package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mel-project/mel/internal/interop"
	"github.com/mel-project/mel/internal/logging"
	"github.com/mel-project/mel/internal/security"
)

func TestYggdrasilDiagnosticsRoute(t *testing.T) {
	var srv Server
	mux := http.NewServeMux()
	srv.registerInteroperabilityRoutes(mux)
	route := "/api/v1/interoperability/yggdrasil"

	req := httptest.NewRequest(http.MethodGet, route, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected missing capability to be rejected, got %d", rec.Code)
	}

	req = req.WithContext(security.WithIdentity(req.Context(), security.SystemIdentity))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected uncached diagnostics, got %d with %v", rec.Code, rec.Header())
	}
	var snapshot interop.YggdrasilSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.State != "disabled" || snapshot.Peers != nil {
		t.Fatalf("expected disabled diagnostics with unknown peers, got %+v", snapshot)
	}
}

func TestReticulumDiagnosticsRoute(t *testing.T) {
	srv := Server{log: logging.New("error", false)}
	mux := http.NewServeMux()
	srv.registerInteroperabilityRoutes(mux)
	route := "/api/v1/interoperability/reticulum"
	req := httptest.NewRequest(http.MethodGet, route, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected missing capability to be rejected, got %d", rec.Code)
	}
	req = req.WithContext(security.WithIdentity(req.Context(), security.SystemIdentity))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var snapshot interop.ReticulumSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || snapshot.State != "disabled" || snapshot.Interfaces != nil {
		t.Fatalf("expected uncached disabled diagnostics, got %d, %v, %+v", rec.Code, rec.Header(), snapshot)
	}
	mutation := httptest.NewRequest(http.MethodPost, route, nil).WithContext(req.Context())
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, mutation)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected read-only route, got %d", rec.Code)
	}
}
