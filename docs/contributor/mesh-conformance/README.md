# Transport replay and mesh conformance

## MEL transport replay

Export a redacted account of retained audit records for a configured or historical transport.

```sh
mel replay transport --config /path/to/mel.json --transport example-tcp --limit 100 > transport-replay.json
```

The command reads the existing MEL database and respects `platform.retention.allow_export`. It emits an ordered list of connection, interruption, persistence, and duplicate decisions found in the retained audit records. A persistence entry records that MEL wrote a packet before writing the corresponding audit entry. Audit insertion order is local and may reflect worker scheduling. The export omits payloads, endpoints, identifiers, and absolute timestamps. It reports truncated and missing history explicitly and leaves stream continuity unknown. Audit retention, write failures, and observations created before duplicate markers were added can leave gaps.

The loopback test exercises the actual TCP ingest path: connect, persist an observation, lose the connection, reconnect, and suppress the same observation. It checks audit replay and the SQLite packet count.

```sh
go test ./internal/service -run '^TestInterruptedTCPTransportReplay$' -count=1
```

## Proposed upstream cases

[The MEL contribution brief](mesh-contribution-brief.md) maps the available evidence to the mesh design threads and includes draft replies.

[cases.json](cases.json) is a language-neutral contribution for the mesh Rust reference and later independent implementations. It includes direct and relay file scenarios for [#16](https://github.com/codehubbers/mesh/discussions/16) and a pending event trace for [#15](https://github.com/codehubbers/mesh/discussions/15). The ACK/rekey trace leaves its expected result empty until the thread settles the reliability contract. The file scenarios are proposed expectations for a future harness. The checked upstream revision is design-only.

Suggested handoff to #15:

> I put the loss/rekey case into an event trace we can use from Rust or Go. It stops short of picking what the ACK means. Once that’s settled, I can fill in the sender’s terminal result and the expected application delivery count.

## Offline test-report import

[example-report.json](example-report.json) is synthetic and shows the MEL draft report format. Each source chooses pseudonyms for `producer_id` and `run_id`. Use a new run ID for each independent execution. The report carries a claimed observation time, a reported path, and five independent outcomes. Each outcome is one of `passed`, `failed`, `not_run`, and `unknown`. `path` is `direct`, `relay`, or `unknown`. The fields in the example are all required, with a 16 KiB input limit. Keep credentials, addresses, personal identifiers, petnames, and payloads out of reports.

```sh
mel fleet evidence import-mesh-report --config /path/to/mel.json \
  --file docs/contributor/mesh-conformance/example-report.json
mel fleet evidence show <import-id> --config /path/to/mel.json
```

Read `inspection.evidence_envelope.details.outcomes` in the inspection output. The source, observation time, and import time appear alongside the outcomes. MEL stores the normalized projection through its [existing historical evidence import](../../runbooks/remote-evidence-import.md), preserves its unverified origin posture, and leaves live connectivity and trust state untouched. The importer keeps neither the raw source file nor its local path. Upstream has yet to adopt this draft format. Live ingestion requires an agreed upstream diagnostics contract.

## Protocol-aware reports

[Schema 1.1](protocol-test-report.schema.json) adds a required `protocol` label and the `multi_hop` path outcome. Producers use a stable lowercase label for the protocol they exercised and synthetic identifiers for the producer and run. MEL includes the protocol and producer in the run's evidence identity, so the same run label can be used independently across protocols. Schema 1.0 readers and existing MEL imports retain their original identity semantics.

```sh
mel fleet evidence import-mesh-report --config /path/to/mel.json \
  --file docs/contributor/mesh-conformance/reticulum-example-report.json
mel fleet evidence list --config /path/to/mel.json --protocol reticulum
```

The authenticated evidence list also supports `GET /api/v1/fleet/remote-evidence?protocol=reticulum&limit=50`. Use either the protocol filter or the batch filter for a request.

The [Reticulum](reticulum-example-report.json) and [Yggdrasil](yggdrasil-example-report.json) examples are synthetic reports for testing the MEL interface. A protocol label is a claim from the report producer. The platform smoke test imports both, checks their separate identities, and verifies that packet counts and idle readiness retain their live meaning.

### Path to live interoperability

| Surface | Current workflow | Evidence needed for the next step |
| --- | --- | --- |
| Meshtastic | Live serial, TCP, and MQTT ingest plus optional offline protocol reports | Transport fixtures that show reconnect, deduplication, persistence, and truthful degraded state. |
| Yggdrasil | [Live, read-only local peer diagnostics](../../runbooks/yggdrasil-diagnostics.md) and protocol-labeled offline reports | Separate application-delivery fixtures for stronger claims. |
| Reticulum | Import protocol-labeled offline reports from a separate test harness | A documented local diagnostics interface and fixtures from the actual implementation that distinguish reachability, verified peer identity, and application delivery. |
| `codehubbers/mesh` | Local design fixtures and offline test reports | A stable diagnostics boundary from its reference implementation. |
| Other mesh protocols | Import offline reports under a producer-chosen protocol label | A repeatable producer contract, namespace rules, and evidence that can be mapped to explicit outcomes. |

A live adapter should start with a read-only observation path. Before adding it to the runtime support matrix, verify transport lifecycle, bounded input, provenance, persistence, and privacy with the same tests used for the supported MEL ingest paths.

## Console and API

Release builds serve the console at `/console/`. Open **Transports** and select **Load historical replay** on a transport. The console shows interruptions and missing audit history independently of the transport's effective runtime state. The JSON endpoint is `GET /api/v1/transports/replay?transport=<name>&limit=100` and uses the same report as the CLI. The endpoint requires evidence-export access, respects export policy, and sends `Cache-Control: no-store`.

The [replay schema](transport-replay.schema.json), [mesh report schema](mesh-test-report.schema.json), and [canonical evidence schema](remote-evidence.schema.json) define version 1.0. The protocol-aware report has its own version 1.1 schema. The canonical evidence schema checks the structure of supported bundles and batches. MEL additionally checks inherited origin, scope, timing, and merge requirements before admission. Validate the examples with `python3 scripts/verify-evidence-contracts.py` from the repository root with `jsonschema` installed. The Go API test, console test, and [Rust consumer tests](../../../tools/mesh-conformance-rust) share these fixtures.
