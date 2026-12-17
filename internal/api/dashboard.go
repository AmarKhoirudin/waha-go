package api

import (
	"net/http"

	"github.com/AmarKhoirudin/waha-go/internal/web"
)

func (s *Server) serveDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(web.DashboardHTML)
}
