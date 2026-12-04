package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"github.com/guylahav/remote-browser-service-go/internal/browser"
	"github.com/guylahav/remote-browser-service-go/internal/config"
	"github.com/guylahav/remote-browser-service-go/internal/health"
	"github.com/guylahav/remote-browser-service-go/internal/httpx"
	"github.com/guylahav/remote-browser-service-go/internal/load"
	"github.com/guylahav/remote-browser-service-go/internal/pdf"
)

func main() {
	_ = godotenv.Load()
	cfg := config.Load()
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	jobsCtx, cancelJobs := context.WithCancel(context.Background())
	defer cancelJobs()

	manager := browser.NewManager(cfg.ChromePath, cfg.BrowserIdleTimeout, log)
	pool := browser.NewPool(manager, cfg.MaxPages, log)
	sender := &pdf.HTTPWebhookSender{
		Client:  &http.Client{Timeout: cfg.WebhookTimeout},
		Origin:  "http://" + cfg.RailwayPrivateDomain + ":" + cfg.Port,
		Retries: cfg.WebhookRetries,
		Log:     log.With("component", "Webhook"),
	}
	pdfService := pdf.NewService(jobsCtx, pool, pdf.ChromeRenderer{}, sender, cfg.JobTimeout, log)

	mux := http.NewServeMux()
	health.Register(mux)
	load.Register(mux, load.NewService(pool, manager))
	pdf.Register(mux, pdfService)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           httpx.Chain(mux, httpx.Recover(log), httpx.CORS, httpx.Logger(log)),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Info("listening", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server error", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.JobTimeout)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)

	done := make(chan struct{})
	go func() { pdfService.Wait(); close(done) }()
	select {
	case <-done:
	case <-shutdownCtx.Done():
		cancelJobs()
		<-done
	}
	manager.Kill()
}
