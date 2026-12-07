import { DiagnosticsTime, ProtocolDiagnosticsPanel } from './ProtocolDiagnosticsPanel'

type Snapshot = {
  schema_version: '1.0'
  protocol: 'yggdrasil'
  scope: 'local_daemon_diagnostics'
  state: 'disabled' | 'unavailable' | 'partial' | 'observed'
  checked_at: string
  node?: { routing_entries: number }
  peers?: { reported: number; up: number; down: number }
}

function parseSnapshot(raw: unknown): Snapshot {
  if (typeof raw !== 'object' || raw === null) throw new Error('Invalid Yggdrasil diagnostics response.')
  const result = raw as Partial<Snapshot>
  const count = (value: unknown) => typeof value === 'number' && Number.isSafeInteger(value) && value >= 0
  if (result.schema_version !== '1.0' || result.protocol !== 'yggdrasil' || result.scope !== 'local_daemon_diagnostics'
    || !['disabled', 'unavailable', 'partial', 'observed'].includes(result.state ?? '')
    || typeof result.checked_at !== 'string' || !Number.isFinite(Date.parse(result.checked_at))
    || (result.node != null && !count(result.node.routing_entries))
    || ((result.state === 'partial' || result.state === 'observed') && !result.node)
    || (result.state === 'observed' && (!result.peers
      || !count(result.peers.reported) || !count(result.peers.up) || !count(result.peers.down)
      || result.peers.up + result.peers.down !== result.peers.reported))) {
    throw new Error('Invalid Yggdrasil diagnostics response.')
  }
  return result as Snapshot
}

export function YggdrasilDiagnostics() {
  return (
    <ProtocolDiagnosticsPanel name="Yggdrasil" protocol="yggdrasil" description="Read a snapshot from the local daemon."
      parse={parseSnapshot} renderSnapshot={(snapshot) => (
        <>
          {snapshot.state === 'disabled' && <p>Yggdrasil diagnostics are disabled.</p>}
          {snapshot.state === 'unavailable' && <p>The local Yggdrasil daemon could not be queried.</p>}
          {snapshot.state === 'partial' && <p>Peer counts are unavailable.</p>}
          {(snapshot.state === 'observed' || snapshot.state === 'partial') && snapshot.node &&
            <p>Routing entries reported: {snapshot.node.routing_entries}</p>}
          {snapshot.state === 'observed' && snapshot.peers &&
            <p>Peer connections reported: {snapshot.peers.up} up, {snapshot.peers.down} down</p>}
          <DiagnosticsTime label="Checked" timestamp={snapshot.checked_at} />
        </>
      )} />
  )
}
