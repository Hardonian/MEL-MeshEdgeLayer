package status

import (
	"path/filepath"
	"testing"

	"github.com/mel-project/mel/internal/config"
	"github.com/mel-project/mel/internal/db"
	"github.com/mel-project/mel/internal/transport"
)

func BenchmarkCollectTransportStatus(b *testing.B) {
	cfg := config.Default()
	cfg.Storage.DatabasePath = filepath.Join(b.TempDir(), "status.db")
	cfg.Transports = []config.TransportConfig{{Name: "tcp", Type: "tcp", Enabled: true}}
	database, err := db.Open(cfg)
	if err != nil {
		b.Fatal(err)
	}
	runtime := []transport.Health{{Name: "tcp", Type: "tcp", State: transport.StateRetrying}}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Collect(cfg, database, runtime, nil, ""); err != nil {
			b.Fatal(err)
		}
	}
}
