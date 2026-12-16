import { describe, expect, it } from 'vitest'
import { JUMP_CODES, JUMP_PREFIXES, JUMP_SINGLES, assignJumpCodes, jumpMode, jumpStep, narrowJump, startJump, stopJump } from './tabjump'
import { JUMP_KEY, SHORTCUTS, keys, matchAppShortcut, ownsTerminalKey, type KeyLike } from './appkeys'

const ids = (n: number, from = 0) => Array.from({ length: n }, (_, i) => `t${i + from}`)
const ev = (code: string, key: string, mods: Partial<KeyLike> = {}): KeyLike => ({ code, key, metaKey: false, ctrlKey: false, shiftKey: false, altKey: false, ...mods })
const letter = (l: string, mods: Partial<KeyLike> = {}) => ev(`Key${l.toUpperCase()}`, l, mods)

describe('jump letters: which tab gets which', () => {
  it('gives the home row first, never a letter that reads as a digit alone', () => {
    const c = assignJumpCodes({}, ids(9))
    expect(ids(9).map((id) => c[id])).toEqual([...'asdfghjkl'])
    for (const d of ['o', 'i', 'z']) expect(JUMP_SINGLES).not.toContain(d)
    // A prefix letter is never a whole hint, so typing it only narrows.
    for (const p of JUMP_PREFIXES) expect(JUMP_CODES).not.toContain(p)
  })

  it('keeps a tab its letter while others close and open (sticky), and reuses a freed one', () => {
    const first = assignJumpCodes({}, ids(5))
    expect(first.t3).toBe('f')
    // t1 (s) closes: everyone else keeps theirs.
    const closed = assignJumpCodes(first, ['t0', 't2', 't3', 't4'])
    expect(closed).toEqual({ t0: 'a', t2: 'd', t3: 'f', t4: 'g' })
    // A new tab takes the freed s, not the next unused letter.
    const opened = assignJumpCodes(closed, ['t0', 't2', 't3', 't4', 'new'])
    expect(opened.new).toBe('s')
    // A drag reorders the strip; the letters stay with their tabs.
    const dragged = assignJumpCodes(opened, ['t4', 'new', 't0', 't3', 't2'])
    expect(dragged).toBe(opened)
  })

  it('returns the same record when nothing changed, so nothing is saved for nothing', () => {
    const c = assignJumpCodes({}, ids(3))
    expect(assignJumpCodes(c, ids(3))).toBe(c)
  })

  it('drops a stored hint that is not a hint any more, or a duplicate', () => {
    expect(assignJumpCodes({ t0: 'o', t1: 'a', t2: 'a' }, ids(3))).toEqual({ t1: 'a', t0: 's', t2: 'd' })
  })

  it('goes to two letters past the single ones, with no hint the start of another', () => {
    const n = JUMP_SINGLES.length + 10
    const c = assignJumpCodes({}, ids(n))
    const all = Object.values(c)
    expect(new Set(all).size).toBe(n)
    expect(c[`t${JUMP_SINGLES.length}`]).toBe('xa')
    for (const a of all) for (const b of all) if (a !== b) expect(b.startsWith(a), `${a} starts ${b}`).toBe(false)
  })

  it('gives every one of 30 tabs a hint, prefix-free', () => {
    const c = assignJumpCodes({}, ids(30))
    expect(Object.keys(c)).toHaveLength(30)
    const all = Object.values(c)
    for (const a of all) for (const b of all) if (a !== b) expect(b.startsWith(a)).toBe(false)
  })
})

