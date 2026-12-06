package web

import (
	"net/http"

	"github.com/mel-project/mel/internal/interop"
	"github.com/mel-project/mel/internal/security"
)

func (s *Server) registerInteroperabilityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/interoperability/yggdrasil", s.requireMethod(
		security.Require(security.CapReadStatus, s.yggdrasilDiagnostics), http.MethodGet, http.MethodHead,
	))
}

func (s *Server) yggdrasilDiagnostics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	snapshot := interop.ObserveYggdrasil(r.Context(), s.cfg.YggdrasilAdminSocket)
	status := http.StatusOK
	if snapshot.State == "unavailable" {
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, snapshot)
}
