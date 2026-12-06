package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mel-project/mel/internal/config"
	"github.com/mel-project/mel/internal/db"
)

func TestCreateAndValidateRestore(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default()
	cfg.Storage.DataDir = tmp
	cfg.Storage.DatabasePath = filepath.Join(tmp, "mel.db")
	cfgPath := filepath.Join(tmp, "mel.json")
	if _, err := config.WriteInit(cfgPath); err != nil {
		t.Fatal(err)
	}
	d, err := db.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.InsertAuditLog("test", "info", "hello", map[string]any{"ok": true}); err != nil {
		t.Fatal(err)
	}
	bundlePath := filepath.Join(tmp, "bundle.tgz")
	manifest, err := Create(cfg, cfgPath, bundlePath)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.SchemaVersion == "" {
		t.Fatal("expected schema version")
	}
	report, err := ValidateRestore(bundlePath, filepath.Join(tmp, "restore"))
	if err != nil {
		t.Fatal(err)
	}
	if !report.Valid {
		t.Fatalf("expected valid report: %#v", report)
	}
}

func TestBackupRestoresCommittedWALAndKeepsExistingFileOnFailure(t *testing.T) {
	tmp := t.TempDir()
	cfg := config.Default()
	cfg.Storage.DataDir = tmp
	cfg.Storage.DatabasePath = filepath.Join(tmp, "mel.db")
	if _, err := db.Open(cfg); err != nil {
		t.Fatal(err)
	}
	writer, err := sql.Open("sqlite", cfg.Storage.DatabasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	writer.SetMaxOpenConns(1)
	if _, err := writer.Exec(`PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0;
		INSERT INTO instance_metadata(key,value) VALUES('qa_wal','committed');`); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(tmp, "backup.tgz")
	if _, err := Create(cfg, "", path); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Create(cfg, filepath.Join(tmp, "missing.json"), path); err == nil {
		t.Fatal("expected failure when config snapshot is missing")
	}
	retained, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(original, retained) {
		t.Fatalf("failed backup replaced the existing bundle: %v", err)
	}

	gzipReader, err := gzip.NewReader(bytes.NewReader(original))
	if err != nil {
		t.Fatal(err)
	}
	defer gzipReader.Close()
	archive := tar.NewReader(gzipReader)
	for {
		entry, err := archive.Next()
		if err != nil {
			t.Fatal(err)
		}
		if entry.Name != "db/mel.db" {
			continue
		}
		raw, err := io.ReadAll(archive)
		if err != nil {
			t.Fatal(err)
		}
		restored := filepath.Join(tmp, "restored.db")
		if err := os.WriteFile(restored, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		database := &db.DB{Path: restored}
		got, err := database.Scalar("SELECT value FROM instance_metadata WHERE key='qa_wal';")
		if err != nil || got != "committed" {
			t.Fatalf("committed WAL evidence absent: value=%q err=%v", got, err)
		}
		break
	}
}
