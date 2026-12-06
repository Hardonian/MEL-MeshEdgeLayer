# Local evidence pipeline benchmarks

Run these benchmarks from the repository root with the pinned Go toolchain and SQLite CLI.

```sh
go test ./internal/db ./internal/status -run '^$' \
  -bench 'Benchmark(PersistIngest|CollectTransportStatus)' -benchmem -benchtime=300ms
```

These tests use a temporary local database. The ingest benchmark commits a distinct synthetic packet each iteration. The status benchmark assembles a snapshot for a retrying TCP transport with no packet history. The table records short Linux amd64 Cloud samples, so use repeated runs and a representative database before setting a budget.

| Operation | Before | After |
| --- | ---: | ---: |
| Atomic ingest write | 4.37 ms/op, 19,994 B/op | 2.65 ms/op, 6,357 B/op |
| Status snapshot | 62.6 ms/op, 388,921 B/op | Baseline only |

The ingest path now uses bound SQLite arguments in one transaction for the message, node, and optional telemetry. Its tests cover retries, duplicate suppression, and rollback on a telemetry failure. Other database paths still use the SQLite CLI. Measure them independently before changing drivers or caching status responses. Backlog, lock wait, and tail latency under concurrent load require a separate workload.
