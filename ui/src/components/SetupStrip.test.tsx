/**
 * The setup strip asks about the phone until one is paired: it ticks each
 * item from the daemon, has two buttons — Set up (a list of the items) and
 * Later (three days) — retires an item for good on "Not needed", folds to a
 * status-bar chip on ×, and never appears again once a phone is paired or
 * "Not needed", whatever Telegram's state. It waits for every answer it
 * reads, shows nothing on an error, and only after real use.
 */
import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { SetupChip, SetupStrip, resetSetupChip } from './SetupStrip'
import { api, type PairedDevice, type PairState, type TelegramStatus } from '@/lib/api'
import { hydratePrompts, promptAt, resetPrompts, resetPromptsHydrated } from '@/lib/prompts'
import { resetNudgeSlots } from '@/lib/nudges'

const NOW = Date.parse('2026-10-10T12:00:00Z')
const DAY = 24 * 60 * 60 * 1000

function phone(i: number, extra: Partial<PairedDevice> = {}): PairedDevice {
  return { id: `d${i}`, name: 'iPhone', paired_at: NOW, last_seen: NOW, role: 'viewer', ...extra }
}

function devices(list: PairedDevice[]) {
  return vi.spyOn(api, 'pairState').mockResolvedValue({ enabled: false, devices: list } as unknown as PairState)
}

function used(days = 5, sessions = 15) {
  vi.spyOn(api, 'history').mockResolvedValue({ totals: { days, sessions } } as unknown as Awaited<ReturnType<typeof api.history>>)
}

function state(phones: number, telegram: boolean) {
  devices(Array.from({ length: phones }, (_, i) => phone(i)))
  vi.spyOn(api, 'telegram').mockResolvedValue({ bot_set: telegram, chat_set: telegram, polling: false } as TelegramStatus)
  used()
}

/** The daemon's answers read: an install in use for a while, unless told otherwise. */
function hydrated(prompts: Record<string, number> = { 'setup-first-seen': NOW - 3 * DAY }) {
  act(() => hydratePrompts(prompts))
}

const settle = () => act(() => new Promise((r) => setTimeout(r, 20)))
const strip = () => screen.queryByRole('region', { name: 'Take Caprock with you' })

beforeEach(() => {
  resetPrompts(); resetPromptsHydrated(); resetNudgeSlots(); resetSetupChip(); vi.restoreAllMocks(); location.hash = ''
})

