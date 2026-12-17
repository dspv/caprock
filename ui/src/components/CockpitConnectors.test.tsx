import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, type MCPServer, type SessionMCP, type SessionSummary } from '@/lib/api'
import { SetupShellContext } from '@/lib/setupShell'

const h = vi.hoisted(() => ({
  answer: undefined as SessionMCP | Error | undefined,
  asks: [] as { id: string; opts?: { refresh?: boolean; machine?: string } }[],
  opened: [] as string[],
}))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      sessionMCP: async (id: string, opts?: { refresh?: boolean; machine?: string }) => {
        h.asks.push({ id, opts })
        if (h.answer instanceof Error) throw h.answer
        return h.answer
      },
    },
  }
})
const r = vi.hoisted(() => ({
  runStep: vi.fn(),
  fetchRuns: vi.fn(),
}))
vi.mock('@/lib/remotesetup', async (orig) => ({ ...(await orig<typeof import('@/lib/remotesetup')>()), runStep: r.runStep, fetchRuns: r.fetchRuns }))
vi.mock('@/lib/nudges', async (orig) => ({ ...(await orig<typeof import('@/lib/nudges')>()), openExternal: (u: string) => { h.opened.push(u) } }))

import { CockpitConnectors } from './CockpitConnectors'

const s = { session_id: 's1', agent: 'claude', cwd: '/work/app' } as SessionSummary
const srv = (name: string, state: MCPServer['state'], kind: MCPServer['kind'] = 'stdio', detail?: string): MCPServer => ({ name, kind, state, detail })
const answer = (servers: MCPServer[], supported = true): SessionMCP => ({ agent: 'claude', supported, servers, checked_at: 1, cached: false })

async function draw(setup: ((c: string, home?: string) => void) | null = null, id = 's1') {
  const r = render(<SetupShellContext.Provider value={setup}><CockpitConnectors s={{ ...s, session_id: id }} sessionId={id} /></SetupShellContext.Provider>)
  await act(async () => { await new Promise((ok) => setTimeout(ok, 0)) })
  return r
}

const section = () => screen.getByRole('region', { name: 'Connectors' })
const fold = () => section().closest('[data-fold]')!
/** The heading's chevron button, the section's fold. */
const chevron = () => section().querySelector<HTMLButtonElement>('[data-section-head] button[aria-expanded]')!
const rows = () => Array.from(section().querySelectorAll<HTMLElement>('[data-connector-row]'))

beforeEach(() => {
  h.asks = []
  h.opened = []
  localStorage.clear()
  sessionStorage.clear()
})
afterEach(() => vi.restoreAllMocks())

