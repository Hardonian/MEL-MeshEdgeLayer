import { DiagnosticsTime, ProtocolDiagnosticsPanel } from './ProtocolDiagnosticsPanel'

type Snapshot = {
  schema_version: '1.0'
  protocol: 'reticulum'
  scope: 'local_status_snapshot'
  state: 'disabled' | 'unavailable' | 'stale' | 'observed'
  checked_at: string
  sampled_at?: string
  interfaces?: { reported: number; online: number; offline: number }
}

function parseSnapshot(raw: unknown): Snapshot {
  if (typeof raw !== 'object' || raw === null) throw new Error('Invalid Reticulum diagnostics response.')
  const result = raw as Partial<Snapshot>
  const count = (value: unknown) => typeof value === 'number' && Number.isSafeInteger(value) && value >= 0
  const timestamp = (value: unknown) => typeof value === 'string' && Number.isFinite(Date.parse(value))
  const interfaces = result.interfaces
  if (result.schema_version !== '1.0' || result.protocol !== 'reticulum' || result.scope !== 'local_status_snapshot'
    || !['disabled', 'unavailable', 'stale', 'observed'].includes(result.state ?? '') || !timestamp(result.checked_at)
    || (result.sampled_at !== undefined && !timestamp(result.sampled_at))
    || ((result.state === 'observed' || result.state === 'stale') && !result.sampled_at)
    || (result.state === 'observed' && (!interfaces || !count(interfaces.reported) || !count(interfaces.online)
      || !count(interfaces.offline) || interfaces.online + interfaces.offline !== interfaces.reported))) {
    throw new Error('Invalid Reticulum diagnostics response.')
  }
  return result as Snapshot
}

export function ReticulumDiagnostics() {
  return (
    <ProtocolDiagnosticsPanel name="Reticulum" protocol="reticulum" description="Read the latest status published by the local collector."
      parse={parseSnapshot} renderSnapshot={(snapshot) => (
        <>
          {snapshot.state === 'disabled' && <p>Reticulum diagnostics are disabled.</p>}
          {snapshot.state === 'unavailable' && <p>Reticulum interface counts are unavailable.</p>}
          {snapshot.state === 'stale' && <p>The latest Reticulum sample has expired. Current interface counts are unknown.</p>}
          {snapshot.state === 'observed' && snapshot.interfaces &&
            <p>Interfaces reported: {snapshot.interfaces.online} online, {snapshot.interfaces.offline} offline</p>}
          {snapshot.sampled_at && <DiagnosticsTime label="Sampled" timestamp={snapshot.sampled_at} />}
          <DiagnosticsTime label="Checked" timestamp={snapshot.checked_at} />
        </>
      )} />
  )
}
