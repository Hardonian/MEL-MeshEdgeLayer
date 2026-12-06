import { useState } from 'react'
import { MelPanel } from '@/components/ui/operator'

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
  const [snapshot, setSnapshot] = useState<Snapshot>()
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  async function load() {
    setLoading(true)
    setError('')
    setSnapshot(undefined)
    try {
      const response = await fetch('/api/v1/interoperability/yggdrasil')
      if (response.status === 401 || response.status === 403) throw new Error('Yggdrasil diagnostics require status access.')
      if (!response.ok && response.status !== 503) throw new Error('Yggdrasil diagnostics are unavailable in this MEL build.')
      setSnapshot(parseSnapshot(await response.json()))
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Yggdrasil diagnostics could not be loaded.')
    } finally {
      setLoading(false)
    }
  }

  return (
    <MelPanel className="space-y-3 p-5">
      <h2 className="font-semibold">Yggdrasil diagnostics</h2>
      <p className="text-sm text-muted-foreground">Read a snapshot from the local daemon.</p>
      <button type="button" className="button-secondary" disabled={loading} onClick={() => void load()}>
        {loading ? 'Checking Yggdrasil…' : 'Check Yggdrasil'}
      </button>
      {error && <p role="alert">{error}</p>}
      {snapshot && (
        <div className="space-y-1 text-sm" aria-live="polite">
          {snapshot.state === 'disabled' && <p>Yggdrasil diagnostics are disabled.</p>}
          {snapshot.state === 'unavailable' && <p>The local Yggdrasil daemon could not be queried.</p>}
          {snapshot.state === 'partial' && <p>Peer counts are unavailable.</p>}
          {(snapshot.state === 'observed' || snapshot.state === 'partial') && snapshot.node &&
            <p>Routing entries reported: {snapshot.node.routing_entries}</p>}
          {snapshot.state === 'observed' && snapshot.peers &&
            <p>Peer connections reported: {snapshot.peers.up} up, {snapshot.peers.down} down</p>}
          <p className="text-muted-foreground">
            Checked <time dateTime={snapshot.checked_at}>{new Date(snapshot.checked_at).toLocaleString()}</time>
          </p>
        </div>
      )}
    </MelPanel>
  )
}
