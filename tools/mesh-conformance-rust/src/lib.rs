//! Cross-language checks for the published MEL interchange fixtures.
#[cfg(test)]
mod tests {
    use serde_json::{Value, json};

    fn fixture(source: &str, kind: &str) -> Value {
        let value: Value = serde_json::from_str(source).expect("fixture is JSON");
        assert_eq!(value["kind"], kind);
        assert_eq!(value["schema_version"], "1.0");
        value
    }

    #[test]
    fn replay_keeps_gap_and_event_order() {
        let replay = fixture(
            include_str!("../../../docs/contributor/mesh-conformance/replay-example.json"),
            "mel_transport_replay",
        );
        let events = replay["events"].as_array().expect("ordered audit events");
        for (index, event) in events.iter().enumerate() {
            assert_eq!(event["sequence"], index + 1);
        }
        assert_eq!(events[2]["kind"], "interrupted");
        assert_eq!(events[2]["gap"], "traffic_during_interruption_unknown");
        assert_eq!(events[4]["kind"], "duplicate_ignored");
        assert_eq!(replay["scope"], "local_historical_audit");
    }

    #[test]
    fn offline_report_keeps_outcomes_independent() {
        let report = fixture(
            include_str!("../../../docs/contributor/mesh-conformance/example-report.json"),
            "mesh_test_report",
        );
        let evidence = fixture(
            include_str!("../../../docs/contributor/mesh-conformance/remote-evidence-example.json"),
            "mel_remote_evidence_bundle",
        );
        assert_eq!(evidence["evidence"]["observation_origin_class"], "remote_reported");
        let details = &evidence["evidence"]["details"];
        assert_eq!(details["path"], report["path"]);
        let outcomes = &details["outcomes"];
        assert_eq!(outcomes["reachability"], json!("passed"));
        assert_eq!(outcomes["authentication"], json!("failed"));
        assert_eq!(outcomes["delivery"], json!("not_run"));
        for (name, value) in outcomes.as_object().expect("outcome object") {
            assert_eq!(*value, report[name]);
        }
    }

    #[test]
    fn protocol_reports_can_repeat_run_labels_across_protocols() {
        let reticulum: Value = serde_json::from_str(include_str!(
            "../../../docs/contributor/mesh-conformance/reticulum-example-report.json"
        )).expect("Reticulum fixture");
        let yggdrasil: Value = serde_json::from_str(include_str!(
            "../../../docs/contributor/mesh-conformance/yggdrasil-example-report.json"
        )).expect("Yggdrasil fixture");
        assert_eq!(reticulum["kind"], "mesh_test_report");
        assert_eq!(yggdrasil["kind"], "mesh_test_report");
        assert_eq!(reticulum["schema_version"], "1.1");
        assert_eq!(yggdrasil["schema_version"], "1.1");
        assert_eq!(reticulum["producer_id"], yggdrasil["producer_id"]);
        assert_eq!(reticulum["run_id"], yggdrasil["run_id"]);
        assert_eq!(reticulum["protocol"], "reticulum");
        assert_eq!(yggdrasil["protocol"], "yggdrasil");
        assert_eq!(reticulum["path"], "multi_hop");
        assert_eq!(yggdrasil["path"], "unknown");
    }
}
