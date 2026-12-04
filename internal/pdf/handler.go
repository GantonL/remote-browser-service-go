package pdf

import (
	"encoding/json"
	"net/http"

	"github.com/guylahav/remote-browser-service-go/internal/httpx"
)

const maxBodyBytes = 1 << 20

func Register(mux *http.ServeMux, s *Service) {
	mux.HandleFunc("POST /pdf", func(w http.ResponseWriter, r *http.Request) {
		var req Request
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil {
			httpx.Error(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
			return
		}
		if err := req.Validate(); err != nil {
			httpx.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		s.Generate(req)
		httpx.JSON(w, http.StatusAccepted, map[string]string{
			"message": "PDF generation started in background, check webhook for result",
		})
	})
}
