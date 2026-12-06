package web

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/mel-project/mel/internal/db"
	"github.com/mel-project/mel/internal/fleet"
	"github.com/mel-project/mel/internal/security"
)

// registerFleetEvidenceRoutes keeps the offline evidence surface together.
func (s *Server) registerFleetEvidenceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/fleet/remote-evidence", s.requireMethod(s.fleetRemoteEvidenceHandler, http.MethodGet, http.MethodHead, http.MethodPost))
	mux.HandleFunc("/api/v1/fleet/remote-evidence/", s.requireMethod(s.fleetRemoteEvidenceItemHandler, http.MethodGet, http.MethodHead))
	mux.HandleFunc("/api/v1/fleet/imports", s.requireMethod(s.fleetImportBatchHandler, http.MethodGet, http.MethodHead))
	mux.HandleFunc("/api/v1/fleet/imports/", s.requireMethod(s.fleetImportBatchItemHandler, http.MethodGet, http.MethodHead))
}

// SetFleetImport wires offline remote evidence import/list (instance-local; not live federation).
func (s *Server) SetFleetImport(
	importFn func(raw []byte, strictOrigin bool, actor string) (map[string]any, error),
	listFn func(limit int) ([]db.ImportedRemoteEvidenceRecord, error),
	getFn func(id string) (db.ImportedRemoteEvidenceRecord, bool, error),
) {
	s.importRemoteEvidence = importFn
	s.listImportedRemoteEvidence = listFn
	s.getImportedRemoteEvidence = getFn
}

func (s *Server) fleetRemoteEvidenceHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		security.Require(security.CapExecuteAction, func(w http.ResponseWriter, r *http.Request) {
			s.fleetRemoteEvidenceImportHandler(w, r)
		})(w, r)
		return
	}
	security.RequireAny([]security.Capability{security.CapReadStatus, security.CapReadIncidents}, func(w http.ResponseWriter, r *http.Request) {
		s.fleetRemoteEvidenceListHandler(w, r)
	})(w, r)
}

func (s *Server) fleetRemoteEvidenceItemHandler(w http.ResponseWriter, r *http.Request) {
	security.RequireAny([]security.Capability{security.CapReadStatus, security.CapReadIncidents}, func(w http.ResponseWriter, r *http.Request) {
		s.fleetRemoteEvidenceGetHandler(w, r)
	})(w, r)
}

func (s *Server) fleetImportBatchHandler(w http.ResponseWriter, r *http.Request) {
	security.RequireAny([]security.Capability{security.CapReadStatus, security.CapReadIncidents}, func(w http.ResponseWriter, r *http.Request) {
		s.fleetImportBatchListHandler(w, r)
	})(w, r)
}

func (s *Server) fleetImportBatchItemHandler(w http.ResponseWriter, r *http.Request) {
	security.RequireAny([]security.Capability{security.CapReadStatus, security.CapReadIncidents}, func(w http.ResponseWriter, r *http.Request) {
		s.fleetImportBatchGetHandler(w, r)
	})(w, r)
}

func (s *Server) fleetRemoteEvidenceImportHandler(w http.ResponseWriter, r *http.Request) {
	if s.importRemoteEvidence == nil {
		writeError(w, http.StatusServiceUnavailable, "remote evidence import not wired", "")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, fleet.MaxRemoteEvidenceBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "remote evidence exceeds the request size limit", "")
			return
		}
		writeError(w, http.StatusBadRequest, "could not read body", "")
		return
	}
	strict := strings.EqualFold(r.URL.Query().Get("strict_origin"), "1") ||
		strings.EqualFold(r.URL.Query().Get("strict_origin"), "true")
	identity, _ := security.GetIdentity(r.Context())
	out, err := s.importRemoteEvidence(raw, strict, identity.ActorID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not store remote evidence", "")
		return
	}
	status := http.StatusOK
	if v, ok := out["status"].(string); ok {
		switch v {
		case "error":
			status = http.StatusBadRequest
		case "rejected":
			status = http.StatusUnprocessableEntity
		}
	}
	writeJSON(w, status, out)
}

func (s *Server) fleetRemoteEvidenceListHandler(w http.ResponseWriter, r *http.Request) {
	if s.listImportedRemoteEvidence == nil {
		writeJSON(w, http.StatusOK, map[string]any{"imports": []any{}, "note": "fleet import hooks not wired"})
		return
	}
	limit := parseIntOr(r.URL.Query().Get("limit"), 50)
	if limit > 500 {
		limit = 500
	}
	batchID := strings.TrimSpace(r.URL.Query().Get("batch_id"))
	protocol := r.URL.Query().Get("protocol")
	if protocol != "" && (!fleet.ValidMeshProtocolID(protocol) || batchID != "") {
		writeError(w, http.StatusBadRequest, "protocol must be a lowercase identifier and is separate from batch_id", "")
		return
	}
	if (batchID != "" || protocol != "") && s.db == nil {
		writeError(w, http.StatusServiceUnavailable, db.ErrDatabaseUnavailable, "")
		return
	}
	var rows []db.ImportedRemoteEvidenceRecord
	var err error
	if protocol != "" {
		rows, err = s.db.ListImportedMeshReportsByProtocol(protocol, limit)
	} else if batchID != "" {
		rows, err = s.db.ImportedRemoteEvidenceByBatch(batchID)
	} else {
		rows, err = s.listImportedRemoteEvidence(limit)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list imports", err.Error())
		return
	}
	truth, err := fleet.BuildTruthSummary(s.cfg, s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not build fleet truth", err.Error())
		return
	}
	summaries, err := fleet.SummarizeImportedRemoteEvidenceRecords(truth, rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not inspect imports", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"imports":          rows,
		"summaries":        summaries,
		"count":            len(rows),
		"batch_id":         batchID,
		"truth_posture":    truth,
		"inspection_notes": []string{"Imported remote evidence remains distinct from local observations. Related evidence analysis is explanatory only; rows are not silently merged."},
	})
}

