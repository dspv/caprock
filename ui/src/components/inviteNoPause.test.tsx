/**
 * Sending Caprock to a colleague keeps `invite-used`, which lets the team
 * question be asked once (lib/offer.ts), but it is not an answer to whatever
 * strip is on screen: it must not start the "one strip a day" pause
 * (lib/nudges.ts). Written with markAnswered, a strip on screen when the
 * invite was copied or shared, and that then left the queue, paused every
 * other strip until the next day although the person answered nothing.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { InviteSetting } from './InviteColleague'
import { isDue, promptAt, resetPrompts } from '@/lib/prompts'
import { resetNudgeSlots, setNudgeClock, useNudgeSlot } from '@/lib/nudges'

const NOON = new Date(2026, 11, 4, 12, 0).getTime()
const nav = navigator as unknown as Record<string, unknown>
const orig = { share: nav.share, canShare: nav.canShare, clipboard: Object.getOwnPropertyDescriptor(navigator, 'clipboard') }

beforeEach(() => {
  resetPrompts()
  resetNudgeSlots()
  setNudgeClock(() => NOON)
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: vi.fn(async () => {}) } })
  vi.stubGlobal('fetch', vi.fn(() => Promise.reject(new Error('no network here'))))
})
afterEach(() => {
  nav.share = orig.share
  nav.canShare = orig.canShare
  if (orig.clipboard) Object.defineProperty(navigator, 'clipboard', orig.clipboard)
  else delete nav.clipboard
  vi.unstubAllGlobals()
})

/** A strip that takes the slot while `on`, and leaves without being answered. */
function Strip({ on }: { on: boolean }) {
  return useNudgeSlot('star', on) ? <p>the star strip</p> : null
}

function Page() {
  const [strip, setStrip] = useState(true)
  return (
    <>
      <Strip on={strip} />
      <InviteSetting />
      <button onClick={() => setStrip(false)}>strip leaves</button>
    </>
  )
}

describe('sending Caprock to a colleague', () => {
  it('copied: notes invite-used but starts no strip pause', async () => {
    nav.share = undefined
    render(<Page />)
    expect(screen.getByText('the star strip')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Copy link and message' }))
    await waitFor(() => expect(promptAt('invite-used')).toBeTruthy())
    expect(isDue('invite-used', Date.now() + 3650 * 24 * 60 * 60 * 1000)).toBe(false)
    act(() => { screen.getByText('strip leaves').click() })
    expect(promptAt('nudge-ended')).toBeUndefined()
  })

  it('shared: notes invite-used but starts no strip pause', async () => {
    nav.canShare = () => true
    nav.share = async () => {}
    render(<Page />)
    fireEvent.click(screen.getByRole('button', { name: 'Share…' }))
    await waitFor(() => expect(promptAt('invite-used')).toBeTruthy())
    act(() => { screen.getByText('strip leaves').click() })
    expect(promptAt('nudge-ended')).toBeUndefined()
  })
})
