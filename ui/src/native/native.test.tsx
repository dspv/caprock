import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

// The plugins' native halves do not exist under jsdom; nothing here may reach them.
vi.mock('@aparajita/capacitor-secure-storage', () => ({
  KeychainAccess: { whenUnlockedThisDeviceOnly: 1 },
  SecureStorage: { setKeyPrefix: vi.fn(), setSynchronize: vi.fn(), setDefaultKeychainAccess: vi.fn(), get: vi.fn(async () => null), set: vi.fn(), remove: vi.fn() },
}))
vi.mock('@aparajita/capacitor-biometric-auth', () => ({ BiometryType: { faceId: 2, touchId: 1 }, BiometricAuth: { checkBiometry: vi.fn(), authenticate: vi.fn() } }))
const app = vi.hoisted(() => ({ urlOpen: undefined as undefined | ((e: { url: string }) => void), launch: undefined as undefined | string, removed: 0 }))
vi.mock('@capacitor/app', () => ({
  App: {
    addListener: vi.fn(async (_name: string, fn: (e: { url: string }) => void) => {
      app.urlOpen = fn
      return { remove: async () => { app.removed++ } }
    }),
    getLaunchUrl: vi.fn(async () => (app.launch ? { url: app.launch } : undefined)),
  },
}))

import { isNativeApp, sellsHere } from './platform'
import { DEMO_KEY, NOT_A_LINK, OPENED_KEY, openOpenedLink, openPairLink, pairHash, sessionHash } from './pairing'
import { listenForOpenedLinks } from './opened'
import { startPhase, Welcome } from './NativeRoot'
import { roleWords } from './Settings'
import { scanFailure } from './scan'
import { errorCode } from './speech'
import { speechHint, speechSupport, speechWhere } from '@/lib/speech'
import { PhoneBar } from '@/components/PhoneBar'
import { resetNudgeSlots, useNudgeSlot } from '@/lib/nudges'

const KEY = 'A'.repeat(43)
const LINK = `https://m.caprock.dev/#/pair?r=wss%3A%2F%2Frelay.caprock.dev&h=${KEY}&k=${KEY}&c=123456&n=Studio`

function native(on: boolean) {
  const w = window as unknown as { Capacitor?: unknown }
  if (on) w.Capacitor = { isNativePlatform: () => true, getPlatform: () => 'ios' }
  else delete w.Capacitor
}

afterEach(() => native(false))

describe('the iOS app check', () => {
  it('is false on the web page and the desktop, true inside the app', () => {
    expect(isNativeApp()).toBe(false)
    expect(sellsHere()).toBe(true)
    native(true)
    expect(isNativeApp()).toBe(true)
    expect(sellsHere()).toBe(false)
  })
})