func (s *Server) fleetRemoteEvidenceGetHandler(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/v1/fleet/remote-evidence/")
	id = strings.TrimSpace(id)
	if id == "" {
		writeError(w, http.StatusBadRequest, "import id required", "")
		return
	}
	if s.getImportedRemoteEvidence == nil {
		writeError(w, http.StatusServiceUnavailable, "remote evidence import not wired", "")
		return
	}
	rec, ok, err := s.getImportedRemoteEvidence(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load import", err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "import not found", "")
		return
	}
	rows, err := s.listImportedRemoteEvidence(500)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not inspect related imports", err.Error())
		return
	}
	truth, err := fleet.BuildTruthSummary(s.cfg, s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not build fleet truth", err.Error())
		return
	}
	inspection, err := fleet.InspectImportedRemoteEvidenceRecord(truth, rec, rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not inspect import", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"import":        rec,
		"inspection":    inspection,
		"truth_posture": truth,
	})
}

func (s *Server) fleetImportBatchListHandler(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		writeJSON(w, http.StatusOK, map[string]any{"batches": []any{}, "note": db.ErrDatabaseUnavailable})
		return
	}
	limit := parseIntOr(r.URL.Query().Get("limit"), 50)
	if limit > 500 {
		limit = 500
	}
	rows, err := s.db.ListRemoteImportBatches(limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list import batches", err.Error())
		return
	}
	summaries, err := fleet.SummarizeRemoteImportBatches(rows)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not summarize import batches", err.Error())
		return
	}
	truth, err := fleet.BuildTruthSummary(s.cfg, s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not build fleet truth", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"batches":       rows,
		"summaries":     summaries,
		"count":         len(rows),
		"truth_posture": truth,
		"note":          "Import batches are offline audit containers. They preserve source payloads and validation posture, not live federation state.",
	})
}

func (s *Server) fleetImportBatchGetHandler(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		writeError(w, http.StatusServiceUnavailable, db.ErrDatabaseUnavailable, "")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/v1/fleet/imports/")
	id = strings.TrimSpace(id)
	if id == "" {
		writeError(w, http.StatusBadRequest, "batch id required", "")
		return
	}
	batch, ok, err := s.db.GetRemoteImportBatch(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load import batch", err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "import batch not found", "")
		return
	}
	limit := parseIntOr(r.URL.Query().Get("limit"), 100)
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	offset := parseIntOr(r.URL.Query().Get("offset"), 0)
	if offset < 0 {
		offset = 0
	}
	batchItems, err := s.db.ImportedRemoteEvidenceByBatch(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load batch items", err.Error())
		return
	}
	totalItems := len(batchItems)
	start := offset
	if start > totalItems {
		start = totalItems
	}
	end := start + limit
	if end > totalItems {
		end = totalItems
	}
	pagedItems := batchItems[start:end]
	allItems, err := s.db.ListImportedRemoteEvidence(500)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load related import items", err.Error())
		return
	}
	truth, err := fleet.BuildTruthSummary(s.cfg, s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not build fleet truth", err.Error())
		return
	}
	inspection, err := fleet.InspectRemoteImportBatchRecord(truth, batch, batchItems, allItems)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not inspect import batch", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"batch":         batch,
		"items":         pagedItems,
		"inspection":    inspection,
		"truth_posture": truth,
		"pagination": map[string]any{
			"limit":          limit,
			"offset":         offset,
			"returned":       len(pagedItems),
			"total":          totalItems,
			"truncated":      end < totalItems,
			"max_limit":      500,
			"related_capped": len(allItems) >= 500,
		},
	})
}

func (s *Server) fleetMergeExplainHandler(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	keyA := q.Get("key_a")
	keyB := q.Get("key_b")
	sameObserver := strings.EqualFold(q.Get("same_observer"), "1") || strings.EqualFold(q.Get("same_observer"), "true")
	c := fleet.ClassifyMerge(keyA, keyB, sameObserver)
	writeJSON(w, http.StatusOK, map[string]any{
		"classification":   c,
		"explain_operator": fleet.ExplainMergeForOperator(c),
		"merge_inspection": fleet.MergeInspectionFromClassification(c),
		"physics_note":     "Structural dedupe only; does not prove RF coverage, flooding, or routing outcomes.",
	})
}
