package db

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/mel-project/mel/internal/config"
)

func BenchmarkPersistIngest(b *testing.B) {
	cfg := config.Default()
	cfg.Storage.DatabasePath = filepath.Join(b.TempDir(), "ingest.db")
	database, err := Open(cfg)
	if err != nil {
		b.Fatal(err)
	}
	const observed = "2026-01-01T00:00:00Z"
	record := IngestRecord{
		Message:    map[string]any{"transport_name": "tcp", "raw_hex": "01", "rx_time": observed},
		Node:       map[string]any{"node_num": int64(1), "last_seen": observed},
		ObservedAt: observed,
	}
	b.ReportAllocs()
	id := 0
	for b.Loop() {
		id++
		record.Message["dedupe_hash"] = strconv.Itoa(id)
		record.Message["packet_id"] = id
		stored, err := database.PersistIngest(record)
		if err != nil || !stored {
			b.Fatalf("persisted=%v error=%v", stored, err)
		}
	}
}
