package pdf

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guylahav/remote-browser-service-go/internal/browser"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-3 }

func TestParseLength(t *testing.T) {
	cases := map[string]float64{"96px": 1, "96": 1, "1in": 1, "2.54cm": 1, "25.4mm": 1, " 5MM ": 5 / 25.4}
	for in, want := range cases {
		got, err := ParseLength(in)
		if err != nil || !approx(float64(got), want) {
			t.Errorf("%q: got %v err %v", in, got, err)
		}
	}
	if _, err := ParseLength("abc"); err == nil {
		t.Error("expected error")
	}
}

func TestBuildPrintParamsDefaults(t *testing.T) {
	p, err := BuildPrintParams(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !approx(p.PaperWidth, 8.2677) || !approx(*p.MarginTop, 5/25.4) || p.Scale != 1 {
		t.Fatalf("got %+v", p)
	}
	l := Length(1)
	p, _ = BuildPrintParams(&Options{Format: "letter", Margin: &Margin{Top: &l}})
	if p.PaperWidth != 8.5 || *p.MarginTop != 1 || *p.MarginBottom != 0 {
		t.Fatalf("got %+v", p)
	}
	if _, err := BuildPrintParams(&Options{Format: "nope"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestClassifyError(t *testing.T) {
	cases := map[string]error{
		ErrNavigation:        errors.New("page load error net::ERR_NAME_NOT_RESOLVED"),
		ErrBrowserConnection: errors.New("Protocol error: x"),
		ErrPDFGeneration:     errors.New("PrintToPDF: boom"),
		ErrTimeout:           context.DeadlineExceeded,
		ErrUnknown:           errors.New("x"),
	}
	for want, err := range cases {
		if got, _ := ClassifyError(err); got != want {
			t.Errorf("%v: got %s want %s", err, got, want)
		}
	}
}

func TestValidate(t *testing.T) {
	ok := Request{URL: "https://a.com", Webhook: &Webhook{URL: "http://b"}, ContainerClass: "main-content"}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := []Request{
		{URL: "nope"},
		{URL: "https://a.com", Webhook: &Webhook{URL: ""}},
		{URL: "https://a.com", ContainerClass: "x{}body"},
	}
	for _, r := range bad {
		if r.Validate() == nil {
			t.Errorf("expected error for %+v", r)
		}
	}
}

type fakePages struct{}

func (fakePages) Acquire(context.Context) (*browser.Page, func(), error) {
	return &browser.Page{Ctx: context.Background(), Close: func() {}}, func() {}, nil
}

type fakeRenderer struct{ err error }

func (f fakeRenderer) Render(context.Context, Request) ([]byte, error) {
	return []byte("%PDF"), f.err
}

func TestEndToEndWebhook(t *testing.T) {
	type got struct {
		fields map[string]string
		file   string
	}
	var mu sync.Mutex
	var calls []got
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseMultipartForm(1 << 20)
		if o := r.Header.Get("Origin"); o != "http://"+r.Host {
			t.Errorf("origin %q, want same-origin http://%s", o, r.Host)
		}
		g := got{fields: map[string]string{}}
		for k, v := range r.MultipartForm.Value {
			g.fields[k] = v[0]
		}
		if f, fh, err := r.FormFile("file"); err == nil {
			if ct := fh.Header.Get("Content-Type"); ct != "application/pdf" || fh.Filename != "document.pdf" {
				t.Errorf("file part: type %q name %q", ct, fh.Filename)
			}
			b, _ := io.ReadAll(f)
			g.file = string(b)
		}
		mu.Lock()
		calls = append(calls, g)
		mu.Unlock()
	}))
	defer hook.Close()

	sender := &HTTPWebhookSender{Client: hook.Client(), Log: discard}
	for _, tc := range []struct {
		err     error
		success string
		file    string
	}{{nil, "true", "%PDF"}, {errors.New("net::ERR"), "false", ""}} {
		calls = nil
		svc := NewService(context.Background(), fakePages{}, fakeRenderer{tc.err}, sender, time.Second, discard)
		mux := http.NewServeMux()
		Register(mux, svc)
		body := `{"url":"https://x.com","webhook":{"url":"` + hook.URL + `","customPayload":{"id":7,"success":"x"}}}`
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/pdf", strings.NewReader(body)))
		if rec.Code != http.StatusAccepted {
			t.Fatalf("status %d", rec.Code)
		}
		svc.Wait()
		if len(calls) != 1 || calls[0].fields["success"] != tc.success || calls[0].fields["id"] != "7" || calls[0].file != tc.file {
			t.Fatalf("got %+v", calls)
		}
		if tc.err != nil && calls[0].fields["errorCode"] != ErrNavigation {
			t.Fatalf("got %+v", calls)
		}
	}
}

func TestHandlerBadRequest(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, NewService(context.Background(), fakePages{}, fakeRenderer{}, nil, time.Second, discard))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/pdf", strings.NewReader(`{"url":"bad"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rec.Code)
	}
}
