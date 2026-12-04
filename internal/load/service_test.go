package load

import (
	"testing"

	"github.com/guylahav/remote-browser-service-go/internal/browser"
)

type fakeStats browser.Stats

func (f fakeStats) Stats() browser.Stats { return browser.Stats(f) }

type fakeBrowser struct{ alive, warmed, killed bool }

func (f *fakeBrowser) IsAlive() bool { return f.alive }
func (f *fakeBrowser) Kill()         { f.killed = true }
func (f *fakeBrowser) Warm() error   { f.warmed = true; return nil }

func TestDetermineStatus(t *testing.T) {
	cases := map[int]Status{0: Minimum, 1: Low, 30: Low, 31: Medium, 70: Medium, 71: High, 99: High, 100: Extreme, 150: Extreme}
	for pct, want := range cases {
		if got := DetermineStatus(pct); got != want {
			t.Errorf("%d: got %s want %s", pct, got, want)
		}
	}
}

func TestStatus(t *testing.T) {
	s := NewService(fakeStats{Active: 3, Queue: 2, Max: 10}, &fakeBrowser{})
	r := s.Status()
	if r.Percentage != "30%" || r.Status != Low || r.Queue != 2 || r.Message != messages[Low] {
		t.Fatalf("got %+v", r)
	}
}

func TestPrepare(t *testing.T) {
	b := &fakeBrowser{}
	_ = NewService(fakeStats{Max: 10}, b).Prepare()
	if !b.warmed {
		t.Fatal("expected warm")
	}
	b = &fakeBrowser{}
	_ = NewService(fakeStats{Active: 1, Max: 10}, b).Prepare()
	if b.warmed {
		t.Fatal("unexpected warm")
	}
}

func TestReset(t *testing.T) {
	b := &fakeBrowser{alive: true}
	NewService(fakeStats{Max: 10}, b).Reset()
	if !b.killed {
		t.Fatal("expected kill")
	}
}
