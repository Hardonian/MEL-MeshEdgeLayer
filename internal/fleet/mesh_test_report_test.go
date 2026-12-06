package fleet

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestMeshTestReport(t *testing.T) {
	file, err := os.Open("../../docs/contributor/mesh-conformance/example-report.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	bundle, err := ReadMeshTestReport(file)
	if err != nil {
		t.Fatal(err)
	}
	ev := bundle.Evidence
	if ev.OriginClass != OriginRemoteReported || ev.EventTimeSrc != "claimed_mesh_test_observed_at" {
		t.Fatalf("wrong evidence posture: %+v", ev)
	}
	if ev.OriginInstanceID != "mesh-test:local-fixture" || ev.CorrelationID != "mesh-test:relay-example" {
		t.Fatalf("schema 1.0 import identity changed: %+v", ev)
	}
	outcomes := ev.Details["outcomes"].(map[string]any)
	if outcomes["reachability"] != "passed" || outcomes["authentication"] != "failed" || outcomes["delivery"] != "not_run" {
		t.Fatalf("reported outcomes were conflated: %+v", outcomes)
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	normalized, err := ValidateRemoteEvidenceImportPayload(raw, "", "", IngestValidateOptions{StrictOriginMatch: true})
	if err != nil || normalized.Validation.AcceptedWithCaveatsCount != 1 {
		t.Fatalf("canonical import lost its historical caveats: %+v, %v", normalized.Validation, err)
	}
}

func TestMeshTestReportRejectsUnallowedInput(t *testing.T) {
	raw, err := os.ReadFile("../../docs/contributor/mesh-conformance/example-report.json")
	if err != nil {
		t.Fatal(err)
	}
	example := string(raw)
	for label, input := range map[string]string{
		"unknown field":   strings.Replace(example, "{", `{"lookup_target":"private",`, 1),
		"unknown version": strings.Replace(example, "\"1.0\"", "\"2.0\"", 1),
		"unknown path":    strings.Replace(example, "\"relay\"", "\"other\"", 1),
		"missing outcome": strings.Replace(example, `"delivery": "not_run",`, "", 1),
		"invalid outcome": strings.Replace(example, "\"failed\"", "\"verified\"", 1),
		"invalid time":    strings.Replace(example, "2026-12-05T12:00:00Z", "today", 1),
		"nonopaque ID":    strings.Replace(example, "local-fixture", "192.0.2.1", 1),
		"trailing JSON":   example + "{}",
		"size limit":      example + strings.Repeat(" ", maxMeshReportSize),
	} {
		t.Run(label, func(t *testing.T) {
			if _, err := ReadMeshTestReport(strings.NewReader(input)); err == nil {
				t.Fatal("invalid report accepted")
			}
		})
	}
}

func TestCanonicalFixtureKeepsClockSkewAndHistoricalProvenance(t *testing.T) {
	raw, err := os.ReadFile("../../docs/contributor/mesh-conformance/remote-evidence-example.json")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := ValidateRemoteEvidenceImportPayload(raw, "", "", IngestValidateOptions{})
	if err != nil || len(payload.Items) != 1 {
		t.Fatalf("canonical fixture failed validation: %v", err)
	}
	validation := payload.Items[0].Validation
	if validation.Outcome != ValidationAcceptedWithCaveats || validation.OrderingPosture != TimingOrderReceiveDiffersFromObserved {
		t.Fatalf("wrong posture for different source clocks: %+v", validation)
	}
}

func TestProtocolAwareReportsRemainInSeparateNamespaces(t *testing.T) {
	var bundles []RemoteEvidenceBundle
	for _, protocol := range []string{"reticulum", "yggdrasil"} {
		raw, err := os.ReadFile("../../docs/contributor/mesh-conformance/" + protocol + "-example-report.json")
		if err != nil {
			t.Fatal(err)
		}
		bundle, err := ReadMeshTestReport(strings.NewReader(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		if bundle.Evidence.Details["protocol"] != protocol || bundle.Evidence.OriginClass != OriginRemoteReported {
			t.Fatalf("wrong protocol or provenance: %+v", bundle.Evidence)
		}
		bundles = append(bundles, bundle)
	}
	if shouldCompareImportedEvidence(bundles[0], bundles[1]) {
		t.Fatal("different protocols with the same run identifier became related evidence")
	}
}

func TestMeshProtocolVersionAndLabelValidation(t *testing.T) {
	raw, err := os.ReadFile("../../docs/contributor/mesh-conformance/reticulum-example-report.json")
	if err != nil {
		t.Fatal(err)
	}
	input := string(raw)
	for label, invalid := range map[string]string{
		"protocol missing": strings.Replace(input, `"protocol": "reticulum",`, "", 1),
		"protocol null":    strings.Replace(input, `"reticulum"`, "null", 1),
		"protocol URL":     strings.Replace(input, `"reticulum"`, `"https://example.net"`, 1),
		"legacy field":     strings.Replace(input, `"1.1"`, `"1.0"`, 1),
		"legacy path":      strings.Replace(strings.Replace(input, `"1.1"`, `"1.0"`, 1), `"protocol": "reticulum",`, "", 1),
	} {
		t.Run(label, func(t *testing.T) {
			if _, err := ReadMeshTestReport(strings.NewReader(invalid)); err == nil {
				t.Fatal("incompatible protocol report accepted")
			}
		})
	}
}
