/**
 * The product-led surfaces' rules (lib/nudges.ts): who is eligible, how long a
 * dismissal lasts, and that only one offer is ever on screen.
 */
import { useState } from 'react'
import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { pickNudge, resetNudgeSlots, starEligible, teamEligible, useNudgeSlot, type NudgeId } from './nudges'
import { hydratePrompts, isDue, markAnswered, resetPrompts } from './prompts'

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
