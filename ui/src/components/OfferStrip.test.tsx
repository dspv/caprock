/**
 * The offer survey (ADR-062): the show rules per offer, nothing sent unless
 * Send is pressed, and exactly what was chosen when it is.
 */
import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { OfferStrip, OFFER_DISCLOSURE, OFFER_THANKS } from './OfferStrip'
import { SetupStrip, resetSetupChip } from './SetupStrip'
import { api, type PairState, type TelegramStatus } from '@/lib/api'
import { hydratePrompts, isDue, markAnswered, promptAt, resetPrompts, resetPromptsHydrated } from '@/lib/prompts'
import { NUDGE_PRIORITY, resetNudgeSlots, setNudgeClock } from '@/lib/nudges'
import {
  currentDraw, drawnVariant, firstQuestion, forcedOffer, markOfferAnswered, markShown, offerById,
  offerForToday, offerShowable, OFFERS, resetPendingDraw, teamModalQuestion,
} from '@/lib/offer'

const NOW = new Date(2026, 9, 14, 12, 0, 0).getTime()
const DAY = 24 * 60 * 60 * 1000
const USED = { days: 5 }
const settle = () => act(() => new Promise((r) => setTimeout(r, 30)))

function given(days: number, authors = 1, weekUsd = 0) {
  vi.spyOn(api, 'history').mockImplementation(async (range) => ({
    totals: { days, sessions: days * 3, cost_usd: range === '7d' ? weekUsd : weekUsd * 4 },
  }) as unknown as Awaited<ReturnType<typeof api.history>>)
  vi.spyOn(api, 'teamSignal').mockResolvedValue({ authors, repos: 1, window_days: 30, checked_ms: NOW })
  return vi.spyOn(api, 'sendOffer').mockResolvedValue({ status: 'sent' })
}

// Second Brain is built and free (owner decision, 2026-10-14): its pre-order
// sale is gone from the strip, and no address brings it back.
describe('2nd Brain', () => {
  it('is no longer offered for sale', () => {
    expect(OFFERS.map((o) => o.id)).not.toContain('second-brain')
    expect(forcedOffer('?offer=second-brain')).toBe(null)
  })
})

beforeEach(() => {
  resetPrompts(); resetPromptsHydrated(); resetNudgeSlots(); resetPendingDraw(); resetSetupChip(); vi.restoreAllMocks()
  history.replaceState(null, '', '/')
})

describe('the draw', () => {
  it('is kept only once its card is shown, and never redrawn', () => {
    expect(currentDraw(() => 0.9)).toBe('youtube')
    expect(drawnVariant()).toBe(null)
    markShown(offerById('youtube'), NOW)
    expect(drawnVariant()).toBe('youtube')
    resetPendingDraw()
    expect(currentDraw(() => 0.1)).toBe('youtube')
  })

  it('draws both variants', () => {
    expect(currentDraw(() => 0.1)).toBe('ads')
    resetPendingDraw()
    expect(currentDraw(() => 0.6)).toBe('youtube')
  })

  it('keeps the earlier draw when two windows drew at once', () => {
    markAnswered('offer-variant-youtube', NOW)
    markAnswered('offer-variant-ads', NOW + 5)
    expect(drawnVariant()).toBe('youtube')
  })
})

describe('show rules', () => {
  it('waits for two days of use', () => {
    expect(offerForToday(undefined, NOW)).toBe(null)
    expect(offerForToday({ days: 1 }, NOW)).toBe(null)
    expect(offerForToday({ days: 2 }, NOW)?.id).toBe('local-models')
  })

  it('local models twice on different days, the drawn one once, one offer a day', () => {
    const order: string[] = []
    for (let d = 0; d < 8; d++) {
      const t = NOW + d * DAY
      const o = offerForToday(USED, t, () => 0.1)
      order.push(o?.id ?? '-')
      if (!o) continue
      markShown(o, t)
      // A reload the same day keeps the same offer; another one never joins it.
      expect(offerForToday(USED, t + 60_000, () => 0.1)?.id).toBe(o.id)
    }
    expect(order).toEqual(['local-models', 'local-models', 'ads', '-', '-', '-', '-', '-'])
  })

  it('never shows the other half of the pair', () => {
    markAnswered('offer-local-models-no', NOW)
    markShown(offerById('youtube'), NOW)
    expect(offerForToday(USED, NOW + DAY, () => 0.1)).toBe(null)
  })

  it('an answer is final', () => {
    expect(offerForToday(USED, NOW + 10 * DAY, () => 0.1)?.id).toBe('local-models')
    markOfferAnswered(offerById('local-models'), 'no', NOW)
    expect(offerForToday(USED, NOW + 10 * DAY, () => 0.1)?.id).toBe('ads')
    markOfferAnswered(offerById('ads'), 'no', NOW)
    expect(offerForToday(USED, NOW + 10 * DAY, () => 0.1)).toBe(null)
  })

  it('the question for teams only where others commit, first, and once', () => {
    // Someone who works alone is never asked it, whatever else is due.
    expect(offerForToday(USED, NOW, () => 0.1)?.id).toBe('local-models')
    expect(offerForToday(USED, NOW, () => 0.1, false)?.id).toBe('local-models')
    const order: string[] = []
    for (let d = 0; d < 5; d++) {
      const t = NOW + d * DAY
      const o = offerForToday(USED, t, () => 0.1, true)
      order.push(o?.id ?? '-')
      if (o) markShown(o, t)
    }
    expect(order).toEqual(['team-needs', 'local-models', 'local-models', 'ads', '-'])
  })

  it('an answer to the question for teams is final', () => {
    markOfferAnswered(offerById('team-needs'), 'sent', NOW)
    expect(offerForToday(USED, NOW + 10 * DAY, () => 0.1, true)?.id).toBe('local-models')
  })

  it('the question for teams presents the product, and considers nothing (rule 11)', () => {
    const o = offerById('team-needs')
    expect(`${o.title} ${o.line}`).not.toMatch(/considering|soon|pilot|planned/i)
    expect(o.emailLabel).not.toMatch(/ready/i)
  })

  it('takes only known offers from the address', () => {
    expect(forcedOffer('?offer=team-needs')?.id).toBe('team-needs')
    expect(forcedOffer('?offer=ads')?.id).toBe('ads')
    expect(forcedOffer('?offer=local-models')?.id).toBe('local-models')
    expect(forcedOffer('?offer=other')).toBe(null)
    expect(forcedOffer('')).toBe(null)
  })
})

