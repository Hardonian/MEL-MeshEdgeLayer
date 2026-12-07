package interop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const (
	reticulumScope     = "local_status_snapshot"
	maxReticulumStatus = 4096
	maxRnstatusOutput  = 1 << 20
	reticulumFreshness = 2 * time.Minute
)

type ReticulumInterfaces struct {
	Reported uint32 `json:"reported"`
	Online   uint32 `json:"online"`
	Offline  uint32 `json:"offline"`
}

func (c *ReticulumInterfaces) UnmarshalJSON(data []byte) error {
	var input struct {
		Reported *uint32 `json:"reported"`
		Online   *uint32 `json:"online"`
		Offline  *uint32 `json:"offline"`
	}
	if err := json.Unmarshal(data, &input); err != nil {
		return err
	}
	if input.Reported == nil || input.Online == nil || input.Offline == nil {
		return errors.New("Reticulum interface totals are incomplete")
	}
	*c = ReticulumInterfaces{Reported: *input.Reported, Online: *input.Online, Offline: *input.Offline}
	return nil
}

type ReticulumSnapshot struct {
	SchemaVersion string               `json:"schema_version"`
	Protocol      string               `json:"protocol"`
	Scope         string               `json:"scope"`
	State         string               `json:"state"`
	CheckedAt     time.Time            `json:"checked_at"`
	SampledAt     *time.Time           `json:"sampled_at,omitempty"`
	Interfaces    *ReticulumInterfaces `json:"interfaces,omitempty"`
	Reason        string               `json:"reason,omitempty"`
}

type reticulumStatus struct {
	SchemaVersion string               `json:"schema_version"`
	Protocol      string               `json:"protocol"`
	SampledAt     time.Time            `json:"sampled_at"`
	Interfaces    *ReticulumInterfaces `json:"interfaces,omitempty"`
	Failure       string               `json:"failure,omitempty"`
}

// ReadReticulumStatus reads the atomically published status from a trusted local
// directory. The API never runs rnstatus or connects to Reticulum management IPC.
func ReadReticulumStatus(path string, now time.Time) ReticulumSnapshot {
	out := ReticulumSnapshot{
		SchemaVersion: "1.0", Protocol: "reticulum", Scope: reticulumScope,
		State: "unavailable", CheckedAt: now.UTC(),
	}
	if path == "" {
		out.State, out.Reason = "disabled", "status_file_not_configured"
		return out
	}
	if !ValidLocalPath(path) {
		out.Reason = "invalid_status_path"
		return out
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		out.Reason = "status_file_unavailable"
		return out
	}
	file, err := os.Open(path)
	if err != nil {
		out.Reason = "status_file_unavailable"
		return out
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o022 != 0 {
		out.Reason = "status_file_unavailable"
		return out
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxReticulumStatus+1))
	var sample reticulumStatus
	if err != nil || len(raw) > maxReticulumStatus || json.Unmarshal(raw, &sample) != nil || !sample.valid() {
		out.Reason = "invalid_status_file"
		return out
	}
	if sample.SampledAt.After(now) {
		out.Reason = "future_sample"
		return out
	}
	out.SampledAt = &sample.SampledAt
	if now.Sub(sample.SampledAt) > reticulumFreshness {
		out.State, out.Reason = "stale", "sample_expired"
		return out
	}
	if sample.Failure != "" {
		out.Reason = sample.Failure
		return out
	}
	out.State, out.Interfaces = "observed", sample.Interfaces
	return out
}

func (s reticulumStatus) valid() bool {
	if s.SchemaVersion != "1.0" || s.Protocol != "reticulum" || s.SampledAt.IsZero() {
		return false
	}
	if s.Failure != "" {
		switch s.Failure {
		case "rnstatus_failed", "rnstatus_timeout", "rnstatus_output_too_large", "invalid_rnstatus_response":
			return s.Interfaces == nil
		default:
			return false
		}
	}
	c := s.Interfaces
	return c != nil && c.Online <= c.Reported && c.Offline == c.Reported-c.Online
}

// CollectReticulumStatus runs only the shared-instance status command and
// publishes a bounded, redacted sample. Collection failures supersede old counts.
func CollectReticulumStatus(ctx context.Context, executable, configDir, path string) error {
	if !ValidLocalPath(executable) || !ValidLocalPath(configDir) || !ValidLocalPath(path) {
		return errors.New("Reticulum collector requires absolute local paths")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	output := &rnstatusOutput{}
	cmd := exec.CommandContext(ctx, executable, "--config", configDir, "--json")
	cmd.Stdout = output
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	sample := reticulumStatus{SchemaVersion: "1.0", Protocol: "reticulum", SampledAt: time.Now().UTC()}
	switch {
	case ctx.Err() != nil:
		sample.Failure = "rnstatus_timeout"
	case output.overflow:
		sample.Failure = "rnstatus_output_too_large"
	case err != nil:
		sample.Failure = "rnstatus_failed"
	default:
		sample.Interfaces = parseRnstatus(output.data.Bytes())
		if sample.Interfaces == nil {
			sample.Failure = "invalid_rnstatus_response"
		}
	}
	return publishReticulumStatus(path, sample)
}

type rnstatusOutput struct {
	data     bytes.Buffer
	overflow bool
}

func (o *rnstatusOutput) Write(p []byte) (int, error) {
	if len(p) > maxRnstatusOutput-o.data.Len() {
		o.overflow = true
		return 0, errors.New("rnstatus response exceeds limit")
	}
	return o.data.Write(p)
}

func parseRnstatus(raw []byte) *ReticulumInterfaces {
	var status struct {
		Interfaces []struct {
			Status *bool `json:"status"`
		} `json:"interfaces"`
	}
	if json.Unmarshal(raw, &status) != nil || status.Interfaces == nil {
		return nil
	}
	counts := &ReticulumInterfaces{Reported: uint32(len(status.Interfaces))}
	for _, entry := range status.Interfaces {
		if entry.Status == nil {
			return nil
		}
		if *entry.Status {
			counts.Online++
		}
	}
	counts.Offline = counts.Reported - counts.Online
	return counts
}

func publishReticulumStatus(path string, sample reticulumStatus) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".mel-reticulum-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := file.Chmod(0o640); err != nil {
		return err
	}
	if err := json.NewEncoder(file).Encode(sample); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
