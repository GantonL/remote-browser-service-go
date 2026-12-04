package browser

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

type mockBrowser struct{ idleStarts, idleStops atomic.Int32 }

func (m *mockBrowser) NewPage() (*Page, error) {
	return &Page{Ctx: context.Background(), Close: func() {}}, nil
}
func (m *mockBrowser) StartIdle() { m.idleStarts.Add(1) }
func (m *mockBrowser) StopIdle()  { m.idleStops.Add(1) }

func newTestPool(max int) (*Pool, *mockBrowser) {
	b := &mockBrowser{}
	return NewPool(b, max, slog.New(slog.NewTextHandler(io.Discard, nil))), b
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPoolLimitAndQueue(t *testing.T) {
	p, b := newTestPool(10)
	releases := make([]func(), 0, 10)
	for i := 0; i < 10; i++ {
		_, rel, err := p.Acquire(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, rel)
	}
	if s := p.Stats(); s.Active != 10 || s.Queue != 0 {
		t.Fatalf("got %+v", s)
	}

	got := make(chan func())
	go func() {
		_, rel, _ := p.Acquire(context.Background())
		got <- rel
	}()
	waitFor(t, func() bool { return p.Stats().Queue == 1 })
	if p.Stats().Active != 10 {
		t.Fatalf("got %+v", p.Stats())
	}

	releases[0]()
	releases[0]() // idempotent
	rel := <-got
	if s := p.Stats(); s.Active != 10 || s.Queue != 0 {
		t.Fatalf("got %+v", s)
	}

	rel()
	for _, r := range releases[1:] {
		r()
	}
	if s := p.Stats(); s.Active != 0 {
		t.Fatalf("got %+v", s)
	}
	if b.idleStarts.Load() != 1 {
		t.Fatalf("idle starts = %d", b.idleStarts.Load())
	}
}

func TestPoolQueueCancel(t *testing.T) {
	p, _ := newTestPool(1)
	_, rel, _ := p.Acquire(context.Background())
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error)
	go func() {
		_, _, err := p.Acquire(ctx)
		errc <- err
	}()
	waitFor(t, func() bool { return p.Stats().Queue == 1 })
	cancel()
	if err := <-errc; err == nil {
		t.Fatal("expected error")
	}
	rel()
	if s := p.Stats(); s.Active != 0 || s.Queue != 0 {
		t.Fatalf("got %+v", s)
	}
}