describe('jump letters: the keys while they are shown', () => {
  const codes = new Map([['A', 'a'], ['S', 's'], ['X1', 'xa'], ['X2', 'xs']])

  it('a letter brings its tab', () => {
    expect(jumpStep(letter('s'), '', codes)).toEqual({ kind: 'focus', tabId: 'S' })
    // Shift is fine: the letter is the key's code, on any layout.
    expect(jumpStep(letter('S', { shiftKey: true }), '', codes)).toEqual({ kind: 'focus', tabId: 'S' })
    expect(jumpStep(ev('KeyA', 'α'), '', codes)).toEqual({ kind: 'focus', tabId: 'A' })
  })

  it('the first of two letters narrows, the second brings the tab', () => {
    expect(jumpStep(letter('x'), '', codes)).toEqual({ kind: 'narrow', typed: 'x' })
    expect(jumpStep(letter('s'), 'x', codes)).toEqual({ kind: 'focus', tabId: 'X2' })
  })

  it('Esc, a letter no tab has, or any other key puts them away, and is swallowed', () => {
    expect(jumpStep(ev('Escape', 'Escape'), '', codes)).toEqual({ kind: 'cancel', pass: false })
    expect(jumpStep(letter('q'), '', codes)).toEqual({ kind: 'cancel', pass: false })
    expect(jumpStep(ev('Digit1', '1'), '', codes)).toEqual({ kind: 'cancel', pass: false })
    expect(jumpStep(ev('Enter', 'Enter'), '', codes)).toEqual({ kind: 'cancel', pass: false })
    expect(jumpStep(ev('Space', ' '), '', codes)).toEqual({ kind: 'cancel', pass: false })
  })

  it('a chord puts them away and goes on to do what it does', () => {
    expect(jumpStep(letter('k', { metaKey: true }), '', codes)).toEqual({ kind: 'cancel', pass: true })
    expect(jumpStep(letter('t', { ctrlKey: true, shiftKey: true }), '', codes)).toEqual({ kind: 'cancel', pass: true })
    // The mode's own chord only puts them away.
    expect(jumpStep(ev('Space', ' ', { metaKey: true, shiftKey: true }), '', codes, true)).toEqual({ kind: 'cancel', pass: false })
  })

  it('a modifier pressed alone waits', () => {
    for (const k of ['Shift', 'Meta', 'Control', 'Alt']) expect(jumpStep(ev(`${k}Left`, k), '', codes)).toEqual({ kind: 'ignore' })
  })

  it('the shared store starts, narrows and stops', () => {
    startJump(codes)
    expect(jumpMode()).toMatchObject({ on: true, typed: '' })
    narrowJump('x')
    expect(jumpMode()).toMatchObject({ on: true, typed: 'x' })
    stopJump()
    expect(jumpMode()).toEqual({ on: false })
  })
})

describe(`${JUMP_KEY}: the chord, on every OS (rule 12)`, () => {
  it('is listed and spelled per OS', () => {
    expect(SHORTCUTS.some(([k]) => k === JUMP_KEY)).toBe(true)
    expect(keys(JUMP_KEY, true)).toBe('⇧⌘Space')
    expect(keys(JUMP_KEY, false)).toBe('Ctrl+Shift+Space')
  })

  it('is the app’s on macOS, Windows and Linux, and never reaches the terminal', () => {
    const mac = ev('Space', ' ', { metaKey: true, shiftKey: true })
    const off = ev('Space', ' ', { ctrlKey: true, shiftKey: true })
    expect(matchAppShortcut(mac, true)).toEqual({ kind: 'jump-tabs' })
    expect(matchAppShortcut(off, false)).toEqual({ kind: 'jump-tabs' })
    expect(ownsTerminalKey(off, false)).toBe(true)
    expect(ownsTerminalKey(mac, true)).toBe(true)
  })

  it('leaves Ctrl+Space, ⌘Space and Shift+Space alone', () => {
    // Ctrl+Space: the shell's set-mark, PSReadLine's MenuComplete. ⌘Space: Spotlight.
    expect(matchAppShortcut(ev('Space', ' ', { ctrlKey: true }), false)).toBeNull()
    expect(matchAppShortcut(ev('Space', ' ', { ctrlKey: true }), true)).toBeNull()
    expect(matchAppShortcut(ev('Space', ' ', { metaKey: true }), true)).toBeNull()
    expect(matchAppShortcut(ev('Space', ' ', { shiftKey: true }), false)).toBeNull()
    expect(matchAppShortcut(ev('Space', ' ', { ctrlKey: true, altKey: true, shiftKey: true }), false)).toBeNull()
    // Neither OS's spelling is the other's.
    expect(matchAppShortcut(ev('Space', ' ', { ctrlKey: true, shiftKey: true }), true)).toBeNull()
  })
})
