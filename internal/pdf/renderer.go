package pdf

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// Renderer turns a tab into PDF bytes.
type Renderer interface {
	Render(tabCtx context.Context, req Request) ([]byte, error)
}

type ChromeRenderer struct{}

const (
	idleMaxInflight = 2 // networkidle2
	idleQuietPeriod = 500 * time.Millisecond
)

func (ChromeRenderer) Render(ctx context.Context, req Request) ([]byte, error) {
	params, err := BuildPrintParams(req.Options)
	if err != nil {
		return nil, err
	}
	idle, err := watchNetworkIdle(ctx)
	if err != nil {
		return nil, err
	}

	steps := []chromedp.Action[chromedp.Void]{
		chromedp.Func(func(ctx context.Context, t *chromedp.Target) error {
			if _, err := cdp.Call(ctx, t, network.Enable, network.EnableParams{}); err != nil {
				return err
			}
			_, err := cdp.Call(ctx, t, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Media: "print"})
			return err
		}),
		chromedp.Navigate(req.URL),
		chromedp.Func(func(ctx context.Context, _ *chromedp.Target) error {
			select {
			case <-idle:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}),
		awaitJS(`document.fonts.ready.then(() => true)`),
	}
	if req.ContainerClass != "" {
		steps = append(steps, awaitJS(containerOnlyScript(req.ContainerClass)))
	}
	if err := chromedp.Do(ctx, steps...); err != nil {
		return nil, err
	}

	pdf, err := chromedp.Run(ctx, chromedp.PrintToPDF(func(p *page.PrintToPDFParams) { *p = *params }))
	if err != nil {
		return nil, fmt.Errorf("PrintToPDF: %w", err)
	}
	return pdf, nil
}

func awaitJS(expr string) chromedp.Action[chromedp.Void] {
	return chromedp.Evaluate[chromedp.Void](expr, chromedp.EvalAwaitPromise)
}

// watchNetworkIdle closes the returned channel once the page has loaded and
// at most idleMaxInflight requests have been in flight for idleQuietPeriod.
func watchNetworkIdle(ctx context.Context) (<-chan struct{}, error) {
	done := make(chan struct{})
	var (
		mu       sync.Mutex
		inflight = map[network.RequestID]struct{}{}
		loaded   bool
		timer    *time.Timer
		once     sync.Once
	)
	err := chromedp.Listen(ctx, func(ev any) {
		mu.Lock()
		defer mu.Unlock()
		switch e := ev.(type) {
		case *network.EventRequestWillBeSent:
			inflight[e.RequestID] = struct{}{}
		case *network.EventLoadingFinished:
			delete(inflight, e.RequestID)
		case *network.EventLoadingFailed:
			delete(inflight, e.RequestID)
		case *page.EventLoadEventFired:
			loaded = true
		default:
			return
		}
		if timer != nil {
			timer.Stop()
		}
		if loaded && len(inflight) <= idleMaxInflight {
			timer = time.AfterFunc(idleQuietPeriod, func() { once.Do(func() { close(done) }) })
		}
	})
	return done, err
}

func containerOnlyScript(class string) string {
	css := fmt.Sprintf(`
@media print {
  body * { visibility: hidden !important; }
  .%[1]s, .%[1]s * { visibility: visible !important; }
  .%[1]s { position: absolute; top: 0; width: 100%%; left: 50%%; transform: translateX(-50%%); }
  * { overflow: visible !important; }
  [style*="position: fixed"], [style*="position: sticky"] { position: static !important; }
}`, class)
	js, _ := json.Marshal(css)
	return fmt.Sprintf(`(() => { const s = document.createElement('style'); s.textContent = %s; document.head.appendChild(s); return true; })()`, js)
}
