package replay

import (
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/mel-project/mel/internal/db"
)

const MaxTransportEvents = 1000

type TransportEvent struct {
	Sequence int    `json:"sequence"`
	Kind     string `json:"kind"`
	Gap      string `json:"gap,omitempty"`
}

type TransportReport struct {
	Kind          string           `json:"kind"`
	SchemaVersion string           `json:"schema_version"`
	Scope         string           `json:"scope"`
	Ordering      string           `json:"ordering"`
	Truncated     bool             `json:"truncated"`
	Events        []TransportEvent `json:"events"`
	Gaps          []string         `json:"gaps"`
}

// ReplayTransport projects retained local audit records into an allowlisted report.
// Audit insertion order cannot attribute a queued write to a particular connection.
func ReplayTransport(database *db.DB, name string, limit int) (TransportReport, error) {
	out := TransportReport{
		Kind: "mel_transport_replay", SchemaVersion: "1.0",
		Scope: "local_historical_audit", Ordering: "audit_insertion_order",
		Events: []TransportEvent{}, Gaps: []string{},
	}
	if strings.TrimSpace(name) == "" || limit < 1 || limit > MaxTransportEvents {
		return out, fmt.Errorf("a transport name and limit in 1..%d are required", MaxTransportEvents)
	}

	rows, err := database.QueryRows(fmt.Sprintf(`
WITH retained AS (
	SELECT id, CASE
		WHEN category = 'node' AND message = 'node observed via transport' THEN 'packet_persistence_recorded'
		WHEN category = 'transport' AND message = 'transport connected' THEN 'connected'
		WHEN category = 'transport' AND message = 'transport subscribe failed' THEN 'interrupted'
		WHEN category = 'transport' AND message = 'transport connect failed' THEN 'connect_failed'
		WHEN category = 'transport' AND message = 'duplicate packet ignored after dedupe' THEN 'duplicate_ignored'
	END AS kind
	FROM audit_logs
	WHERE json_extract(CASE WHEN json_valid(details_json) THEN details_json ELSE '{}' END, '$.transport')
		= CAST(X'%s' AS TEXT)
)
SELECT kind FROM retained WHERE kind IS NOT NULL ORDER BY id DESC LIMIT %d;`, hex.EncodeToString([]byte(name)), limit+1))
	if err != nil {
		return out, err
	}
	if len(rows) > limit {
		rows = rows[:limit]
		out.Truncated = true
		out.Gaps = append(out.Gaps, "older_matching_audit_records_omitted")
	}
	if len(rows) == 0 {
		out.Gaps = append(out.Gaps, "no_matching_retained_audit_records")
		return out, nil
	}
	out.Gaps = append(out.Gaps, "audit_history_does_not_establish_stream_continuity")
	for i := len(rows) - 1; i >= 0; i-- {
		kind, _ := rows[i]["kind"].(string)
		event := TransportEvent{Sequence: len(out.Events) + 1, Kind: kind}
		switch kind {
		case "interrupted":
			event.Gap = "traffic_during_interruption_unknown"
		case "connect_failed":
			event.Gap = "connection_unavailable_at_attempt"
		}
		out.Events = append(out.Events, event)
	}
	return out, nil
}
