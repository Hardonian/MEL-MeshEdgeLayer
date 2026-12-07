import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { ReticulumDiagnostics } from './ReticulumDiagnostics'

const snapshot = {
  schema_version: '1.0',
  protocol: 'reticulum',
  scope: 'local_status_snapshot',
  checked_at: '2026-01-01T01:00:05Z',
  sampled_at: '2026-01-01T01:00:00Z',
}

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it('shows the published counts and sample time after a manual check', async () => {
  const fetch = vi.fn().mockResolvedValue(Response.json({
    ...snapshot, state: 'observed', interfaces: { reported: 1, online: 1, offline: 0 },
  }))
  vi.stubGlobal('fetch', fetch)
  render(<ReticulumDiagnostics />)
  expect(fetch).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('button', { name: 'Check Reticulum' }))
  expect(await screen.findByText('Interfaces reported: 1 online, 0 offline')).toBeTruthy()
  expect(screen.getByText(/^Sampled/)).toBeTruthy()
})

it('hides current totals when the latest sample is stale', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(Response.json({ ...snapshot, state: 'stale' }, { status: 503 })))
  render(<ReticulumDiagnostics />)
  fireEvent.click(screen.getByRole('button', { name: 'Check Reticulum' }))
  expect(await screen.findByText(/sample has expired/)).toBeTruthy()
  expect(screen.queryByText(/Interfaces reported/)).toBeNull()
})