describe('the Connectors section', () => {
  it('is folded with a muted count when every server is connected', async () => {
    h.answer = answer([srv('notes', 'connected'), srv('claude.ai Linear', 'connected', 'connector')])
    await draw()
    expect(section().textContent).toContain('Connectors · 2')
    expect(fold().hasAttribute('data-folded')).toBe(true)
    const part = section().querySelector('[data-connectors-part]')!
    expect(part.textContent).toBe('2 connected')
    expect(part.getAttribute('data-connectors-part')).toBe('muted')
    expect(within(section()).getByRole('button', { expanded: false })).toBeTruthy()
  })

  it('stays folded when a row needs the user, its line saying so, and sorts those rows first', async () => {
    h.answer = answer([
      srv('notes', 'connected'),
      srv('broken', 'failed', 'stdio', 'Failed to connect'),
      srv('claude.ai Google Drive', 'needs-auth', 'connector', 'Needs authentication'),
      srv('github', 'connected', 'http'),
    ])
    await draw()
    expect(fold().hasAttribute('data-folded')).toBe(true)
    expect(chevron().getAttribute("aria-expanded")).toBe("false")
    expect(rows().map((r) => r.dataset.connectorRow)).toEqual(['needs-auth', 'failed', 'connected', 'connected'])
    const parts = Array.from(section().querySelectorAll('[data-fit-variant="0"] [data-connectors-part]')).map((p) => `${p.textContent}:${p.getAttribute('data-connectors-part')}`)
    expect(parts).toEqual(['1 needs sign-in:warn', '1 failed:danger'])
    // A connector by its own name, with the quiet hint.
    expect(within(rows()[0]!).getByText('Google Drive')).toBeTruthy()
    expect(within(rows()[0]!).getByText('claude.ai')).toBeTruthy()
    expect(rows()[0]!.querySelector('[data-connector-dot]')!.getAttribute('data-connector-dot')).toBe('warn')
    expect(rows()[1]!.querySelector('[data-connector-dot]')!.getAttribute('data-connector-dot')).toBe('danger')
    expect(rows()[2]!.querySelector('[data-connector-dot]')!.getAttribute('data-connector-dot')).toBe('ok')
  })

  it('unfolds for the moment only: never stored, folded again on the next draw and for another session', async () => {
    h.answer = answer([srv('sentry', 'needs-auth', 'http')])
    const first = await draw()
    expect(fold().hasAttribute('data-folded')).toBe(true)
    fireEvent.click(chevron())
    expect(fold().hasAttribute('data-folded')).toBe(false)
    // Nothing kept anywhere a reload would read it.
    expect(localStorage.length).toBe(0)
    expect(sessionStorage.length).toBe(0)
    // Another session in the same panel: folded.
    first.rerender(<SetupShellContext.Provider value={null}><CockpitConnectors s={{ ...s, session_id: 's2' }} sessionId="s2" /></SetupShellContext.Provider>)
    await act(async () => { await new Promise((ok) => setTimeout(ok, 0)) })
    expect(fold().hasAttribute('data-folded')).toBe(true)
    first.unmount()
    // The same session drawn again (a new panel, a reload): folded.
    await draw()
    expect(fold().hasAttribute('data-folded')).toBe(true)
    fireEvent.click(chevron())
    fireEvent.click(chevron())
    expect(fold().hasAttribute('data-folded')).toBe(true)
  })

  it('connects a claude.ai connector on claude.ai', async () => {
    h.answer = answer([srv('claude.ai Google Drive', 'needs-auth', 'connector')])
    const setup = vi.fn()
    await draw(setup)
    fireEvent.click(within(section()).getByRole('button', { name: 'Connect' }))
    expect(h.opened).toEqual(['https://claude.ai/settings/connectors'])
    expect(setup).not.toHaveBeenCalled()
    expect(section().textContent).toContain('Connect it on claude.ai, then start a new session.')
  })

  it('types the sign-in into a new shell tab in the session folder for another server', async () => {
    h.answer = answer([srv('sentry', 'needs-auth', 'http')])
    const setup = vi.fn()
    await draw(setup)
    fireEvent.click(within(section()).getByRole('button', { name: 'Connect' }))
    expect(setup).toHaveBeenCalledWith('claude mcp login "sentry" --no-browser', '/work/app')
    expect(h.opened).toEqual([])
    expect(section().textContent).toContain('paste the address you land on back into that tab')
  })

  it('shows the command to run where there is no tab strip', async () => {
    h.answer = answer([srv('sentry', 'needs-auth', 'http')])
    await draw(null)
    fireEvent.click(within(section()).getByRole('button', { name: 'Connect' }))
    expect(section().querySelector('[data-connector-help]')!.textContent).toContain('claude mcp login "sentry" --no-browser')
  })

  it("shows a failed server's detail under Why", async () => {
    h.answer = answer([srv('broken', 'failed', 'stdio', 'Failed to connect: spawn npx ENOENT')])
    await draw()
    expect(section().querySelector('[data-connector-detail]')).toBeNull()
    fireEvent.click(within(section()).getByRole('button', { name: 'Why' }))
    expect(section().querySelector('[data-connector-detail]')!.textContent).toBe('Failed to connect: spawn npx ENOENT')
  })

  it('is not drawn for an agent other than Claude Code', async () => {
    h.answer = answer([], false)
    const { container } = await draw()
    expect(screen.queryByRole('region', { name: 'Connectors' })).toBeNull()
    expect(container.querySelector('[data-fold="connectors"]')!.childElementCount).toBe(0)
  })

  it('says checking while it reads, the error when it fails, and asks again with refresh', async () => {
    let release: (v: SessionMCP) => void = () => {}
    h.answer = undefined
    const { api } = await import('@/lib/api')
    vi.spyOn(api, 'sessionMCP').mockImplementationOnce((id, opts) => { h.asks.push({ id, opts }); return new Promise<SessionMCP>((ok) => { release = ok }) })
    await draw()
    expect(section().querySelector('[data-connectors-checking]')!.textContent).toBe('checking…')
    await act(async () => { release(answer([srv('notes', 'connected')])) })
    expect(section().querySelector('[data-connectors-checking]')).toBeNull()

    h.answer = new ApiError(502, '502', { error: 'claude mcp list did not finish in 20s' })
    await act(async () => { fireEvent.click(within(section()).getByRole('button', { name: 'Check the connectors again' })) })
    await act(async () => { await new Promise((ok) => setTimeout(ok, 0)) })
    expect(h.asks.map((a) => !!a.opts?.refresh)).toEqual([false, true])
    expect(section().querySelector('[data-connectors-error]')!.textContent).toBe('claude mcp list did not finish in 20s')
    expect(fold().hasAttribute('data-folded')).toBe(true)
  })
})

