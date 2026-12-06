package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/mel-project/mel/internal/replay"
	"github.com/mel-project/mel/internal/security"
)

func (s *Server) registerTransportReplayRoute(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/transports/replay", s.requireMethod(
		security.Require(security.CapExportBundle, s.transportReplay),
		http.MethodGet, http.MethodHead,
	))
}

func (s *Server) transportReplay(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Platform.Retention.AllowExport {
		writeError(w, http.StatusForbidden, "transport replay export is disabled by policy", "")
		return
	}
	name := r.URL.Query().Get("transport")
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		var err error
		limit, err = strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "limit must be an integer", "")
			return
		}
	}
	if strings.TrimSpace(name) == "" || limit < 1 || limit > replay.MaxTransportEvents {
		writeError(w, http.StatusBadRequest, "transport and a limit between 1 and 1000 are required", "")
		return
	}
	if s.db == nil {
		writeError(w, http.StatusServiceUnavailable, "transport replay database is unavailable", "")
		return
	}
	report, err := replay.ReplayTransport(s.db, name, limit)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "transport replay is unavailable", "")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, report)
}