describe('OfferStrip', () => {
  it('says nothing on the first day', async () => {
    given(1)
    const { container } = render(<OfferStrip now={NOW} quietMs={0} />)
    await settle()
    expect(container.textContent).toBe('')
  })

  it('waits while a session needs a permission answer', async () => {
    given(5)
    const { container } = render(<OfferStrip now={NOW} quietMs={0} busy />)
    await settle()
    expect(container.textContent).toBe('')
  })

  it('waits for the keyboard to be still', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    try {
      given(5)
      const { container } = render(<OfferStrip now={NOW} quietMs={20_000} />)
      await act(async () => { await vi.advanceTimersByTimeAsync(10_000) })
      fireEvent.keyDown(window, { key: 'a' })
      await act(async () => { await vi.advanceTimersByTimeAsync(15_000) })
      expect(container.textContent).toBe('')
      await act(async () => { await vi.advanceTimersByTimeAsync(6_000) })
      expect(container.textContent).not.toBe('')
    } finally {
      vi.useRealTimers()
    }
  })

  for (const label of ['Not interested', 'Close, not interested']) {
    it(`sends nothing on "${label}", and never asks that again`, async () => {
      const send = given(5)
      const first = render(<OfferStrip now={NOW} quietMs={0} />)
      const btn = label === 'Not interested' ? await screen.findByText(label) : await screen.findByLabelText(label)
      fireEvent.click(btn)
      first.unmount()
      expect(send).not.toHaveBeenCalled()
      expect(isDue('offer-local-models-no', NOW + 1)).toBe(false)
      resetNudgeSlots()
      const again = render(<OfferStrip now={NOW + 400 * DAY} quietMs={0} />)
      await settle()
      expect(again.container.textContent).not.toMatch(/Hugging Face/)
    })
  }

  it('sends exactly the chosen answers, says what it sends, and is answered for good', async () => {
    for (const k of ['offer-local-models-no', 'offer-variant-youtube'] as const) markAnswered(k, NOW)
    const send = given(5)
    render(<OfferStrip now={NOW} quietMs={0} />)
    expect(await screen.findByText('Would you watch YouTube in Caprock while agents work?')).toBeTruthy()
    expect(screen.getByText(OFFER_DISCLOSURE)).toBeTruthy()
    const sendBtn = screen.getByText('Send') as HTMLButtonElement
    expect(sendBtn.disabled).toBe(true)
    fireEvent.click(screen.getByText('8–12'))
    fireEvent.click(screen.getByText('Over 70%'))
    expect(sendBtn.disabled).toBe(false)
    expect(send).not.toHaveBeenCalled()
    fireEvent.click(sendBtn)
    await screen.findByText(OFFER_THANKS)
    expect(send).toHaveBeenCalledTimes(1)
    expect(send.mock.calls[0]![0]).toEqual({ offer: 'youtube', answers: { q1: '8-12', q2: 'over-70' } })
    expect(isDue('offer-youtube-sent', NOW + 1)).toBe(false)
  })

  it('local models: sends the two picks', async () => {
    const send = given(5)
    render(<OfferStrip now={NOW} quietMs={0} />)
    expect(await screen.findByText('Would you run Hugging Face models on this computer from Caprock?')).toBeTruthy()
    fireEvent.click(screen.getByText('Search over my files'))
    fireEvent.click(screen.getByText('PC with an NVIDIA GPU'))
    fireEvent.click(screen.getByText('Send'))
    await screen.findByText(OFFER_THANKS)
    expect(send.mock.calls[0]![0]).toEqual({ offer: 'local-models', answers: { q1: 'search', q2: 'pc-nvidia' } })
  })

  it('asks a team what it needs, and sends the two picks and the email', async () => {
    const send = given(5, 3)
    render(<OfferStrip now={NOW} quietMs={0} />)
    expect(await screen.findByText('What would your team need from Caprock?')).toBeTruthy()
    expect(screen.getByText('Email, if you want the developer to write back (optional)')).toBeTruthy()
    expect(screen.getByText(OFFER_DISCLOSURE)).toBeTruthy()
    fireEvent.click(screen.getByText('What agents cost and shipped'))
    fireEvent.click(screen.getByText('6–20'))
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'lead@example.com' } })
    expect(send).not.toHaveBeenCalled()
    fireEvent.click(screen.getByText('Send'))
    await screen.findByText(OFFER_THANKS)
    expect(send.mock.calls[0]![0]).toEqual({ offer: 'team-needs', answers: { q1: 'cost-shipped', q2: '6-20' }, email: 'lead@example.com' })
    expect(isDue('offer-team-needs-sent', NOW + 1)).toBe(false)
  })

  it('never asks someone who works alone what their team needs', async () => {
    given(5, 1)
    const { container } = render(<OfferStrip now={NOW} quietMs={0} />)
    expect(await screen.findByText(/Hugging Face/)).toBeTruthy()
    expect(container.textContent).not.toMatch(/your team/)
  })

  it('waits for the team signal before it picks a card', async () => {
    vi.spyOn(api, 'history').mockResolvedValue({ totals: { days: 5, sessions: 15 } } as unknown as Awaited<ReturnType<typeof api.history>>)
    let answer: (v: Awaited<ReturnType<typeof api.teamSignal>>) => void = () => {}
    vi.spyOn(api, 'teamSignal').mockReturnValue(new Promise((r) => { answer = r }))
    const { container } = render(<OfferStrip now={NOW} quietMs={0} />)
    await settle()
    expect(container.textContent).toBe('')
    await act(async () => { answer({ authors: 2, repos: 1, window_days: 30, checked_ms: NOW }) })
    expect(await screen.findByText('What would your team need from Caprock?')).toBeTruthy()
  })

  it('shows on demand from the address, and records nothing', async () => {
    history.replaceState(null, '', '/?offer=youtube')
    given(0)
    render(<OfferStrip now={NOW} quietMs={20_000} />)
    expect(await screen.findByText(/watch YouTube/)).toBeTruthy()
    fireEvent.click(screen.getByText('Not interested'))
    expect(isDue('offer-youtube-no', NOW)).toBe(true)
    expect(isDue('offer-variant-youtube', NOW)).toBe(true)
    expect(isDue('offer-last', NOW)).toBe(true)
  })
})

