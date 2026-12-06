import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { YggdrasilDiagnostics } from './YggdrasilDiagnostics'
import fixture from './testdata/yggdrasil-observed-v0.5.14.json?raw'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it('reads the captured local peer counts only when requested', async () => {
  const poll = vi.fn().mockResolvedValue(new Response(fixture))
  vi.stubGlobal('fetch', poll)
  render(<YggdrasilDiagnostics />)
  expect(poll).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('button', { name: 'Check Yggdrasil' }))
  expect(await screen.findByText('Peer connections reported: 1 up, 0 down')).toBeTruthy()
})

it('preserves an unavailable result without fabricating a zero peer count', async () => {
  const captured = JSON.parse(fixture)
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
    ...captured, state: 'unavailable', node: undefined, peers: undefined,
  }), { status: 503 })))
  render(<YggdrasilDiagnostics />)
  fireEvent.click(screen.getByRole('button', { name: 'Check Yggdrasil' }))
  expect(await screen.findByText('The local Yggdrasil daemon could not be queried.')).toBeTruthy()
  expect(screen.queryByText(/Peer connections reported/)).toBeNull()
})
