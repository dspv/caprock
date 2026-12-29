/**
 * The user's other computers on this phone (hand-over 87): listed with
 * nothing scanned, paired with by itself, grey with why while off, and gone
 * when the computer that let this phone in takes it back.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { forgetMachine, machines, saveMachines } from './boot'
import { computerList, moreComputers, refreshComputers, whyOff } from './computers'
import type { Machine } from './transport'

const ID = (c: string) => c.repeat(43)
const [HOME, PC, MINI] = [ID('h'), ID('p'), ID('m')]
const home: Machine = { id: HOME, key: ID('k'), relay: 'wss://relay.example.dev', name: 'Laptop', token: 't-home' }
const json = (b: unknown, status = 200) => new Response(JSON.stringify(b), { status, headers: { 'content-type': 'application/json' } })
const linkOf = (id: string) => `https://app.example.dev/#/pair?r=${encodeURIComponent('wss://relay.example.dev')}&h=${id}&k=${ID('k')}&n=PC&c=123456`

function start() {
  saveMachines([home])
  localStorage.setItem('caprock.remote.current', HOME)
}
afterEach(() => localStorage.clear())

const pcOn = { id: PC, name: 'Win PC1', status: 'online' }
const miniOff = { id: MINI, name: 'Mini', status: 'offline' }

function world(answer: unknown, link = linkOf(PC)) {
  const asked: string[] = []
  const redeemed: unknown[] = []
  const close = vi.fn()
  const ask = async (path: string) => {
    asked.push(path)
    return path === '/v1/computers/mine' ? json(answer) : json({ link })
  }
  const open = (m: Machine) => ({ close, ask: async (path: string, init?: RequestInit) => { redeemed.push([m.id, path, JSON.parse(String(init?.body))]); return json({ token: 't-pc' }) } })
  return { asked, redeemed, close, ask, open }
}

describe('the user’s computers on this phone', () => {
  it('pairs with one that is on, over its own channel, and lists one that is off with why', async () => {
    start()
    const w = world({ allowed: true, computers: [pcOn, miniOff] })
    await refreshComputers(HOME, w.ask, 'iPhone', w.open)
    expect(w.redeemed).toEqual([[PC, '/v1/pair', { code: '123456', name: 'iPhone' }]])
    expect(w.close).toHaveBeenCalledTimes(1)
    expect(machines().find((m) => m.id === PC)).toMatchObject({ token: 't-pc', name: 'Win PC1', via: HOME })
    expect(computerList().map((c) => [c.name, c.paired, c.why])).toEqual([['Laptop', true, undefined], ['Win PC1', true, undefined], ['Mini', false, 'offline']])
    // Read again: nothing is paired twice.
    await refreshComputers(HOME, w.ask, 'iPhone', w.open)
    expect(w.redeemed).toHaveLength(1)
  })

  it('refuses a link to another computer than the one asked for', async () => {
    start()
    const w = world({ allowed: true, computers: [pcOn] }, linkOf(MINI))
    await refreshComputers(HOME, w.ask, 'iPhone', w.open)
    expect(w.redeemed).toEqual([])
    expect(machines()).toHaveLength(1)
    expect(computerList()[1]).toMatchObject({ id: PC, paired: false, why: 'its link could not be read' })
  })

  it('drops what came through the computer once it takes the phone back, and nothing paired by hand', async () => {
    start()
    saveMachines([home, { ...home, id: PC, token: 'a', via: HOME }, { ...home, id: MINI, token: 'b' }])
    const w = world({ allowed: false, computers: [], more: 2 })
    await refreshComputers(HOME, w.ask, 'iPhone', w.open)
    expect(machines().map((m) => m.id)).toEqual([HOME, MINI])
    expect(moreComputers()).toBe(2)
    expect(w.asked).toEqual(['/v1/computers/mine'])
  })

  it('leaves one forgotten on this phone forgotten', async () => {
    start()
    const w = world({ allowed: true, computers: [pcOn] })
    await refreshComputers(HOME, w.ask, 'iPhone', w.open)
    forgetMachine(PC)
    await refreshComputers(HOME, w.ask, 'iPhone', w.open)
    expect(w.redeemed).toHaveLength(1)
    expect(computerList().map((c) => c.id)).toEqual([HOME])
  })

  it('an older Caprock that has no such list changes nothing', async () => {
    start()
    saveMachines([home, { ...home, id: PC, token: 'a', via: HOME }])
    await refreshComputers(HOME, async () => json({}, 403), 'iPhone', world({}).open)
    expect(machines()).toHaveLength(2)
  })

  it('says why in a word or two', () => {
    expect([whyOff('online'), whyOff('offline'), whyOff('revoked'), whyOff('pending'), whyOff('')]).toEqual(['', 'offline', 'removed there', 'waits for Allow there', ''])
  })
})