// The question for teams, asked of someone who just showed they have a
// colleague: they copied or shared the invite, or said "A colleague" to the
// first-run question. Once, from the next open, never after team-needs.
describe('the question for teams after an invite', () => {
  const LATER = NOW + 3 * DAY // a later open: the moment is before this page
  const ask = (opened = LATER, team = false) => offerForToday(USED, LATER, () => 0.9, team, opened)?.id

  it('is not asked without the moment', () => {
    expect(ask()).not.toBe('team-invite')
  })

  for (const mark of ['invite-used', 'found-via-colleague'] as const) {
    it(`is asked once after ${mark}, from the next open, and without the team signal`, () => {
      markAnswered(mark, NOW)
      expect(ask(NOW)).not.toBe('team-invite') // the same open: not yet
      expect(ask()).toBe('team-invite')
      markShown(offerById('team-invite'), LATER)
      expect(offerForToday(USED, LATER + 2 * DAY, () => 0.9, false, LATER)?.id).not.toBe('team-invite')
    })
  }

  it('is not asked where team-needs was answered or dismissed, nor team-needs after it', () => {
    markAnswered('invite-used', NOW)
    markOfferAnswered(offerById('team-needs'), 'no', NOW)
    expect(ask()).not.toBe('team-invite')
    resetPrompts()
    markAnswered('invite-used', NOW)
    markOfferAnswered(offerById('team-invite'), 'sent', NOW)
    expect(ask(LATER, true)).not.toBe('team-needs')
  })

  it('never shares a day with another offer', () => {
    markAnswered('invite-used', NOW)
    markAnswered('offer-last', LATER)
    expect(ask()).not.toBe('team-invite')
  })

  it('asks the team questions, with a line true for its trigger, no price, nothing unbuilt', () => {
    const o = offerById('team-invite')
    expect(o.questions).toEqual(offerById('team-needs').questions)
    expect(o.emailLabel).toBe(offerById('team-needs').emailLabel)
    expect(`${o.title} ${o.line}`).not.toMatch(/considering|soon|pilot|planned|\$|price|free/i)
    expect(o.line).not.toMatch(/commit to your repositories/)
  })

  it('records the moments: a copied invite, and "A colleague" on Send, not on Skip', async () => {
    expect(promptAt('invite-used')).toBeUndefined()
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: vi.fn(async () => {}) } })
    const { copyInvite } = await import('@/lib/invite')
    expect(await copyInvite()).toBe(true)
    expect(promptAt('invite-used')).toBeTruthy()

    resetPrompts()
    const send = given(0)
    act(() => hydratePrompts({}))
    const first = render(<OfferStrip now={NOW} quietMs={0} />)
    fireEvent.click(await screen.findByText('A colleague'))
    fireEvent.click(screen.getByText('Skip'))
    expect(promptAt('found-via-colleague')).toBeUndefined()
    first.unmount()

    resetPrompts(); resetNudgeSlots()
    act(() => hydratePrompts({}))
    render(<OfferStrip now={NOW} quietMs={0} />)
    fireEvent.click(await screen.findByText('A colleague'))
    fireEvent.click(screen.getByText('Send'))
    await screen.findByText('Thanks. That helps us decide.')
    expect(send).toHaveBeenCalledTimes(1)
    expect(promptAt('found-via-colleague')).toBe(NOW)
  })

  it('shows its card and sends {offer: team-invite, ...} only on Send', async () => {
    const send = given(5)
    markAnswered('invite-used', NOW - DAY)
    act(() => hydratePrompts({ 'invite-used': NOW - DAY, 'offer-found-via-no': NOW - DAY, 'offer-last': NOW - 3 * DAY }))
    const { container } = render(<OfferStrip now={NOW} quietMs={0} />)
    expect(await screen.findByText('What would your team need from Caprock?')).toBeTruthy()
    expect(container.textContent).toMatch(/You know someone else who runs coding agents/)
    fireEvent.click(screen.getByText('Sharing what agents learned'))
    fireEvent.click(screen.getByText('6–20'))
    expect(send).not.toHaveBeenCalled()
    fireEvent.click(screen.getByText('Send'))
    await screen.findByText(OFFER_THANKS)
    expect(send.mock.calls[0]![0]).toEqual({ offer: 'team-invite', answers: { q1: 'shared-memory', q2: '6-20' } })
    expect(isDue('offer-team-invite-sent', NOW + 1)).toBe(false)
  })

  it('is not shown in the open where the moment just happened', async () => {
    given(5)
    act(() => hydratePrompts({ 'offer-found-via-no': NOW - DAY }))
    const { container } = render(<OfferStrip now={NOW} quietMs={0} />)
    await settle()
    markAnswered('invite-used', Date.now())
    await settle()
    expect(container.textContent).not.toMatch(/your team need/)
  })
})

