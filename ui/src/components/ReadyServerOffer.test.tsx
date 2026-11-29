/**
 * The ready server banner (ADR-114, amended 2026-11-29 and 2026-11-30): only
 * on the daemon's yes; its title the benefit with the recommended size, its
 * small line the measured reason and the price hook; Details and price… opens
 * a short, large dialog (three doubts answered, the period switch and the two
 * sizes with the recommended one marked, the same order Get a ready server
 * makes); How it works, a tinted button in the banner and an outlined one in
 * the dialog, opens the site page in the browser with the recommendation in
 * the fragment; Remind me later is three days, Not now two weeks.
 */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { HOW_IT_WORKS_URL, ReadyServerStrip, fromPrice, howItWorksUrl, offerShown, offerTitle } from './ReadyServerOffer'
import { orderApi, type ServerAdvice } from '@/lib/machines'
import { resetPrompts } from '@/lib/prompts'
import * as nudges from '@/lib/nudges'

const NOW = Date.parse('2026-11-29T12:00:00Z')
const DAY = 24 * 60 * 60 * 1000
const ID = 'b'.repeat(32)
const WHY = 'Memory ran short on 4 of the last 7 days.'
const STATS: ServerAdvice['stats'] = { days: 7, minutes: 6000, peak_agents: 7, typical_agents: 5, peak_agent_bytes: 13 * 2 ** 30, short_times: 6, short_minutes: 41 }
const YES: ServerAdvice = { stats: STATS, recommend: '48', reason: 'You usually run 5–7 agents at once …', suggest: true, suggest_reason: WHY }

function mock(advice: ServerAdvice) {
  vi.spyOn(orderApi, 'advice').mockResolvedValue(advice)
  vi.spyOn(orderApi, 'list').mockResolvedValue({ sizes: [{ id: '24', memory: '24 GB', price_usd: 39, year_usd: 390 }, { id: '48', memory: '48 GB', price_usd: 59, year_usd: 590 }], orders: [] })
}

const settle = () => new Promise((r) => setTimeout(r, 20))

beforeEach(() => { resetPrompts(); nudges.resetNudgeSlots(); vi.restoreAllMocks() })