describe('Codex as a helper', () => {
  const withHelper = (helper: SessionMCP['codex_helper'], servers: MCPServer[] = [srv('notes', 'connected')]): SessionMCP => ({ ...answer(servers), codex_helper: helper })
  const row = () => section().querySelector<HTMLElement>('[data-codex-helper]')

  it('is left out by a Caprock that does not say', async () => {
    h.answer = answer([srv('notes', 'connected')])
    await draw()
    expect(row()).toBeNull()
  })

  it('turns on with the switch, then reads the section again', async () => {
    h.answer = withHelper({ on: false, codex: 'ready' })
    const { api } = await import('@/lib/api')
    const set = vi.spyOn(api, 'setCodexHelper').mockResolvedValue({ on: true })
    await draw()
    const sw = within(section()).getByRole('switch', { name: 'Codex as a helper: off' })
    expect(sw.getAttribute('aria-checked')).toBe('false')
    expect(row()!.querySelector('[data-codex-helper-hint]')!.textContent).toBe('Claude can ask Codex (your ChatGPT) for help in this project. Takes effect in a new session.')
    h.answer = withHelper({ on: true, codex: 'ready' }, [srv('notes', 'connected'), srv('codex', 'connected')])
    await act(async () => { fireEvent.click(sw) })
    await act(async () => { await new Promise((ok) => setTimeout(ok, 0)) })
    expect(set).toHaveBeenCalledWith('s1', true, { machine: undefined })
    expect(h.asks.map((a) => !!a.opts?.refresh)).toEqual([false, true])
    expect(within(section()).getByRole('switch').getAttribute('aria-checked')).toBe('true')
    expect(row()!.dataset.codexHelper).toBe('on')
  })

  it('says why a change failed and keeps the switch where it was', async () => {
    h.answer = withHelper({ on: true, codex: 'ready' })
    const { api } = await import('@/lib/api')
    vi.spyOn(api, 'setCodexHelper').mockRejectedValue(new ApiError(502, '502', { error: 'claude mcp remove: boom' }))
    await draw()
    await act(async () => { fireEvent.click(within(section()).getByRole('switch')) })
    await act(async () => { await new Promise((ok) => setTimeout(ok, 0)) })
    expect(row()!.querySelector('[data-codex-helper-error]')!.textContent).toBe('claude mcp remove: boom')
    expect(within(section()).getByRole('switch').getAttribute('aria-checked')).toBe('true')
  })

  it('offers Install with the checklist command typed into a new shell tab', async () => {
    h.answer = withHelper({ on: false, codex: 'not_installed', install: 'npm install -g @openai/codex' })
    const setup = vi.fn()
    await draw(setup)
    expect(within(section()).queryByRole('switch')).toBeNull()
    fireEvent.click(within(section()).getByRole('button', { name: 'Install' }))
    expect(setup).toHaveBeenCalledWith('npm install -g @openai/codex', '/work/app')
    expect(row()!.querySelector('[data-codex-helper-hint]')!.textContent).toBe('Press Enter in the new tab, then ↻ here.')
  })

  it('offers Sign in, and names the command where there is no tab strip', async () => {
    h.answer = withHelper({ on: false, codex: 'signed_out', sign_in: 'codex login' })
    await draw(null)
    fireEvent.click(within(section()).getByRole('button', { name: 'Sign in' }))
    expect(row()!.querySelector('[data-codex-helper-hint]')!.textContent).toBe('Run codex login in a terminal on this computer, then ↻ here.')
  })

  describe('for a session on another computer', () => {
    const id = 'abcdefghijklmnop0123'
    beforeEach(() => {
      window.history.replaceState(null, '', `/?machine=${id}`)
      r.runStep.mockReset()
      r.fetchRuns.mockReset()
    })
    afterEach(() => { window.history.replaceState(null, '', '/'); vi.useRealTimers() })

    it('signs Codex in there by its checklist step, with the one-time code shown here', async () => {
      h.answer = withHelper({ on: false, codex: 'signed_out', sign_in: 'codex login' })
      const run = { key: 'agent:codex', step: 'agent', agent: 'codex', shell: 'sh1', state: 'running' as const, code: 'ABCD-12345', url: 'https://auth.openai.com/codex/device', started_at: 1 }
      r.runStep.mockResolvedValue(run)
      r.fetchRuns.mockResolvedValue([{ ...run, state: 'finished', code: undefined }])
      vi.useFakeTimers({ shouldAdvanceTime: true })
      await draw(vi.fn())
      await act(async () => { fireEvent.click(within(section()).getByRole('button', { name: 'Sign in' })) })
      expect(r.runStep).toHaveBeenCalledWith(id, 'agent', 'codex')
      expect(row()!.querySelector('[data-device-code-value]')!.textContent).toBe('ABCD-12345')
      // Finished there: the section reads itself again.
      const asked = h.asks.length
      await act(async () => { await vi.advanceTimersByTimeAsync(2600) })
      expect(r.fetchRuns).toHaveBeenCalledWith(id)
      expect(h.asks.length).toBeGreaterThan(asked)
      expect(h.asks.at(-1)!.opts).toEqual({ refresh: true, machine: id })
    })

    it('opens that computer’s page when its checklist would run nothing', async () => {
      h.answer = withHelper({ on: false, codex: 'not_installed', install: 'npm install -g @openai/codex' })
      r.runStep.mockRejectedValue(new ApiError(409, '409', { error: 'nothing to run for agent' }))
      const setup = vi.fn()
      await draw(setup)
      await act(async () => { fireEvent.click(within(section()).getByRole('button', { name: 'Install' })) })
      expect(setup).not.toHaveBeenCalled()
      expect(window.location.hash).toBe(`#/m/${id}`)
    })
  })
})
