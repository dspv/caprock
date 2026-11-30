/**
 * Private modules (ADR-076): nothing is drawn without a valid admin key; with
 * one, each installed module gets a square button beside Settings and a
 * route; Settings names a stored key and the modules it opens, with no field
 * to paste one into.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { href, parseHash } from './router'
import { moduleKeyLabel, moduleTitle } from '@/components/ModuleButtons'
import { SidebarFooter } from '@/components/SidebarFooter'
import { AdminKeyStatus } from '@/components/AdminKeyStatus'
import type { AdminState, ModuleAttention } from './api'

function stubFetch(admin: AdminState, onPut?: (body: unknown) => AdminState) {
  const calls: { method: string; url: string; body?: unknown }[] = []
  vi.stubGlobal('fetch', vi.fn(async (url: string, init?: RequestInit) => {
    const method = init?.method ?? 'GET'
    const body = init?.body ? JSON.parse(String(init.body)) : undefined
    calls.push({ method, url, body })
    let out: unknown = {}
    if (url === '/v1/admin') out = method === 'PUT' && onPut ? onPut(body) : admin
    return new Response(JSON.stringify(out), { status: 200, headers: { 'Content-Type': 'application/json' } })
  }))
  return calls
}

afterEach(() => {
  vi.unstubAllGlobals()
  localStorage.clear()
})

/** The sidebar's footer, open or folded, with modules on. */
function footer(onModule: (hash: string) => void, folded = false) {
  return render(<SidebarFooter folded={folded} onToggleFold={() => {}} dashboardActive={false} onDashboard={() => {}} onSettings={() => {}} onModule={onModule} moduleActive />)
}

describe('the module route', () => {
  it('reads #/x/<id> and writes it back; anything that is not an id is Home', () => {
    expect(parseHash('#/x/alpha')).toEqual({ name: 'module', id: 'alpha' })
    expect(href({ name: 'module', id: 'alpha' })).toBe('#/x/alpha')
    expect(parseHash('#/x/..')).toEqual({ name: 'now' })
    expect(parseHash('#/x/')).toEqual({ name: 'now' })
    expect(parseHash('#/x/Alpha')).toEqual({ name: 'now' })
  })

  it('carries a route inside the module, and only a #route', () => {
    expect(parseHash('#/x/alpha?to=%23review%2F42')).toEqual({ name: 'module', id: 'alpha', to: '#review/42' })
    expect(href({ name: 'module', id: 'alpha', to: '#review/42' })).toBe('#/x/alpha?to=%23review%2F42')
    expect(parseHash('#/x/alpha?to=https%3A%2F%2Fexample.com')).toEqual({ name: 'module', id: 'alpha' })
    expect(parseHash('#/x/alpha?to=%23')).toEqual({ name: 'module', id: 'alpha' })
  })
})

const ops = (attention?: ModuleAttention): AdminState => ({
  admin: true, modules: ['ops'], installed: [{ id: 'ops', name: 'Ops', url: '/x/ops/', ...(attention ? { attention } : {}) }],
})
const two = { count: 2, updated_at: Date.now(), items: [{ label: 'Review PR 42', href: '#review/42' }, { label: 'Approve deploy', href: '#deploy' }] }

describe('what waits in a module', () => {
  it('draws no badge at 0: the button is as it always is', async () => {
    stubFetch(ops({ count: 0, items: [], updated_at: Date.now() }))
    footer(vi.fn())
    const b = await screen.findByRole('button', { name: 'Ops' })
    expect(b.querySelector('[data-module-attention]')).toBeNull()
    expect(b).not.toHaveAttribute('aria-haspopup')
  })

  it('draws none for a report over a day old', async () => {
    stubFetch(ops({ ...two, updated_at: Date.now() - 25 * 3600_000 }))
    footer(vi.fn())
    await screen.findByRole('button', { name: 'Ops' })
    expect(document.querySelector('[data-module-attention]')).toBeNull()
  })

  it('shows the count on the button’s corner, and a click lists the items, each opening its route', async () => {
    stubFetch(ops(two))
    const onOpen = vi.fn()
    footer(onOpen)
    const b = await screen.findByRole('button', { name: 'Ops, 2 waiting' })
    expect(b.querySelector('[data-module-attention]')!.textContent).toBe('2')
    expect(b.querySelector('[data-module-attention]')).toHaveClass('bg-warn')
    expect(b.title).toMatch(/^Ops · .+ · 2 waiting$/)
    expect(b).toHaveAttribute('aria-haspopup', 'menu')
    fireEvent.click(b)
    const menu = await screen.findByRole('menu', { name: '2 waiting in Ops' })
    const items = Array.from(menu.querySelectorAll<HTMLButtonElement>('[role="menuitem"]'))
    expect(items.map((i) => i.textContent?.replace(/⇧⌘1|Ctrl\+Alt\+Shift\+1/, ''))).toEqual(['OOpen Ops', 'Review PR 42', 'Approve deploy'])
    fireEvent.click(items[1]!)
    expect(onOpen).toHaveBeenCalledWith('#/x/ops?to=%23review%2F42')
    // *Open Ops* opens the module itself.
    fireEvent.click(b)
    fireEvent.click((await screen.findAllByRole('menuitem'))[0]!)
    expect(onOpen).toHaveBeenLastCalledWith('#/x/ops')
  })

  it('opens the module from the button when nothing is named', async () => {
    stubFetch(ops({ count: 3, items: [], updated_at: Date.now() }))
    const onOpen = vi.fn()
    footer(onOpen)
    fireEvent.click(await screen.findByRole('button', { name: 'Ops, 3 waiting' }))
    expect(onOpen).toHaveBeenCalledWith('#/x/ops')
    expect(screen.queryByRole('menu')).toBeNull()
  })

  it('asks for the admin state again on an admin frame', async () => {
    const calls = stubFetch(ops())
    footer(vi.fn())
    await screen.findByRole('button', { name: 'Ops' })
    const before = calls.filter((c) => c.url === '/v1/admin').length
    const { live } = await import('./live')
    act(() => { live.handle({ type: 'admin', data: {} }) })
    await waitFor(() => expect(calls.filter((c) => c.url === '/v1/admin').length).toBeGreaterThan(before))
  })
})

