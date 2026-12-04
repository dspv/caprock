/**
 * The product-led surfaces' rules (lib/nudges.ts): who is eligible, how long a
 * dismissal lasts, and that only one offer is ever on screen.
 */
import { useState } from 'react'
import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import {
  nextLocalDay, nudgeHeld, pickNudge, recomputeNudges, resetNudgeSlots, setNudgeClock, starEligible, teamEligible,
  useNudgeSlot, type NudgeId,
} from './nudges'
import { hydratePrompts, isDue, markAnswered, promptAt, resetPrompts, type PromptKind } from './prompts'

const DAY = 24 * 60 * 60 * 1000
const T0 = Date.parse('2026-10-07T12:00:00Z') // a Wednesday

beforeEach(() => { resetPrompts(); resetNudgeSlots() })

describe('star strip eligibility', () => {
  it('waits for real use: three days and ten sessions', () => {
    expect(starEligible(undefined)).toBe(false)
    expect(starEligible({ days: 1, sessions: 40 })).toBe(false)
    expect(starEligible({ days: 3, sessions: 9 })).toBe(false)
    expect(starEligible({ days: 3, sessions: 10 })).toBe(true)
  })

  it('"I starred it" is final; the cross is a month', () => {
    markAnswered('star-done', T0)
    expect(isDue('star-done', T0 + 3650 * DAY)).toBe(false)
    markAnswered('star-dismissed', T0)
    expect(isDue('star-dismissed', T0 + 29 * DAY)).toBe(false)
    expect(isDue('star-dismissed', T0 + 30 * DAY)).toBe(true)
  })
})

describe('snooze', () => {
  it('the team card comes back after two weeks', () => {
    markAnswered('teams-nudge', T0)
    expect(isDue('teams-nudge', T0 + 13 * DAY)).toBe(false)
    expect(isDue('teams-nudge', T0 + 14 * DAY)).toBe(true)
  })

  it('takes the later answer from the daemon and ignores unknown ids', () => {
    markAnswered('star-dismissed', T0)
    hydratePrompts({ 'star-dismissed': T0 - DAY, 'star-done': T0, 'not-a-prompt': T0 })
    expect(isDue('star-done', T0 + 1000 * DAY)).toBe(false)
    expect(isDue('star-dismissed', T0 + 29 * DAY)).toBe(false)
  })
})

describe('team detection', () => {
  it('needs a second person committing', () => {
    expect(teamEligible(undefined)).toBe(false)
    expect(teamEligible({ authors: 1 })).toBe(false)
    expect(teamEligible({ authors: 2 })).toBe(true)
  })
})

describe('one offer at a time', () => {
  it('picks the highest priority, then the first registered', () => {
    expect(pickNudge([])).toBeNull()
    expect(pickNudge([
      { key: 'a', id: 'star', order: 0 },
      { key: 'b', id: 'teams-nudge', order: 1 },
      { key: 'c', id: 'mail', order: 2 },
    ])).toBe('b')
    // The share card's moment: the least urgent offer, above only the star.
    expect(pickNudge([{ key: 'a', id: 'share-moment', order: 0 }, { key: 'b', id: 'offer', order: 1 }])).toBe('b')
    expect(pickNudge([{ key: 'a', id: 'star', order: 0 }, { key: 'b', id: 'share-moment', order: 1 }])).toBe('b')
    expect(pickNudge([
      { key: 'a', id: 'mail', order: 3 },
      { key: 'b', id: 'mail', order: 1 },
    ])).toBe('b')
  })

  function Offer({ id, on = true }: { id: NudgeId; on?: boolean }) {
    return useNudgeSlot(id, on) ? <p>{id}</p> : null
  }

  it('renders only the winner, and the next one once it goes', () => {
    const view = render(<><Offer id="star" /><Offer id="teams-nudge" /></>)
    expect(screen.queryByText('teams-nudge')).not.toBeNull()
    expect(screen.queryByText('star')).toBeNull()
    act(() => { view.rerender(<><Offer id="star" /><Offer id="teams-nudge" on={false} /></>) })
    expect(screen.queryByText('star')).not.toBeNull()
  })

  it('a dismissed offer gives the slot back', () => {
    function Dismissable() {
      const [gone, setGone] = useState(false)
      return useNudgeSlot('teams-nudge', !gone) ? <button onClick={() => setGone(true)}>cap</button> : null
    }
    render(<><Dismissable /><Offer id="star" /></>)
    expect(screen.queryByText('star')).toBeNull()
    fireEvent.click(screen.getByText('cap'))
    expect(screen.queryByText('star')).not.toBeNull()
  })
})

