package service

import (
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mel-project/mel/internal/config"
	"github.com/mel-project/mel/internal/replay"
)

func TestInterruptedTCPTransportReplay(t *testing.T) {
	peer, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()

	const name = "synthetic-tcp"
	cfg := config.Default()
	cfg.Storage.DataDir = t.TempDir()
	cfg.Storage.DatabasePath = filepath.Join(cfg.Storage.DataDir, "mel.db")
	cfg.Bind.API = "127.0.0.1:0"
	cfg.Features.WebUI = false
	cfg.Transports = []config.TransportConfig{{
		Name: name, Type: "tcp", Enabled: true, Endpoint: peer.Addr().String(),
		ReconnectSeconds: 1, ReadTimeoutSec: 30,
	}}
	app, err := New(cfg, false)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- app.Start(ctx) }()
	defer func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("stop fixture: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("fixture did not stop")
		}
	}()
	// Meshtastic TCP header, FromRadio, then a decoded text packet with no RX time.
	frame := []byte{
		0x94, 0xc3, 0, 0x18, 0x0a, 0x16,
		0x0d, 42, 0, 0, 0, 0x15, 0xff, 0, 0, 0,
		0x22, 0x05, 0x08, 0x01, 0x12, 0x01, 'x',
		0x35, 99, 0, 0, 0,
	}
	send := func() *net.TCPConn {
		t.Helper()
		if err := peer.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
			t.Fatal(err)
		}
		conn, err := peer.AcceptTCP()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		if _, err := conn.Write(frame); err != nil {
			t.Fatal(err)
		}
		return conn
	}
	awaitEvents := func(count int) replay.TransportReport {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			report, err := replay.ReplayTransport(app.DB, name, 100)
			if err != nil {
				t.Fatal(err)
			}
			if len(report.Events) >= count {
				return report
			}
			if time.Now().After(deadline) {
				t.Fatalf("wanted %d events, got %+v", count, report.Events)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}

	first := send()
	awaitEvents(2)
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	// Keep the reconnected socket open while we inspect the report.
	send()
	report := awaitEvents(5)
	want := []replay.TransportEvent{
		{Sequence: 1, Kind: "connected"},
		{Sequence: 2, Kind: "packet_persistence_recorded"},
		{Sequence: 3, Kind: "interrupted", Gap: "traffic_during_interruption_unknown"},
		{Sequence: 4, Kind: "connected"},
		{Sequence: 5, Kind: "duplicate_ignored"},
	}
	if !reflect.DeepEqual(report.Events, want) {
		t.Fatalf("wrong audit sequence: %+v", report)
	}
	rows, err := app.DB.QueryRows("SELECT count(*) AS count FROM messages;")
	if err != nil || len(rows) != 1 || rows[0]["count"] != float64(1) {
		t.Fatalf("expected one persisted packet: rows=%v err=%v", rows, err)
	}
	again := awaitEvents(5)
	if !reflect.DeepEqual(report, again) {
		t.Fatalf("same retained audit records produced a different report: %+v", again)
	}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{name, "127.0.0.1", "payload", "node_num", "timestamp"} {
		if strings.Contains(string(raw), private) {
			t.Fatalf("report contains private field or value %q", private)
		}
	}
	tail, err := replay.ReplayTransport(app.DB, name, 2)
	if err != nil || !tail.Truncated || len(tail.Events) != 2 || tail.Events[0].Kind != "connected" || tail.Events[1].Kind != "duplicate_ignored" {
		t.Fatalf("wrong truncated report: %+v, %v", tail, err)
	}
	empty, err := replay.ReplayTransport(app.DB, "missing", 100)
	if err != nil || len(empty.Events) != 0 || len(empty.Gaps) != 1 || empty.Gaps[0] != "no_matching_retained_audit_records" {
		t.Fatalf("wrong missing-data report: %+v, %v", empty, err)
	}
}
