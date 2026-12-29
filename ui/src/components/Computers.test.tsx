import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { addError, Computers, mainSteps, ROLE_KEY, secondarySteps, stateWord } from './Computers'
import { api, ApiError, type PairedDevice, type PairState, type RemoteState } from '@/lib/api'
import { codeApi, machinesApi, type Machine } from '@/lib/machines'
import { CONNECT_ROW_ID, requestAddComputer, takeAddComputer } from '@/lib/addcomputer'
import { settingsSectionInner } from './Pairing'

const ID = 'f7kc4QaG4HRPYEjg19Pr-au-FeTljmKHkikFrAmRTzM'
const mini: Machine = { id: ID, name: 'Mac mini', relay: 'wss://relay.example', added_at: 1, status: 'online', kind: 'machine', role: 'controller', version: '0.133.0', streams: 0, last_seen: Date.now() }
const relayOn: RemoteState = { enabled: true, status: 'online', phones: 0, relay: 'wss://relay.example', app: 'https://m.caprock.dev', name: 'M1' }
const relayOff: RemoteState = { ...relayOn, enabled: false, status: 'off' }
const office: PairedDevice = { id: 'dev-office', name: 'Office PC', paired_at: Date.now() - 60_000, last_seen: Date.now() - 120_000, role: 'controller', kind: 'machine' }
const phone: PairedDevice = { id: 'dev-phone', name: 'iPhone · Safari', paired_at: 1, last_seen: 1, role: 'viewer' }

function pairState(remote: RemoteState | undefined, devices: PairedDevice[] = []): PairState {
  return { enabled: false, remote, devices }
}

const step = (n: number) => document.querySelector(`[data-steps="main"] [data-step="${n}"]`)!
const advanced = () => document.querySelector('[data-computers-advanced]') as HTMLDetailsElement

