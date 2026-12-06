package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mel-project/mel/internal/interop"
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