describe('one strip a day', () => {
  // Local times, so "the next day" is the reader's own midnight wherever the test runs.
  const NOON = new Date(2026, 11, 4, 12, 0).getTime()
  const LATE = new Date(2026, 11, 4, 23, 59).getTime()
  const MORNING = new Date(2026, 11, 5, 0, 1).getTime()

  /** A strip with an answer: the mark goes in, and its own rule stops holding, as every real strip does. */
  function Answerable({ id, kind, at = NOON }: { id: NudgeId; kind: PromptKind; at?: number }) {
    const [gone, setGone] = useState(false)
    const mine = useNudgeSlot(id, !gone)
    if (!mine) return null
    return <button onClick={() => { markAnswered(kind, at); setGone(true) }}>answer {id}</button>
  }
  function Offer({ id, on = true }: { id: NudgeId; on?: boolean }) {
    return useNudgeSlot(id, on) ? <p>{id}</p> : null
  }

  it('holds every kind until the next local day, except the ones about right now', () => {
    expect(nextLocalDay(NOON)).toBe(new Date(2026, 11, 5).getTime())
    expect(nudgeHeld('star', LATE, NOON)).toBe(true)
    expect(nudgeHeld('star', MORNING, NOON)).toBe(false)
    expect(nudgeHeld('star', NOON, undefined)).toBe(false)
    expect(nudgeHeld('ready-server', NOON, NOON)).toBe(false)
    for (const id of ['teams-nudge', 'share-moment', 'setup', 'brain-cloud', 'mail', 'offer'] as const) {
      expect(nudgeHeld(id, LATE, NOON)).toBe(true)
    }
    // A kind added later is held by default.
    expect(nudgeHeld('a-kind-added-later' as NudgeId, LATE, NOON)).toBe(true)
  })

  it('answered today: the next strip is held, and shows the next day', () => {
    setNudgeClock(() => NOON)
    render(<><Answerable id="mail" kind="mail-later" /><Offer id="star" /></>)
    expect(screen.queryByText('star')).toBeNull()
    fireEvent.click(screen.getByText('answer mail'))
    expect(promptAt('nudge-ended')).toBe(NOON)
    expect(screen.queryByText('star')).toBeNull()
    // Late the same evening, a focus computes the queue again: still held.
    setNudgeClock(() => LATE)
    act(() => { recomputeNudges() })
    expect(screen.queryByText('star')).toBeNull()
    // The next morning, the first time the queue is computed, it shows.
    setNudgeClock(() => MORNING)
    act(() => { window.dispatchEvent(new Event('focus')) })
    expect(screen.queryByText('star')).not.toBeNull()
  })

  it('a strip about right now is not held back', () => {
    setNudgeClock(() => NOON)
    const view = render(<><Answerable id="mail" kind="mail-later" /><Offer id="star" /></>)
    fireEvent.click(screen.getByText('answer mail'))
    expect(screen.queryByText('star')).toBeNull()
    act(() => { view.rerender(<><Answerable id="mail" kind="mail-later" /><Offer id="star" /><Offer id="ready-server" /></>) })
    expect(screen.queryByText('ready-server')).not.toBeNull()
    expect(screen.queryByText('star')).toBeNull()
  })

  it('the ready server strip answered starts the pause for the others too', () => {
    setNudgeClock(() => NOON)
    render(<><Answerable id="ready-server" kind="ready-server-later" /><Offer id="star" /></>)
    fireEvent.click(screen.getByText('answer ready-server'))
    expect(screen.queryByText('star')).toBeNull()
  })

  it('a strip on screen and unanswered stays: a skipped item, a fold, a pause from another window', () => {
    setNudgeClock(() => NOON)
    function Setup() {
      return useNudgeSlot('setup', true)
        ? <>
            <button onClick={() => markAnswered('setup-phone-skip', NOON)}>skip phone</button>
            <button onClick={() => markAnswered('setup-collapsed', NOON)}>fold</button>
          </>
        : null
    }
    render(<><Setup /><Offer id="star" /></>)
    fireEvent.click(screen.getByText('skip phone'))
    fireEvent.click(screen.getByText('fold'))
    expect(screen.queryByText('fold')).not.toBeNull()
    expect(promptAt('nudge-ended')).toBeUndefined()
    // Another window ended a turn later today; the daemon's copy arrives here.
    act(() => { hydratePrompts({ 'nudge-ended': NOON + 60_000 }); recomputeNudges() })
    expect(screen.queryByText('fold')).not.toBeNull()
  })

  it('the first-run question, answered, lets the setup strip in at once; the setup strip then starts the pause', () => {
    setNudgeClock(() => NOON)
    render(<>
      <Answerable id="setup" kind="setup-later" />
      <Answerable id="first-question" kind="offer-found-via-no" />
      <Offer id="star" />
    </>)
    expect(screen.queryByText('answer setup')).toBeNull()
    fireEvent.click(screen.getByText('answer first-question'))
    expect(screen.queryByText('answer setup')).not.toBeNull()
    expect(promptAt('nudge-ended')).toBeUndefined()
    fireEvent.click(screen.getByText('answer setup'))
    expect(promptAt('nudge-ended')).toBe(NOON)
    expect(screen.queryByText('star')).toBeNull()
  })

  it('the first-run question starts no pause, but waits out one already running', () => {
    expect(nudgeHeld('first-question', LATE, NOON)).toBe(true)
    expect(nudgeHeld('first-question', MORNING, NOON)).toBe(false)
  })

  it('a strip that leaves without an answer starts no pause', () => {
    setNudgeClock(() => NOON)
    const view = render(<><Offer id="mail" /><Offer id="star" /></>)
    act(() => { view.rerender(<><Offer id="mail" on={false} /><Offer id="star" /></>) })
    expect(screen.queryByText('star')).not.toBeNull()
    expect(promptAt('nudge-ended')).toBeUndefined()
  })

  it('a strip that won only before the daemon\'s pause arrived gives way', () => {
    setNudgeClock(() => NOON)
    render(<Offer id="star" />)
    expect(screen.queryByText('star')).not.toBeNull()
    act(() => { hydratePrompts({ 'nudge-ended': NOON - 60_000 }); recomputeNudges() })
    expect(screen.queryByText('star')).toBeNull()
  })

  it('the pause survives a reload of the stored answers', () => {
    setNudgeClock(() => NOON)
    const first = render(<><Answerable id="mail" kind="mail-later" /><Offer id="star" /></>)
    fireEvent.click(screen.getByText('answer mail'))
    first.unmount()
    // A reload: the page's own state is gone, the stored answers are not.
    resetNudgeSlots()
    setNudgeClock(() => LATE)
    const again = render(<Offer id="star" />)
    expect(screen.queryByText('star')).toBeNull()
    again.unmount()
    // A fresh browser tab: nothing local, the daemon's answers loaded.
    resetPrompts()
    resetNudgeSlots()
    hydratePrompts({ 'nudge-ended': NOON })
    setNudgeClock(() => LATE)
    const tab = render(<Offer id="star" />)
    expect(screen.queryByText('star')).toBeNull()
    tab.unmount()
    resetNudgeSlots()
    setNudgeClock(() => MORNING)
    render(<Offer id="star" />)
    expect(screen.queryByText('star')).not.toBeNull()
  })
})
