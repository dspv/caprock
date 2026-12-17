import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { ConnectComputer, RENAME_HINT_KEY, ROLE_KEY, STILL_WAITING_MS, codeLine, readRole } from './ConnectComputer'
import { JOIN_POLL_MS } from './JoinKey'
import { ApiError } from '@/lib/api'
import { codeApi, codeError, codeGroups, joinApi, machinesApi, tidyCode, type Machine } from '@/lib/machines'

const pc: Machine = { id: 'f7kc4QaG4HRPYEjg19Pr-au-FeTljmKHkikFrAmRTzM', name: 'Home PC', relay: 'wss://relay.caprock.dev', added_at: 1, status: 'online', kind: 'machine', role: 'controller', streams: 0 }
const waiting = { state: 'waiting' as const, code: 'K7Q-4MZ-81X', expires_at: Date.now() + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online' }
/** The other computer's code field, unfolded from its quiet link first. */
const field = () => {
  const open = screen.queryByRole('button', { name: 'The other computer is showing a code?' })
  if (open) fireEvent.click(open)
  return screen.getByLabelText('Type the other computer\'s code') as HTMLInputElement
}

describe('Connect a computer (ADR-108, amended 2026-12-16)', () => {
  beforeEach(() => { localStorage.removeItem(ROLE_KEY) })
  afterEach(() => {
    cleanup()
    vi.useRealTimers()
    vi.restoreAllMocks()
    localStorage.removeItem(ROLE_KEY)
  })

  it('tidies a typed code and groups a shown one', () => {
    expect(tidyCode('k7q4mz81x')).toBe('K7Q-4MZ-81X')
    expect(tidyCode('K7Q 4MZ')).toBe('K7Q-4MZ')
    expect(tidyCode('k7q-4mz-81x-extra')).toBe('K7Q-4MZ-81X')
    expect(codeGroups('K7Q-4MZ-81X')).toEqual(['K7Q', '4MZ', '81X'])
  })

  it('one screen: this computer\'s code in big type, shown on open with the plan, and a field for the other\'s', async () => {
    vi.spyOn(codeApi, 'state').mockResolvedValue({ state: 'none' })
    const show = vi.spyOn(codeApi, 'show').mockResolvedValue(waiting)
    render(<ConnectComputer />)
    await vi.waitFor(() => expect(document.querySelector('[data-join-code]')).toBeTruthy())
    // No click: the code is shown as the screen opens, with what this
    // computer's key carries if it hosts (every tool and the sign-ins).
    expect(show).toHaveBeenCalledWith(false, { tools: ['git', 'node', 'gh', 'python'], sign_ins: true })
    const big = document.querySelector('[data-join-code]')!
    expect(big.getAttribute('data-join-code')).toBe('K7Q-4MZ-81X')
    expect(big.textContent).toContain('K7Q·4MZ·81X')
    expect(document.querySelector('[data-connect-mine]')!.textContent).toContain('This computer\'s code')
    expect(document.querySelector('[data-code-line]')!.textContent).toBe('Waiting for the code to be typed on the other computer…')
    expect(document.querySelector('[data-code-left]')!.textContent).toContain('15 min')
    // Everything technical is folded.
    const adv = document.querySelector('[data-connect-advanced]') as HTMLDetailsElement
    expect(adv.open).toBe(false)
    expect(adv.querySelector('summary')!.textContent).toBe('Advanced')
    expect(within(adv).getByRole('button', { name: 'Add with a key' })).toBeTruthy()
    expect(within(adv).getByLabelText(/Join with a key/)).toBeTruthy()
    expect(within(adv).getByRole('checkbox', { name: 'Python' })).toBeTruthy()
  })

  it('one code, typed once: says where to type this one, and folds the field for the other\'s until asked', async () => {
    vi.spyOn(codeApi, 'state').mockResolvedValue(waiting)
    render(<ConnectComputer />)
    await vi.waitFor(() => expect(document.querySelector('[data-join-code]')).toBeTruthy())
    const how = document.querySelector('[data-code-how]')!
    expect(how.textContent).toBe('Type this code on your other computerThere: Caprock → + beside Computers (or + Connect a computer) in the sidebar.')
    // Never a second code to type: the field is not on the screen until the link is pressed.
    expect(screen.queryByLabelText('Type the other computer\'s code')).toBeNull()
    expect(screen.queryByRole('button', { name: 'Connect' })).toBeNull()
    expect(document.querySelector('[data-connect-theirs]')!.getAttribute('data-connect-theirs')).toBe('folded')
    const text = document.querySelector('[data-connect-computer]')!.textContent!
    expect(text).not.toMatch(/both codes|each other's code|then type/i)
    const link = screen.getByRole('button', { name: 'The other computer is showing a code?' })
    expect(link.getAttribute('aria-expanded')).toBe('false')
    fireEvent.click(link)
    const input = screen.getByLabelText('Type the other computer\'s code')
    expect(document.activeElement).toBe(input)
    expect(screen.getByRole('button', { name: 'Connect' })).toBeTruthy()
    expect(document.querySelector('[data-connect-once]')!.textContent).toBe('Either way, one code typed once is enough.')
    expect(screen.queryByRole('button', { name: 'The other computer is showing a code?' })).toBeNull()
  })

  it('after a minute with nobody typing the code, one faint hint says what to check there', async () => {
    vi.useFakeTimers()
    vi.spyOn(codeApi, 'state').mockResolvedValue(waiting)
    render(<ConnectComputer />)
    await act(async () => { await vi.advanceTimersByTimeAsync(0) })
    expect(document.querySelector('[data-join-code]')).toBeTruthy()
    await act(async () => { await vi.advanceTimersByTimeAsync(STILL_WAITING_MS - 1_000) })
    expect(document.querySelector('[data-code-still-waiting]')).toBeNull()
    await act(async () => { await vi.advanceTimersByTimeAsync(1_000) })
    expect(document.querySelector('[data-code-still-waiting]')!.textContent).toContain('Check that Caprock is open on the other computer')
  })

  describe('connected, the new computer\'s name is quietly editable', () => {
    beforeEach(() => { localStorage.removeItem(RENAME_HINT_KEY) })
    afterEach(() => { localStorage.removeItem(RENAME_HINT_KEY) })
    const connected = async () => {
      vi.spyOn(codeApi, 'state').mockResolvedValue(waiting)
      vi.spyOn(codeApi, 'add').mockResolvedValue({ state: 'joined', name: 'Home PC', direction: 'host', machine: pc })
      vi.spyOn(joinApi, 'state').mockResolvedValue({ state: 'joined', machine: pc })
      render(<ConnectComputer />)
      await vi.waitFor(() => expect(document.querySelector('[data-join-code]')).toBeTruthy())
      fireEvent.change(field(), { target: { value: 'A1B2C3D4E' } })
      fireEvent.keyDown(field(), { key: 'Enter' })
      await vi.waitFor(() => expect(document.querySelector('[data-connect-result]')!.textContent).toBe('✓ Connected to Home PC'))
    }
    const nameButton = () => screen.getByRole('button', { name: 'Home PC' })
    const input = () => screen.getByLabelText('Computer name') as HTMLInputElement

    it('Enter saves through the rename the Computers rows use, and the screen says the new name; the hint shows the first time only', async () => {
      const rename = vi.spyOn(machinesApi, 'rename').mockResolvedValue({ ...pc, name: 'Studio PC' })
      await connected()
      expect(document.querySelector('[data-connect-rename-hint]')!.textContent).toBe('Click the name to rename it.')
      expect(localStorage.getItem(RENAME_HINT_KEY)).toBe('1')
      fireEvent.click(nameButton())
      expect(document.activeElement).toBe(input())
      expect(input().value).toBe('Home PC')
      fireEvent.change(input(), { target: { value: '  Studio PC ' } })
      fireEvent.keyDown(input(), { key: 'Enter' })
      await vi.waitFor(() => expect(rename).toHaveBeenCalledWith(pc.id, 'Studio PC'))
      expect(rename).toHaveBeenCalledTimes(1)
      await vi.waitFor(() => expect(document.querySelector('[data-connect-result]')!.textContent).toBe('✓ Connected to Studio PC'))
      expect(document.querySelector('[data-add-open]')!.textContent).toBe('Open Studio PC')
      cleanup()
      await connected()
      expect(document.querySelector('[data-connect-rename-hint]')).toBeNull()
    })

    it('leaving the field saves too', async () => {
      const rename = vi.spyOn(machinesApi, 'rename').mockResolvedValue({ ...pc, name: 'Den' })
      await connected()
      fireEvent.click(nameButton())
      fireEvent.change(input(), { target: { value: 'Den' } })
      fireEvent.blur(input())
      await vi.waitFor(() => expect(rename).toHaveBeenCalledWith(pc.id, 'Den'))
    })

    it('Esc cancels, and an empty name keeps the old one', async () => {
      const rename = vi.spyOn(machinesApi, 'rename').mockResolvedValue(pc)
      await connected()
      fireEvent.click(nameButton())
      fireEvent.change(input(), { target: { value: 'Nope' } })
      fireEvent.keyDown(input(), { key: 'Escape' })
      expect(screen.queryByLabelText('Computer name')).toBeNull()
      expect(document.querySelector('[data-connect-result]')!.textContent).toBe('✓ Connected to Home PC')
      fireEvent.click(nameButton())
      fireEvent.change(input(), { target: { value: '   ' } })
      fireEvent.keyDown(input(), { key: 'Enter' })
      expect(document.querySelector('[data-connect-result]')!.textContent).toBe('✓ Connected to Home PC')
      expect(rename).not.toHaveBeenCalled()
    })
  })

  it('the welcome\'s answer shows a code that joins; a code shown for the other purpose is replaced', async () => {
    vi.spyOn(codeApi, 'state').mockResolvedValue(waiting)
    const show = vi.spyOn(codeApi, 'show').mockResolvedValue({ ...waiting, join: true })
    render(<ConnectComputer join />)
    await vi.waitFor(() => expect(show).toHaveBeenCalledWith(true, expect.anything()))
  })

  it('keeps a code already shown, counts wrong tries, and shows a new one when it expires', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const state = vi.spyOn(codeApi, 'state').mockResolvedValue(waiting)
    const show = vi.spyOn(codeApi, 'show').mockResolvedValue({ ...waiting, code: 'ABC-DEF-GH1' })
    render(<ConnectComputer />)
    await vi.waitFor(() => expect(document.querySelector('[data-join-code="K7Q-4MZ-81X"]')).toBeTruthy())
    expect(show).not.toHaveBeenCalled()
    state.mockResolvedValue({ ...waiting, wrong: 1 })
    await act(async () => { await vi.advanceTimersByTimeAsync(JOIN_POLL_MS + 10) })
    await vi.waitFor(() => expect(document.querySelector('[data-code-wrong]')!.textContent).toBe('· 1 wrong try of 3'))
    state.mockResolvedValue({ state: 'expired' })
    await act(async () => { await vi.advanceTimersByTimeAsync(JOIN_POLL_MS + 10) })
    await vi.waitFor(() => expect(document.querySelector('[data-join-code="ABC-DEF-GH1"]')).toBeTruthy())
    expect(show).toHaveBeenCalledTimes(1)
  })

  it('a burned code waits for New code; a changed plan goes to the daemon and keeps the code', async () => {
    vi.spyOn(codeApi, 'state').mockResolvedValue({ state: 'none' })
    const show = vi.spyOn(codeApi, 'show').mockResolvedValue({ state: 'failed', error: 'the code was typed wrong too many times: show a new one' })
    const setPlan = vi.spyOn(codeApi, 'setPlan').mockResolvedValue(waiting)
    render(<ConnectComputer />)
    await vi.waitFor(() => expect(document.querySelector('[data-code-line]')!.textContent).toBe('The code was typed wrong too many times: show a new one.'))
    expect(show).toHaveBeenCalledTimes(1)
    show.mockResolvedValue(waiting)
    fireEvent.click(screen.getByRole('button', { name: 'New code' }))
    await vi.waitFor(() => expect(document.querySelector('[data-join-code="K7Q-4MZ-81X"]')).toBeTruthy())
    fireEvent.click(screen.getByRole('checkbox', { name: 'Python' }))
    await vi.waitFor(() => expect(setPlan).toHaveBeenCalledWith({ tools: ['git', 'node', 'gh'], sign_ins: true }))
  })

  it('words each state of a shown code', () => {
    expect(codeLine({ state: 'waiting', relay: 'wss://relay.example.org', relay_status: 'connecting' })).toBe('Connecting…')
    expect(codeLine({ state: 'waiting', relay: 'wss://relay.example.org', relay_status: 'offline' })).toContain('Cannot reach relay.example.org')
    expect(codeLine({ state: 'joining', from: 'MacBook' })).toBe('Connecting to MacBook…')
    expect(codeLine({ state: 'hosted', from: 'Mac mini' })).toBe('Mac mini has the code.')
    expect(codeLine({ state: 'expired' })).toContain('new one')
  })

  it('typing the other\'s code, this one hosts: it follows the key to the linked computer and its page', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.spyOn(codeApi, 'state').mockResolvedValue(waiting)
    const add = vi.spyOn(codeApi, 'add').mockResolvedValue({ state: 'waiting', name: 'Home PC', direction: 'host', setup: true })
    const state = vi.spyOn(joinApi, 'state').mockResolvedValue({ state: 'joined', machine: pc })
    render(<ConnectComputer />)
    await vi.waitFor(() => expect(document.querySelector('[data-join-code]')).toBeTruthy())
    fireEvent.change(field(), { target: { value: 'k7q4mz' } })
    const go = screen.getByRole('button', { name: 'Connect' }) as HTMLButtonElement
    expect(field().value).toBe('K7Q-4MZ')
    expect(go.disabled).toBe(true)
    fireEvent.change(field(), { target: { value: 'a1b 2c3 d4e' } })
    expect(go.disabled).toBe(false)
    fireEvent.click(go)
    await vi.waitFor(() => expect(add).toHaveBeenCalledWith('A1B-2C3-D4E', { tools: ['git', 'node', 'gh', 'python'], sign_ins: true }))
    await vi.waitFor(() => expect(document.querySelector('[data-connect-computer="hosting"]')).toBeTruthy())
    expect(document.body.textContent).toContain('Connecting Home PC…')
    await act(async () => { await vi.advanceTimersByTimeAsync(JOIN_POLL_MS + 10) })
    expect(state).toHaveBeenCalled()
    await vi.waitFor(() => expect(document.querySelector('[data-add-computer-progress="joined"]')).toBeTruthy())
    expect(document.querySelector('[data-connect-result]')!.textContent).toBe('✓ Connected to Home PC')
    const open = document.querySelector('[data-add-open]') as HTMLAnchorElement
    expect(open.textContent).toBe('Open Home PC')
    expect(open.getAttribute('href')).toContain(`#/m/${pc.id}`)
    expect(readRole()).toBe('main')
  })

  it('typing the other\'s code, this one joins: connecting, then connected with what is set up here', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const state = vi.spyOn(codeApi, 'state').mockResolvedValue(waiting)
    vi.spyOn(codeApi, 'add').mockResolvedValue({ state: 'none', name: 'MacBook', direction: 'join' })
    vi.spyOn(codeApi, 'progress').mockResolvedValue({ steps: [{ id: 'tool:git', kind: 'tool', label: 'Git', state: 'ok' }, { id: 'tool:node', kind: 'tool', label: 'Node.js', state: 'running' }] })
    render(<ConnectComputer />)
    await vi.waitFor(() => expect(document.querySelector('[data-join-code]')).toBeTruthy())
    fireEvent.change(field(), { target: { value: 'A1B2C3D4E' } })
    fireEvent.keyDown(field(), { key: 'Enter' })
    await vi.waitFor(() => expect(document.querySelector('[data-connect-result]')!.textContent).toBe('Connecting to MacBook…'))
    state.mockResolvedValue({ state: 'joined', from: 'MacBook', joined: { controller_name: 'MacBook' } })
    await act(async () => { await vi.advanceTimersByTimeAsync(JOIN_POLL_MS + 10) })
    await vi.waitFor(() => expect(document.querySelector('[data-connect-result]')!.textContent).toBe('✓ Connected to MacBook'))
    await vi.waitFor(() => expect(document.querySelector('[data-join-step="tool:node"]')!.getAttribute('data-state')).toBe('running'))
    expect(readRole()).toBe('secondary')
  })

  it('the other typed this one\'s code and this one hosts: the key is followed here', async () => {
    vi.spyOn(codeApi, 'state').mockResolvedValue({ state: 'hosted', from: 'Mac mini' })
    vi.spyOn(joinApi, 'state').mockResolvedValue({ state: 'joining', joiner: 'Mac mini' })
    render(<ConnectComputer />)
    await vi.waitFor(() => expect(document.querySelector('[data-connect-computer="hosting"]')).toBeTruthy())
    expect(document.querySelector('[data-connect-result]')!.textContent).toBe('Connecting Mac mini…')
  })

  it('opened again after a link it hosted has finished, it shows a new code', async () => {
    vi.spyOn(codeApi, 'state').mockResolvedValue({ state: 'hosted', from: 'Mac mini' })
    vi.spyOn(joinApi, 'state').mockResolvedValue({ state: 'joined', joiner: 'Mac mini', machine: pc })
    const show = vi.spyOn(codeApi, 'show').mockResolvedValue(waiting)
    render(<ConnectComputer />)
    await vi.waitFor(() => expect(document.querySelector('[data-join-code="K7Q-4MZ-81X"]')).toBeTruthy())
    expect(show).toHaveBeenCalled()
    expect(document.querySelector('[data-connect-computer="hosting"]')).toBeNull()
  })

  it('says why two computers cannot be connected, and what a refused code means', async () => {
    vi.spyOn(codeApi, 'state').mockResolvedValue({ ...waiting, notice: 'both computers are already connected to others: disconnect one of them first, then connect again' })
    const add = vi.spyOn(codeApi, 'add').mockRejectedValue(new ApiError(409, '409', { error: 'these two computers are already connected' }))
    render(<ConnectComputer />)
    await vi.waitFor(() => expect(document.querySelector('[data-connect-notice]')!.textContent).toContain('Both computers are already connected to others'))
    fireEvent.change(field(), { target: { value: 'A1B2C3D4E' } })
    fireEvent.click(screen.getByRole('button', { name: 'Connect' }))
    expect((await screen.findByRole('alert')).textContent).toBe('These two computers are already connected.')
    expect(add).toHaveBeenCalledTimes(1)
    expect(codeError(new ApiError(403, '403', { error: 'that code did not match' }))).toContain('did not match')
    expect(codeError(new ApiError(404, '404', { error: 'no computer is showing that code now' }))).toContain('use a key')
    // This Caprock's own daemon from before codes: the route is not there.
    expect(codeError(new ApiError(405, '405', {}))).toContain('use a key')
    expect(codeError(new ApiError(404, '404', { error: '404 page not found' }))).toContain('use a key')
    expect(codeError(new ApiError(410, '410', { error: 'the code was typed wrong too many times: show a new one' }))).toBe('The code was typed wrong too many times: show a new one.')
    expect(codeError(new ApiError(400, '400', { error: 'that code has a typo: check it against the new computer\'s screen' }))).toContain('typo')
  })

  it('closing withdraws a code still waiting', async () => {
    vi.spyOn(codeApi, 'state').mockResolvedValue(waiting)
    const withdraw = vi.spyOn(codeApi, 'withdraw').mockResolvedValue({ withdrawn: true })
    const done = vi.fn()
    render(<ConnectComputer onDone={done} />)
    await vi.waitFor(() => expect(document.querySelector('[data-join-code]')).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(withdraw).toHaveBeenCalled()
    expect(done).toHaveBeenCalled()
  })
})