// "How did you find Caprock?" (#1180): from the first open, ahead of the
// setup strip, one answer sent only on Send, never again after Send, Skip or ×.
describe('the first-run question', () => {
  const CHOICES = ['A colleague', 'A video', 'ChatGPT or another AI', 'Search', 'A post', 'Other']
  const DISCLOSURE = 'Sends this one answer to caprock.dev. Nothing else.'
  const THANKS = 'Thanks. That helps us decide.'
  /** A fresh install: no sessions yet, the daemon's (empty) answers read. */
  function freshInstall() {
    const send = given(0)
    act(() => hydratePrompts({}))
    return send
  }

  it('is due until answered, and is never one of the day-two offers', () => {
    expect(firstQuestion(NOW)?.id).toBe('found-via')
    for (let d = 0; d < 6; d++) expect(offerForToday(USED, NOW + d * DAY, () => 0.1, true)?.id).not.toBe('found-via')
    markOfferAnswered(offerById('found-via'), 'no', NOW)
    expect(firstQuestion(NOW + 400 * DAY)).toBe(null)
    resetPrompts()
    markOfferAnswered(offerById('found-via'), 'sent', NOW)
    expect(firstQuestion(NOW + 400 * DAY)).toBe(null)
  })

  it('outranks the setup strip, and nothing that sells or answers something happening now', () => {
    expect(NUDGE_PRIORITY['first-question']).toBeGreaterThan(NUDGE_PRIORITY.setup)
    expect(NUDGE_PRIORITY['first-question']).toBeGreaterThan(NUDGE_PRIORITY.offer)
    expect(NUDGE_PRIORITY['first-question']).toBeGreaterThan(NUDGE_PRIORITY['share-moment'])
    expect(NUDGE_PRIORITY['first-question']).toBeLessThan(NUDGE_PRIORITY['ready-server'])
  })

  it('shows on the first open, with no days of use and no keyboard wait, as designed', async () => {
    freshInstall()
    const { container } = render(<OfferStrip now={NOW} quietMs={20_000} />)
    expect(await screen.findByText('How did you find Caprock?')).toBeTruthy()
    expect(screen.getByText('One question, asked once.')).toBeTruthy()
    expect([...container.querySelectorAll('.of-opt')].map((b) => b.textContent)).toEqual(CHOICES)
    expect(screen.getByText(DISCLOSURE)).toBeTruthy()
    expect(screen.getByText('Skip')).toBeTruthy()
    expect(screen.getByLabelText('Close, skip')).toBeTruthy()
    // No free text, no email: one tap is the whole answer.
    expect(container.querySelector('input, textarea')).toBe(null)
    expect((screen.getByText('Send') as HTMLButtonElement).disabled).toBe(true)
    // Showing it records nothing: only an answer retires it.
    expect(promptAt('offer-found-via-seen-1')).toBeUndefined()
    expect(promptAt('offer-last')).toBeUndefined()
  })

  it('waits for the daemon\'s answers, so one given elsewhere is not asked again', async () => {
    given(0)
    const { container } = render(<OfferStrip now={NOW} quietMs={0} />)
    await settle()
    expect(container.textContent).toBe('')
    act(() => hydratePrompts({ 'offer-found-via-no': NOW - DAY }))
    await settle()
    expect(container.textContent).toBe('')
  })

  it('sends exactly the one answer on Send, thanks, and never asks again', async () => {
    const send = freshInstall()
    const first = render(<OfferStrip now={NOW} quietMs={0} />)
    fireEvent.click(await screen.findByText('ChatGPT or another AI'))
    expect(send).not.toHaveBeenCalled()
    fireEvent.click(screen.getByText('Send'))
    await screen.findByText(THANKS)
    expect(send).toHaveBeenCalledTimes(1)
    expect(send.mock.calls[0]![0]).toEqual({ offer: 'found-via', answers: { q1: 'ai' } })
    expect(isDue('offer-found-via-sent', NOW + 1)).toBe(false)
    first.unmount()
    resetNudgeSlots()
    const again = render(<OfferStrip now={NOW + 400 * DAY} quietMs={0} />)
    await settle()
    expect(again.container.textContent).not.toMatch(/find Caprock/)
  })

  for (const label of ['Skip', 'Close, skip']) {
    it(`sends nothing on "${label}", and never asks again`, async () => {
      const send = freshInstall()
      const first = render(<OfferStrip now={NOW} quietMs={0} />)
      fireEvent.click(await screen.findByText('A colleague'))
      fireEvent.click(label === 'Skip' ? screen.getByText('Skip') : screen.getByLabelText(label))
      expect(send).not.toHaveBeenCalled()
      expect(isDue('offer-found-via-no', NOW + 1)).toBe(false)
      first.unmount()
      resetNudgeSlots()
      const again = render(<OfferStrip now={NOW + DAY} quietMs={0} />)
      await settle()
      expect(again.container.textContent).not.toMatch(/find Caprock/)
      expect(send).not.toHaveBeenCalled()
    })
  }

  it('is not shown at phone width', async () => {
    const was = window.matchMedia
    window.matchMedia = ((q: string) => ({
      matches: q === '(max-width: 639px)', media: q, onchange: null,
      addEventListener: () => {}, removeEventListener: () => {}, addListener: () => {}, removeListener: () => {}, dispatchEvent: () => false,
    })) as unknown as typeof window.matchMedia
    try {
      freshInstall()
      const { container } = render(<OfferStrip now={NOW} quietMs={0} />)
      await settle()
      expect(container.textContent).toBe('')
    } finally {
      window.matchMedia = was
    }
  })

  /** An install that updated with the question still due, in use for days. */
  function inUse() {
    const send = given(5)
    act(() => hydratePrompts({ 'setup-first-seen': NOW - 3 * DAY }))
    return send
  }

  it('on a fresh install, the setup strip does not follow the answer: it waits for real use', async () => {
    freshInstall()
    vi.spyOn(api, 'pairState').mockResolvedValue({ enabled: false, devices: [] } as unknown as PairState)
    vi.spyOn(api, 'telegram').mockResolvedValue({ bot_set: false, chat_set: false, polling: false } as TelegramStatus)
    setNudgeClock(() => NOW)
    render(<><SetupStrip now={NOW} /><OfferStrip now={NOW} quietMs={0} /></>)
    fireEvent.click(await screen.findByText('Skip'))
    await settle()
    expect(screen.queryByRole('region', { name: 'Take Caprock with you' })).toBe(null)
  })

  it('comes before the setup strip, which follows once it is answered', async () => {
    inUse()
    vi.spyOn(api, 'pairState').mockResolvedValue({ enabled: false, devices: [] } as unknown as PairState)
    vi.spyOn(api, 'telegram').mockResolvedValue({ bot_set: false, chat_set: false, polling: false } as TelegramStatus)
    // Mounted in the shells' order: the setup strip first.
    // The queue's clock on the same day as the answers, so a pause would hold.
    setNudgeClock(() => NOW)
    render(<><SetupStrip now={NOW} /><OfferStrip now={NOW} quietMs={0} /></>)
    expect(await screen.findByText('How did you find Caprock?')).toBeTruthy()
    await settle()
    expect(screen.queryByRole('region', { name: 'Take Caprock with you' })).toBe(null)
    fireEvent.click(screen.getByText('Skip'))
    expect(await screen.findByRole('region', { name: 'Take Caprock with you' })).toBeTruthy()
    expect(screen.queryByText('How did you find Caprock?')).toBe(null)
    // The one-a-day pause did not start: the first-run question is exempt.
    expect(promptAt('nudge-ended')).toBeUndefined()
  })

  it('after Send and its thanks, the setup strip follows the same day, with no pause', async () => {
    inUse()
    vi.spyOn(api, 'pairState').mockResolvedValue({ enabled: false, devices: [] } as unknown as PairState)
    vi.spyOn(api, 'telegram').mockResolvedValue({ bot_set: false, chat_set: false, polling: false } as TelegramStatus)
    setNudgeClock(() => NOW)
    vi.useFakeTimers({ shouldAdvanceTime: true })
    try {
      render(<><SetupStrip now={NOW} /><OfferStrip now={NOW} quietMs={0} /></>)
      fireEvent.click(await screen.findByText('A video'))
      fireEvent.click(screen.getByText('Send'))
      await screen.findByText(THANKS)
      expect(screen.queryByRole('region', { name: 'Take Caprock with you' })).toBe(null)
      await act(async () => { vi.advanceTimersByTime(4_000) })
      expect(await screen.findByRole('region', { name: 'Take Caprock with you' })).toBeTruthy()
      expect(promptAt('nudge-ended')).toBeUndefined()
      // Answering the setup strip does start the pause: it is no exemption.
      fireEvent.click(screen.getByText('Later'))
      await settle()
      expect(promptAt('nudge-ended')).toBe(NOW)
    } finally {
      vi.useRealTimers()
    }
  })
})

