package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/mel-project/mel/internal/selfobs"
)

type IngestRecord struct {
	Message        map[string]any
	Node           map[string]any
	TelemetryType  string
	TelemetryValue any
	ObservedAt     string
}

func (d *DB) PersistIngest(record IngestRecord) (bool, error) {
	message := record.Message
	if strings.TrimSpace(asString(message["transport_name"])) == "" || strings.TrimSpace(asString(message["dedupe_hash"])) == "" || strings.TrimSpace(asString(message["raw_hex"])) == "" {
		return false, fmt.Errorf("ingest record missing required message identity fields")
	}
	payloadJSON, err := json.Marshal(message["payload_json"])
	if err != nil {
		return false, fmt.Errorf("encode ingest payload: %w", err)
	}
	var telemetryJSON []byte
	if record.TelemetryType != "" {
		telemetryJSON, err = json.Marshal(record.TelemetryValue)
		if err != nil {
			return false, fmt.Errorf("encode ingest telemetry: %w", err)
		}
	}
	path, err := filepath.Abs(d.Path)
	if err != nil {
		return false, err
	}
	dsn := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: "mode=rw&_pragma=busy_timeout(5000)&_txlock=immediate"}
	database, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return false, err
	}
	defer database.Close()
	tx, err := database.Begin()
	if err != nil {
		return false, fmt.Errorf("start ingest transaction: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.Exec(`INSERT INTO messages(transport_name,packet_id,dedupe_hash,channel_id,gateway_id,from_node,to_node,portnum,payload_text,payload_json,raw_hex,rx_time,hop_limit,relay_node)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(dedupe_hash) DO NOTHING;`,
		asString(message["transport_name"]), asInt(message["packet_id"]), asString(message["dedupe_hash"]),
		asString(message["channel_id"]), asString(message["gateway_id"]), asInt(message["from_node"]),
		asInt(message["to_node"]), asInt(message["portnum"]), asString(message["payload_text"]),
		string(payloadJSON), asString(message["raw_hex"]), asString(message["rx_time"]),
		asInt(message["hop_limit"]), asInt(message["relay_node"]))
	if err != nil {
		return false, fmt.Errorf("persist ingest message: %w", err)
	}
	inserted, err := result.RowsAffected()
	if err != nil || inserted == 0 {
		return false, err
	}

	node := record.Node
	_, err = tx.Exec(`INSERT INTO nodes(node_num,node_id,long_name,short_name,last_seen,last_gateway_id,last_snr,last_rssi,lat_redacted,lon_redacted,altitude,updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(node_num) DO UPDATE SET node_id=excluded.node_id,long_name=excluded.long_name,short_name=excluded.short_name,last_seen=excluded.last_seen,last_gateway_id=excluded.last_gateway_id,last_snr=excluded.last_snr,last_rssi=excluded.last_rssi,lat_redacted=excluded.lat_redacted,lon_redacted=excluded.lon_redacted,altitude=excluded.altitude,updated_at=excluded.updated_at;`,
		asInt(node["node_num"]), asString(node["node_id"]), asString(node["long_name"]),
		asString(node["short_name"]), asString(node["last_seen"]), asString(node["last_gateway_id"]),
		asFloat(node["last_snr"]), asInt(node["last_rssi"]), asFloat(node["lat_redacted"]),
		asFloat(node["lon_redacted"]), asInt(node["altitude"]), record.ObservedAt)
	if err != nil {
		return false, fmt.Errorf("persist ingest node: %w", err)
	}
	if record.TelemetryType != "" {
		_, err := tx.Exec(`INSERT INTO telemetry_samples(node_num,sample_type,value_json,observed_at) VALUES(?,?,?,?);`,
			asInt(node["node_num"]), record.TelemetryType, string(telemetryJSON), record.ObservedAt)
		if err != nil {
			return false, fmt.Errorf("persist ingest telemetry: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit ingest transaction: %w", err)
	}
	selfobs.MarkFresh("ingest")
	return true, nil
}
