import { TransportReplay } from '@/components/TransportReplay'
import { useStatus } from '@/hooks/useApi'
import { PageHeader } from '@/components/ui/PageHeader'
import { Loading } from '@/components/ui/StateViews'
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/Card'
import { TransportBadge } from '@/components/ui/Badge'
import { MelPanelInset, MelTruthBadge } from '@/components/ui/operator'
import { AlertCard } from '@/components/ui/AlertCard'
import { NoTransportsConfigured } from '@/components/ui/EmptyState'

const transportState: Record<string, [string, string]> = {
  disabled: ['Disabled', 'unknown'],
  configured: ['Configured', 'unknown'],
  connecting: ['Connecting', 'unknown'],
  live: ['Live ingest', 'live'],
  idle: ['Idle', 'unknown'],
  retrying: ['Retrying', 'degraded'],
  failed: ['Failed', 'critical'],
  disconnected: ['Disconnected', 'degraded'],
  historical_only: ['Historical only', 'stale'],
}

export function Transports() {
  const { data, loading, error, refresh } = useStatus()

  if (loading && !data) {
    return <Loading message="Loading transports..." />
  }

  if (error && !data) {
    return (
      <div className="p-8">
        <AlertCard
          variant="critical"
          title="Unable to load transports"
          description={error}
          action={
            <button type="button" onClick={refresh} className="button-danger">
              Retry
            </button>
          }
        />
      </div>
    )
  }

  const transports = data?.transports || []

  return (
    <div className="space-y-6">
      <PageHeader
        title="Transports"
        subtitle="Mesh operations cockpit"
        description="View ingest evidence, transport health, and degraded conditions."
      />

      {error && data && (
        <p role="status" className="text-warning">Current transport status is unavailable. Showing the last successful snapshot.</p>
      )}

      {transports.length === 0 ? (
        <NoTransportsConfigured />
      ) : (
        <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
          {transports.map((transport) => {
            const [label, semantic] = transportState[transport.effective_state] ?? ['Unknown', 'unknown']

            return (
              <Card key={transport.name}>
                <CardHeader>
                  <CardTitle className="flex items-center justify-between gap-2 text-base">
                    <span className="min-w-0 truncate">{transport.name}</span>
                    <MelTruthBadge semantic={semantic}>{label}</MelTruthBadge>
                  </CardTitle>
                  <CardDescription className="flex flex-wrap items-center gap-2 text-xs">
                    <TransportBadge type={transport.type} />
                    <span className="text-muted-foreground">
                      runtime: <span className="font-mono text-foreground/90">{transport.runtime_state || 'unknown'}</span>
                    </span>
                  </CardDescription>
                </CardHeader>
                <CardContent>
                  <div className="space-y-2 text-sm">
                    {transport.health?.state && transport.health.state !== 'healthy' && (
                       <div className="flex justify-between text-warning">
                         <span className="font-medium">Health Check:</span>
                         <span className="font-medium">{transport.health.state}</span>
                       </div>
                    )}
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Messages / observation drops:</span>
                      <span className="font-medium">{transport.total_messages ?? 'Unknown'} / {transport.observation_drops ?? 'Unknown'}</span>
                    </div>
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Heartbeat:</span>
                      <span className="font-medium">{transport.last_heartbeat_at ? new Date(transport.last_heartbeat_at).toLocaleTimeString() : 'Never'}</span>
                    </div>
                    <div className="flex justify-between">
                      <span className="text-muted-foreground">Last Ingest:</span>
                      <span className="font-medium">{transport.last_ingest_at ? new Date(transport.last_ingest_at).toLocaleTimeString() : 'Never'}</span>
                    </div>
                    {(transport.consecutive_timeouts > 0 || transport.last_error) && (
                      <MelPanelInset tone="critical" className="mt-2 text-xs text-foreground" role="status">
                        {transport.last_error || `Timeouts: ${transport.consecutive_timeouts}`}
                      </MelPanelInset>
                    )}
                  </div>
                  <TransportReplay transport={transport.name} />
                </CardContent>
              </Card>
            );
          })}
        </div>
      )}
    </div>
  )
}
