package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/mel-project/mel/internal/db"
	"github.com/mel-project/mel/internal/fleet"
	"github.com/mel-project/mel/internal/replay"
	"github.com/mel-project/mel/internal/security"
)

func TestEvidenceImportUsesAuthenticatedActorAndBoundsBody(t *testing.T) {
	srv := newTestServer(t, nil, nil)
	actor := ""
	srv.SetFleetImport(func(_ []byte, _ bool, got string) (map[string]any, error) {
		actor = got
		return map[string]any{"status": "imported"}, nil
	}, nil, nil)
	mux := http.NewServeMux()
	srv.registerFleetEvidenceRoutes(mux)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/fleet/remote-evidence?actor=wrong", strings.NewReader("{}"))
	req.Header.Set("X-Operator-ID", "also-wrong")
	identity := security.BuildAdminIdentity("authenticated")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req.WithContext(security.WithIdentity(req.Context(), identity)))
	if rec.Code != http.StatusOK || actor != identity.ActorID {
		t.Fatalf("actor=%q HTTP=%d", actor, rec.Code)
	}

	actor = ""
	req = httptest.NewRequest(http.MethodPost, "/api/v1/fleet/remote-evidence", strings.NewReader(strings.Repeat(" ", fleet.MaxRemoteEvidenceBytes+1)))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req.WithContext(security.WithIdentity(req.Context(), identity)))
	if rec.Code != http.StatusRequestEntityTooLarge || actor != "" {
		t.Fatalf("oversize import reached service: actor=%q HTTP=%d", actor, rec.Code)
	}
}

func TestTransportReplayHTTPMatchesSharedContract(t *testing.T) {
	srv := newTestServer(t, nil, func(database *db.DB) {
		for _, row := range [][2]string{
			{"transport", "transport connected"}, {"node", "node observed via transport"},
			{"transport", "transport subscribe failed"}, {"transport", "transport connected"},
			{"transport", "duplicate packet ignored after dedupe"},
		} {
			if err := database.InsertAuditLog(row[0], "info", row[1], map[string]any{"transport": "test-tcp", "payload_hex": "sensitive"}); err != nil {
				t.Fatal(err)
			}
		}
	})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/transports/replay?transport=test-tcp", nil)
	rec := httptest.NewRecorder()
	srv.http.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), "sensitive") {
		t.Fatalf("unexpected replay response: HTTP=%d %s", rec.Code, rec.Body.String())
	}
	golden, err := os.ReadFile("../../docs/contributor/mesh-conformance/replay-example.json")
	if err != nil {
		t.Fatal(err)
	}
	var want, got replay.TransportReport
	if err := json.Unmarshal(golden, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("replay contract mismatch: got %+v; want %+v", got, want)
	}

	mux := http.NewServeMux()
	srv.registerTransportReplayRoute(mux)
	viewer := security.Identity{ActorID: "viewer", Capabilities: map[security.Capability]bool{security.CapReadStatus: true}}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req.WithContext(security.WithIdentity(req.Context(), viewer)))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status-only identity received replay: HTTP=%d", rec.Code)
	}
}
