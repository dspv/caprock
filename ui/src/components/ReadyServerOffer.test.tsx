/**
 * The ready server banner (ADR-114, amended 2026-11-29): only on the daemon's
 * yes, its small line the measured reason alone; See how it works is a short,
 * large dialog: three steps, the period switch and the two sizes with the
 * recommended one marked, the same order Get a ready server makes, and the
 * site page in the browser; Remind me later is three days, Not now two weeks.
 */
import { fireEvent, render, screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { HOW_IT_WORKS_URL, ReadyServerStrip, offerShown } from './ReadyServerOffer'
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
  it('names the measured reason and opens how it works, ordering the recommended size', async () => {
    mock(YES)
    const order = vi.spyOn(orderApi, 'order').mockResolvedValue({ id: ID, size: '48', pay_url: `https://buy.stripe.com/x?client_reference_id=server-48-${ID}`, expires_at: 1 })
    const opened = vi.spyOn(nudges, 'openExternal').mockImplementation(() => {})
    render(<ReadyServerStrip now={NOW} />)
    const banner = await screen.findByRole('region', { name: 'A ready server' })
    expect(banner.querySelector('.bn-line')!.textContent).toBe(WHY)
    expect(banner.textContent).not.toMatch(/pilot|coming soon|not built/i)
    fireEvent.click(within(banner).getByText('See how it works'))
    const dialog = await screen.findByRole('dialog', { name: 'A ready server' })
    expect(dialog.querySelectorAll('[data-ready-offer-steps] li')).toHaveLength(3)
    expect(dialog.querySelector('[data-ready-offer-steps]')!.textContent).toContain('Pay on Stripe')
    const site = within(dialog).getByRole('link', { name: 'How it works, and prices compared' })
    expect(site.getAttribute('href')).toBe(HOW_IT_WORKS_URL)
    expect(site.getAttribute('target')).toBe('_blank')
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
    expect(opened).toHaveBeenCalledWith(`https://buy.stripe.com/x?client_reference_id=server-48-${ID}`)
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