describe('the module buttons', () => {
  it('draws nothing without a key: the Settings row is as it was', async () => {
    const calls = stubFetch({ admin: false })
    footer(vi.fn())
    await waitFor(() => expect(calls.some((c) => c.url === '/v1/admin')).toBe(true))
    expect(document.querySelector('[data-module-button]')).toBeNull()
    expect(document.querySelector('[data-module-rows]')).toBeNull()
  })

  // Owner, 2026-11-30, translated: "Ops should move somewhere" — a row of its
  // own under 2nd Brain was where the card's lines ran over it.
  it('puts each module in the Settings row as a square with its initial, never a row of its own, and opens its route', async () => {
    stubFetch({ admin: true, modules: ['alpha'], installed: [{ id: 'alpha', name: 'Alpha', url: '/x/alpha/' }] })
    const onOpen = vi.fn()
    footer(onOpen)
    const b = await screen.findByRole('button', { name: 'Alpha' })
    expect(b.closest('[data-settings-line]')).not.toBeNull()
    expect(b).toHaveClass('h-[32px]', 'w-[32px]')
    expect(b.textContent).toBe('A')
    // Its key in the tooltip: ⇧⌘1 on a Mac, Ctrl+Alt+Shift+1 elsewhere.
    expect(b.title).toMatch(/^Alpha · (⇧⌘1|Ctrl\+Alt\+Shift\+1)$/)
    fireEvent.click(b)
    expect(onOpen).toHaveBeenCalledWith('#/x/alpha')
  })

  it('is a column of the folded row too, after the theme', async () => {
    stubFetch(ops())
    footer(vi.fn(), true)
    const b = await screen.findByRole('button', { name: 'Ops' })
    expect(b.closest('[data-key-slot]')).not.toBeNull()
    const slots = [...document.querySelectorAll('[data-key-slot]')]
    expect(slots.at(-1)!.contains(b)).toBe(true)
  })

  it('marks the module in front', async () => {
    stubFetch(ops())
    window.location.hash = '#/x/ops'
    try {
      footer(vi.fn())
      expect(await screen.findByRole('button', { name: 'Ops' })).toHaveAttribute('aria-current', 'true')
    } finally {
      window.location.hash = ''
    }
  })

  // Rule 12: the key spelled for every OS in the same change.
  it('spells the key for each OS: ⇧⌘1 on a Mac, Ctrl+Alt+Shift+1 on Windows and Linux; macOS’s screenshot keys say so', () => {
    const m = { id: 'ops', name: 'Ops', url: '/x/ops/' }
    expect(moduleKeyLabel(0, true)).toBe('⇧⌘1')
    expect(moduleKeyLabel(0, false)).toBe('Ctrl+Alt+Shift+1')
    expect(moduleTitle(m, 0, undefined, true)).toBe('Ops · ⇧⌘1')
    expect(moduleTitle(m, 0, undefined, false)).toBe('Ops · Ctrl+Alt+Shift+1')
    expect(moduleKeyLabel(2, true)).toBe('')
    expect(moduleTitle(m, 2, undefined, true)).toMatch(/^Ops \(⇧⌘3 is taken by macOS screenshots/)
    expect(moduleTitle(m, 2, undefined, false)).toBe('Ops · Ctrl+Alt+Shift+3')
  })
})

describe('the admin key in Settings', () => {
  it('says nothing to someone without one', async () => {
    const calls = stubFetch({ admin: false })
    const { container } = render(<AdminKeyStatus />)
    await waitFor(() => expect(calls.some((c) => c.url === '/v1/admin')).toBe(true))
    expect(container.innerHTML).toBe('')
  })

  it('names the modules a stored key opens', async () => {
    stubFetch({ admin: true, modules: ['alpha'], installed: [] })
    render(<AdminKeyStatus />)
    await screen.findByText(/Admin key is on — alpha/)
    expect(screen.queryByLabelText(/licence key/i)).toBeNull()
  })
})
