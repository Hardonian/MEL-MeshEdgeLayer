# Reticulum diagnostics in MEL

MEL reads interface totals published by a local collector. The collector queries the existing Reticulum shared instance using `rnstatus --config <directory> --json`. It publishes only aggregate online and offline interface counts. These totals include local interfaces exposed by Reticulum. A listening interface can be online without an authenticated peer or an application delivery.

## Collect and inspect

Install Reticulum separately on the daemon host. MEL verifies this workflow with Reticulum 1.6.2. Run the collector under the trusted account that can query the local shared instance. Give that account a private output directory and grant MEL read access to the directory and its status file. The collector writes a mode-0640 file using atomic replacement. Keep the directory writable only by the collector account and trusted administrators.

```sh
mel collect reticulum --rnstatus /opt/reticulum/bin/rnstatus \
  --config-dir /etc/reticulum --status-file /run/mel-reticulum/status.json
mel inspect reticulum --status-file /run/mel-reticulum/status.json
```

Schedule the first command every 30 seconds using the host’s service manager. Run one collector per output file. The command publishes a failure sample and exits nonzero if the native collection fails. Its output carries a fixed error code and excludes daemon messages, identities, interface names, and endpoints. MEL’s server reads the file directly, so it needs neither Reticulum executables nor access to Reticulum management IPC. For container deployments mount the **directory** read-only so atomic replacements remain visible, and give the container’s effective user read access.

## Enable the API and console

Set `reticulum_status_file` in MEL configuration or `MEL_RETICULUM_STATUS_FILE` to its absolute path on the MEL host or container. In **Diagnostics**, select **Check Reticulum**. The authenticated API is `GET /api/v1/interoperability/reticulum` and uses the same projection as the CLI.

| State | Observed behavior |
| --- | --- |
| `disabled` | MEL has no status path configured. |
| `observed` | MEL read a complete sample at most two minutes old. The response carries its sample time. |
| `stale` | The latest sample is older than two minutes. The API returns HTTP 503 and omits interface counts. |
| `unavailable` | Collection failed or the file was missing, invalid, unsafe to read, or future-dated. The API returns HTTP 503 and omits interface counts. |

Removing the setting disables the panel’s data source. The optional diagnostics have their own lifecycle. MEL retains its process and Meshtastic ingest readiness checks independently. The collector stores no packet payloads or transport history in MEL’s database.

## Verify a deployment

Run the collector against the target shared instance, compare the sample time in **Diagnostics**, and record an observed sample. In staging, stop the collector long enough for the sample to expire, then run it again and verify it returns to `observed`. Use the integration smoke test for an isolated daemon lifecycle exercise.

```sh
python3 scripts/smoke-reticulum.py ./bin/mel /opt/reticulum/bin
```