describe('Settings → Devices → Computers (ADR-067, rebuilt 2026-12-16)', () => {
  beforeEach(() => {
    localStorage.removeItem(ROLE_KEY)
    // A daemon from before the checklist (404): the three steps it had.
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => new Response('{}', { status: 404 }))
    vi.spyOn(api, 'pairState').mockResolvedValue(pairState(relayOff))
    vi.spyOn(codeApi, 'state').mockResolvedValue({ state: 'none' })
    vi.spyOn(codeApi, 'show').mockResolvedValue({ state: 'waiting', code: 'K7Q-4MZ-81X', expires_at: Date.now() + 900_000, relay_status: 'online' })
  })
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
    localStorage.removeItem(ROLE_KEY)
  })

  it('big rows: this one first, each it reaches and each that reaches it, a dot and one word; servers are left out', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([{ ...mini, status: 'offline', error: 'the computer is offline' }, { ...mini, id: 'srv', name: 'Hetzner box', server: true }])
    vi.spyOn(api, 'pairState').mockResolvedValue(pairState(relayOn, [office, phone]))
    render(<Computers />)
    await screen.findByText('Office PC')
    const rows = [...document.querySelectorAll('[data-computers] > li')]
    expect(rows).toHaveLength(3)
    expect(rows[0]!.hasAttribute('data-this-computer')).toBe(true)
    expect(rows[0]!.textContent).toBe('M1· this onerunning')
    expect(rows[1]!.textContent).toContain('Mac mini')
    expect(rows[1]!.querySelector('[data-computer-state]')!.textContent).toBe('offline')
    // The rest is under More.
    expect(rows[1]!.textContent).not.toContain('through relay.example')
    fireEvent.click(within(rows[1] as HTMLElement).getByRole('button', { name: 'More about Mac mini' }))
    expect(rows[1]!.textContent).toContain('not at its relay')
    expect(rows[1]!.textContent).toContain('through relay.example')
    expect(rows[1]!.textContent).toContain('Caprock 0.133.0')
    expect(rows[2]!.textContent).toContain('Office PC')
    expect(rows[2]!.querySelector('[data-computer-state]')!.textContent).toBe('linked')
    fireEvent.click(within(rows[2] as HTMLElement).getByRole('button', { name: 'More about Office PC' }))
    expect(rows[2]!.textContent).toContain('connected 2m ago')
    expect(screen.queryByText('iPhone · Safari')).toBeNull()
    expect(screen.queryByText('Hetzner box')).toBeNull()
  })

  it('says each state in one word', () => {
    expect(stateWord({ ...mini, status: 'online' })).toBe('online')
    expect(stateWord({ ...mini, status: 'offline' })).toBe('offline')
    expect(stateWord({ ...mini, status: 'pending' })).toBe('waiting')
    expect(stateWord({ ...mini, status: 'revoked' })).toBe('removed')
    expect(stateWord({ ...mini, status: 'idle' })).toBe('linked')
  })

  it('checks each computer on open', async () => {
    const list = vi.spyOn(machinesApi, 'list').mockResolvedValue([mini])
    render(<Computers />)
    await screen.findByTitle('Mac mini')
    expect(list).toHaveBeenCalledWith(true)
  })

  it('one action, + Connect a computer, opening the same screen as on the other computer; the old two buttons are gone', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([])
    render(<Computers />)
    const open = await screen.findByRole('button', { name: 'Connect a computer' })
    expect(screen.queryByRole('button', { name: /Add a computer/ })).toBeNull()
    expect(screen.queryByRole('button', { name: /Link this computer to another/ })).toBeNull()
    expect(screen.queryByRole('radio')).toBeNull()
    fireEvent.click(open)
    await vi.waitFor(() => expect(document.querySelector('[data-join-code="K7Q-4MZ-81X"]')).toBeTruthy())
    expect(screen.getByText('Type this code on your other computer')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'The other computer is showing a code?' })).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Connect a computer' })).toBeNull()
  })

  it('a link to Computers with Connect asked for lands on the Connect screen, not the section\'s top', () => {
    takeAddComputer()
    expect(settingsSectionInner('computers')).toBeUndefined()
    requestAddComputer()
    expect(settingsSectionInner('computers')).toBe(CONNECT_ROW_ID)
    takeAddComputer()
    expect(settingsSectionInner('computers')).toBeUndefined()
  })

  it('opens Connect a computer when the sidebar asked before Settings was drawn, and on an ask while it is', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([])
    requestAddComputer()
    const first = render(<Computers />)
    await vi.waitFor(() => expect(document.querySelector('[data-connect-computer]')).toBeTruthy())
    first.unmount()
    render(<Computers />)
    await screen.findByRole('button', { name: 'Connect a computer' })
    expect(document.querySelector('[data-connect-computer]')).toBeNull()
    act(() => requestAddComputer())
    expect(document.querySelector('[data-connect-computer]')).toBeTruthy()
  })

  it('allows a computer that waits right on its row, and disconnects one after a confirm under More', async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValue([])
    vi.spyOn(api, 'pairState').mockResolvedValue(pairState(relayOn, [{ ...office, pending: true }]))
    const allow = vi.spyOn(api, 'pairAllow').mockResolvedValue({ id: office.id, role: 'controller' })
    const revoke = vi.spyOn(api, 'pairRevoke').mockResolvedValue({ revoked: 1 })
    render(<Computers />)
    const row = (await screen.findByText('Office PC')).closest('li')!
    expect(row.querySelector('[data-computer-state]')!.textContent).toBe('waiting')
    fireEvent.click(within(row).getByRole('button', { name: 'Allow' }))
    await vi.waitFor(() => expect(allow).toHaveBeenCalledWith(office.id))
    fireEvent.click(within(row).getByRole('button', { name: 'More about Office PC' }))
    fireEvent.click(within(row).getByRole('button', { name: 'Disconnect' }))
    expect(revoke).not.toHaveBeenCalled()
    fireEvent.click(within(row).getByRole('button', { name: 'Disconnect' }))
    await vi.waitFor(() => expect(revoke).toHaveBeenCalledWith(office.id))
  })

  it("takes one of the user's own out of every computer, and names the one that did not answer", async () => {
    vi.spyOn(machinesApi, 'list').mockResolvedValueOnce([{ ...mini, mine: true }]).mockResolvedValue([])
    const forget = vi.spyOn(machinesApi, 'forget')
    const remove = vi.spyOn(machinesApi, 'removeMine').mockResolvedValue({ removed: true, missed: ['Office PC'] })
    render(<Computers />)
    fireEvent.click(await screen.findByRole('button', { name: 'More about Mac mini' }))
    fireEvent.click(screen.getByRole('button', { name: 'Disconnect' }))
    expect(screen.getByText('Disconnect Mac mini from all your computers?')).toBeTruthy()
    fireEvent.click(screen.getAllByRole('button', { name: 'Disconnect' })[0]!)
    await vi.waitFor(() => expect(remove).toHaveBeenCalledWith(ID))
    expect((await screen.findByText(/did not answer/)).textContent).toMatch(/^Office PC .*Mac mini/)
    expect(forget).not.toHaveBeenCalled()
  })

  it('renames, moves to Servers and disconnects under More', async () => {
    const list = vi.spyOn(machinesApi, 'list').mockResolvedValue([mini])
    const rename = vi.spyOn(machinesApi, 'rename').mockResolvedValue({ ...mini, name: 'Cupboard' })
    const move = vi.spyOn(machinesApi, 'setServer').mockResolvedValue({ ...mini, server: true })
    const forget = vi.spyOn(machinesApi, 'forget').mockResolvedValue({ forgotten: true, released: true })
    vi.spyOn(api, 'brainSync').mockResolvedValue({ on: true, self: { id: 'a', name: 'here' }, homes: [], readers: [{ machine: ID, name: 'Mac mini', state: 'sharing', has_copy: true, sent: 0, taken: 0 }] })
    render(<Computers />)
    await screen.findByTitle('Mac mini')
    expect(screen.queryByRole('button', { name: 'Rename' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'More about Mac mini' }))
    fireEvent.click(screen.getByRole('button', { name: 'Rename' }))
    const name = screen.getByLabelText('Computer name')
    fireEvent.change(name, { target: { value: 'Cupboard' } })
    fireEvent.keyDown(name, { key: 'Enter' })
    await vi.waitFor(() => expect(rename).toHaveBeenCalledWith(ID, 'Cupboard'))
    fireEvent.click(screen.getByRole('button', { name: 'Move to Servers' }))
    await vi.waitFor(() => expect(move).toHaveBeenCalledWith(ID, true))
    fireEvent.click(screen.getByRole('button', { name: 'Disconnect' }))
    expect(forget).not.toHaveBeenCalled()
    expect(screen.getByText('Disconnect Mac mini?')).toBeTruthy()
    expect(await screen.findByText(/keeps the copy of your 2nd Brain/)).toBeTruthy()
    fireEvent.click(screen.getAllByRole('button', { name: 'Disconnect' })[0]!)
    await vi.waitFor(() => expect(forget).toHaveBeenCalledWith(ID))
    expect(list.mock.calls.length).toBeGreaterThan(1)
  })

  describe('Advanced', () => {
    it('is folded, and holds the sign-ins switch, the checklist, linking by a link and the relay text', async () => {
      vi.spyOn(machinesApi, 'list').mockResolvedValue([])
      vi.spyOn(api, 'pairState').mockResolvedValue(pairState(relayOn))
      render(<Computers />)
      await screen.findByRole('button', { name: 'Connect a computer' })
      expect(advanced().open).toBe(false)
      expect(advanced().querySelector('summary')!.textContent).toBe('Advanced')
      expect(advanced().querySelector('[data-steps="main"]')).toBeTruthy()
      const info = advanced().querySelector('[data-relay-info]')!
      expect(info.textContent).toContain('caprock remote on')
      expect(info.textContent).toContain('caprock remote off')
      expect(info.textContent).toContain('relay.example')
      expect(info.querySelector('[data-relay-sends]')!.textContent).toContain('end-to-end encrypted: the relay sees that two machines talk, when and how much, never what')
      const steps = advanced().querySelector('[data-computer-steps]')!
      expect(steps.textContent).toContain('caprock pair --computer')
      expect(steps.textContent).toContain('caprock machines allow')
    })

    it('the link steps: pasted, then allowed there; access from anywhere, a computer arrived, it is allowed', () => {
      expect(mainSteps([])).toEqual([false, false, false])
      expect(mainSteps([{ status: 'pending' }])).toEqual([true, true, false])
      expect(mainSteps([{ status: 'revoked' }])).toEqual([true, true, false])
      expect(mainSteps([{ status: 'idle' }])).toEqual([true, true, true])
      expect(secondarySteps(undefined, [])).toEqual([false, false, false])
      expect(secondarySteps(relayOff, [phone])).toEqual([false, false, false])
      expect(secondarySteps(relayOn, [phone])).toEqual([true, false, false])
      expect(secondarySteps(relayOn, [{ ...office, pending: true }])).toEqual([true, true, false])
      expect(secondarySteps(relayOn, [office])).toEqual([true, true, true])
    })

    it('ticks the link steps from the list', async () => {
      vi.spyOn(machinesApi, 'list').mockResolvedValue([{ ...mini, status: 'pending' }])
      render(<Computers />)
      await screen.findByTitle('Mac mini')
      expect(step(1).getAttribute('data-done')).toBe('yes')
      expect(step(2).getAttribute('data-done')).toBe('yes')
      expect(step(3).getAttribute('data-done')).toBe('no')
    })

    it('turns access from anywhere on and shows the link with its validity and Copy', async () => {
      vi.spyOn(machinesApi, 'list').mockResolvedValue([])
      const state = vi.spyOn(api, 'pairState').mockResolvedValue(pairState(relayOff))
      const set = vi.spyOn(api, 'setRemote').mockImplementation(async () => {
        state.mockResolvedValue(pairState(relayOn))
        return relayOn
      })
      const code = vi.spyOn(api, 'pairComputerCode').mockResolvedValue({ code: '123456', kind: 'machine', expires_in_sec: 300, url: 'http://192.168.1.2:22776', remote: { ...relayOn, link: 'https://m.caprock.dev/#/pair?c=123456' } })
      const write = vi.fn().mockResolvedValue(undefined)
      Object.defineProperty(navigator, 'clipboard', { value: { writeText: write }, configurable: true })
      render(<Computers />)
      fireEvent.click(await screen.findByRole('button', { name: 'Turn on' }))
      await vi.waitFor(() => expect(set).toHaveBeenCalledWith(true))
      fireEvent.click(await screen.findByRole('button', { name: 'Show the link' }))
      await vi.waitFor(() => expect(code).toHaveBeenCalled())
      expect((await screen.findByText('https://m.caprock.dev/#/pair?c=123456')).tagName).toBe('CODE')
      expect(document.querySelector('[data-link-valid]')!.textContent).toContain('valid 5 more min, once')
      fireEvent.click(screen.getByRole('button', { name: 'Copy' }))
      expect(write).toHaveBeenCalledWith('https://m.caprock.dev/#/pair?c=123456')
    })

    it('adds a computer by its link and says to allow it there; a refused one says what it means', async () => {
      vi.spyOn(machinesApi, 'list').mockResolvedValue([])
      const add = vi.spyOn(machinesApi, 'add').mockResolvedValue({ ...mini, status: 'pending' })
      render(<Computers />)
      fireEvent.change(await screen.findByPlaceholderText(/Paste the link/), { target: { value: '  https://m.caprock.dev/#/pair?r=wss://x&h=a&k=b&c=123456  ' } })
      fireEvent.click(screen.getByRole('button', { name: 'Add' }))
      await vi.waitFor(() => expect(add).toHaveBeenCalledWith('https://m.caprock.dev/#/pair?r=wss://x&h=a&k=b&c=123456'))
      expect((await screen.findByText(/Now allow it there/)).textContent).toContain('Now allow it there')
      expect(addError(new ApiError(400, '400', { error: 'the computer refused the code' }))).toContain('a link works once, for five minutes')
      expect(addError(new ApiError(503, '503', { error: 'offline' }))).toContain('could not be reached')
      expect(addError(new ApiError(409, '409', {}))).toContain('not taking a computer')
    })
  })
})
