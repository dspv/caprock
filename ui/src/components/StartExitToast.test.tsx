/** A start that ended at once, said with its last line and what it means (#1086). */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { announceStartExit } from '@/lib/startwatch'
import { codexSignInGone, earlyExitHint } from '@/lib/earlyexit'
import { StartExitToast, lastLine } from './StartExitToast'

const ID = 'f7kc4QaG4HRPYEjg19Pr-au-FeTljmKHkikFrAmRTzM'
// Codex 0.175.0 on a linked station, 2026-12-23, as its screen wrapped it.
const CODEX_GONE = 'Your access token could not be refreshed because your refresh token was\nalready used. Please log out and sign in again. (code -32603)\n'
const WARNING = 'WARNING: Claude Code running in Bypass Permissions mode\n\n❯ 1. No, exit\n  2. Yes, I accept\n'

describe('StartExitToast', () => {
  afterEach(cleanup)

  it('says which agent on which computer ended at once, its last line, what it means, and opens the session', () => {
    render(<StartExitToast />)
    expect(screen.queryByRole('alert')).toBeNull()
    act(() => announceStartExit({ machine: ID, name: 'Windows PC', sessionId: 's1', report: { session_id: 's1', agent: 'claude', code: 0, early: true, ran_ms: 8200, tail: WARNING, at: 1 } }))
    const toast = screen.getByRole('alert')
    expect(toast.textContent).toMatch(/Claude Code on Windows PC exited at once \(code 0\)/)
    expect(toast.textContent).toMatch(/It ended 8 s after it started/)
    expect(toast.querySelector('[data-start-exit-line]')?.textContent).toBe('2. Yes, I accept')
    expect(toast.querySelector('[data-start-exit-hint]')?.textContent).toMatch(/one-time warning for skipping permissions/)
    expect(screen.getByRole('link', { name: 'Open the session' }).getAttribute('href')).toBe(`#/m/${ID}/session/s1`)
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('reads the bypass warning wherever the screen wrapped it', () => {
    expect(earlyExitHint('WARNING: Claude Code running in Bypass\nPermissions mode')).toMatch(/Accept and start/)
    expect(lastLine('a\n\n  b  \n\n')).toBe('b')
    expect(lastLine('')).toBe('')
  })

  it('offers to sign Codex in again there when OpenAI refused its sign-in', async () => {
    const calls: { url: string; body: string }[] = []
    vi.stubGlobal('fetch', vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, body: String(init?.body ?? '') })
      return new Response(JSON.stringify({ key: 'agent:codex', state: 'running' }), { status: 200, headers: { 'Content-Type': 'application/json' } })
    }))
    try {
      location.hash = ''
      render(<StartExitToast />)
      act(() => announceStartExit({ machine: ID, name: 'agent015', sessionId: 's2', report: { session_id: 's2', agent: 'codex', code: 1, early: true, ran_ms: 5000, tail: CODEX_GONE, at: 1 } }))
      expect(screen.getByRole('alert').querySelector('[data-start-exit-hint]')?.textContent).toMatch(/Sign in to Codex again/)
      fireEvent.click(screen.getByRole('button', { name: 'Sign in to Codex again on agent015' }))
      await waitFor(() => expect(location.hash).toBe(`#/m/${ID}`))
      const run = calls.find((c) => c.url.includes('/v1/setup/run'))
      expect(run?.url).toContain(`/v1/m/${ID}/`)
      expect(JSON.parse(run!.body)).toEqual({ step: 'agent', agent: 'codex', again: true })
      expect(screen.queryByRole('alert')).toBeNull()
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('offers no sign-in for another agent, or on this computer', () => {
    expect(codexSignInGone(CODEX_GONE)).toBe(true)
    expect(codexSignInGone('error: no such model')).toBe(false)
    render(<StartExitToast />)
    act(() => announceStartExit({ machine: '', name: '', sessionId: 's3', report: { session_id: 's3', agent: 'codex', code: 1, early: true, ran_ms: 5000, tail: CODEX_GONE, at: 1 } }))
    expect(screen.queryByRole('button', { name: /Sign in to Codex again/ })).toBeNull()
    act(() => announceStartExit({ machine: ID, name: 'agent015', sessionId: 's4', report: { session_id: 's4', agent: 'claude', code: 1, early: true, ran_ms: 5000, tail: CODEX_GONE, at: 1 } }))
    expect(screen.queryByRole('button', { name: /Sign in to Codex again/ })).toBeNull()
  })
})
