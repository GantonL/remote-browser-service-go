package browser

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/chromedp/chromedp"
)

// Page is a browser tab. Ctx is a chromedp context bound to the tab; Close closes it.
type Page struct {
	Ctx   context.Context
	Close func()
}

// Manager owns a single lazily-launched Chromium instance that shuts down after being idle.
type Manager struct {
	execPath    string
	idleTimeout time.Duration
	log         *slog.Logger

	mu            sync.Mutex
	browserCtx    context.Context
	cancelBrowser context.CancelFunc
	cancelAlloc   context.CancelFunc
	launching     chan struct{}
	launchErr     error
	idleTimer     *time.Timer
}

func NewManager(execPath string, idleTimeout time.Duration, log *slog.Logger) *Manager {
	return &Manager{execPath: execPath, idleTimeout: idleTimeout, log: log.With("component", "BrowserService")}
}

func (m *Manager) IsAlive() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.aliveLocked()
}

func (m *Manager) aliveLocked() bool {
	return m.browserCtx != nil && m.browserCtx.Err() == nil
}

// Warm launches the browser if needed and arms the idle timer.
func (m *Manager) Warm() error {
	if _, err := m.get(); err != nil {
		return err
	}
	m.StartIdle()
	return nil
}

// NewPage opens a new tab, relaunching the browser once if it turned out to be dead.
func (m *Manager) NewPage() (*Page, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		bctx, err := m.get()
		if err != nil {
			return nil, err
		}
		tabCtx, cancel := chromedp.NewContext(bctx)
		if err := chromedp.Do(tabCtx); err != nil {
			cancel()
			lastErr = err
			m.log.Error("failed to open page, relaunching browser", "err", err)
			m.Kill()
			continue
		}
		return &Page{Ctx: tabCtx, Close: cancel}, nil
	}
	return nil, fmt.Errorf("open page: %w", lastErr)
}

func (m *Manager) get() (context.Context, error) {
	for {
		m.mu.Lock()
		if m.aliveLocked() {
			ctx := m.browserCtx
			m.mu.Unlock()
			return ctx, nil
		}
		if wait := m.launching; wait != nil {
			m.mu.Unlock()
			m.log.Info("Browser launch already in progress, waiting...")
			<-wait
			m.mu.Lock()
			err := m.launchErr
			m.mu.Unlock()
			if err != nil {
				return nil, err
			}
			continue
		}
		done := make(chan struct{})
		m.launching = done
		m.mu.Unlock()

		m.log.Info("Browser disconnected or not found, relaunching...")
		err := m.launch()

		m.mu.Lock()
		m.launchErr = err
		m.launching = nil
		m.mu.Unlock()
		close(done)
		if err != nil {
			return nil, err
		}
	}
}

func (m *Manager) launch() error {
	m.Kill()
	m.log.Info("Launching new browser instance...")

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.NoSandbox,
		chromedp.Flag("disable-setuid-sandbox", true),
		chromedp.Flag("font-render-hinting", "none"),
		chromedp.Flag("force-color-profile", "srgb"),
		chromedp.Flag("disable-font-subpixel-positioning", true),
	)
	if m.execPath != "" {
		opts = append(opts, chromedp.ExecPath(m.execPath))
	}

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	browserCtx, cancelBrowser := chromedp.NewContext(allocCtx)
	if err := chromedp.Do(browserCtx); err != nil {
		cancelBrowser()
		cancelAlloc()
		m.log.Error("Failed to launch browser", "err", err)
		return fmt.Errorf("launch browser: %w", err)
	}

	m.mu.Lock()
	m.browserCtx, m.cancelBrowser, m.cancelAlloc = browserCtx, cancelBrowser, cancelAlloc
	m.mu.Unlock()
	m.log.Info("Browser launched successfully.")
	return nil
}

// Kill closes the browser (if any). Open tabs get cancelled and their owners release them.
func (m *Manager) Kill() {
	m.mu.Lock()
	cancelBrowser, cancelAlloc := m.cancelBrowser, m.cancelAlloc
	m.browserCtx, m.cancelBrowser, m.cancelAlloc = nil, nil, nil
	m.stopIdleLocked()
	m.mu.Unlock()

	if cancelBrowser != nil {
		m.log.Info("Closing browser instance...")
		cancelBrowser()
		cancelAlloc()
	}
}

// StartIdle (re)arms the idle-shutdown timer.
func (m *Manager) StartIdle() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopIdleLocked()
	m.idleTimer = time.AfterFunc(m.idleTimeout, func() {
		m.log.Info("Browser shutting down on purpose by debounce...")
		m.Kill()
	})
}

func (m *Manager) StopIdle() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopIdleLocked()
}

func (m *Manager) stopIdleLocked() {
	if m.idleTimer != nil {
		m.idleTimer.Stop()
		m.idleTimer = nil
	}
}
