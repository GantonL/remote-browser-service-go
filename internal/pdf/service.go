package pdf

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/guylahav/remote-browser-service-go/internal/browser"
)

type PageProvider interface {
	Acquire(ctx context.Context) (*browser.Page, func(), error)
}

type Service struct {
	pages      PageProvider
	renderer   Renderer
	webhook    WebhookSender
	jobTimeout time.Duration
	log        *slog.Logger

	baseCtx context.Context
	wg      sync.WaitGroup
}

func NewService(baseCtx context.Context, pages PageProvider, r Renderer, wh WebhookSender, jobTimeout time.Duration, log *slog.Logger) *Service {
	return &Service{baseCtx: baseCtx, pages: pages, renderer: r, webhook: wh, jobTimeout: jobTimeout, log: log.With("component", "PDFService")}
}

// Generate starts a background job and returns immediately.
func (s *Service) Generate(req Request) {
	s.log.Info("Received PDF generation request", "url", req.URL)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.run(req)
	}()
}

// Wait blocks until all running jobs finish.
func (s *Service) Wait() { s.wg.Wait() }

func (s *Service) run(req Request) {
	ctx, cancel := context.WithTimeout(s.baseCtx, s.jobTimeout)
	defer cancel()

	pdf, err := s.render(ctx, req)
	if err != nil {
		s.log.Error("PDF generation failed", "url", req.URL, "err", err)
		if req.Webhook == nil {
			return
		}
		code, msg := ClassifyError(err)
		s.log.Info("Sending error webhook", "to", req.Webhook.URL)
		if err := s.webhook.Send(s.baseCtx, *req.Webhook, map[string]any{"success": false, "errorCode": code, "errorMessage": msg}, nil); err != nil {
			s.log.Error("Failed to send error webhook", "err", err)
		}
		return
	}

	s.log.Info("PDF generated successfully", "bytes", len(pdf))
	if req.Webhook == nil {
		return
	}
	s.log.Info("Sending success webhook", "to", req.Webhook.URL)
	if err := s.webhook.Send(s.baseCtx, *req.Webhook, map[string]any{"success": true}, pdf); err != nil {
		s.log.Error("Failed to send success webhook", "err", err)
	}
}

func (s *Service) render(ctx context.Context, req Request) ([]byte, error) {
	page, release, err := s.pages.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	tabCtx, cancel := context.WithCancel(page.Ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()

	s.log.Info("Navigating", "url", req.URL)
	pdf, err := s.renderer.Render(tabCtx, req)
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return pdf, err
}
