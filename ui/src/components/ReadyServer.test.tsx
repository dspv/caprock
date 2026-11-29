import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { ReadyServer, ServerOrderRows, continueLabel, orderError, orderRows, orderStops, priceLine, yearlyOffered } from './ReadyServer'
import { monthsFree, orderApi, orderLine, preparing, serverPrice, type ServerOrder, type ServerSize } from '@/lib/machines'
import { ApiError } from '@/lib/api'
import * as nudges from '@/lib/nudges'

const SIZES: ServerSize[] = [{ id: '24', memory: '24 GB', price_usd: 39, year_usd: 390 }, { id: '48', memory: '48 GB', price_usd: 59, year_usd: 590 }]
const ID = 'a'.repeat(32)
const order = (over: Partial<ServerOrder> = {}): ServerOrder => ({ id: ID, size: '24', status: 'booting', created_at: 1, expires_at: 2, ...over })

describe('Get a ready server (ADR-114)', () => {
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
  })

  it('shows both sizes with the prices the daemon names, and says what Continue sends', () => {
    render(<ReadyServer sizes={SIZES} onOrdered={() => {}} />)
    fireEvent.click(screen.getByRole('button', { name: 'Get a ready server' }))
    const sizes = document.querySelector('[data-ready-server-sizes]')!.textContent!
    expect(sizes).toContain('24 GB of memory')
    expect(sizes).toContain('$39 / month')
    expect(sizes).toContain('$59 / month')
    // Monthly is the default, Yearly one click away with what it saves.
    expect(document.querySelector('[data-ready-server-period-option="month"]')!.getAttribute('aria-checked')).toBe('true')
    expect(document.querySelector('[data-ready-server-period-option="year"]')!.textContent).toBe('Yearly2 months free')
    expect(screen.getByRole('button', { name: /^Continue to payment/ }).textContent).toBe('Continue to payment · $39 a month')
    const sends = document.querySelector('[data-ready-server-sends]')!.textContent!
    expect(sends).toContain('caprock.dev')
    expect(sends).toContain('deletes it')
    expect(sends).toContain('never go there')
  })

  it('orders the size picked, opens Stripe and says the server joins by itself', async () => {
    const made = vi.spyOn(orderApi, 'order').mockResolvedValue({ id: ID, size: '48', pay_url: `https://buy.stripe.com/x?client_reference_id=server-48-${ID}`, expires_at: 3 })
    const opened = vi.spyOn(nudges, 'openExternal').mockImplementation(() => {})
    const onOrdered = vi.fn()
    render(<ReadyServer sizes={SIZES} onOrdered={onOrdered} />)
    fireEvent.click(screen.getByRole('button', { name: 'Get a ready server' }))
    fireEvent.click(document.querySelector('[data-ready-server-size="48"]')!)
    fireEvent.click(screen.getByRole('button', { name: /^Continue to payment/ }))
    await screen.findByText('Finish paying on Stripe')
    expect(made).toHaveBeenCalledWith('48', 'month')
    expect(opened).toHaveBeenCalledWith(`https://buy.stripe.com/x?client_reference_id=server-48-${ID}`)
    expect(onOrdered).toHaveBeenCalled()
    expect((document.querySelector('[data-ready-server-pay]') as HTMLAnchorElement).href).toContain('buy.stripe.com')
    expect(document.body.textContent).toContain('joins this computer by itself')
  })

  it('switches both cards to the yearly price, names the charge on Continue, and orders a year', async () => {
    const made = vi.spyOn(orderApi, 'order').mockResolvedValue({ id: ID, size: '24', period: 'year', pay_url: `https://buy.stripe.com/y?client_reference_id=server-24-${ID}`, expires_at: 3 })
    vi.spyOn(nudges, 'openExternal').mockImplementation(() => {})
    render(<ReadyServer sizes={SIZES} onOrdered={() => {}} />)
    fireEvent.click(screen.getByRole('button', { name: 'Get a ready server' }))
    fireEvent.click(document.querySelector('[data-ready-server-period-option="year"]')!)
    const prices = [...document.querySelectorAll('[data-ready-server-price]')].map((p) => p.textContent)
    expect(prices).toEqual(['$390 / year$32.50 a month · 2 months free', '$590 / year$49.17 a month · 2 months free'])
    expect(screen.getByRole('button', { name: /^Continue to payment/ }).textContent).toBe('Continue to payment · $390 a year')
    fireEvent.click(document.querySelector('[data-ready-server-size="48"]')!)
    expect(screen.getByRole('button', { name: /^Continue to payment/ }).textContent).toBe('Continue to payment · $590 a year')
    fireEvent.click(document.querySelector('[data-ready-server-size="24"]')!)
    fireEvent.click(screen.getByRole('button', { name: /^Continue to payment/ }))
    await screen.findByText('Finish paying on Stripe')
    expect(made).toHaveBeenCalledWith('24', 'year')
  })

  it('offers only monthly when the daemon names no yearly price', () => {
    const old = SIZES.map(({ year_usd: _y, ...s }) => s)
    render(<ReadyServer sizes={old} onOrdered={() => {}} />)
    fireEvent.click(screen.getByRole('button', { name: 'Get a ready server' }))
    expect(document.querySelector('[data-ready-server-period]')).toBeNull()
    expect(yearlyOffered(old)).toBe(false)
    expect(serverPrice(old[0]!, 'year')).toEqual({ price: '$39 / month', charge: '$39 a month' })
    expect(monthsFree(SIZES)).toBe(2)
    expect(continueLabel(undefined, 'year')).toBe('Continue to payment')
  })

  it('says plainly when ready servers are not on sale', async () => {
    vi.spyOn(orderApi, 'order').mockRejectedValue(new ApiError(503, '503', { error: 'ready servers are not on sale yet' }))
    render(<ReadyServer sizes={SIZES} onOrdered={() => {}} />)
    fireEvent.click(screen.getByRole('button', { name: 'Get a ready server' }))
    fireEvent.click(screen.getByRole('button', { name: /^Continue to payment/ }))
    expect((await screen.findByRole('alert')).textContent).toContain('not on sale yet')
    expect(orderError(new ApiError(409, '409', { error: 'a ready server is being prepared already' }))).toContain('being prepared')
    expect(priceLine(SIZES[0]!)).toBe('$39 a month')
  })

  it('gives each order on its way a row that says where it is, and none once it joined', () => {
    const orders = [
      order({ id: '1', status: 'waiting_payment', pay_url: 'https://buy.stripe.com/x' }),
      order({ id: '2', status: 'creating' }),
      order({ id: '3', status: 'running' }),
      order({ id: '4', status: 'failed', reason: 'the hosting company refused it' }),
      order({ id: '5', status: 'joined', machine: 'm1', stops_at: 1_900_000_000 }),
      order({ id: '6', status: 'expired' }),
    ]
    render(<ul><ServerOrderRows orders={orders} onChanged={() => {}} /></ul>)
    const rows = [...document.querySelectorAll('[data-server-order]')].map((r) => r.getAttribute('data-server-order'))
    expect(rows).toEqual(['1', '2', '3', '4'])
    expect(document.querySelector('[data-server-order="1"] [data-server-order-pay]')).not.toBeNull()
    expect(document.querySelector('[data-server-order="1"] [data-server-order-drop]')!.textContent).toBe('Cancel')
    // A paid server on its way cannot be cancelled from here.
    expect(document.querySelector('[data-server-order="2"] [data-server-order-drop]')).toBeNull()
    expect(document.querySelector('[data-server-order="4"] [data-server-order-drop]')!.textContent).toBe('Dismiss')
    expect(document.querySelector('[data-server-order="4"]')!.textContent).toContain('the hosting company refused it')
    expect(orderStops(orders, 'm1')).toBe(1_900_000_000)
    expect(orderStops(orders, 'm2')).toBeUndefined()
    expect(orderRows(orders)).toHaveLength(4)
  })

  it('reads every status in words, and polls only while one is on its way', () => {
    for (const s of ['waiting_payment', 'creating', 'booting', 'running', 'failed', 'stopped', 'unknown', 'joined', 'expired', 'key_lost'] as const) {
      expect(orderLine(order({ status: s })).length).toBeGreaterThan(5)
    }
    expect(preparing({ status: 'running' })).toBe(true)
    expect(preparing({ status: 'joined' })).toBe(false)
    expect(preparing({ status: 'failed' })).toBe(false)
  })

  it('drops an unpaid order on Cancel', async () => {
    const drop = vi.spyOn(orderApi, 'drop').mockResolvedValue({ dropped: true })
    const onChanged = vi.fn()
    render(<ul><ServerOrderRows orders={[order({ status: 'waiting_payment' })]} onChanged={onChanged} /></ul>)
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    await vi.waitFor(() => expect(onChanged).toHaveBeenCalled())
    expect(drop).toHaveBeenCalledWith(ID)
  })
})
