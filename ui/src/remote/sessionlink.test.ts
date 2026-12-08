import { beforeEach, describe, expect, it } from 'vitest'
import { DEVICE_TOKEN_KEY, currentId, currentMachine, dismissUnpairedLink, machines, parseSessionLink, prepare, saveMachines, unpairedLink } from './boot'
import type { Machine } from './transport'

// The link `caprock new` prints (internal/remote.SessionLink).
const studio = 'S'.repeat(43)
const laptop = 'L'.repeat(43)
const unknown = 'U'.repeat(43)
const sessionLink = (machine: string, extra = '') => `#/session/3f2a-1?machine=${machine}&name=studio${extra}`

function fakeLocation(hash: string) {
  const loc = { hash, pathname: '/', href: `https://m.caprock.dev/${hash}` } as Location
  const hist = {
    replaceState: (_s: unknown, _t: string, url: string) => {
      loc.hash = url.slice(url.indexOf('#'))
    },
  } as unknown as History
  return { loc, hist }
}

const machine = (id: string, name: string, token: string): Machine => ({ id, key: 'k'.repeat(43), relay: 'wss://relay.example', name, token })

describe('a session link', () => {
  it('names the session, the machine and its name, and keeps the session screen’s own parameters', () => {
    expect(parseSessionLink(sessionLink(studio))).toEqual({ session: '3f2a-1', machine: studio, name: 'studio', hash: '#/session/3f2a-1' })
    expect(parseSessionLink(sessionLink(studio, '&tab=terminal'))?.hash).toBe('#/session/3f2a-1?tab=terminal')
    expect(parseSessionLink(`#/session/a%20b?machine=${studio}`)).toEqual({ session: 'a b', machine: studio, name: '', hash: '#/session/a%20b' })
  })

  it('is not a plain session address, a pairing link, or a machine that is not an id', () => {
    expect(parseSessionLink('#/session/3f2a-1')).toBeNull()
    expect(parseSessionLink('#/session/3f2a-1?tab=terminal')).toBeNull()
    expect(parseSessionLink(`#/session/?machine=${studio}`)).toBeNull()
    expect(parseSessionLink('#/session/x?machine=short')).toBeNull()
    expect(parseSessionLink(`#/pair?h=${studio}`)).toBeNull()
    expect(parseSessionLink(`#/m/x/session/y?machine=${studio}`)).toBeNull()
  })
})

describe('opening a session link', () => {
  beforeEach(() => {
    localStorage.clear()
    dismissUnpairedLink()
  })

  it('on the current machine goes straight to the session', () => {
    saveMachines([machine(studio, 'studio', 'tok-s')])
    localStorage.setItem('caprock.remote.current', studio)
    const { loc, hist } = fakeLocation(sessionLink(studio))
    expect(prepare(loc, hist)?.id).toBe(studio)
    expect(loc.hash).toBe('#/session/3f2a-1')
    expect(localStorage.getItem(DEVICE_TOKEN_KEY)).toBe('tok-s')
    expect(unpairedLink()).toBeNull()
  })

  it('on another paired machine selects it first, and keeps the token the current one had', () => {
    saveMachines([machine(laptop, 'laptop', ''), machine(studio, 'studio', 'tok-s')])
    localStorage.setItem('caprock.remote.current', laptop)
    localStorage.setItem(DEVICE_TOKEN_KEY, 'tok-l') // only where the dashboard reads it
    const { loc, hist } = fakeLocation(sessionLink(studio, '&tab=terminal'))
    expect(prepare(loc, hist)?.id).toBe(studio)
    expect(currentId()).toBe(studio)
    expect(loc.hash).toBe('#/session/3f2a-1?tab=terminal')
    expect(localStorage.getItem(DEVICE_TOKEN_KEY)).toBe('tok-s')
    expect(machines().find((m) => m.id === laptop)?.token).toBe('tok-l')
    expect(unpairedLink()).toBeNull()
  })

  it('for a machine this phone does not know says so, and leaves the current machine as it was', () => {
    saveMachines([machine(laptop, 'laptop', 'tok-l')])
    localStorage.setItem('caprock.remote.current', laptop)
    const { loc, hist } = fakeLocation(sessionLink(unknown))
    expect(prepare(loc, hist)?.id).toBe(laptop)
    expect(loc.hash).toBe('#/')
    expect(unpairedLink()).toEqual({ name: 'studio', session: '3f2a-1', href: `https://m.caprock.dev/${sessionLink(unknown)}` })
    expect(localStorage.getItem(DEVICE_TOKEN_KEY)).toBe('tok-l')
    dismissUnpairedLink()
    expect(unpairedLink()).toBeNull()
  })

  it('on a phone with no machine at all still says which computer', () => {
    const { loc, hist } = fakeLocation(sessionLink(unknown))
    expect(prepare(loc, hist)).toBeUndefined()
    expect(currentMachine()).toBeUndefined()
    expect(unpairedLink()?.name).toBe('studio')
  })
})
