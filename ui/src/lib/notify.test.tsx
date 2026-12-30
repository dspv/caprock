import { renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { NotifyFrame } from './live'
import { live } from './live'
import { CLICK_WINDOW_MS, Notifier, clicksReported, machineSessionHash, promptRoute, useOsNotifications, type Viewing } from './notify'
import { OPEN_SESSION_EVENT } from './shell'

const approval = (over: Partial<NotifyFrame> = {}): NotifyFrame => ({
  id: 'approval-s1-1',
  kind: 'approval',
  session_id: 's1',
  project: 'caprock',
  title: 'Needs approval · caprock',
  body: 'Tidy the cache · main\nBash: go test ./...',
  prompt_id: 'p1',
  actions: ['allow', 'deny'],
  ...over,
})

function setup(viewing: Viewing, waiting = true) {
  let t = 1_000
  const v = { ...viewing }
  const invoke = vi.fn(async () => undefined)
  const open = vi.fn()
  const stillWaiting = vi.fn(async () => waiting)
  const n = new Notifier({ invoke, open, stillWaiting, viewing: () => v, now: () => t, later: (fn) => fn() })
  return { n, v, invoke, open, stillWaiting, advance: (ms: number) => { t += ms } }
}

describe('Notifier', () => {
  it('shows what the daemon wrote, once per id', async () => {
    const { n, invoke } = setup({ focused: false })
    expect(await n.receive(approval())).toBe(true)
    expect(await n.receive(approval())).toBe(false) // a replay after a reconnect
    expect(invoke).toHaveBeenCalledTimes(1)
    expect(invoke).toHaveBeenCalledWith('notify', {
      title: 'Needs approval · caprock', body: 'Tidy the cache · main\nBash: go test ./...',
      id: 'approval-s1-1', sessionId: 's1', promptId: 'p1', actions: ['allow', 'deny'],
    })
  })

  it('withdraws a session\'s approval notifications when its prompt goes away, once', async () => {
    const { n, invoke } = setup({ focused: false })
    await n.receive(approval())
    await n.receive(approval({ id: 'approval-s1-2', prompt_id: 'p2' }))
    await n.receive(approval({ id: 'f', kind: 'finished', prompt_id: undefined, actions: undefined }))
    await n.receive(approval({ id: 'approval-s2-1', session_id: 's2' }))
    n.answered('s1')
    expect(invoke).toHaveBeenCalledWith('withdraw_notifications', { ids: ['approval-s1-1', 'approval-s1-2'] })
    n.answered('s1')
    n.answered('s3')
    expect(invoke.mock.calls.filter((c) => (c as unknown[])[0] === 'withdraw_notifications')).toHaveLength(1)
  })

  it('shows a reminder in place of the first notification, and withdraws it when answered', async () => {
    const { n, invoke } = setup({ focused: false })
    await n.receive(approval())
    expect(await n.receive(approval({ id: 'approval-s1-1-reminder', reminder: true }))).toBe(true)
    expect(invoke.mock.calls.map((c) => (c as unknown[])[0])).toEqual(['notify', 'withdraw_notifications', 'notify'])
    expect(invoke).toHaveBeenCalledWith('withdraw_notifications', { ids: ['approval-s1-1'] })
    n.answered('s1')
    expect(invoke).toHaveBeenLastCalledWith('withdraw_notifications', { ids: ['approval-s1-1-reminder'] })
  })

  it('does not remind of a prompt that is no longer waiting', async () => {
    const { n, invoke } = setup({ focused: false }, false)
    expect(await n.receive(approval({ reminder: true }))).toBe(false)
    expect(invoke).not.toHaveBeenCalled()
  })

  it('passes a module notification’s route to the shell, and its click opens the module', async () => {
    const { n, invoke, open } = setup({ focused: false })
    const mod = approval({ id: 'module-ops-1', kind: 'module', session_id: '', prompt_id: undefined, actions: undefined, title: 'Ops desk · Review ready', body: '3 items', route: '#/x/ops' })
    expect(await n.receive(mod)).toBe(true)
    expect(invoke).toHaveBeenCalledWith('notify', expect.objectContaining({ id: 'module-ops-1', route: '#/x/ops', sessionId: '' }))
    n.focused()
    expect(open).toHaveBeenCalledWith(mod)
  })

  it('names another computer’s notification, gives it buttons that answer there, and opens it there', async () => {
    const { n, invoke, open } = setup({ focused: false })
    const far = approval({ id: 'approval-s9-1', session_id: 's9', machine: 'mini-id', machine_name: 'Mac mini' })
    expect(await n.receive(far)).toBe(true)
    expect(invoke).toHaveBeenCalledWith('notify', {
      title: 'Needs approval · caprock · on Mac mini', body: far.body, id: 'm-approval-s9-1',
      sessionId: 's9', promptId: 'p1', actions: ['allow', 'deny'], machine: 'mini-id',
    })
    expect(promptRoute(far)).toBe('#/m/mini-id/session/s9')
    n.focused()
    expect(open).toHaveBeenCalledWith(far)
    const withdrawn = () => invoke.mock.calls.filter((c) => (c as unknown[])[0] === 'withdraw_notifications')
    // A prompt of the same id ending on this machine is not that one.
    n.answered('s9')
    expect(withdrawn()).toHaveLength(0)
    // Its prompt ended there: withdrawn by its own id.
    n.answered('s9', 'mini-id')
    expect(withdrawn()).toEqual([['withdraw_notifications', { ids: ['m-approval-s9-1'] }]])
  })

  it('opens a session on another computer only by a plain machine route', () => {
    expect(machineSessionHash('#/m/Ab_c-1234567890123/session/s-9.x')).toBe('#/m/Ab_c-1234567890123/session/s-9.x')
    for (const bad of ['#/m//session/s', '#/m/short/session/s', '#/m/Ab_c-1234567890123/session/..', '#/m/Ab_c-1234567890123/session/s?x=1', '#/m/..%2f/session/s', 'javascript:x', '#/settings', 7]) {
      expect(machineSessionHash(bad)).toBeNull()
    }
  })

  it('never hands the shell a route that is not a module’s', async () => {
    const { n, invoke, open } = setup({ focused: false })
    await n.receive(approval({ id: 'x', kind: 'module', session_id: '', prompt_id: undefined, actions: undefined, route: '#/settings' }))
    expect(invoke).toHaveBeenCalledWith('notify', expect.objectContaining({ route: undefined }))
    n.focused()
    expect(open).not.toHaveBeenCalled()
  })

  it('is quiet for the session in front of a focused window, and only then', async () => {
    expect(await setup({ focused: true, sessionId: 's1' }).n.receive(approval())).toBe(false)
    expect(await setup({ focused: false, sessionId: 's1' }).n.receive(approval())).toBe(true)
    expect(await setup({ focused: true, sessionId: 's2' }).n.receive(approval())).toBe(true)
  })

  it('does not show an approval whose prompt is no longer waiting', async () => {
    const { n, invoke, stillWaiting } = setup({ focused: false }, false)
    expect(await n.receive(approval())).toBe(false)
    expect(stillWaiting).toHaveBeenCalled()
    expect(invoke).not.toHaveBeenCalled()
    // Without a prompt (another agent, a finished run) there is nothing to check.
    expect(await n.receive(approval({ id: 'f', kind: 'finished', prompt_id: undefined, actions: undefined }))).toBe(true)
  })

  it('opens the session when the app comes forward soon after, as a click does', async () => {
    const { n, open } = setup({ focused: false })
    await n.receive(approval())
    n.focused()
    expect(open).toHaveBeenCalledWith(expect.objectContaining({ session_id: 's1' }))
    n.focused()
    expect(open).toHaveBeenCalledTimes(1)
  })

  it('never takes the window coming forward for a click where the shell reports clicks', async () => {
    // A Cmd-Tab back to the app opened the session that had just finished,
    // over the tab being read (owner, 2026-12-07).
    const open = vi.fn()
    const n = new Notifier({
      invoke: vi.fn(async () => undefined), open, stillWaiting: async () => true,
      viewing: () => ({ focused: false }), later: (fn) => fn(), clicksReported: true,
    })
    expect(await n.receive(approval({ id: 'f', kind: 'finished', prompt_id: undefined, actions: undefined }))).toBe(true)
    n.focused()
    expect(open).not.toHaveBeenCalled()
  })

  it('reports clicks everywhere but Windows', () => {
    expect(clicksReported('Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15')).toBe(true)
    expect(clicksReported('Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36')).toBe(true)
    expect(clicksReported('Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Edg/120.0')).toBe(false)
  })

  it('does not open anything later, after an answer elsewhere, or when the window was in front', async () => {
    const late = setup({ focused: false })
    await late.n.receive(approval())
    late.advance(CLICK_WINDOW_MS + 1)
    late.n.focused()
    expect(late.open).not.toHaveBeenCalled()

    const answered = setup({ focused: false })
    await answered.n.receive(approval())
    answered.n.answered('s1')
    answered.n.focused()
    expect(answered.open).not.toHaveBeenCalled()

    const inFront = setup({ focused: true, sessionId: 's2' })
    await inFront.n.receive(approval())
    inFront.n.focused()
    expect(inFront.open).not.toHaveBeenCalled()
  })

  it('opens nothing when the menu bar, tray or hotkey brought the window up', async () => {
    // The shell says so before the window comes up, or a moment after the
    // focus; either way the notification is dropped.
    const before = setup({ focused: false })
    await before.n.receive(approval())
    before.n.shown()
    before.n.focused()
    expect(before.open).not.toHaveBeenCalled()

    let deferred: () => void = () => {}
    const open = vi.fn()
    const after = new Notifier({
      invoke: vi.fn(async () => undefined), open, stillWaiting: async () => true,
      viewing: () => ({ focused: false }), later: (fn) => { deferred = fn },
    })
    await after.receive(approval())
    after.focused()
    after.shown()
    deferred()
    expect(open).not.toHaveBeenCalled()
  })

  it('opens the session with its prompt card in view', () => {
    expect(promptRoute(approval())).toBe('#/session/s1?tab=terminal')
  })
})

describe('useOsNotifications', () => {
  afterEach(() => {
    delete (window as unknown as { __TAURI_INTERNALS__?: unknown }).__TAURI_INTERNALS__
  })

  const frame = (id: string) => ({ type: 'notify' as const, data: approval({ id, kind: 'finished', prompt_id: undefined }) })

  it('does nothing in a browser tab', async () => {
    const { unmount } = renderHook(() => useOsNotifications(undefined))
    expect(() => live.handle(frame('browser-1'))).not.toThrow()
    unmount()
  })

  it('asks the shell to show a notify frame in the app', async () => {
    const invoke = vi.fn(async () => undefined)
    ;(window as unknown as { __TAURI_INTERNALS__: unknown }).__TAURI_INTERNALS__ = { invoke }
    const { unmount } = renderHook(() => useOsNotifications('s9'))
    live.handle(frame('app-1'))
    await vi.waitFor(() => expect(invoke).toHaveBeenCalledWith('notify', expect.objectContaining({ title: 'Needs approval · caprock' })))
    unmount()
  })

  it('opens the session in its tab when the window coming forward is the click (Windows)', async () => {
    const invoke = vi.fn(async () => undefined)
    ;(window as unknown as { __TAURI_INTERNALS__: unknown }).__TAURI_INTERNALS__ = { invoke }
    vi.spyOn(navigator, 'userAgent', 'get').mockReturnValue('Mozilla/5.0 (Windows NT 10.0; Win64; x64)')
    vi.spyOn(document, 'hasFocus').mockReturnValue(false)
    const opened = vi.fn()
    const on = (e: Event) => opened((e as CustomEvent<unknown>).detail)
    window.addEventListener(OPEN_SESSION_EVENT, on)
    const { unmount } = renderHook(() => useOsNotifications('s9'))
    live.handle(frame('win-1'))
    await vi.waitFor(() => expect(invoke).toHaveBeenCalledWith('notify', expect.anything()))
    window.dispatchEvent(new Event('focus'))
    await vi.waitFor(() => expect(opened).toHaveBeenCalledWith('s1'))
    window.removeEventListener(OPEN_SESSION_EVENT, on)
    unmount()
    vi.restoreAllMocks()
  })
})
