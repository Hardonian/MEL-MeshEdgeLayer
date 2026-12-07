package interop

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReticulumStatusFreshnessAndProjection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.json")
	now := time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)
	sample := reticulumStatus{SchemaVersion: "1.0", Protocol: "reticulum", SampledAt: now,
		Interfaces: parseRnstatus([]byte(`{"interfaces":[{"status":true,"name":"private"},{"status":false}]}`))}
	if err := publishReticulumStatus(path, sample); err != nil {
		t.Fatal(err)
	}
	fresh := ReadReticulumStatus(path, now.Add(time.Second))
	if fresh.State != "observed" || fresh.Interfaces == nil || *fresh.Interfaces != (ReticulumInterfaces{Reported: 2, Online: 1, Offline: 1}) {
		t.Fatalf("expected aggregate interface totals, got %+v", fresh)
	}
	for _, tc := range []struct {
		at     time.Time
		state  string
		reason string
	}{
		{now.Add(3 * time.Minute), "stale", "sample_expired"},
		{now.Add(-time.Second), "unavailable", "future_sample"},
	} {
		got := ReadReticulumStatus(path, tc.at)
		if got.State != tc.state || got.Reason != tc.reason || got.Interfaces != nil {
			t.Fatalf("expected %s with no counts, got %+v", tc.state, got)
		}
	}
	sample.Failure, sample.Interfaces = "rnstatus_failed", nil
	if err := publishReticulumStatus(path, sample); err != nil {
		t.Fatal(err)
	}
	got := ReadReticulumStatus(path, now)
	if got.State != "unavailable" || got.Reason != "rnstatus_failed" || got.Interfaces != nil {
		t.Fatalf("expected failed collection to replace counts, got %+v", got)
	}
}

func TestReticulumRejectsIncompleteStatus(t *testing.T) {
	for _, raw := range []string{`{}`, `{"interfaces":null}`, `{"interfaces":[{}]}`, `{"interfaces":[{"status":null}]}`} {
		if counts := parseRnstatus([]byte(raw)); counts != nil {
			t.Errorf("incomplete status %s produced counts %+v", raw, counts)
		}
	}
	if counts := parseRnstatus([]byte(`{"interfaces":[]}`)); counts == nil || *counts != (ReticulumInterfaces{}) {
		t.Fatalf("expected a known zero count, got %+v", counts)
	}
	path := filepath.Join(t.TempDir(), "status.json")
	if err := os.WriteFile(path, []byte(`{"schema_version":"1.0","protocol":"reticulum","sampled_at":"2026-01-01T01:00:00Z","interfaces":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ReadReticulumStatus(path, time.Now()); got.Reason != "invalid_status_file" {
		t.Fatalf("expected incomplete file to be rejected, got %+v", got)
	}
	output := &rnstatusOutput{}
	if n, err := output.Write(make([]byte, maxRnstatusOutput+1)); n != 0 || err == nil || !output.overflow {
		t.Fatalf("expected oversized output to be rejected, got %d, %v", n, err)
	}
}
