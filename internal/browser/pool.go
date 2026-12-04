package browser

import (
	"context"
	"log/slog"
	"sync"
)

// Browser is what the pool needs from a browser implementation.
type Browser interface {
	NewPage() (*Page, error)
	StartIdle()
	StopIdle()
}

type Stats struct {
	Active int
	Queue  int
	Max    int
}

// Pool limits concurrent pages and queues extra requests FIFO.
type Pool struct {
	browser Browser
	max     int
	log     *slog.Logger

	mu      sync.Mutex
	active  int
	waiters []chan struct{}
}

func NewPool(b Browser, max int, log *slog.Logger) *Pool {
	return &Pool{browser: b, max: max, log: log.With("component", "PageService")}
}

// Acquire returns a page once a slot is free. Call release when done.
func (p *Pool) Acquire(ctx context.Context) (*Page, func(), error) {
	if err := p.acquireSlot(ctx); err != nil {
		return nil, nil, err
	}
	p.browser.StopIdle()

	page, err := p.browser.NewPage()
	if err != nil {
		p.releaseSlot()
		return nil, nil, err
	}
	p.log.Info("Page created", "active", p.Stats().Active)

	var once sync.Once
	release := func() {
		once.Do(func() {
			page.Close()
			p.releaseSlot()
			p.log.Info("Page closed", "active", p.Stats().Active)
		})
	}
	return page, release, nil
}

func (p *Pool) acquireSlot(ctx context.Context) error {
	p.mu.Lock()
	if p.active < p.max && len(p.waiters) == 0 {
		p.active++
		p.mu.Unlock()
		return nil
	}
	ch := make(chan struct{})
	p.waiters = append(p.waiters, ch)
	p.mu.Unlock()
	p.log.Info("Max pages reached. Queuing request...")

	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		p.mu.Lock()
		for i, w := range p.waiters {
			if w == ch {
				p.waiters = append(p.waiters[:i], p.waiters[i+1:]...)
				p.mu.Unlock()
				return ctx.Err()
			}
		}
		p.mu.Unlock()
		// Slot was handed over concurrently; give it back.
		p.releaseSlot()
		return ctx.Err()
	}
}

// releaseSlot hands the slot to the next waiter or frees it.
func (p *Pool) releaseSlot() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.waiters) > 0 {
		next := p.waiters[0]
		p.waiters = p.waiters[1:]
		p.log.Info("Processing queued page request...")
		close(next)
		return
	}
	p.active--
	if p.active == 0 {
		p.browser.StartIdle()
	}
}

func (p *Pool) Stats() Stats {
	p.mu.Lock()
	defer p.mu.Unlock()
	return Stats{Active: p.active, Queue: len(p.waiters), Max: p.max}
}