// The question for teams, asked of an install that uses Caprock steadily and
// shows neither sign. Once, never after another team card, yields to both.
describe('the question for teams at steady use', () => {
  const LATER = NOW + 3 * DAY
  const ask = (days: number, team = false, opened = LATER) => offerForToday({ days }, LATER, () => 0.9, team, opened)?.id

  it('is shown at 7 days without a sign, not at 6', () => {
    expect(ask(7)).toBe('team-steady')
    expect(ask(6)).not.toBe('team-steady')
  })

  it('is not shown where the team signal holds or an invite mark is set', () => {
    expect(ask(9, true)).toBe('team-needs')
    for (const mark of ['invite-used', 'found-via-colleague'] as const) {
      resetPrompts()
      markAnswered(mark, NOW)
      expect(ask(9)).not.toBe('team-steady')
      expect(ask(9, false, NOW)).not.toBe('team-steady')
    }
  })

  it('is not shown after another team card was answered or dismissed, nor they after it', () => {
    for (const id of ['team-needs', 'team-invite'] as const) {
      resetPrompts()
      markOfferAnswered(offerById(id), 'no', NOW)
      expect(ask(9)).not.toBe('team-steady')
    }
    resetPrompts()
    markOfferAnswered(offerById('team-steady'), 'sent', NOW)
    expect(ask(9, true)).not.toBe('team-needs')
    markAnswered('invite-used', NOW)
    expect(ask(9)).not.toBe('team-invite')
  })

  it('is asked once, and never on a day another offer was shown', () => {
    markShown(offerById('team-steady'), LATER)
    expect(offerForToday({ days: 9 }, LATER + 2 * DAY, () => 0.9, false, LATER)?.id).not.toBe('team-steady')
    resetPrompts()
    markAnswered('offer-last', LATER)
    expect(ask(9)).not.toBe('team-steady')
  })

  it('asks the team questions, with a line true for its trigger, no price, nothing unbuilt', () => {
    const o = offerById('team-steady')
    expect(o.questions).toEqual(offerById('team-needs').questions)
    expect(o.emailLabel).toBe(offerById('team-needs').emailLabel)
    expect(`${o.title} ${o.line}`).not.toMatch(/considering|soon|pilot|planned|\$|price|free/i)
    expect(forcedOffer('?offer=team-steady')?.id).toBe('team-steady')
  })

  it('shows its card and sends {offer: team-steady, ...} only on Send', async () => {
    const send = given(8)
    act(() => hydratePrompts({ 'offer-found-via-no': NOW - DAY, 'offer-last': NOW - 3 * DAY }))
    const { container } = render(<OfferStrip now={NOW} quietMs={0} />)
    expect(await screen.findByText('What would your team need from Caprock?')).toBeTruthy()
    expect(container.textContent).toMatch(/You run coding agents most weeks/)
    fireEvent.click(screen.getByText('What agents cost and shipped'))
    fireEvent.click(screen.getByText('2–5'))
    expect(send).not.toHaveBeenCalled()
    fireEvent.click(screen.getByText('Send'))
    await screen.findByText(OFFER_THANKS)
    expect(send.mock.calls[0]![0]).toEqual({ offer: 'team-steady', answers: { q1: 'cost-shipped', q2: '2-5' } })
    expect(isDue('offer-team-steady-sent', NOW + 1)).toBe(false)
  })
})

// The question for teams, asked of an install whose priced calls in the last
// 7 days total $200 or more, before the steady rule applies. Once, never after
// another team card, yields to the team signal and the invite marks.
describe('the question for teams at a heavy week', () => {
  const LATER = NOW + 3 * DAY
  const ask = (weekUsd: number, days = 3, team = false, opened = LATER) =>
    offerForToday({ days }, LATER, () => 0.9, team, opened, weekUsd)?.id

  it('is shown at $200 without a sign, not at $199', () => {
    expect(ask(200)).toBe('team-spend')
    expect(ask(199.99)).not.toBe('team-spend')
    expect(ask(0)).not.toBe('team-spend')
  })

  it('is not shown where another team sign holds', () => {
    expect(ask(500, 3, true)).toBe('team-needs')
    expect(ask(500, 7)).toBe('team-steady')
    for (const mark of ['invite-used', 'found-via-colleague'] as const) {
      resetPrompts()
      markAnswered(mark, NOW)
      expect(ask(500)).not.toBe('team-spend')
      expect(ask(500, 3, false, NOW)).not.toBe('team-spend')
    }
  })

  it('is not shown after another team card was answered or dismissed, nor they after it', () => {
    for (const id of ['team-needs', 'team-invite', 'team-steady', 'team-modal'] as const) {
      resetPrompts()
      markOfferAnswered(offerById(id), 'no', NOW)
      expect(ask(500)).not.toBe('team-spend')
    }
    resetPrompts()
    markOfferAnswered(offerById('team-spend'), 'sent', NOW)
    expect(ask(500, 3, true)).not.toBe('team-needs')
    expect(ask(500, 7)).not.toBe('team-steady')
    markAnswered('invite-used', NOW)
    expect(ask(500)).not.toBe('team-invite')
  })

  it('is asked once, and never on a day another offer was shown', () => {
    markShown(offerById('team-spend'), LATER)
    expect(offerForToday({ days: 3 }, LATER + 2 * DAY, () => 0.9, false, LATER, 500)?.id).not.toBe('team-spend')
    resetPrompts()
    markAnswered('offer-last', LATER)
    expect(ask(500)).not.toBe('team-spend')
  })

  it('asks the team questions, with a line true for its trigger, no price, no figure, nothing unbuilt', () => {
    const o = offerById('team-spend')
    expect(o.questions).toEqual(offerById('team-needs').questions)
    expect(o.emailLabel).toBe(offerById('team-needs').emailLabel)
    expect(`${o.title} ${o.line}`).not.toMatch(/considering|soon|pilot|planned|\$|\d|price|free/i)
    expect(forcedOffer('?offer=team-spend')?.id).toBe('team-spend')
  })

  it('shows its card from the 7-day history and sends {offer: team-spend, ...} only on Send', async () => {
    const send = given(3, 1, 250)
    act(() => hydratePrompts({ 'offer-found-via-no': NOW - DAY, 'offer-last': NOW - 3 * DAY }))
    const { container } = render(<OfferStrip now={NOW} quietMs={0} />)
    expect(await screen.findByText('What would your team need from Caprock?')).toBeTruthy()
    expect(container.textContent).toMatch(/Caprock for Teams shows every laptop/)
    fireEvent.click(screen.getByText('What agents cost and shipped'))
    fireEvent.click(screen.getByText('2–5'))
    expect(send).not.toHaveBeenCalled()
    fireEvent.click(screen.getByText('Send'))
    await screen.findByText(OFFER_THANKS)
    expect(send.mock.calls[0]![0]).toEqual({ offer: 'team-spend', answers: { q1: 'cost-shipped', q2: '2-5' } })
    expect(isDue('offer-team-spend-sent', NOW + 1)).toBe(false)
  })

  it('is not shown at $199 a week', async () => {
    given(3, 1, 199)
    act(() => hydratePrompts({ 'offer-found-via-no': NOW - DAY, 'offer-last': NOW - 3 * DAY }))
    render(<OfferStrip now={NOW} quietMs={0} />)
    await settle()
    expect(screen.queryByText('What would your team need from Caprock?')).toBe(null)
  })
})