describe('pairing links', () => {
  it('keeps the #/pair part of a scanned or pasted link, and refuses anything else', () => {
    expect(pairHash(` ${LINK} `)).toBe(LINK.slice(LINK.indexOf('#')))
    expect(pairHash('https://example.com/#/pair?r=wss://x&h=short&k=short')).toBe('')
    expect(pairHash('hello')).toBe('')
  })

  it('starts on the page for a link, the demo when asked, else welcome or the page', () => {
    expect(startPhase({ demo: false, machines: 0, pairLink: true })).toBe('remote')
    expect(startPhase({ demo: true, machines: 2, pairLink: false })).toBe('demo')
    expect(startPhase({ demo: false, machines: 0, pairLink: false })).toBe('welcome')
    expect(startPhase({ demo: false, machines: 1, pairLink: false })).toBe('remote')
  })

  function fakeLoc() {
    return { pathname: '/index.html', replace: vi.fn(), reload: vi.fn() } as unknown as Location & { replace: ReturnType<typeof vi.fn>; reload: ReturnType<typeof vi.fn> }
  }

  function fakeHist() {
    return { replaceState: vi.fn() } as unknown as Pick<History, 'replaceState'> & { replaceState: ReturnType<typeof vi.fn> }
  }

  // Owner, 2026-11-15: a scanned code did nothing. In the app's web view
  // location.replace left the address unchanged, so the reload lost the link;
  // replaceState keeps it (checked in the iOS Simulator).
  it('puts the link in the address through replaceState, never location.replace, then reloads', () => {
    const loc = fakeLoc()
    const hist = fakeHist()
    expect(openPairLink(LINK, loc, hist)).toBe(true)
    expect(hist.replaceState).toHaveBeenCalledWith(null, '', LINK.slice(LINK.indexOf('#')))
    expect(loc.replace).not.toHaveBeenCalled()
    expect(loc.reload).toHaveBeenCalledOnce()
    const untouched = fakeHist()
    expect(openPairLink('https://example.com/', fakeLoc(), untouched)).toBe(false)
    expect(untouched.replaceState).not.toHaveBeenCalled()
  })

  function fakeStore(init: Record<string, string> = {}) {
    const m = new Map(Object.entries(init))
    return {
      m,
      getItem: (k: string) => m.get(k) ?? null,
      setItem: (k: string, v: string) => { m.set(k, v) },
      removeItem: (k: string) => { m.delete(k) },
    }
  }

  it('opens a link iOS opened the app with exactly as a scanned one, once, and leaves the demo', () => {
    const scanned = fakeHist()
    expect(openPairLink(LINK, fakeLoc(), scanned)).toBe(true)
    const opened = fakeLoc()
    const openedHist = fakeHist()
    const store = fakeStore({ [DEMO_KEY]: '1' })
    expect(openOpenedLink(LINK, opened, store, openedHist)).toBe(true)
    expect(openedHist.replaceState.mock.calls).toEqual(scanned.replaceState.mock.calls)
    expect(opened.reload).toHaveBeenCalledOnce()
    expect(store.m.get(OPENED_KEY)).toBe(LINK)
    expect(store.m.has(DEMO_KEY)).toBe(false)
    // After the reload iOS still reports the same launch link: it is not opened again.
    const again = fakeLoc()
    expect(openOpenedLink(LINK, again, store, fakeHist())).toBe(false)
    expect(again.reload).not.toHaveBeenCalled()
    // A new code from the computer is a new link.
    const next = LINK.replace('c=123456', 'c=654321')
    expect(openOpenedLink(next, fakeLoc(), store, fakeHist())).toBe(true)
  })

  it('ignores an opened link that is not a pairing link, and still opens one when storage is refused', () => {
    const loc = fakeLoc()
    const hist = fakeHist()
    const store = fakeStore()
    expect(openOpenedLink('https://m.caprock.dev/', loc, store, hist)).toBe(false)
    expect(openOpenedLink('https://m.caprock.dev/#/sessions', loc, store, hist)).toBe(false)
    expect(hist.replaceState).not.toHaveBeenCalled()
    expect(store.m.size).toBe(0)
    const refusing = { getItem: () => { throw new Error('no') }, setItem: () => {}, removeItem: () => {} }
    expect(openOpenedLink(LINK, loc, refusing, fakeHist())).toBe(true)
    expect(openOpenedLink(LINK, fakeLoc(), null, fakeHist())).toBe(true)
  })

  // `caprock new` prints this; tapped in Slack it opens the app (universal link).
  const SESSION = `https://m.caprock.dev/#/session/3f2a-1?machine=${KEY}&name=Studio`

  it('opens a session link iOS opened the app with at that session, once, and leaves the demo', () => {
    expect(sessionHash(SESSION)).toBe(`#/session/3f2a-1?machine=${KEY}&name=Studio`)
    expect(sessionHash('https://m.caprock.dev/#/session/3f2a-1')).toBe('') // no machine: not a session link
    const loc = fakeLoc()
    const hist = fakeHist()
    const store = fakeStore({ [DEMO_KEY]: '1' })
    expect(openOpenedLink(SESSION, loc, store, hist)).toBe(true)
    // The page reloads at the link; remote/boot's prepare() picks the machine.
    expect(hist.replaceState).toHaveBeenCalledWith(null, '', sessionHash(SESSION))
    expect(loc.reload).toHaveBeenCalledOnce()
    expect(store.m.get(OPENED_KEY)).toBe(SESSION)
    expect(store.m.has(DEMO_KEY)).toBe(false)
    const again = fakeLoc()
    expect(openOpenedLink(SESSION, again, store, fakeHist())).toBe(false)
    expect(again.reload).not.toHaveBeenCalled()
  })

  it('hands both a launch link and a link opened later to the same opener', async () => {
    app.launch = LINK
    const open = vi.fn()
    const stop = await listenForOpenedLinks(open)
    expect(open).toHaveBeenCalledWith(LINK)
    app.urlOpen?.({ url: 'https://m.caprock.dev/#/pair?x' })
    expect(open).toHaveBeenLastCalledWith('https://m.caprock.dev/#/pair?x')
    stop()
    expect(app.removed).toBe(1)
    app.launch = undefined
    const quiet = vi.fn()
    await listenForOpenedLinks(quiet)
    expect(quiet).not.toHaveBeenCalled()
  })

  it('tells a closed scanner from a refused camera', () => {
    expect(scanFailure({ code: 'OS-PLUG-BARC-0006' })).toEqual({ cancelled: true })
    expect('error' in scanFailure({ code: 'OS-PLUG-BARC-0007' })).toBe(true)
  })
})

