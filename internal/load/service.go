package load

import (
	"fmt"
	"math"

	"github.com/guylahav/remote-browser-service-go/internal/browser"
)

type StatsProvider interface {
	Stats() browser.Stats
}

type BrowserController interface {
	IsAlive() bool
	Kill()
	Warm() error
}

type Response struct {
	Percentage string `json:"percentage"`
	Status     Status `json:"status"`
	Message    string `json:"message"`
	Queue      int    `json:"queue"`
}

type Service struct {
	stats   StatsProvider
	browser BrowserController
}

func NewService(s StatsProvider, b BrowserController) *Service {
	return &Service{stats: s, browser: b}
}

func (s *Service) Status() Response {
	st := s.stats.Stats()
	pct := 0
	if st.Max > 0 {
		pct = int(math.Round(float64(st.Active) / float64(st.Max) * 100))
	}
	status := DetermineStatus(pct)
	return Response{
		Percentage: fmt.Sprintf("%d%%", pct),
		Status:     status,
		Message:    messages[status],
		Queue:      st.Queue,
	}
}

func (s *Service) Prepare() error {
	st := s.stats.Stats()
	if st.Active > 0 || st.Queue > 0 || s.browser.IsAlive() {
		return nil
	}
	return s.browser.Warm()
}

func (s *Service) Reset() {
	if s.browser.IsAlive() {
		s.browser.Kill()
	}
}
