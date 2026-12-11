package pdf

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"sort"
	"time"
)

type WebhookSender interface {
	Send(ctx context.Context, wh Webhook, status map[string]any, file []byte) error
}

type HTTPWebhookSender struct {
	Client  *http.Client
	Origin  string
	Retries int
	Log     *slog.Logger
}

func (s *HTTPWebhookSender) Send(ctx context.Context, wh Webhook, status map[string]any, file []byte) error {
	body, contentType, err := buildMultipart(wh.CustomPayload, status, file)
	if err != nil {
		return err
	}

	var lastErr error
	for attempt := 0; attempt <= s.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-time.After(time.Duration(1<<(attempt-1)) * time.Second):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		retry, err := s.post(ctx, wh.URL, body, contentType)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retry {
			break
		}
		s.Log.Warn("webhook attempt failed", "attempt", attempt+1, "err", err)
	}
	return lastErr
}

func (s *HTTPWebhookSender) post(ctx context.Context, url string, body []byte, contentType string) (retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", contentType)
	origin := s.Origin
	if origin == "" {
		// Same-origin so receivers with CSRF origin checks accept it.
		origin = req.URL.Scheme + "://" + req.URL.Host
	}
	req.Header.Set("Origin", origin)

	resp, err := s.Client.Do(req)
	if err != nil {
		return true, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		s.Log.Info("Webhook request successful", "status", resp.StatusCode)
		return false, nil
	}
	text, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests,
		fmt.Errorf("webhook request failed with status %d: %s", resp.StatusCode, text)
}

// buildMultipart writes file (if any) then customPayload merged with status (status wins).
func buildMultipart(custom, status map[string]any, file []byte) ([]byte, string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	if file != nil {
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", `form-data; name="file"; filename="document.pdf"`)
		h.Set("Content-Type", "application/pdf")
		fw, err := mw.CreatePart(h)
		if err != nil {
			return nil, "", err
		}
		if _, err := fw.Write(file); err != nil {
			return nil, "", err
		}
	}

	merged := make(map[string]any, len(custom)+len(status))
	for k, v := range custom {
		merged[k] = v
	}
	for k, v := range status {
		merged[k] = v
	}
	keys := make([]string, 0, len(merged))
	for k := range merged {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := mw.WriteField(k, stringify(merged[k])); err != nil {
			return nil, "", err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), mw.FormDataContentType(), nil
}

func stringify(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return t
	case bool, float64, int:
		return fmt.Sprint(t)
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}