describe('the first-launch screen', () => {
  it('offers pairing, the demo and a pasted link, and says a bad paste is not a link', () => {
    render(<Welcome />)
    expect(screen.getByText('Your coding agents, on your phone')).toBeTruthy()
    expect(screen.getByRole('button', { name: /Pair with your Mac/ })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Try it without a Mac' })).toBeTruthy()
    expect(screen.getByText(/connects to nothing/)).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Paste a link instead' }))
    fireEvent.change(screen.getByPlaceholderText('Paste the link'), { target: { value: 'not a link' } })
    fireEvent.click(screen.getByRole('button', { name: 'Pair' }))
    expect(screen.getByRole('alert').textContent).toBe(NOT_A_LINK)
  })
})

describe('settings words', () => {
  it('says what the role lets this phone do', () => {
    expect(roleWords('controller')).toBe('type, start, approve')
    expect(roleWords('viewer')).toBe('read only')
    expect(roleWords(undefined)).toBe('—')
  })
})

describe('voice in the app', () => {
  it('is offered without the Web Speech API, and says the words stay on the iPhone', () => {
    expect(speechWhere()).toBe("Your browser's speech service turns it into text.")
    native(true)
    expect(speechSupport()).toBe('ok')
    expect(speechWhere()).toMatch(/on this iPhone/)
    expect(speechHint('on-device-unavailable')).toMatch(/cannot recognise that language on its own/)
  })

  it('reads the plugin\'s failures as the codes the hints know', () => {
    expect(errorCode('Missing speech recognition permission.')).toBe('not-allowed')
    expect(errorCode('ON_DEVICE_RECOGNITION_UNAVAILABLE')).toBe('on-device-unavailable')
    expect(errorCode('KAFASSISTANTERRORDOMAIN_1110 No speech detected')).toBe('aborted-native')
  })
})

describe('nothing for sale in the app', () => {
  beforeEach(() => resetNudgeSlots())

  it('the phone bar has the app settings and no Get premium', () => {
    native(true)
    const link = { phase: 'live', attempt: 0, nextAt: 0, offlineSince: 0 } as unknown as Parameters<typeof PhoneBar>[0]['link']
    render(<PhoneBar link={link} heardAt={() => Date.now()} />)
    expect(screen.getByRole('link', { name: 'App settings' }).getAttribute('href')).toBe('#/app-settings')
    fireEvent.click(screen.getByRole('button', { name: 'More' }))
    expect(screen.queryByRole('menuitem', { name: /Get premium/ })).toBeNull()
  })

  it('a selling offer never wins the slot; others still do', () => {
    native(true)
    function Offer({ id }: { id: 'teams-nudge' | 'star' }) {
      return useNudgeSlot(id, true) ? <p>{id}</p> : null
    }
    const { unmount } = render(<Offer id="teams-nudge" />)
    expect(screen.queryByText('teams-nudge')).toBeNull()
    unmount()
    render(<Offer id="star" />)
    expect(screen.getByText('star')).toBeTruthy()
  })
})