// The team-size question: a later day after an answer sent to the first-run one.
describe('first-size', () => {
  const TITLE = 'How many developers on your team run coding agents?'
  const TEAM = ['team-needs', 'team-invite', 'team-steady', 'team-spend', 'team-modal'] as const
  const answered = (at = NOW - DAY) => act(() => hydratePrompts({ 'offer-found-via-sent': at }))
  const today = (team = true) => offerForToday(USED, NOW, () => 0.1, team)?.id

  it('is due the day after Send, before the team cards', () => {
    answered()
    expect(today()).toBe('first-size')
    expect(today(false)).toBe('first-size')
  })

  it('is not due on the day of the answer, after Skip, or with no answer', () => {
    expect(today()).toBe('team-needs')
    act(() => hydratePrompts({ 'offer-found-via-no': NOW - DAY }))
    expect(today()).toBe('team-needs')
    answered(NOW - 60_000)
    expect(today()).toBe('team-needs')
  })

  it('keeps the shared rules: two days of use, one offer a day, once', () => {
    answered()
    expect(offerForToday({ days: 1 }, NOW)).toBe(null)
    markAnswered('offer-last', NOW)
    expect(today()).toBeUndefined()
    resetPrompts()
    answered()
    markShown(offerById('first-size'), NOW)
    expect(offerForToday(USED, NOW + DAY, () => 0.1, true)?.id).toBe('team-needs')
  })

  for (const how of ['no', 'sent'] as const) {
    it(`asks nobody about a team twice (${how})`, () => {
      for (const id of TEAM) {
        resetPrompts()
        answered()
        markOfferAnswered(offerById(id), how, NOW - DAY)
        expect(today()).not.toBe('first-size')
      }
      resetPrompts()
      markOfferAnswered(offerById('first-size'), how, NOW - DAY)
      for (const id of TEAM) expect(offerShowable(offerById(id), NOW, () => 0.1, true, NOW, 8, 250)).toBe(false)
      expect(teamModalQuestion(NOW)).toBe(null)
    })
  }

  async function card() {
    const send = given(3)
    answered()
    const view = render(<OfferStrip now={NOW} quietMs={0} />)
    expect(await screen.findByText(TITLE)).toBeTruthy()
    return { send, ...view }
  }

  it('draws three presses and no email, and sends nothing on Skip', async () => {
    const { send, container } = await card()
    expect([...container.querySelectorAll('.of-opt')].map((b) => b.textContent)).toEqual(['Just me', '2 to 5', '6 or more'])
    expect(screen.getByText('One question, asked once.')).toBeTruthy()
    expect(screen.getByText('Sends this one answer to caprock.dev. Nothing else.')).toBeTruthy()
    expect(container.querySelector('input, textarea')).toBe(null)
    fireEvent.click(screen.getByText('6 or more'))
    fireEvent.click(screen.getByText('Skip'))
    expect(send).not.toHaveBeenCalled()
    expect(isDue('offer-first-size-no', NOW + 1)).toBe(false)
  })

  for (const [label, value] of [['2 to 5', '2-5'], ['6 or more', '6-plus']] as const) {
    it(`sends exactly the answer and thanks a team with the link (${value})`, async () => {
      const { send } = await card()
      fireEvent.click(screen.getByText(label))
      fireEvent.click(screen.getByText('Send'))
      await screen.findByText('Thanks. That helps us decide.')
      expect(send.mock.calls[0]![0]).toEqual({ offer: 'first-size', answers: { q1: value } })
      expect(screen.getByText('See Caprock for Teams').getAttribute('href')).toBe('https://caprock.dev/teams/?ref=first-size')
      fireEvent.click(screen.getByLabelText('Close, no thanks'))
      expect(screen.queryByText('See Caprock for Teams')).toBe(null)
    })
  }

  it('thanks one person with no link', async () => {
    const { send } = await card()
    fireEvent.click(screen.getByText('Just me'))
    fireEvent.click(screen.getByText('Send'))
    await screen.findByText('Thanks. That helps us decide.')
    expect(send.mock.calls[0]![0]).toEqual({ offer: 'first-size', answers: { q1: 'alone' } })
    expect(screen.queryByText('See Caprock for Teams')).toBe(null)
  })
})

