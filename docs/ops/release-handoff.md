# MEL release handoff

Pin the release candidate to its commit and container image ID. Keep the previous deployable image or binary, its configuration, and a validated backup together. Use an isolated environment for rehearsals and the normal deployment controls for promotion.

```sh
docker build --build-arg MEL_GIT_COMMIT="$(git rev-parse HEAD)" --tag mel:candidate .
./scripts/smoke-image.sh mel:candidate
docker image inspect --format '{{.Id}} {{index .Config.Labels "org.opencontainers.image.revision"}}' mel:candidate
```

| Layer | Candidate verification | Target verification and rollback trigger |
| --- | --- | --- |
| Source and build | `make premerge-verify` runs Go vet, Go tests, console and site verification, build, and the main smoke flow. GitHub Actions also verifies generated protobuf and the shared Go, schema, and Rust report fixtures. | Compare `mel version` with the intended release and check the deployed image identity against the selected artifact. Revert the deployment if the identity differs. |
| Storage and upgrade | `scripts/smoke-image.sh <image>` exercises a clean boot, database migrations, backup validation, and recovery into an isolated database. Go upgrade tests exercise an earlier schema. | Run `mel upgrade preflight --config /etc/mel/mel.json` against the target and validate a pre-upgrade bundle with `mel backup restore --bundle <backup> --dry-run --destination <stage>`. Stop promotion on migration errors or database integrity failures. [Recovery procedure](../runbooks/database-maintenance.md#system-recovery) |
| Runtime and trust | Go and image checks cover readiness, authorization, redaction, and platform posture. Fresh installations report `TRANSPORT_IDLE`. | Check `/readyz` and `/api/v1/platform/posture` with the production auth and TLS configuration. Verify a fresh persisted observation from an intended Meshtastic transport. Roll back on unexpected remote access, mismatched policy, or loss of previously verified persistence. |
| Optional protocol diagnostics | CI runs a live two-node Yggdrasil test and a real Reticulum daemon test for fresh, unavailable, stale, and recovered samples. | Check the configured protocols on the target. Compare the returned counts and timestamps with the local daemon or collector. Disable the affected optional integration if host permissions or daemon compatibility disagree. [Supported protocols](support-matrix.md#live-protocol-diagnostics) |

When rolling back across a schema change, keep the candidate database for investigation. Rehearse the previous binary against the staged pre-upgrade copy before switching the service to that pair. Record the final deployed identity and the first persisted observation after restart.

The `codehubbers/mesh` reference remains a design dependency for live integration. MEL’s versioned reports and [conformance cases](../contributor/mesh-conformance/README.md) can be reviewed independently of that runtime.
