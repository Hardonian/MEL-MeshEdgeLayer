#!/usr/bin/env bash
set -euo pipefail

image=${1:?usage: smoke-image.sh IMAGE}
revision=$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$image")
if [[ -n "$revision" ]]; then
  docker run --rm "$image" version | grep -Fq "Git Commit:         $revision"
fi
container=$(docker run --detach "$image")
trap 'docker rm -f "$container" >/dev/null' EXIT

for attempt in {1..40}; do
  if docker exec "$container" wget -Y off -qO- http://127.0.0.1:8080/readyz >/dev/null 2>&1; then
    break
  fi
  sleep 0.25
done
if ! docker exec "$container" wget -Y off -qO- http://127.0.0.1:8080/readyz | grep -q TRANSPORT_IDLE; then
  docker logs "$container" >&2
  exit 1
fi
docker exec "$container" wget -Y off -qO- http://127.0.0.1:8080/api/v1/status >/dev/null
docker exec "$container" wget -Y off -qO- http://127.0.0.1:8080/api/v1/platform/posture | grep -q '"export_redaction_enabled":true'
for protocol in reticulum yggdrasil; do
  docker exec "$container" wget -Y off -qO- "http://127.0.0.1:8080/api/v1/interoperability/$protocol" | grep -q '"state":"disabled"'
done
console=$(docker exec "$container" wget -Y off -qO- http://127.0.0.1:8080/console/transports)
asset=$(sed -n 's/.*src="\(\/console\/assets\/[^"]*\.js\)".*/\1/p' <<<"$console" | head -1)
test -n "$asset"
docker exec "$container" wget -Y off -qO- "http://127.0.0.1:8080$asset" >/dev/null
docker exec "$container" mel backup create --config /config/mel.json --out /data/smoke.tgz >/dev/null
docker exec "$container" mel backup restore --bundle /data/smoke.tgz --dry-run --destination /data/restored >/dev/null
docker exec "$container" sh -ec '
  mkdir /data/restored
  tar -xOzf /data/smoke.tgz db/mel.db > /data/restored/mel.db
  test "$(sqlite3 /data/restored/mel.db "PRAGMA integrity_check;")" = ok
  schema=$(sqlite3 /data/mel.db "SELECT max(version) FROM schema_migrations;")
  test -n "$schema"
  test "$(sqlite3 /data/restored/mel.db "SELECT max(version) FROM schema_migrations;")" = "$schema"
  MEL_DATA_DIR=/data/restored MEL_DB_PATH=/data/restored/mel.db mel status --config /config/mel.json >/dev/null
'
echo "image smoke: startup, readiness, migrations and backup database restore passed"
