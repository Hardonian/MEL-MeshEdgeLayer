package db

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mel-project/mel/internal/config"
	"github.com/mel-project/mel/migrations"
)

func TestEmbeddedMigrationsUpgradePriorSchemaAndPreserveEvidence(t *testing.T) {
	cfg := config.Default()
	cfg.Storage.DatabasePath = filepath.Join(t.TempDir(), "previous.db")
	prior := &DB{Path: cfg.Storage.DatabasePath}
	files, err := fs.ReadDir(migrations.Files, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".sql") || file.Name() >= "0037" {
			continue
		}
		sql, err := fs.ReadFile(migrations.Files, file.Name())
		if err != nil {
			t.Fatal(err)
		}
		if err := prior.ExecScript(string(sql)); err != nil {
			t.Fatalf("prepare prior schema %s: %v", file.Name(), err)
		}
	}
	if version, err := prior.HighestMigrationNumeric(); err != nil || version != 36 {
		t.Fatalf("expected prior schema 36, got %d (%v)", version, err)
	}
	if err := prior.InsertAuditLog("transport", "info", "transport connected", map[string]any{"transport": "upgrade-fixture"}); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		upgraded, err := Open(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := upgraded.RequireSchemaCompatibleWithBinary(); err != nil {
			t.Fatal(err)
		}
		count, err := upgraded.Scalar(`SELECT count(*) FROM audit_logs WHERE message='transport connected' AND json_extract(details_json,'$.transport')='upgrade-fixture';`)
		if err != nil || count != "1" {
			t.Fatalf("prior audit evidence was lost: count=%s error=%v", count, err)
		}
	}
}

func TestParameterizedIngestRollsBackFailedTelemetryAndRetries(t *testing.T) {
	cfg := config.Default()
	cfg.Storage.DatabasePath = filepath.Join(t.TempDir(), "edge sample?.db")
	database, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	const observed = "2026-01-01T00:00:00Z"
	record := IngestRecord{
		Message:       map[string]any{"transport_name": "tcp", "dedupe_hash": "once", "raw_hex": "01", "rx_time": observed, "payload_text": "operator's note"},
		Node:          map[string]any{"node_num": 1, "last_seen": observed},
		TelemetryType: "sample", TelemetryValue: 1, ObservedAt: observed,
	}
	if err := database.ExecScript(`CREATE TRIGGER reject_sample BEFORE INSERT ON telemetry_samples BEGIN SELECT RAISE(ABORT, 'sample blocked'); END;`); err != nil {
		t.Fatal(err)
	}
	if inserted, err := database.PersistIngest(record); err == nil || inserted {
		t.Fatalf("failed telemetry was accepted: inserted=%v err=%v", inserted, err)
	}
	if count, err := database.Scalar("SELECT (SELECT count(*) FROM messages)+(SELECT count(*) FROM nodes);"); err != nil || count != "0" {
		t.Fatalf("partial ingest survived: count=%s err=%v", count, err)
	}
	if err := database.Exec("DROP TRIGGER reject_sample;"); err != nil {
		t.Fatal(err)
	}
	if inserted, err := database.PersistIngest(record); err != nil || !inserted {
		t.Fatalf("retry failed: inserted=%v err=%v", inserted, err)
	}
	if inserted, err := database.PersistIngest(record); err != nil || inserted {
		t.Fatalf("duplicate was not suppressed: inserted=%v err=%v", inserted, err)
	}
	if text, err := database.Scalar("SELECT payload_text FROM messages;"); err != nil || text != "operator's note" {
		t.Fatalf("payload changed: text=%q err=%v", text, err)
	}
}
