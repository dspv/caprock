import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { Servers } from './Servers'
import { clearShared } from '@/lib/refresh'
import { machinesApi, orderApi, type Machine, type ServerSize } from '@/lib/machines'

const SIZES: ServerSize[] = [{ id: '24', memory: '24 GB', price_usd: 39, year_usd: 390 }, { id: '48', memory: '48 GB', price_usd: 59, year_usd: 590 }]
const box: Machine = { id: 'srv1', name: 'Hetzner box', relay: 'wss://relay.example', added_at: 1, status: 'online', kind: 'machine', role: 'controller', streams: 0, server: true }
const mac: Machine = { ...box, id: 'mac', name: 'Mac mini', server: false }

describe('Settings → Devices → Servers (ADR-108 amended 2026-12-16)', () => {
  beforeEach(() => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => new Response('{}', { status: 404 }))
  })
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
    clearShared()
  })

  it('lists the servers alone, each order on its way, and offers a ready server and New server', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([mac, box])
    vi.spyOn(orderApi, 'list').mockResolvedValue({ sizes: SIZES, orders: [{ id: 'a'.repeat(32), size: '24', status: 'booting', created_at: 1, expires_at: 2 }] })
    const move = vi.spyOn(machinesApi, 'setServer').mockResolvedValue({ ...box, server: false })
    render(<Servers />)
    const row = (await screen.findByText('Hetzner box')).closest('li')!
    expect(screen.queryByText('Mac mini')).toBeNull()
    expect(row.querySelector('[data-computer-state]')!.textContent).toBe('online')
    await vi.waitFor(() => expect(document.querySelector('[data-server-order]')).toBeTruthy())
    expect(screen.getByRole('button', { name: 'Get a ready server' })).toBeTruthy()
    expect(document.querySelector('[data-server-actions]')!.textContent).toContain('New server')
    fireEvent.click(within(row).getByRole('button', { name: 'More about Hetzner box' }))
    fireEvent.click(within(row).getByRole('button', { name: 'Move to Computers' }))
    await vi.waitFor(() => expect(move).toHaveBeenCalledWith('srv1', false))
  })

  it('with none, one line and the two ways to get one', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([mac])
    vi.spyOn(orderApi, 'list').mockResolvedValue({ sizes: [], orders: [] })
    render(<Servers />)
    expect((await screen.findByText(/Run agents on a server/)).textContent).toBe('Run agents on a server: one from Caprock, or your own.')
    expect(document.querySelector('[data-server-list]')).toBeNull()
  })
})