// The second step under the thanks of "6 or more" (W466, H220).
describe('size-write', () => {
  const ASK = 'Want the developer to write to you about your team?'
  async function sent(label: string) {
    const send = given(3)
    act(() => hydratePrompts({ 'offer-found-via-sent': NOW - DAY }))
    const view = render(<OfferStrip now={NOW} quietMs={0} />)
    await screen.findByText('How many developers on your team run coding agents?')
    fireEvent.click(screen.getByText(label))
    fireEvent.click(screen.getByText('Send'))
    await screen.findByText('Thanks. That helps us decide.')
    return { send, ...view }
  }
  const fill = (size = '21–50', email = 'a@b.co') => {
    fireEvent.click(screen.getByText(size))
    fireEvent.change(screen.getByLabelText('Email'), { target: { value: email } })
  }

  it('is shown after "6 or more" is sent, with its words, and not before', async () => {
    const { send, container } = await sent('6 or more')
    expect(send).toHaveBeenCalledTimes(1)
    expect(screen.getByText(ASK)).toBeTruthy()
    expect(screen.getByText('Developers who run agents')).toBeTruthy()
    expect([...container.querySelectorAll('.of-opt')].map((b) => b.textContent)).toEqual(['6–20', '21–50', 'Over 50'])
    expect(screen.getByText('Sends the team size and your email to caprock.dev, so the developer can write back. Nothing else.')).toBeTruthy()
    expect(screen.getByText('See Caprock for Teams')).toBeTruthy()
    expect(screen.getByText('No thanks')).toBeTruthy()
  })

  it('is not shown before the first answer is sent', async () => {
    given(3)
    act(() => hydratePrompts({ 'offer-found-via-sent': NOW - DAY }))
    render(<OfferStrip now={NOW} quietMs={0} />)
    await screen.findByText('How many developers on your team run coding agents?')
    fireEvent.click(screen.getByText('6 or more'))
    expect(screen.queryByText(ASK)).toBe(null)
  })

  for (const label of ['Just me']) {
    it(`is not shown for "${label}"`, async () => {
      await sent(label)
      expect(screen.queryByText(ASK)).toBe(null)
    })
  }

  it('needs a size and an address before Send, and sends exactly them', async () => {
    const { send } = await sent('6 or more')
    const go = screen.getByText('Send') as HTMLButtonElement
    expect(go.disabled).toBe(true)
    fireEvent.click(screen.getByText('21–50'))
    expect(go.disabled).toBe(true)
    fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'not an address' } })
    expect(go.disabled).toBe(true)
    fill()
    expect(go.disabled).toBe(false)
    fireEvent.click(go)
    await screen.findByText('Thanks. The developer will write to you.')
    expect(send).toHaveBeenCalledTimes(2)
    expect(send.mock.calls[1]![0]).toEqual({ offer: 'size-write', answers: { q2: '21-50' }, email: 'a@b.co' })
    expect(isDue('offer-size-write-sent', NOW + 1)).toBe(false)
    expect(screen.queryByText(ASK)).toBe(null)
  })

  it('sends nothing on No thanks, and never asks again', async () => {
    const { send } = await sent('6 or more')
    fill()
    fireEvent.click(screen.getByText('No thanks'))
    expect(send).toHaveBeenCalledTimes(1)
    expect(isDue('offer-size-write-no', NOW + 1)).toBe(false)
    expect(screen.queryByText(ASK)).toBe(null)
  })

  it('sends nothing on ×', async () => {
    const { send } = await sent('6 or more')
    fireEvent.click(screen.getByLabelText('Close, no thanks'))
    expect(send).toHaveBeenCalledTimes(1)
    expect(isDue('offer-size-write-no', NOW + 1)).toBe(false)
  })

  it('is not shown again once closed or answered', async () => {
    given(3)
    act(() => hydratePrompts({ 'offer-found-via-sent': NOW - DAY, 'offer-size-write-no': NOW - DAY }))
    render(<OfferStrip now={NOW} quietMs={0} />)
    await screen.findByText('How many developers on your team run coding agents?')
    fireEvent.click(screen.getByText('6 or more'))
    fireEvent.click(screen.getByText('Send'))
    await screen.findByText('Thanks. That helps us decide.')
    expect(screen.queryByText(ASK)).toBe(null)
  })

  it('shows an error and keeps the step when the site did not take it', async () => {
    const { send } = await sent('6 or more')
    send.mockRejectedValueOnce(new Error('caprock.dev answered 500'))
    fill('6–20')
    fireEvent.click(screen.getByText('Send'))
    await screen.findByRole('alert')
    expect(screen.getByText(ASK)).toBeTruthy()
    expect(isDue('offer-size-write-sent', NOW + 1)).toBe(true)
  })
})

