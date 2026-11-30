import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { PairPhoneThere } from './PairPhoneThere'
import { pairPhoneError } from '@/lib/pairphone'
import { ApiError } from '@/lib/api'

const ID = 'srv1000000000000000000000000000000000000000AB'
const BASE = `/v1/m/${ID}/v1/pair/phones`
const remote = (code = '') => ({ enabled: true, status: 'online', phones: 0, relay: 'wss://relay.invalid', app: 'https://m.caprock.dev', host_id: 'srv', link: `https://m.caprock.dev/#/r/srv${code ? `?code=${code}` : ''}` })

function answer(by: (method: string, path: string, body: unknown) => { status?: number; body: unknown }) {
  return vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const u = new URL(String(input), 'http://x')
    const body = init?.body ? JSON.parse(String(init.body)) : undefined
    const out = by(init?.method ?? 'GET', u.pathname, body)
    return new Response(JSON.stringify(out.body), { status: out.status ?? 200 })
  })
}

describe('Pair your phone with a linked computer', () => {
  afterEach(() => { cleanup(); vi.restoreAllMocks(); localStorage.clear() })

  it('asks that computer for a phone code on the click and draws its QR', async () => {
    let code = ''
    const asked: unknown[] = []
    answer((method, path, body) => {
      if (method === 'GET' && path === BASE) return { body: { devices: [], ...(code ? { code, code_role: 'viewer', expires_in_sec: 300 } : {}), remote: remote(code) } }
      if (method === 'POST' && path === `${BASE}/code`) {
        asked.push(body)
        code = '482913'
        return { body: { code, role: 'controller', expires_in_sec: 300, remote: remote(code) } }
      }
      if (method === 'DELETE' && path === `${BASE}/code`) { code = ''; return { body: { cleared: true } } }
      return { status: 404, body: { error: 'not here' } }
    })
    render(<PairPhoneThere m={{ id: ID, name: 'Hetzner box' }} />)
    const show = await screen.findByRole('button', { name: 'Connect a phone to Hetzner box' })
    expect(asked).toEqual([])
    expect(screen.getByText('No phone is paired with Hetzner box yet.')).toBeTruthy()

    fireEvent.click(show)
    const qr = await screen.findByRole('img', { name: /pairs with code 482913/ })
    expect(qr).toBeTruthy()
    // A phone's code with the tick's role (on unless unticked, as in
    // Settings → Phone); never a computer's kind.
    expect(asked).toEqual([{ role: 'controller' }])

    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    await waitFor(() => expect(screen.queryByRole('img', { name: /QR code/ })).toBeNull())
    expect(code).toBe('')
  })

  it('asks for a view-only code when the tick is off, and lists the phones there', async () => {
    const asked: unknown[] = []
    let code = ''
    answer((method, path, body) => {
      if (method === 'GET' && path === BASE) {
        return { body: { devices: [{ id: 'p1', name: 'iPhone', role: 'controller', paired_at: 1, last_seen: Date.now() }], ...(code ? { code, expires_in_sec: 300 } : {}), remote: remote(code) } }
      }
      if (method === 'POST') { asked.push(body); code = '111222'; return { body: { code, role: 'viewer', expires_in_sec: 300, remote: remote(code) } } }
      return { status: 404, body: {} }
    })
    render(<PairPhoneThere m={{ id: ID, name: 'Hetzner box' }} />)
    await screen.findByText('iPhone')
    expect(screen.getByText('can control')).toBeTruthy()
    fireEvent.click(screen.getByRole('checkbox'))
    fireEvent.click(screen.getByRole('button', { name: 'Connect another phone to Hetzner box' }))
    await screen.findByRole('img', { name: /pairs with code 111222/ })
    expect(asked).toEqual([{ role: 'viewer' }])
  })

  it('says to update Caprock there when the computer has no such route', async () => {
    answer(() => ({ status: 404, body: { error: 'not found' } }))
    render(<PairPhoneThere m={{ id: ID, name: 'Old PC' }} />)
    await screen.findByText(/update Caprock there first/)
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('offers nothing while access from anywhere is off there', async () => {
    answer(() => ({ body: { devices: [], remote: { ...remote(), enabled: false, link: undefined } } }))
    render(<PairPhoneThere m={{ id: ID, name: 'Mini' }} />)
    await screen.findByText(/Access from anywhere is off on Mini/)
    expect(screen.queryByRole('button')).toBeNull()
  })

  it('words a refusal for a person', () => {
    expect(pairPhoneError(new ApiError(409, '409', { error: 'busy' }), 'Mini')).toBe('Mini said: busy')
    expect(pairPhoneError(new ApiError(503, '503'), 'Mini')).toMatch(/did not answer/)
  })
})