describe('ReadyServerStrip', () => {
  it('names the benefit, the measured reason and the price; Details and price… opens the dialog, whose How it works opens the site; it orders the recommended size', async () => {
    mock(YES)
    const order = vi.spyOn(orderApi, 'order').mockResolvedValue({ id: ID, size: '48', pay_url: `https://buy.stripe.com/x?client_reference_id=server-48-${ID}`, expires_at: 1 })
    const opened = vi.spyOn(nudges, 'openExternal').mockImplementation(() => {})
    render(<ReadyServerStrip now={NOW} />)
    const banner = await screen.findByRole('region', { name: 'A ready server' })
    expect(banner.querySelector('.bn-title')!.textContent).toMatch(/^Give your agents 48 GB and keep this (Mac|computer) fast$/)
    expect(banner.querySelector('[data-ready-offer-why]')!.textContent).toBe(WHY)
    await waitFor(() => expect(banner.querySelector('.bn-line')!.textContent).toBe(`${WHY} From $39 a month, cancel any time.`))
    expect(banner.textContent).not.toMatch(/pilot|coming soon|not built/i)
    // Three controls: Details and price…, Remind me later, Not now; no site button on the banner.
    expect(banner.querySelectorAll('button')).toHaveLength(3)
    expect(within(banner).queryByText('How it works')).toBeNull()
    fireEvent.click(within(banner).getByRole('button', { name: 'Details and price…' }))
    const dialog = await screen.findByRole('dialog', { name: 'A ready server' })
    expect(dialog.querySelector('h2')!.textContent).toMatch(/^Give your agents 48 GB\. Keep this (Mac|computer) fast\.$/)
    expect(dialog.querySelectorAll('[data-ready-offer-points] li')).toHaveLength(3)
    expect(dialog.querySelector('[data-ready-offer-points]')!.textContent).toContain('Cancel any time')
    fireEvent.click(within(dialog).getByRole('button', { name: /How it works and prices compared/ }))
    expect(opened).toHaveBeenLastCalledWith(`${HOW_IT_WORKS_URL}#for=48&agents=7&short=4of7`)
    await within(dialog).findByText('Recommended for you')
    expect(dialog.querySelector('[data-ready-server-size="48"]')!.getAttribute('aria-checked')).toBe('true')
    expect(dialog.querySelector('[data-ready-server-size="24"]')!.textContent).toContain('$39 / month')
    const sends = dialog.querySelector('[data-ready-offer-sends]')!
    expect(sends.tagName).toBe('DETAILS')
    expect(sends.querySelector('summary')!.textContent).toBe('What is sent')
    expect(sends.textContent).toMatch(/caprock\.dev the size, monthly or yearly, an order number and the server’s setup script/)
    expect(sends.textContent).toContain('Your sessions and files never go there')
    expect(within(dialog).getByRole('button', { name: /^Continue to payment/ }).textContent).toBe('Continue to payment · $59 a month')
    // Yearly keeps the recommended size picked, and the button names the year's charge.
    fireEvent.click(dialog.querySelector('[data-ready-server-period-option="year"]')!)
    expect(dialog.querySelector('[data-ready-server-size="48"]')!.getAttribute('aria-checked')).toBe('true')
    expect(dialog.querySelector('[data-ready-server-size="48"]')!.textContent).toContain('$590 / year')
    fireEvent.click(within(dialog).getByRole('button', { name: 'Continue to payment · $590 a year' }))
    await within(dialog).findByText('Finish paying on Stripe')
    expect(order).toHaveBeenCalledWith('48', 'year')
    expect(opened).toHaveBeenLastCalledWith(`https://buy.stripe.com/x?client_reference_id=server-48-${ID}`)
  })

  it('carries only a known size and small whole numbers in the fragment', () => {
    expect(howItWorksUrl(undefined)).toBe(HOW_IT_WORKS_URL)
    expect(howItWorksUrl({ ...YES, recommend: undefined })).toBe(HOW_IT_WORKS_URL)
    expect(howItWorksUrl({ ...YES, recommend: '96' })).toBe(HOW_IT_WORKS_URL)
    expect(howItWorksUrl({ ...YES, suggest_reason: undefined })).toBe(`${HOW_IT_WORKS_URL}#for=48&agents=7`)
    expect(howItWorksUrl({ ...YES, stats: { ...STATS, peak_agents: 0 } })).toBe(`${HOW_IT_WORKS_URL}#for=48&short=4of7`)
    expect(new URL(howItWorksUrl(YES)).search).toBe('?ref=app')
  })

  it('says a server, not a size, with too little history to recommend one', () => {
    expect(offerTitle({ ...YES, recommend: undefined }, 'Mac')).toBe('Give your agents a server and keep this Mac fast')
    expect(fromPrice(undefined)).toBe('')
    expect(fromPrice([{ id: '48', memory: '48 GB', price_usd: 59 }, { id: '24', memory: '24 GB', price_usd: 39 }])).toBe('From $39 a month')
  })

  it('says nothing without the daemon’s yes', async () => {
    mock({ ...YES, suggest: false, suggest_reason: undefined })
    const { container } = render(<ReadyServerStrip now={NOW} />)
    await settle()
    expect(container.textContent).toBe('')
    expect(offerShown({ ...YES, suggest_reason: '' }, true)).toBe(false)
    expect(offerShown(YES, false)).toBe(false)
    expect(offerShown(YES, true)).toBe(true)
  })

  it('stays away for two weeks once Not now is pressed', async () => {
    mock(YES)
    const first = render(<ReadyServerStrip now={NOW} />)
    fireEvent.click(await screen.findByText('Not now'))
    first.unmount()
    const later = render(<ReadyServerStrip now={NOW + 13 * DAY} />)
    await settle()
    expect(later.container.textContent).toBe('')
    later.unmount()
    render(<ReadyServerStrip now={NOW + 15 * DAY} />)
    expect(await screen.findByRole('region', { name: 'A ready server' })).toBeTruthy()
  })

  it('stays away for three days once Remind me later is pressed', async () => {
    mock(YES)
    const first = render(<ReadyServerStrip now={NOW} />)
    fireEvent.click(await screen.findByText('Remind me later'))
    first.unmount()
    const soon = render(<ReadyServerStrip now={NOW + 2 * DAY} />)
    await settle()
    expect(soon.container.textContent).toBe('')
    soon.unmount()
    render(<ReadyServerStrip now={NOW + 4 * DAY} />)
    expect(await screen.findByRole('region', { name: 'A ready server' })).toBeTruthy()
  })
})
