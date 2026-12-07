package web

import (
	"net/http"
	"time"

	"github.com/mel-project/mel/internal/interop"
	"github.com/mel-project/mel/internal/security"
)

func (s *Server) registerInteroperabilityRoutes(mux *http.ServeMux) {
	register := func(protocol string, handler http.HandlerFunc) {
		mux.HandleFunc("/api/v1/interoperability/"+protocol, s.requireMethod(
			security.Require(security.CapReadStatus, handler), http.MethodGet, http.MethodHead,
		))
	}
	register("yggdrasil", s.yggdrasilDiagnostics)
	register("reticulum", s.reticulumDiagnostics)
}

func (s *Server) yggdrasilDiagnostics(w http.ResponseWriter, r *http.Request) {
	snapshot := interop.ObserveYggdrasil(r.Context(), s.cfg.YggdrasilAdminSocket)
	writeDiagnostics(w, snapshot.State, snapshot)
}

func (s *Server) reticulumDiagnostics(w http.ResponseWriter, _ *http.Request) {
	snapshot := interop.ReadReticulumStatus(s.cfg.ReticulumStatusFile, time.Now())
	writeDiagnostics(w, snapshot.State, snapshot)
}

func writeDiagnostics(w http.ResponseWriter, state string, snapshot any) {
	w.Header().Set("Cache-Control", "no-store")
	status := http.StatusOK
	if state == "unavailable" || state == "stale" {
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, snapshot)
}
