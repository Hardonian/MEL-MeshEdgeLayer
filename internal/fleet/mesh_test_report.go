package fleet

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"time"
)

const (
	meshTestReportKind = "mesh_test_report"
	maxMeshReportSize  = 16 * 1024
)

// ValidMeshProtocolID checks a producer-claimed protocol label, independent of transport support.
func ValidMeshProtocolID(protocol string) bool { return meshReportID.MatchString(protocol) }

var meshReportID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)

type meshTestReport struct {
	Kind           string          `json:"kind"`
	SchemaVersion  string          `json:"schema_version"`
	ProducerID     string          `json:"producer_id"`
	RunID          string          `json:"run_id"`
	ObservedAt     time.Time       `json:"observed_at"`
	Path           string          `json:"path"`
	Protocol       json.RawMessage `json:"protocol,omitempty"`
	Discovery      string          `json:"discovery"`
	Reachability   string          `json:"reachability"`
	Authentication string          `json:"authentication"`
	Delivery       string          `json:"delivery"`
	FileIntegrity  string          `json:"file_integrity"`
}

// ReadMeshTestReport translates an allowlisted MEL draft report into historical
// remote evidence. Every outcome and timestamp is claimed by the producer.
func ReadMeshTestReport(source io.Reader) (RemoteEvidenceBundle, error) {
	var out RemoteEvidenceBundle
	raw, err := io.ReadAll(io.LimitReader(source, maxMeshReportSize+1))
	if err != nil {
		return out, err
	}
	if len(raw) > maxMeshReportSize {
		return out, fmt.Errorf("mesh test report exceeds %d bytes", maxMeshReportSize)
	}
	var report meshTestReport
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&report); err != nil {
		return out, fmt.Errorf("invalid mesh test report JSON or unsupported field")
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return out, fmt.Errorf("mesh test report must contain one JSON object")
	}
	if report.Kind != meshTestReportKind {
		return out, fmt.Errorf("expected mesh_test_report")
	}
	var protocol string
	switch report.SchemaVersion {
	case "1.0":
		if len(report.Protocol) != 0 {
			return out, fmt.Errorf("protocol requires mesh_test_report schema 1.1")
		}
	case "1.1":
		if err := json.Unmarshal(report.Protocol, &protocol); err != nil || !ValidMeshProtocolID(protocol) {
			return out, fmt.Errorf("schema 1.1 requires a lowercase protocol identifier of at most 48 characters")
		}
	default:
		return out, fmt.Errorf("expected mesh_test_report schema 1.0 or 1.1")
	}
	if !meshReportID.MatchString(report.ProducerID) || !meshReportID.MatchString(report.RunID) {
		return out, fmt.Errorf("producer_id and run_id must be lowercase synthetic identifiers of at most 48 characters")
	}
	if report.ObservedAt.IsZero() {
		return out, fmt.Errorf("observed_at must contain a nonzero RFC3339 timestamp")
	}
	switch report.Path {
	case "direct", "relay", "unknown":
	case "multi_hop":
		if report.SchemaVersion == "1.0" {
			return out, fmt.Errorf("multi_hop requires mesh_test_report schema 1.1")
		}
	default:
		return out, fmt.Errorf("unsupported mesh test report path")
	}
	outcomes := map[string]any{
		"discovery": report.Discovery, "reachability": report.Reachability,
		"authentication": report.Authentication, "delivery": report.Delivery,
		"file_integrity": report.FileIntegrity,
	}
	for _, result := range outcomes {
		switch result {
		case "passed", "failed", "unknown", "not_run":
		default:
			return out, fmt.Errorf("all five outcomes must be passed, failed, unknown, or not_run")
		}
	}
	origin := "mesh-test:" + report.ProducerID
	correlation := "mesh-test:" + report.RunID
	details := map[string]any{
		"report_kind": meshTestReportKind, "report_schema_version": report.SchemaVersion,
		"path": report.Path, "outcomes": outcomes,
	}
	if protocol != "" {
		origin = "mesh-test:" + protocol + ":" + report.ProducerID
		correlation = origin + ":" + report.RunID
		details["protocol"] = protocol
	}
	observed := report.ObservedAt.UTC().Format(time.RFC3339Nano)
	out = RemoteEvidenceBundle{
		Kind: RemoteEvidenceBundleKind, SchemaVersion: RemoteEvidenceBundleSchemaVersion,
		ClaimedOriginInstanceID: origin,
		Evidence: EvidenceEnvelope{
			EvidenceClass: EvidenceClassOther, OriginInstanceID: origin, OriginClass: OriginRemoteReported,
			ObservedAt: observed, EventTimeSrc: "claimed_mesh_test_observed_at", CorrelationID: correlation,
			PhysicalUncertainty: PhysicalUncertaintyDefault,
			Details:             details,
		},
		Event: &EventEnvelope{
			EventID: correlation, CorrelationID: correlation, OriginInstanceID: origin,
			ObservedAt: observed, EventType: meshTestReportKind, Summary: "Imported mesh test run outcomes",
		},
	}
	return out, nil
}