describe('SetupStrip', () => {
  it('has two buttons, and Set up lists both items with their actions', async () => {
    state(0, false)
    hydrated()
    render(<SetupStrip now={NOW} />)
    expect(await screen.findByText('Set up')).toBeTruthy()
    expect(screen.getByText('Later')).toBeTruthy()
    expect(screen.queryByText('Connect Telegram')).toBeNull()
    expect(document.body.textContent).toContain('0 of 2')
    fireEvent.click(screen.getByText('Set up'))
    expect(screen.getByRole('dialog')).toBeTruthy()
    expect(screen.getByText('Open on your phone')).toBeTruthy()
    fireEvent.click(screen.getByText('Connect Telegram'))
    expect(location.hash).toBe('#/settings/apps')
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('with Telegram connected and no phone, ticks Telegram and keeps offering the phone', async () => {
    state(0, true)
    hydrated()
    render(<SetupStrip now={NOW} />)
    fireEvent.click(await screen.findByText('Set up'))
    expect(screen.getByText(/Telegram connected/)).toBeTruthy()
    expect(document.body.textContent).toContain('1 of 2')
    expect(screen.queryByText('Connect Telegram')).toBeNull()
    expect(screen.getByText('Open on your phone')).toBeTruthy()
  })

  it('never appears with a phone paired, even with Telegram not set up', async () => {
    state(1, false)
    hydrated()
    const { container } = render(<><SetupStrip now={NOW} /><SetupChip /></>)
    await settle()
    expect(container.textContent).toBe('')
    expect(promptAt('setup-phone-done')).toBe(NOW)
  })

  it('counts a phone however it pairs and whether it is online; never a computer or a pending one', async () => {
    const tg = { bot_set: false, chat_set: false, polling: false } as TelegramStatus
    vi.spyOn(api, 'telegram').mockResolvedValue(tg)
    used()
    hydrated()
    // A linked computer, allowed or waiting for Allow, is not a phone.
    devices([phone(0, { kind: 'machine' }), phone(1, { kind: 'machine', pending: true })])
    const first = render(<SetupStrip now={NOW} />)
    expect(await screen.findByText('Set up')).toBeTruthy()
    first.unmount()
    resetNudgeSlots()
    // The iOS app through the relay, last seen a month ago: a phone.
    devices([phone(0, { kind: 'machine' }), phone(1, { via: 'relay', app: true, last_seen: NOW - 30 * DAY })])
    const { container } = render(<SetupStrip now={NOW} />)
    await settle()
    expect(container.textContent).toBe('')
  })

  it('stays away after a restart once a phone was seen, even with the phone revoked since', async () => {
    state(1, false)
    hydrated()
    const first = render(<SetupStrip now={NOW} />)
    await settle()
    first.unmount()
    // A restart: this window's storage empty, the daemon's answers carry the mark.
    const kept = promptAt('setup-phone-done')!
    resetPrompts(); resetPromptsHydrated(); resetNudgeSlots(); resetSetupChip()
    const ask = devices([])
    ask.mockClear()
    hydrated({ 'setup-first-seen': NOW - 3 * DAY, 'setup-phone-done': kept })
    const { container } = render(<SetupStrip now={NOW + 10 * DAY} />)
    await settle()
    expect(container.textContent).toBe('')
    // And it stops asking the daemon about it.
    expect(ask).not.toHaveBeenCalled()
  })

  it('shows nothing until the daemon answers have been read, and holds Later kept there', async () => {
    state(0, false)
    const { container } = render(<SetupStrip now={NOW} />)
    await settle()
    // The device list and Telegram answered, the daemon's answers not yet.
    expect(container.textContent).toBe('')
    // A restart on another port: this window's storage has nothing, the
    // daemon has *Later* from yesterday.
    hydrated({ 'setup-first-seen': NOW - 3 * DAY, 'setup-later': NOW - DAY })
    await settle()
    expect(container.textContent).toBe('')
    expect(strip()).toBeNull()
  })

  it('holds × and Not needed kept on the daemon across a restart', async () => {
    state(0, false)
    hydrated({ 'setup-first-seen': NOW - 3 * DAY, 'setup-phone-skip': NOW - 20 * DAY })
    const { container } = render(<SetupStrip now={NOW} />)
    await settle()
    expect(container.textContent).toBe('')
    resetPrompts(); resetPromptsHydrated(); resetNudgeSlots(); resetSetupChip()
    hydrated({ 'setup-first-seen': NOW - 3 * DAY, 'setup-collapsed': NOW - DAY })
    const { container: again } = render(<><SetupStrip now={NOW} /><footer data-testid="bar"><SetupChip /></footer></>)
    await settle()
    expect(strip()).toBeNull()
    expect(again.querySelector('[data-setup-chip]')?.textContent).toBe('0 of 2')
  })

  it('shows nothing while the device list or Telegram is still loading', async () => {
    vi.spyOn(api, 'pairState').mockReturnValue(new Promise(() => {}))
    vi.spyOn(api, 'telegram').mockResolvedValue({ bot_set: false, chat_set: false, polling: false } as TelegramStatus)
    used()
    hydrated()
    const { container } = render(<SetupStrip now={NOW} />)
    await settle()
    expect(container.textContent).toBe('')
  })

  it('shows nothing when the device list or Telegram fails to load', async () => {
    vi.spyOn(api, 'pairState').mockRejectedValue(new Error('daemon restarting'))
    vi.spyOn(api, 'telegram').mockResolvedValue({ bot_set: false, chat_set: false, polling: false } as TelegramStatus)
    used()
    hydrated()
    const first = render(<SetupStrip now={NOW} />)
    await settle()
    expect(first.container.textContent).toBe('')
    first.unmount()
    resetNudgeSlots()
    devices([])
    vi.spyOn(api, 'telegram').mockRejectedValue(new Error('daemon restarting'))
    const { container } = render(<SetupStrip now={NOW} />)
    await settle()
    expect(container.textContent).toBe('')
  })

  it('never on a first open: waits for real use and a day since it first looked', async () => {
    state(0, false)
    hydrated({ 'welcome-done': NOW })
    const { container, rerender } = render(<SetupStrip now={NOW} />)
    await settle()
    expect(container.textContent).toBe('')
    // It started its clock.
    expect(promptAt('setup-first-seen')).toBe(NOW)
    rerender(<SetupStrip now={NOW + DAY / 2} />)
    await settle()
    expect(container.textContent).toBe('')
    rerender(<SetupStrip now={NOW + DAY} />)
    expect(await screen.findByText('Set up')).toBeTruthy()
  })

  it('waits for sessions on two days, three in all', async () => {
    state(0, false)
    used(1, 40)
    hydrated()
    const { container } = render(<SetupStrip now={NOW} />)
    await settle()
    expect(container.textContent).toBe('')
  })

  it('starts no clock on a new install’s first open', async () => {
    state(0, false)
    hydrated({})
    const { container } = render(<SetupStrip now={NOW} />)
    await settle()
    expect(container.textContent).toBe('')
    expect(promptAt('setup-first-seen')).toBeUndefined()
  })

  it('"Not needed" on Telegram retires it for good; on the phone it ends the strip', async () => {
    state(0, false)
    hydrated()
    const { container, rerender } = render(<SetupStrip now={NOW} />)
    fireEvent.click(await screen.findByText('Set up'))
    fireEvent.click(screen.getAllByText('Not needed')[1]!)
    expect(screen.queryByText('Connect Telegram')).toBeNull()
    expect(screen.getByText('Open on your phone')).toBeTruthy()
    rerender(<SetupStrip now={NOW + 365 * DAY} />)
    expect(screen.queryByText('Connect Telegram')).toBeNull()
    fireEvent.click(screen.getByText('Not needed'))
    await settle()
    expect(container.textContent).toBe('')
  })

  it('"Not needed" on the phone ends it with Telegram not set up', async () => {
    state(0, false)
    hydrated()
    const { container } = render(<SetupStrip now={NOW} />)
    fireEvent.click(await screen.findByText('Set up'))
    fireEvent.click(screen.getAllByText('Not needed')[0]!)
    await settle()
    expect(container.textContent).toBe('')
  })

  it('Later snoozes it for three days', async () => {
    state(0, false)
    hydrated()
    const { container, rerender } = render(<SetupStrip now={NOW} />)
    fireEvent.click(await screen.findByText('Later'))
    expect(container.textContent).toBe('')
    rerender(<SetupStrip now={NOW + 2 * DAY} />)
    await settle()
    expect(container.textContent).toBe('')
    rerender(<SetupStrip now={NOW + 3 * DAY + 1} />)
    expect(await screen.findByText('Set up')).toBeTruthy()
  })

  it('× folds it to a chip that unfolds it, and folding is not a dismissal', async () => {
    state(0, false)
    hydrated()
    const { container } = render(<><SetupStrip now={NOW} /><footer data-testid="bar"><SetupChip /></footer></>)
    expect(await screen.findByText('Set up')).toBeTruthy()
    expect(screen.getByTestId('bar').textContent).toBe('')
    fireEvent.click(screen.getByLabelText('Fold to the status bar'))
    expect(screen.queryByText('Set up')).toBeNull()
    const chip = container.querySelector('[data-setup-chip]')!
    expect(chip.textContent).toBe('0 of 2')
    // Still folded much later: × is not a snooze that runs out.
    fireEvent.click(chip)
    expect(await screen.findByText('Set up')).toBeTruthy()
    expect(container.querySelector('[data-setup-chip]')).toBeNull()
  })

  it('the chip shows nothing while the strip is unfolded or has nothing left', async () => {
    state(2, true)
    hydrated()
    const { container } = render(<><SetupStrip now={NOW} /><SetupChip /></>)
    await settle()
    expect(container.textContent).toBe('')
  })
})
