# Deployment examples (production-honest)

These files document **real** MEL behaviors shipped in this repository. They are not a managed distribution.

## Config precedence (effective settings)

Order applied by `config.Load`:

1. JSON config file
2. Named profile overlay (`--profile` or `MEL_CONFIG_PROFILE`) from `configs/profiles/<name>.json`
3. Environment variables (`MEL_*` — see `internal/config/config.go` `applyEnv`)
4. Defaults (`config.Default()`)

CLI flags only select which config file path to load; they do not override individual JSON keys except via env after load.

## Commands

- `mel init` — write a starter config (0600).
- `mel bootstrap run|validate` — create data dir, apply migrations, optional dry-run validate.
- `mel doctor` — config + DB + schema compatibility + audit chain spot-check + transports.
- `mel upgrade preflight` — structured readiness report (also `GET /api/v1/health/upgrade`).
- `mel audit verify` — verify `audit_logs` tamper-evident chain (also `GET /api/v1/audit/verify`).

## Auth with API keys

When `auth.enabled` is true, set comma-separated keys in `MEL_AUTH_API_KEYS` or point `auth.api_keys_env` at an env var name whose value is comma-separated keys. Clients send `X-API-Key: <secret>`. If keys are configured, anonymous access is denied even when UI Basic credentials exist.

## Files

| File | Purpose |
|------|---------|
| `mel.systemd.service` | Example unit; adjust `User`, paths, and config. |
| `mel.env.example` | Environment overrides for production-style installs. |
| `docker-compose.yml` | Optional container layout. Requires Docker Compose 2.24 or newer and a local image build. |
| `Dockerfile` | Minimal build from repo root. |
| `reverse-proxy.md` | Notes for TLS termination in front of MEL. |

## Comms-hub compose profiles

The compose stack is intentionally split so base MEL works without paid APIs or cloud dependencies:

- default: `mel` + `nats` (core local mode)
- `comms` profile: adds MinIO + coturn
- `ai` profile: adds Ollama

Examples:

```bash
docker compose up -d
docker compose --profile comms up -d
docker compose --profile comms --profile ai up -d
```

The MEL image runs as UID/GID 10001 and embeds schema migrations in its binary. The default image configuration listens on container loopback. For the Compose port mapping, provide a mode-0600 configuration readable by UID 10001, bind the API to `0.0.0.0:8080` in that configuration, and enable authentication. Supply credentials through the existing environment bindings. Keep the host-side mapping on loopback unless remote access is deliberately configured. A named data volume must be writable by UID 10001, including when reusing a volume from an older image.

The Compose example publishes TURN on loopback. Before exposing TURN to clients on other hosts, set deployment-specific credentials and configure the listener, advertised address, and firewall for the intended network.

For a release handoff, use the [go-live checks](../../docs/ops/release-handoff.md). The optional [Reticulum collector](../../docs/runbooks/reticulum-diagnostics.md) runs alongside its daemon and shares a read-only status directory with MEL.
