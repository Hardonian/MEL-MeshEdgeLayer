#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
MEL="$ROOT/bin/mel"
if [ ! -x "$MEL" ]; then
  echo "smoke: build bin/mel with make build first" >&2
  exit 1
fi

stage=$(mktemp -d)
pid=
cleanup() {
  if [ -n "$pid" ]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf -- "$stage"
}
trap cleanup EXIT
cd "$stage"
chmod 700 "$stage"
port=${MEL_SMOKE_PORT:-18081}
export MEL_BIND_API="127.0.0.1:$port" MEL_DATA_DIR="$stage/data" MEL_DB_PATH="$stage/data/mel.db"
base="http://$MEL_BIND_API"
mkdir data
cfg="$stage/mel.json"
"$MEL" init -config="$cfg" >/dev/null
"$MEL" config validate --config "$cfg" >/dev/null
"$MEL" status --config "$cfg" >/dev/null
"$MEL" replay --config "$cfg" --limit 5 >/dev/null
"$MEL" export --config "$cfg" --out export.json >/dev/null
"$MEL" import validate --bundle export.json >/dev/null
for protocol in reticulum yggdrasil; do
  "$MEL" fleet evidence import-mesh-report --config "$cfg" \
    --file "$ROOT/docs/contributor/mesh-conformance/$protocol-example-report.json" > "$protocol-import.json"
done
for protocol in reticulum yggdrasil; do
  "$MEL" fleet evidence list --config "$cfg" --protocol "$protocol" --limit 1 > "$protocol-list.json"
  python3 - "$protocol" <<'PY_SMOKE'
import json, sys
from pathlib import Path

protocol = sys.argv[1]
result = json.loads(Path(f"{protocol}-import.json").read_text())
assert result["accepted_count"] == 1
item = result["item_inspections"][0]
evidence = item["evidence_envelope"]
assert evidence["details"]["protocol"] == protocol
assert evidence["observation_origin_class"] == "remote_reported"
assert evidence["correlation_id"] == f"mesh-test:{protocol}:local-fixture:edge-example"
assert "historical_import_not_live" in item["validation"]["reasons"]
listing = json.loads(Path(f"{protocol}-list.json").read_text())
assert listing["count"] == 1 and listing["imports"][0]["import_id"] == item["import_id"]
PY_SMOKE
done
test "$(sqlite3 "$MEL_DB_PATH" 'SELECT count(*) FROM messages;')" = 0
schema=$(sqlite3 "$MEL_DB_PATH" 'SELECT max(version) FROM schema_migrations;')
test -n "$schema"
sqlite3 "$MEL_DB_PATH" "INSERT INTO instance_metadata(key,value) VALUES('smoke_marker','restored');"
"$MEL" backup create --config "$cfg" --out backup.tgz >/dev/null
"$MEL" backup restore --bundle backup.tgz --dry-run --destination "$stage/restored" >/dev/null
# Materialize the database from this smoke test's own archive in a fresh directory.
mkdir restored
tar -xOzf backup.tgz db/mel.db > restored/mel.db
test "$(sqlite3 restored/mel.db 'PRAGMA integrity_check;')" = ok
test "$(sqlite3 restored/mel.db 'SELECT max(version) FROM schema_migrations;')" = "$schema"
test "$(sqlite3 restored/mel.db "SELECT value FROM instance_metadata WHERE key='smoke_marker';")" = restored
test "$(sqlite3 restored/mel.db "SELECT count(DISTINCT origin_instance_id) FROM imported_remote_evidence WHERE source_type='mesh_test_report' AND rejected=0;")" = 2
MEL_DATA_DIR="$stage/restored" MEL_DB_PATH="$stage/restored/mel.db" \
  "$MEL" status --config "$cfg" >/dev/null

"$MEL" serve --config "$cfg" > agent.log 2>&1 &
pid=$!
for attempt in {1..40}; do
  kill -0 "$pid" 2>/dev/null || { cat agent.log >&2; exit 1; }
  if curl --noproxy 127.0.0.1 -fs --max-time 2 "$base/healthz" >/dev/null; then
    break
  fi
  sleep 0.25
done
for route in /healthz /api/v1/status /api/v1/diagnostics /api/v1/messages /metrics; do
  curl --noproxy 127.0.0.1 -fsS --max-time 5 "$base$route" >/dev/null
done
for protocol in reticulum yggdrasil; do
  curl --noproxy 127.0.0.1 -fsS --max-time 5 "$base/api/v1/fleet/remote-evidence?protocol=$protocol&limit=1" \
    | python3 -c '
import json, sys
result = json.load(sys.stdin)
assert result["count"] == 1
assert result["imports"][0]["origin_instance_id"] == f"mesh-test:{sys.argv[1]}:local-fixture"
' "$protocol"
done
for route in /readyz /api/v1/readyz; do
  curl --noproxy 127.0.0.1 -fsS --max-time 5 "$base$route" | python3 -c '
import json, sys
result = json.load(sys.stdin)
assert result["ready"] and result["process_ready"]
assert not result["ingest_ready"] and "TRANSPORT_IDLE" in result["reason_codes"]
'
done
echo "smoke: protocol report isolation, idle readiness, backup restore and API checks passed"
