import { useState } from 'react'

const eventLabels: Record<string, string> = {
  connected: 'Transport connected',
  packet_persistence_recorded: 'Packet persistence recorded',
  interrupted: 'Transport interrupted',
  connect_failed: 'Connection attempt failed',
  duplicate_ignored: 'Duplicate packet ignored',
}

const gapLabels: Record<string, string> = {
  audit_history_does_not_establish_stream_continuity: 'Stream continuity is unknown.',
  traffic_during_interruption_unknown: 'Traffic during the interruption is unknown.',
  connection_unavailable_at_attempt: 'Connection was unavailable at this attempt.',
  older_matching_audit_records_omitted: 'Older matching records are outside this view.',
}

type ReplayEvent = { sequence: number; kind: string; gap?: string }
type ReplayReport = {
  kind: 'mel_transport_replay'
  schema_version: '1.0'
  scope: 'local_historical_audit'
  events: ReplayEvent[]
  gaps: string[]
}

function isReplayReport(body: unknown): body is ReplayReport {
  if (typeof body !== 'object' || body === null) return false
  const report = body as Partial<ReplayReport>
  return report.kind === 'mel_transport_replay'
    && report.schema_version === '1.0'
    && report.scope === 'local_historical_audit'
    && Array.isArray(report.events)
    && report.events.every((event) => event && Number.isInteger(event.sequence) && typeof event.kind === 'string'
      && (event.gap === undefined || typeof event.gap === 'string'))
    && Array.isArray(report.gaps)
    && report.gaps.every((gap) => typeof gap === 'string')
}

export function TransportReplay({ transport }: { transport: string }) {
  const [report, setReport] = useState<ReplayReport>()
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  async function load() {
    setLoading(true)
    setError('')
    setReport(undefined)
    try {
      const params = new URLSearchParams({ transport })
      const response = await fetch(`/api/v1/transports/replay?${params}`)
      if (response.status === 403) throw new Error('Replay requires evidence export access.')
      if (!response.ok) throw new Error('Transport replay is unavailable.')
      const body: unknown = await response.json()
      if (!isReplayReport(body)) throw new Error('This replay format is unavailable in this console.')
      setReport(body)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Transport replay is unavailable.')
    } finally {
      setLoading(false)
    }
  }

  return (
    <section className="space-y-2 border-t border-border pt-3" aria-label={`Historical replay for ${transport}`}>
      <button type="button" className="button-secondary" disabled={loading} onClick={() => void load()}>
        {loading ? 'Loading replay…' : 'Load historical replay'}
      </button>
      {error && <p role="alert">{error}</p>}
      {report && (
        <div className="space-y-2" aria-live="polite">
          {report.events.length === 0 ? <p>No retained audit records for this transport.</p> : (
            <ol className="list-decimal space-y-1 pl-5">
              {report.events.map((event) => (
                <li key={event.sequence}>
                  {eventLabels[event.kind] ?? 'Unknown audit event'}
                  {event.gap && <p className="text-muted-foreground">{gapLabels[event.gap] ?? 'An evidence gap was reported.'}</p>}
                </li>
              ))}
            </ol>
          )}
          {report.gaps.filter((gap) => gap !== 'no_matching_retained_audit_records').map((gap) => (
            <p key={gap} className="text-muted-foreground">{gapLabels[gap] ?? 'An evidence gap was reported.'}</p>
          ))}
        </div>
      )}
    </section>
  )
}
