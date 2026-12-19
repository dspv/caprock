/**
 * Closed tabs (#/closed): the page the sidebar's *Show all closed tabs*
 * opens (owner, 2026-12-16: it opened the Lifetime cost page instead).
 */
import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ClosedScreen } from './Closed'
import { PipelineHostContext } from '@/lib/pipelineHost'
import { recordClosed, RECENTLY_CLOSED_KEY, type ClosedTab } from '@/lib/recentlyClosed'

const MIN = 60_000
const tab = (id: string, title: string, minsAgo: number, extra: Partial<ClosedTab> = {}): ClosedTab =>
  ({ sessionId: id, title, projectId: 'p', project: 'caprock', cwd: '/w/caprock', closedAt: Date.now() - minsAgo * MIN, at: 0, ...extra })

// At noon, so "30 minutes ago" is today whatever the clock says: run just
// after midnight, the row rightly carried yesterday's date and the test failed.
beforeEach(() => {
  localStorage.clear()
  vi.useFakeTimers({ toFake: ['Date'], now: new Date(2026, 11, 16, 12, 0) })
})
afterEach(() => { vi.useRealTimers() })

describe('Closed tabs', () => {
  it('lists every kept closed tab, newest first, by name, and reopens one in the app', () => {
    localStorage.setItem(RECENTLY_CLOSED_KEY, JSON.stringify([
      tab('old', 'Docs pass', 90),
      tab('new', 'Fix the login', 2),
      tab('nameless', 'new session', 30),
      // Written by the old any-session path: no tab closed, nobody here ended it.
      { sessionId: 'cron', title: 'new session', projectId: 'p', closedAt: Date.now() - MIN },
    ]))
    const onReopenClosed = vi.fn()
    render(<PipelineHostContext.Provider value={{ onReopenClosed }}><ClosedScreen /></PipelineHostContext.Provider>)
    expect(screen.getByRole('heading', { name: /Closed tabs/ })).toBeTruthy()
    const rows = [...document.querySelectorAll('[data-closed-page-row]')]
    expect(rows.map((r) => r.getAttribute('data-closed-page-row'))).toEqual(['new', 'nameless', 'old'])
    expect(rows[0]!.textContent).toContain('Fix the login')
    expect(rows[0]!.textContent).toContain('caprock')
    expect(rows[1]!.querySelector('[data-closed-page-title]')!.textContent).toMatch(/^caprock · \d{2}:\d{2}$/)
    fireEvent.click(rows[2]!)
    expect(onReopenClosed).toHaveBeenCalledWith(expect.objectContaining({ sessionId: 'old', title: 'Docs pass' }))
  })

  it('follows the list as tabs close, and links to the session page in a browser', () => {
    render(<ClosedScreen />)
    expect(screen.getByText('No closed tabs yet.')).toBeTruthy()
    act(() => { recordClosed([tab('s1', 'Write the notes', 0)]) })
    const row = document.querySelector('[data-closed-page-row="s1"]')!
    expect(row.tagName).toBe('A')
    expect(row.getAttribute('href')).toBe('#/session/s1')
  })
})
