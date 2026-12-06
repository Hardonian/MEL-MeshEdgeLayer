import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { TransportReplay } from './TransportReplay'

const historical = JSON.parse(readFileSync(resolve(process.cwd(), '../docs/contributor/mesh-conformance/replay-example.json'), 'utf8'))

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it('only loads on request and renders the shared historical contract', async () => {
  const fetchReport = vi.fn().mockResolvedValue(new Response(JSON.stringify(historical)))
  vi.stubGlobal('fetch', fetchReport)
  render(<TransportReplay transport="test tcp" />)
  expect(fetchReport).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('button', { name: 'Load historical replay' }))
  expect(await screen.findByText('Transport interrupted')).toBeTruthy()
  expect(screen.getByText('Traffic during the interruption is unknown.')).toBeTruthy()
  expect(screen.getByText('Duplicate packet ignored')).toBeTruthy()
  expect(fetchReport).toHaveBeenCalledWith('/api/v1/transports/replay?transport=test+tcp')
})

it('shows an explicit empty history', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
    ...historical, events: [], gaps: ['no_matching_retained_audit_records'],
  }))))
  render(<TransportReplay transport="test-tcp" />)
  fireEvent.click(screen.getByRole('button', { name: 'Load historical replay' }))
  expect(await screen.findByText('No retained audit records for this transport.')).toBeTruthy()
})

it('distinguishes denied access from empty history', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(null, { status: 403 })))
  render(<TransportReplay transport="test-tcp" />)
  fireEvent.click(screen.getByRole('button', { name: 'Load historical replay' }))
  expect((await screen.findByRole('alert')).textContent).toContain('Replay requires evidence export access.')
})