// The same step under "2 to 5" (W605, H449): no size to choose, the answer is sent as given.
describe('small-write', () => {
  const ASK = 'Want the developer to write to you about your team?'
  async function sent(label: string) {
    const send = given(3)
    act(() => hydratePrompts({ 'offer-found-via-sent': NOW - DAY }))
    const view = render(<OfferStrip now={NOW} quietMs={0} />)
    await screen.findByText('How many developers on your team run coding agents?')
    fireEvent.click(screen.getByText(label))
    return { send, ...view }
  }
  const go = async () => {
    fireEvent.click(screen.getByText('Send'))
    await screen.findByText('Thanks. That helps us decide.')
  }

  it('is not shown before the first answer is sent', async () => {
    await sent('2 to 5')
    expect(screen.queryByText(ASK)).toBe(null)
  })

  for (const label of ['Just me', '6 or more']) {
    it(`is not the step of "${label}"`, async () => {
      const { send } = await sent(label)
      await go()
      if (label === 'Just me') expect(screen.queryByText(ASK)).toBe(null)
      else expect(screen.queryAllByText('Developers who run agents')).toHaveLength(1)
      expect(send.mock.calls.every((c) => c[0].offer !== 'small-write')).toBe(true)
    })
  }

  it('is shown after "2 to 5" is sent, with its words and no size to choose', async () => {
    const { send, container } = await sent('2 to 5')
    await go()
    expect(send).toHaveBeenCalledTimes(1)
    expect(screen.getByText(ASK)).toBeTruthy()
    expect(container.querySelectorAll('.of-opt')).toHaveLength(0)
    expect(screen.getByText('Sends the team size and your email to caprock.dev, so the developer can write back. Nothing else.')).toBeTruthy()
    expect(screen.getByText('See Caprock for Teams')).toBeTruthy()
    expect(screen.getByText('No thanks')).toBeTruthy()
  })

  it('needs an address before Send, and sends exactly the answer and the address', async () => {
    const { send } = await sent('2 to 5')
    await go()
    const btn = screen.getByText('Send') as HTMLButtonElement
    expect(btn.disabled).toBe(true)
    fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'not an address' } })
    expect(btn.disabled).toBe(true)
    fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'a@b.co' } })
    expect(btn.disabled).toBe(false)
    fireEvent.click(btn)
    await screen.findByText('Thanks. The developer will write to you.')
    expect(send).toHaveBeenCalledTimes(2)
    expect(send.mock.calls[1]![0]).toEqual({ offer: 'small-write', answers: { q2: '2-5' }, email: 'a@b.co' })
    expect(isDue('offer-small-write-sent', NOW + 1)).toBe(false)
    expect(isDue('offer-size-write-sent', NOW + 1)).toBe(true)
  })

  it('sends nothing on No thanks or ×, and never asks again', async () => {
    const { send, unmount } = await sent('2 to 5')
    await go()
    fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'a@b.co' } })
    fireEvent.click(screen.getByText('No thanks'))
    expect(send).toHaveBeenCalledTimes(1)
    expect(isDue('offer-small-write-no', NOW + 1)).toBe(false)
    expect(isDue('offer-size-write-no', NOW + 1)).toBe(true)
    expect(screen.queryByText(ASK)).toBe(null)
    unmount()
  })

  it('sends nothing on ×', async () => {
    const { send } = await sent('2 to 5')
    await go()
    fireEvent.click(screen.getByLabelText('Close, no thanks'))
    expect(send).toHaveBeenCalledTimes(1)
    expect(isDue('offer-small-write-no', NOW + 1)).toBe(false)
  })

  it('is not shown again once closed', async () => {
    given(3)
    act(() => hydratePrompts({ 'offer-found-via-sent': NOW - DAY, 'offer-small-write-no': NOW - DAY }))
    render(<OfferStrip now={NOW} quietMs={0} />)
    await screen.findByText('How many developers on your team run coding agents?')
    fireEvent.click(screen.getByText('2 to 5'))
    await go()
    expect(screen.queryByText(ASK)).toBe(null)
  })

  it('shows an error and keeps the step when the site did not take it', async () => {
    const { send } = await sent('2 to 5')
    await go()
    send.mockRejectedValueOnce(new Error('caprock.dev answered 500'))
    fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'a@b.co' } })
    fireEvent.click(screen.getByText('Send'))
    await screen.findByRole('alert')
    expect(screen.getByText(ASK)).toBeTruthy()
    expect(isDue('offer-small-write-sent', NOW + 1)).toBe(true)
  })
})

// After the question for teams, the thanks stays and links the step for the size sent.
describe('the step after the question for teams', () => {
  const TITLE = 'What would your team need from Caprock?'
  const FREE = 'https://caprock.dev/teams/install/?ref=team-answered'
  const PAGE = 'https://caprock.dev/teams/?ref=team-answered'

  async function card(id: 'team-needs' | 'team-invite' | 'team-steady' | 'team-spend') {
    const send = given(8, 3, 250)
    history.replaceState(null, '', `/?offer=${id}`)
    const view = render(<OfferStrip now={NOW} quietMs={0} />)
    expect(await screen.findByText(TITLE)).toBeTruthy()
    return { send, ...view }
  }

  async function answer(size: string) {
    fireEvent.click(screen.getByText('Budgets and rules before the bill'))
    fireEvent.click(screen.getByText(size))
    fireEvent.click(screen.getByText('Send'))
    await screen.findByText(OFFER_THANKS)
  }

  for (const id of ['team-needs', 'team-invite', 'team-steady', 'team-spend'] as const) {
    for (const [size, value] of [['2–5', '2-5'], ['6–20', '6-20'], ['21–50', '21-50'], ['Over 50', 'over-50']] as const) {
      it(`${id} links the step for ${value}, and sends what it sent before`, async () => {
        const { send, container } = await card(id)
        expect(container.querySelector('a')).toBe(null)
        await answer(size)
        expect(send.mock.calls[0]![0]).toEqual({ offer: id, answers: { q1: 'budgets-rules', q2: value } })
        const links = [...container.querySelectorAll('a')]
        expect(links.map((a) => a.getAttribute('href'))).toEqual([value === '2-5' ? FREE : PAGE])
        expect(links[0]!.textContent).toBe(value === '2-5' ? 'Install your own server' : 'See Caprock for Teams')
        expect(container.textContent!.includes('Caprock Teams is free for up to 5 developers.')).toBe(value === '2-5')
      })
    }
  }

  it('gives the same thanks with an email', async () => {
    const { send, container } = await card('team-needs')
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'lead@example.com' } })
    await answer('2–5')
    expect(send.mock.calls[0]![0]).toEqual({ offer: 'team-needs', answers: { q1: 'budgets-rules', q2: '2-5' }, email: 'lead@example.com' })
    expect(container.querySelector('a')!.getAttribute('href')).toBe(FREE)
  })

  it('stays after four seconds and goes on ×', async () => {
    const { container } = await card('team-needs')
    vi.useFakeTimers()
    try {
      fireEvent.click(screen.getByText('Budgets and rules before the bill'))
      fireEvent.click(screen.getByText('6–20'))
      await act(async () => { fireEvent.click(screen.getByText('Send')) })
      await act(async () => { await vi.advanceTimersByTimeAsync(10_000) })
      expect(screen.getByText('See Caprock for Teams')).toBeTruthy()
      fireEvent.click(screen.getByLabelText('Close'))
      expect(container.querySelector('a')).toBe(null)
      expect(screen.queryByText(OFFER_THANKS)).toBe(null)
    } finally {
      vi.useRealTimers()
    }
  })

  it('has no step after "Not interested"', async () => {
    const { send, container } = await card('team-needs')
    fireEvent.click(screen.getByText('2–5'))
    fireEvent.click(screen.getByText('Not interested'))
    expect(send).not.toHaveBeenCalled()
    expect(container.querySelector('a')).toBe(null)
  })

  it('is on the four strip cards only', () => {
    expect(OFFERS.filter((o) => o.sizeLinks).map((o) => o.id)).toEqual(['team-needs', 'team-invite', 'team-steady', 'team-spend'])
  })
})
