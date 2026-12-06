# Yggdrasil diagnostics in MEL

MEL can read node and peer counts from a local Yggdrasil admin socket. The adapter uses the reference daemon's `getSelf` and `getPeers` calls. It reports routing-entry counts and the number of peer connections the daemon reports as up or down. These counts describe the local daemon's view at the time of the check.

## Check from the command line

```sh
mel inspect yggdrasil --socket /var/run/yggdrasil.sock
```

Run MEL with a user that already has access to the trusted Unix socket. Yggdrasil's admin socket also exposes management operations to clients with socket access, so keep its existing operating-system access restrictions.

## Enable the console and MEL API

Set `yggdrasil_admin_socket` in MEL's configuration or set `MEL_YGGDRASIL_ADMIN_SOCKET` to the absolute socket path. Open **Diagnostics** in the MEL console and select **Check Yggdrasil**, or request `GET /api/v1/interoperability/yggdrasil` with MEL status access. The server uses the configured socket and returns a fresh snapshot on each request.

| State | Meaning |
| --- | --- |
| `disabled` | The MEL server has no Yggdrasil socket configured. |
| `observed` | Both calls returned usable diagnostics. Zero peers is an observed count. |
| `partial` | Node diagnostics succeeded. Peer counts are unavailable. |
| `unavailable` | MEL could not obtain usable node diagnostics. The API returns HTTP 503. |

MEL omits socket paths, endpoint addresses, keys, and raw daemon errors from results. These diagnostics are separate from persisted Meshtastic ingest, fleet history, and MEL readiness. Peer connections provide reachability evidence at the local daemon boundary. Application delivery requires a separate test.

## Verification

For the verified Yggdrasil v0.5.14 release, build the daemon from its Go module and run the integration smoke test with a built MEL binary.

```sh
GOBIN=/path/to/test-bin go install github.com/yggdrasil-network/yggdrasil-go/cmd/yggdrasil@v0.5.14
python3 scripts/smoke-yggdrasil.py ./bin/mel /path/to/test-bin/yggdrasil
```

The smoke test runs two temporary loopback nodes with TUN and multicast disabled. It verifies zero peers, an active peer, daemon shutdown, CLI/API agreement, and the separation from persisted ingest. See the [MEL support matrix](../ops/support-matrix.md) for other protocols.
