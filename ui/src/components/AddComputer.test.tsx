import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { AddComputerPanel, ShowCode, codeLine } from './AddComputer'
import { JOIN_POLL_MS } from './JoinKey'
import { ApiError } from '@/lib/api'
import { codeApi, codeError, codeGroups, joinApi, tidyCode, type Machine } from '@/lib/machines'

const pc: Machine = { id: 'f7kc4QaG4HRPYEjg19Pr-au-FeTljmKHkikFrAmRTzM', name: 'Home PC', relay: 'wss://relay.caprock.dev', added_at: 1, status: 'online', kind: 'machine', role: 'controller', streams: 0 }
const waiting = { state: 'waiting' as const, code: 'K7Q-4MZ-81X', expires_at: Date.now() + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online' }

describe('Add a computer by code (ADR-108, 2026-12-15)', () => {
  afterEach(() => {
    cleanup()
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('tidies a typed code and groups a shown one', () => {
    expect(tidyCode('k7q4mz81x')).toBe('K7Q-4MZ-81X')
    expect(tidyCode('K7Q 4MZ')).toBe('K7Q-4MZ')
    expect(tidyCode('k7q-4mz-81x-extra')).toBe('K7Q-4MZ-81X')
    expect(codeGroups('K7Q-4MZ-81X')).toEqual(['K7Q', '4MZ', '81X'])
  })

  it('the new computer shows the code in big type, where to type it, and the waiting line', async () => {
    vi.spyOn(codeApi, 'state').mockResolvedValue({ state: 'none' })
    const show = vi.spyOn(codeApi, 'show').mockResolvedValue(waiting)
    render(<ShowCode />)
    await vi.waitFor(() => expect(document.querySelector('[data-join-code]')).toBeTruthy())
    expect(show).toHaveBeenCalledTimes(1)
    const big = document.querySelector('[data-join-code]')!
    expect(big.getAttribute('data-join-code')).toBe('K7Q-4MZ-81X')
    expect(big.textContent).toContain('K7Q·4MZ·81X')
    expect(document.body.textContent).toContain('Type this code on your other computer: Computers → + Add a computer.')
    expect(document.querySelector('[data-code-line]')!.textContent).toBe('Waiting for your other computer…')
    expect(document.querySelector('[data-code-left]')!.textContent).toContain('15 more min')
    // The fallback for an older Caprock, folded.
    const older = document.querySelector('[data-code-older]') as HTMLDetailsElement
    expect(older.open).toBe(false)
    expect(within(older).getByLabelText(/Join with a key/)).toBeTruthy()
  })

  it('keeps a code already shown, counts wrong tries, and shows a new one when it expires', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const state = vi.spyOn(codeApi, 'state').mockResolvedValue(waiting)
    const show = vi.spyOn(codeApi, 'show').mockResolvedValue({ ...waiting, code: 'ABC-DEF-GH1' })
    render(<ShowCode />)
    await vi.waitFor(() => expect(document.querySelector('[data-join-code="K7Q-4MZ-81X"]')).toBeTruthy())
    expect(show).not.toHaveBeenCalled()
    state.mockResolvedValue({ ...waiting, wrong: 1 })
    await act(async () => { await vi.advanceTimersByTimeAsync(JOIN_POLL_MS + 10) })
    await vi.waitFor(() => expect(document.querySelector('[data-code-wrong]')!.textContent).toBe('1 wrong try of 3'))
    state.mockResolvedValue({ state: 'expired' })
    await act(async () => { await vi.advanceTimersByTimeAsync(JOIN_POLL_MS + 10) })
    await vi.waitFor(() => expect(document.querySelector('[data-join-code="ABC-DEF-GH1"]')).toBeTruthy())
    expect(show).toHaveBeenCalledTimes(1)
  })

  it('a burned code waits for a click; a joined one says by whom and lists what is set up here', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const state = vi.spyOn(codeApi, 'state').mockResolvedValue({ state: 'failed', error: 'the code was typed wrong too many times: show a new one' })
    const show = vi.spyOn(codeApi, 'show').mockResolvedValue(waiting)
    render(<ShowCode />)
    // The first read is not a waiting code: a fresh one is shown on open.
    await vi.waitFor(() => expect(show).toHaveBeenCalledTimes(1))
    state.mockResolvedValue({ state: 'failed', error: 'the code was typed wrong too many times: show a new one' })
    await act(async () => { await vi.advanceTimersByTimeAsync(JOIN_POLL_MS + 10) })
    expect((await screen.findByRole('alert')).textContent).toBe('The code was typed wrong too many times: show a new one.')
    expect(show).toHaveBeenCalledTimes(1)

    show.mockResolvedValue({ state: 'joined', from: 'MacBook', joined: { controller_name: 'MacBook' } })
    vi.spyOn(codeApi, 'progress').mockResolvedValue({ steps: [{ id: 'tool:git', kind: 'tool', label: 'Git', state: 'ok' }, { id: 'tool:node', kind: 'tool', label: 'Node.js', state: 'running' }] })
    fireEvent.click(screen.getByRole('button', { name: 'Show a new code' }))
    const done = await screen.findByRole('status')
    expect(done.textContent).toBe('✓ Linked to MacBook.')
    await vi.waitFor(() => expect(document.querySelector('[data-join-step="tool:node"]')!.getAttribute('data-state')).toBe('running'))
    expect(document.querySelector('[data-join-here]')!.textContent).toContain('MacBook is setting this computer up')
    expect(document.body.textContent).toContain('sign in to Claude here')
  })

  it('words each state of a shown code', () => {
    expect(codeLine({ state: 'waiting', relay: 'wss://relay.example.org', relay_status: 'connecting' })).toBe('Connecting to relay.example.org…')
    expect(codeLine({ state: 'joining', from: 'MacBook' })).toBe('MacBook has the code. Linking…')
    expect(codeLine({ state: 'expired' })).toContain('new one')
  })

  it('the computer the user works on types the code, with the plan folded and ticked as before', async () => {
    const add = vi.spyOn(codeApi, 'add').mockResolvedValue({ state: 'waiting', name: 'Home PC', setup: true })
    render(<AddComputerPanel />)
    expect(screen.getByRole('heading', { name: 'Add a computer' })).toBeTruthy()
    const field = screen.getByLabelText('Type the code the new computer shows.')
    const go = screen.getByRole('button', { name: 'Add' })
    fireEvent.change(field, { target: { value: 'k7q4mz' } })
    expect((field as HTMLInputElement).value).toBe('K7Q-4MZ')
    expect((go as HTMLButtonElement).disabled).toBe(true)
    fireEvent.change(field, { target: { value: 'k7q 4mz 81x' } })
    expect((go as HTMLButtonElement).disabled).toBe(false)

    const plan = document.querySelector('[data-add-plan]') as HTMLDetailsElement
    expect(plan.open).toBe(false)
    expect(plan.querySelector('summary')!.textContent).toBe('Set it up like this computer')
    // Every tool and the sign-ins on; the bypass warning never by itself.
    for (const name of ['Git', 'Node.js', 'GitHub CLI', 'Python']) expect((within(plan).getByRole('checkbox', { name }) as HTMLInputElement).checked).toBe(true)
    expect((within(plan).getByRole('checkbox', { name: /Sign in to GitHub and Git as me/ }) as HTMLInputElement).checked).toBe(true)
    expect((within(plan).getByRole('checkbox', { name: /I accept Claude Code/ }) as HTMLInputElement).checked).toBe(false)
    fireEvent.click(within(plan).getByRole('checkbox', { name: 'Python' }))

    fireEvent.click(go)
    await vi.waitFor(() => expect(add).toHaveBeenCalledWith('K7Q-4MZ-81X', { tools: ['git', 'node', 'gh'], sign_ins: true }))
    await vi.waitFor(() => expect(document.querySelector('[data-add-computer-progress="waiting"]')).toBeTruthy())
    expect(document.body.textContent).toContain('The code matched: Home PC has a key from this computer.')
    expect(document.body.textContent).toContain('Linking with Home PC…')
  })

  it('follows the key to the joined computer: linked, then its page for Claude', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.spyOn(codeApi, 'add').mockResolvedValue({ state: 'waiting', name: 'Home PC' })
    const state = vi.spyOn(joinApi, 'state').mockResolvedValue({ state: 'joined', machine: pc })
    render(<AddComputerPanel />)
    fireEvent.change(screen.getByLabelText('Type the code the new computer shows.'), { target: { value: 'K7Q4MZ81X' } })
    fireEvent.keyDown(screen.getByLabelText('Type the code the new computer shows.'), { key: 'Enter' })
    await vi.waitFor(() => expect(document.querySelector('[data-add-computer-progress]')).toBeTruthy())
    await act(async () => { await vi.advanceTimersByTimeAsync(JOIN_POLL_MS + 10) })
    expect(state).toHaveBeenCalled()
    await vi.waitFor(() => expect(document.querySelector('[data-add-computer-progress="joined"]')).toBeTruthy())
    expect(document.body.textContent).toContain('Linked with Home PC.')
    const open = document.querySelector('[data-add-open]') as HTMLAnchorElement
    expect(open.textContent).toBe('Open Home PC')
    expect(open.getAttribute('href')).toContain(`#/m/${pc.id}`)
    expect(document.body.textContent).toContain('Sign in to Claude there')
  })

  it('says what a refused code means, and points an older Caprock at the key', async () => {
    vi.spyOn(codeApi, 'add').mockRejectedValue(new ApiError(403, '403', { error: 'that code did not match' }))
    render(<AddComputerPanel />)
    fireEvent.change(screen.getByLabelText('Type the code the new computer shows.'), { target: { value: 'K7Q4MZ81X' } })
    fireEvent.click(screen.getByRole('button', { name: 'Add' }))
    expect((await screen.findByRole('alert')).textContent).toContain('did not match')
    expect(codeError(new ApiError(404, '404', { error: 'no computer is showing that code now' }))).toContain('use a key instead')
    // This Caprock's own daemon from before codes: the route is not there.
    expect(codeError(new ApiError(405, '405', {}))).toContain('use a key instead')
    expect(codeError(new ApiError(404, '404', { error: '404 page not found' }))).toContain('use a key instead')
    expect(codeError(new ApiError(410, '410', { error: 'the code was typed wrong too many times: show a new one' }))).toBe('The code was typed wrong too many times: show a new one.')
    expect(codeError(new ApiError(400, '400', { error: 'that code has a typo: check it against the new computer\'s screen' }))).toContain('typo')
    const fold = document.querySelector('[data-use-key]') as HTMLDetailsElement
    expect(fold.querySelector('summary')!.textContent).toBe('Or use a key instead')
  })
})
