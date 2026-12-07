import { useState, type ReactNode } from 'react'
import { MelPanel } from '@/components/ui/operator'

type Props<T> = {
  name: string
  protocol: string
  description: string
  parse: (raw: unknown) => T
  renderSnapshot: (snapshot: T) => ReactNode
}

export function ProtocolDiagnosticsPanel<T>({ name, protocol, description, parse, renderSnapshot }: Props<T>) {
  const [state, setState] = useState<{ loading?: boolean; error?: string; snapshot?: T }>({})

  async function load() {
    setState({ loading: true })
    try {
      const response = await fetch(`/api/v1/interoperability/${protocol}`, { cache: 'no-store' })
      if (response.status === 401 || response.status === 403) throw new Error(`${name} diagnostics require status access.`)
      if (!response.ok && response.status !== 503) throw new Error(`${name} diagnostics are unavailable in this MEL build.`)
      setState({ snapshot: parse(await response.json()) })
    } catch (err) {
      setState({ error: err instanceof Error ? err.message : `${name} diagnostics could not be loaded.` })
    }
  }

  return (
    <MelPanel className="space-y-3 p-5">
      <h2 className="font-semibold">{name} diagnostics</h2>
      <p className="text-sm text-muted-foreground">{description}</p>
      <button type="button" className="button-secondary" disabled={state.loading} onClick={() => void load()}>
        {state.loading ? `Checking ${name}…` : `Check ${name}`}
      </button>
      {state.error && <p role="alert">{state.error}</p>}
      {state.snapshot && <div className="space-y-1 text-sm" aria-live="polite">{renderSnapshot(state.snapshot)}</div>}
    </MelPanel>
  )
}

export function DiagnosticsTime({ label, timestamp }: { label: string; timestamp: string }) {
  return <p className="text-muted-foreground">{label} <time dateTime={timestamp}>{new Date(timestamp).toLocaleString()}</time></p>
}
