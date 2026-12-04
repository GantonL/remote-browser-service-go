package load

import (
	"net/http"

	"github.com/guylahav/remote-browser-service-go/internal/httpx"
)

func Register(mux *http.ServeMux, s *Service) {
	mux.HandleFunc("GET /load", func(w http.ResponseWriter, _ *http.Request) {
		httpx.JSON(w, http.StatusOK, s.Status())
	})
	mux.HandleFunc("POST /load/prepare", func(w http.ResponseWriter, _ *http.Request) {
		if err := s.Prepare(); err != nil {
			httpx.Error(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("POST /load/reset", func(w http.ResponseWriter, _ *http.Request) {
		s.Reset()
		w.WriteHeader(http.StatusOK)
	})
}
