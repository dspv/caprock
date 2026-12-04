/**
 * Opening Mail puts the Mail strip away for good (`mail-done`), but it is not
 * an answer to whatever strip is on screen: it must not start the "one strip
 * a day" pause (lib/nudges.ts). Before the fix, a strip on screen when Mail
 * opened and then left the queue (the route changed, say) paused every other
 * strip until the next day although the person answered nothing.
 */
import { act, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { MailScreen, resetSampleLeft } from './MailScreen'
import { api, type State } from './mailApi'
import { isDue, markAnswered, promptAt, resetPrompts } from '@/lib/prompts'
import { resetNudgeSlots, setNudgeClock, useNudgeSlot } from '@/lib/nudges'

const NOON = new Date(2026, 11, 4, 12, 0).getTime()
const acct = { id: 1, name: 'Alex', email: 'alex@northwind.io', username: '', imap_host: '127.0.0.1', imap_port: 1, imap_tls: 'none', smtp_host: '127.0.0.1', smtp_port: 2, smtp_tls: 'none', color: '', signature: '', last_sync: 1, last_error: '' }
const sampleState: State = { accounts: [acct], folders: [], counts: { inbox: 0, unread: 0, flagged: 0 }, version: 3, sample: true }

beforeEach(() => {
  vi.restoreAllMocks()
  resetPrompts()
  resetNudgeSlots()
  resetSampleLeft()
  setNudgeClock(() => NOON)
  vi.spyOn(api, 'settings').mockResolvedValue({})
  vi.spyOn(api, 'list').mockResolvedValue([])
  vi.spyOn(api, 'oauthProviders').mockResolvedValue({})
  vi.spyOn(api, 'importSources').mockResolvedValue({ sources: [] })
  vi.spyOn(api, 'state').mockResolvedValue(sampleState)
})

/** A strip that takes the slot while `on`, and leaves without being answered. */
function Strip({ on }: { on: boolean }) {
  return useNudgeSlot('star', on) ? <p>the star strip</p> : null
}

function Page() {
  const [strip, setStrip] = useState(true)
  const [mail, setMail] = useState(false)
  return (
    <>
      <Strip on={strip} />
      <button onClick={() => setMail(true)}>open mail</button>
      <button onClick={() => setStrip(false)}>strip leaves</button>
      {mail && <MailScreen />}
    </>
  )
}

describe('opening Mail', () => {
  it('notes mail-done but starts no strip pause', async () => {
    render(<Page />)
    expect(screen.getByText('the star strip')).toBeTruthy()
    await act(async () => { screen.getByText('open mail').click() })
    await screen.findByText(/This is a sample inbox/)
    // Mail's own mark is kept, for good: the Mail strip never shows again.
    expect(promptAt('mail-done')).toBeTruthy()
    expect(isDue('mail-done', Date.now() + 3650 * 24 * 60 * 60 * 1000)).toBe(false)
    // The strip that was on screen leaves without an answer: no pause.
    act(() => { screen.getByText('strip leaves').click() })
    expect(promptAt('nudge-ended')).toBeUndefined()
  })

  it('an answer on the strip still starts the pause', () => {
    function Answered() {
      const [gone, setGone] = useState(false)
      return useNudgeSlot('star', !gone)
        ? <button onClick={() => { markAnswered('star-dismissed', NOON); setGone(true) }}>dismiss</button>
        : null
    }
    render(<Answered />)
    act(() => { screen.getByText('dismiss').click() })
    expect(promptAt('nudge-ended')).toBe(NOON)
  })
})
