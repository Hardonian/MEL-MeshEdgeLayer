package interop

import (
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestYggdrasilPartialAndRedacted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin.sock")
	socket, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	requests := make(chan string, 2)
	go func() {
		for _, response := range []string{
			`{"status":"success","request":{"request":"getSelf"},"response":{"routing_entries":3,"key":"private-to-output","address":"200::1"}}`,
			`{"status":"success","request":{"request":"getPeers"},"response":{"peers":[{"remote":"private-endpoint"}]}}`,
		} {
			conn, err := socket.Accept()
			if err != nil {
				return
			}
			var request map[string]string
			_ = json.NewDecoder(conn).Decode(&request)
			requests <- request["request"]
			_, _ = conn.Write([]byte(response))
			_ = conn.Close()
		}
	}()

	report := ObserveYggdrasil(context.Background(), path)
	if report.State != "partial" || report.Reason != "incomplete_peer_response" || report.Node == nil || report.Node.RoutingEntries != 3 || report.Peers != nil {
		t.Fatalf("unexpected diagnostics: %+v", report)
	}
	if len(requests) != 2 || <-requests != "getSelf" || <-requests != "getPeers" {
		t.Fatal("unexpected admin commands")
	}
	encoded, _ := json.Marshal(report)
	if strings.Contains(string(encoded), "private") || strings.Contains(string(encoded), "200::1") {
		t.Fatal("diagnostics exposed source metadata")
	}
}

func TestYggdrasilTimeout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin.sock")
	socket, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	report := ObserveYggdrasil(ctx, path)
	if report.State != "unavailable" || report.Reason != "timeout" || report.Node != nil || report.Peers != nil {
		t.Fatalf("unexpected timeout: %+v", report)
	}
}
