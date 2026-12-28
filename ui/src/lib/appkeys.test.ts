import { afterEach, describe, expect, it } from 'vitest'
import { DASHBOARD_KEY, INPUT_HIGHLIGHT_KEY, PIPELINE_KEY, THEME_KEY, heldClass, sharedModifiers, isPlainKeyLabel, keyChipMode, matchAppShortcut, moveKeysLine, ownsTerminalKey, revealClass, stripKey, type KeyLike, keys, tabNumber, typeTabNumber, type HeldDigit, tabKey, moduleKey, macTakenModuleKey, setModuleKeyCount } from './appkeys'
import { browserKey } from './browsertab'

const k = (key: string, mods: Partial<KeyLike> = {}): KeyLike => ({
  key,
  code: /^[a-z]$/i.test(key) ? `Key${key.toUpperCase()}` : /^\d$/.test(key) ? `Digit${key}` : key,
  metaKey: false,
  ctrlKey: false,
  shiftKey: false,
  altKey: false,
  ...mods,
})

describe('the app keyboard map', () => {
  // Owner, 2026-10-13 (translated): "Command+digit focuses that project …
  // Command+Up/Down to move, or Option+Left/Right". ⌥← ⌥→ and ⌘↑ ⌘↓ are the
  // terminal's, so the moves are ⌥⌘ arrows, Alt+Shift arrows elsewhere.
  // Owner, 2026-10-14 (translated): "I just want to switch between them
  // with key combos". ⌘N is the Nth tab, always; projects have no digit.
  it('maps ⌘1–⌘9 to tabs, no digit chord to projects, and ⌥⌘ arrows to sessions and the strip’s tabs', () => {
    for (let d = 1; d <= 9; d++) {
      expect(matchAppShortcut(k(String(d), { metaKey: true }), true)).toEqual({ kind: 'tab', index: d - 1 })
      expect(matchAppShortcut(k(String(d), { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'tab', index: d - 1 })
      // The project chords of 2026-10-14's first try are gone (owner: no digits for projects).
      expect(matchAppShortcut(k(String(d), { metaKey: true, ctrlKey: true }), true)).toBeNull()
      expect(matchAppShortcut(k('!@#$%^&*('[d - 1]!, { code: `Digit${d}`, altKey: true, shiftKey: true }), false)).toBeNull()
    }
    expect(matchAppShortcut(k('ArrowDown', { metaKey: true, altKey: true }), true)).toEqual({ kind: 'session', delta: 1 })
    expect(matchAppShortcut(k('ArrowUp', { metaKey: true, altKey: true }), true)).toEqual({ kind: 'session', delta: -1 })
    expect(matchAppShortcut(k('ArrowRight', { metaKey: true, altKey: true }), true)).toEqual({ kind: 'step-tab', delta: 1 })
    expect(matchAppShortcut(k('ArrowLeft', { metaKey: true, altKey: true }), true)).toEqual({ kind: 'step-tab', delta: -1 })
    expect(matchAppShortcut(k('ArrowDown', { altKey: true, shiftKey: true }), false)).toEqual({ kind: 'session', delta: 1 })
    expect(matchAppShortcut(k('ArrowLeft', { altKey: true, shiftKey: true }), false)).toEqual({ kind: 'step-tab', delta: -1 })
    expect(matchAppShortcut(k('ArrowRight', { altKey: true, shiftKey: true }), false)).toEqual({ kind: 'step-tab', delta: 1 })
    // Alt+Shift+N is no app chord; only the arrows are.
    expect(matchAppShortcut(k('n', { altKey: true, shiftKey: true }), false)).toBeNull()
    expect(matchAppShortcut(k('0', { altKey: true, shiftKey: true }), false)).toBeNull()
  })

  // Alt+digit is readline's and PSReadLine's digit-argument and a GNOME
  // Terminal tab; Ctrl+Alt+digit is AltGr+digit ({ [ @ on European
  // layouts) and a Windows Terminal tab; Ctrl+digit and ⌃digit the terminal's.
  it('leaves the terminal its digits: Alt, Ctrl+Alt, Ctrl, ⌃ and ⌥', () => {
    for (let d = 1; d <= 9; d++) {
      const key = String(d)
      expect(matchAppShortcut(k(key, { altKey: true }), false), `Alt+${d}`).toBeNull()
      expect(matchAppShortcut(k(key, { ctrlKey: true, altKey: true }), false), `Ctrl+Alt+${d}`).toBeNull()
      expect(matchAppShortcut(k(key, { ctrlKey: true }), false), `Ctrl+${d}`).toBeNull()
      expect(matchAppShortcut(k(key, { ctrlKey: true }), true), `⌃${d}`).toBeNull()
      expect(matchAppShortcut(k(key, { altKey: true }), true), `⌥${d}`).toBeNull()
      expect(matchAppShortcut(k(key, { metaKey: true, ctrlKey: true, shiftKey: true }), true), `⌃⇧⌘${d}`).toBeNull()
    }
  })

  it('says how to move in one line, in this platform\'s words', () => {
    expect(moveKeysLine(true)).toBe('⌘1–9 switch tabs in the order you opened them · double-click a tab to rename')
    expect(moveKeysLine(false)).toBe('Ctrl+Shift+1–9 switch tabs in the order you opened them · double-click a tab to rename')
    expect(keys('⌃Tab', false)).toBe('Ctrl+Tab')
  })

  // PowerShell's PSReadLine (Windows mode) binds Ctrl+Shift+← → to
  // SelectBackwardWord / SelectNextWord and Ctrl+← → to word moves; bash and
  // zsh bind Ctrl+← → and Alt+← → (Meta) to word moves.
  it('leaves the terminal its arrows: ⌥← ⌥→ word-jump, ⌘↑ ⌘↓ ⌘← ⌘→, Ctrl, Alt and Ctrl+Shift arrows', () => {
    for (const a of ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown']) {
      expect(matchAppShortcut(k(a, { altKey: true }), true), `⌥${a}`).toBeNull()
      expect(matchAppShortcut(k(a, { metaKey: true }), true), `⌘${a}`).toBeNull()
      expect(matchAppShortcut(k(a, { metaKey: true, shiftKey: true }), true), `⇧⌘${a}`).toBeNull()
      expect(matchAppShortcut(k(a, { ctrlKey: true }), true), `⌃${a}`).toBeNull()
      expect(matchAppShortcut(k(a, { ctrlKey: true }), false), `Ctrl+${a}`).toBeNull()
      expect(matchAppShortcut(k(a, { altKey: true }), false), `Alt+${a}`).toBeNull()
      expect(matchAppShortcut(k(a, { ctrlKey: true, shiftKey: true }), false), `Ctrl+Shift+${a}`).toBeNull()
      expect(matchAppShortcut(k(a, { altKey: true, shiftKey: true }), true), `⌥⇧${a}`).toBeNull()
      // Ctrl+Alt arrows switch workspaces in GNOME, Ctrl+Alt+Shift move the window there.
      expect(matchAppShortcut(k(a, { ctrlKey: true, altKey: true }), false), `Ctrl+Alt+${a}`).toBeNull()
      expect(matchAppShortcut(k(a, { ctrlKey: true, altKey: true, shiftKey: true }), false), `Ctrl+Alt+Shift+${a}`).toBeNull()
    }
  })

  it('spells the arrow chords Alt+Shift for Windows and Linux, and moving a row Ctrl+Shift', () => {
    expect(keys('⌥⌘↓, ⌥⌘↑', false)).toBe('Alt+Shift+↓, Alt+Shift+↑')
    expect(keys('⌥⌘→, ⌥⌘←', false)).toBe('Alt+Shift+→, Alt+Shift+←')
    expect(keys('⌥⇧↑, ⌥⇧↓', false)).toBe('Ctrl+Shift+↑, Ctrl+Shift+↓')
    expect(keys('⌥⌘↓', true)).toBe('⌥⌘↓')
  })

  it('binds Cmd on macOS', () => {
    expect(matchAppShortcut(k('t', { metaKey: true }), true)).toEqual({ kind: 'new-shell' })
    expect(matchAppShortcut(k('N', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'new-agent' })
    expect(matchAppShortcut(k('o', { metaKey: true }), true)).toEqual({ kind: 'add-project' })
    expect(matchAppShortcut(k('w', { metaKey: true }), true)).toEqual({ kind: 'detach-tab' })
    expect(matchAppShortcut(k('k', { metaKey: true }), true)).toEqual({ kind: 'palette' })
    expect(matchAppShortcut(k('3', { metaKey: true }), true)).toEqual({ kind: 'tab', index: 2 })
    expect(matchAppShortcut(k(',', { metaKey: true }), true)).toEqual({ kind: 'settings' })
  })

  // The session deck was removed on 2026-10-20 (owner: "not needed any
  // more"); its ⌘B is free on every OS and listed nowhere.
  it('leaves ⌘B, Ctrl+Shift+B elsewhere, and Ctrl or Option B to the page and the terminal', () => {
    expect(matchAppShortcut(k('b', { metaKey: true }), true)).toBeNull()
    expect(matchAppShortcut(k('B', { ctrlKey: true, shiftKey: true }), false)).toBeNull()
    expect(SHORTCUTS.some(([key]) => key.split(', ').includes('⌘B'))).toBe(false)
    // Ctrl+B and Option+B are the terminal's (tmux prefix, Meta-b word back).
    expect(matchAppShortcut(k('b', { ctrlKey: true }), true)).toBeNull()
    expect(matchAppShortcut(k('b', { ctrlKey: true }), false)).toBeNull()
    expect(matchAppShortcut(k('b', { altKey: true }), true)).toBeNull()
    expect(keys('⌘B', false)).toBe('Ctrl+Shift+B')
  })

  it('starts a quick chat on ⌥⌘N, Ctrl+Alt+Shift+N elsewhere, and on no other Option chord', () => {
    expect(matchAppShortcut(k('ñ', { code: 'KeyN', metaKey: true, altKey: true }), true)).toEqual({ kind: 'quick-chat' })
    expect(matchAppShortcut(k('N', { ctrlKey: true, shiftKey: true, altKey: true }), false)).toEqual({ kind: 'quick-chat' })
    expect(matchAppShortcut(k('n', { altKey: true }), true)).toBeNull()
    expect(matchAppShortcut(k('n', { metaKey: true, shiftKey: true, altKey: true }), true)).toBeNull()
    expect(matchAppShortcut(k('m', { metaKey: true, altKey: true }), true)).toBeNull()
  })

  it('never takes a key the terminal needs on macOS', () => {
    for (const key of ['c', 'w', 't', 'd', 'z', 'r', 'a', 'e', 'k', 'l', 'j']) {
      expect(matchAppShortcut(k(key, { ctrlKey: true }), true)).toBeNull()
    }
    // Option is Meta in the terminal.
    expect(matchAppShortcut(k('t', { metaKey: true, altKey: true }), true)).toBeNull()
    expect(matchAppShortcut(k('b', { altKey: true }), true)).toBeNull()
    // Cmd+C and Cmd+V are copy and paste.
    expect(matchAppShortcut(k('c', { metaKey: true }), true)).toBeNull()
    expect(matchAppShortcut(k('v', { metaKey: true }), true)).toBeNull()
    expect(matchAppShortcut(k('Enter', { shiftKey: true }), true)).toBeNull()
  })

  it('binds Ctrl+Shift elsewhere and leaves Ctrl alone, and Ctrl+Shift+C/V to the terminal', () => {
    expect(matchAppShortcut(k('T', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'new-shell' })
    expect(matchAppShortcut(k('t', { ctrlKey: true }), false)).toBeNull()
    expect(matchAppShortcut(k('w', { ctrlKey: true }), false)).toBeNull()
    expect(matchAppShortcut(k('C', { ctrlKey: true, shiftKey: true }), false)).toBeNull()
    expect(matchAppShortcut(k('V', { ctrlKey: true, shiftKey: true }), false)).toBeNull()
    expect(matchAppShortcut(k('t', { metaKey: true }), false)).toBeNull()
  })

  it('cycles with Ctrl+Tab everywhere', () => {
    expect(matchAppShortcut(k('Tab', { ctrlKey: true }), true)).toEqual({ kind: 'next-tab' })
    expect(matchAppShortcut(k('Tab', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'prev-tab' })
    expect(matchAppShortcut(k('Tab'), true)).toBeNull()
  })

  it('splits, moves between panes and jumps to the next session waiting on you', () => {
    const br = (code: string, key: string, mods: Partial<KeyLike>) => ({ ...k(key, mods), code })
    expect(matchAppShortcut(k('e', { metaKey: true }), true)).toEqual({ kind: 'split', direction: 'row' })
    expect(matchAppShortcut(k('E', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'split', direction: 'column' })
    expect(matchAppShortcut(k('j', { metaKey: true }), true)).toEqual({ kind: 'next-waiting' })
    expect(matchAppShortcut(br('BracketRight', ']', { metaKey: true }), true)).toEqual({ kind: 'next-pane' })
    expect(matchAppShortcut(br('BracketLeft', '[', { metaKey: true }), true)).toEqual({ kind: 'prev-pane' })
    // ⇧⌘[ ] stay the tabs'.
    expect(matchAppShortcut(br('BracketRight', '}', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'next-tab' })
    expect(matchAppShortcut(k('E', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'split', direction: 'row' })
    expect(matchAppShortcut(k('J', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'next-waiting' })
    expect(matchAppShortcut(k('e', { ctrlKey: true }), false)).toBeNull()
    expect(matchAppShortcut(k('j', { ctrlKey: true }), false)).toBeNull()
  })

  it('finds in the terminal with Cmd+F, Ctrl+Shift+F off macOS, and leaves Ctrl+F to the terminal', () => {
    expect(matchAppShortcut(k('f', { metaKey: true }), true)).toEqual({ kind: 'find' })
    expect(matchAppShortcut(k('F', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'find' })
    // Ctrl+F is a shell's forward-char and less's page-down.
    expect(matchAppShortcut(k('f', { ctrlKey: true }), false)).toBeNull()
    expect(matchAppShortcut(k('f', { ctrlKey: true }), true)).toBeNull()
  })
})

describe('a key label off macOS', () => {
  it('writes the app chords as Ctrl+Shift, Quick chat with Alt, Enter with Ctrl alone', () => {
    expect(keys('⇧⌘N', false)).toBe('Ctrl+Shift+N')
    expect(keys('⌘W', false)).toBe('Ctrl+Shift+W')
    expect(keys('⌥⌘N', false)).toBe('Ctrl+Alt+Shift+N')
    expect(keys('⌘↵', false)).toBe('Ctrl+Enter')
    expect(keys('⇧⌘↵', false)).toBe('Ctrl+Shift+Enter')
    expect(keys('⌃Tab, ⇧⌘[ ]', false)).toBe('Ctrl+Tab, Ctrl+Shift+[ ]')
    expect(keys('⌘1–8, ⌘9', false)).toBe('Ctrl+Shift+1–8, Ctrl+Shift+9')
  })
  it('says F5 for reload and nothing for the pane keys, which have none there', () => {
    expect(keys('⌘R', false)).toBe('F5')
    expect(keys('⌘[ ]', false)).toBe('')
    expect(keys('⌘]', false)).toBe('')
  })
  it('leaves macOS as written', () => {
    expect(keys('⇧⌘N', true)).toBe('⇧⌘N')
  })
})

describe('the folded footer keys off macOS', () => {
  it('writes the modifiers every key holds once and leaves each key the rest', () => {
    // Send feedback, Dashboard, Settings, Pipeline, the theme.
    const labels = ['⇧⌘F', DASHBOARD_KEY, '⌘,', PIPELINE_KEY, THEME_KEY].map((k) => keys(k, false))
    const { prefix, rest } = sharedModifiers(labels)
    expect(prefix).toBe('Ctrl+Shift')
    expect(rest).toEqual(['Alt+F', 'D', ',', 'P', 'Alt+P'])
    for (const r of rest) expect(isPlainKeyLabel(r)).toBe(true)
  })
  it('keeps whole labels when nothing is shared, and a "+" key whole', () => {
    expect(sharedModifiers(['Ctrl+Shift+A', 'F5'])).toEqual({ prefix: '', rest: ['Ctrl+Shift+A', 'F5'] })
    expect(sharedModifiers(['Ctrl+Shift++', 'Ctrl+Shift+M'])).toEqual({ prefix: 'Ctrl+Shift', rest: ['+', 'M'] })
    expect(sharedModifiers([])).toEqual({ prefix: '', rest: [] })
  })
})

describe('the jump key on a tab', () => {
  it('is its place in the strip, past nine too', () => {
    expect([0, 8, 9, 11, 98, 99].map(tabNumber)).toEqual([1, 9, 10, 12, 99, null])
    expect(tabKey(12, true)).toBe('⌘12')
    expect(tabKey(12, false)).toBe('Ctrl+Shift+12')
  })

  // Owner, 2026-12-28 (translated): "not a letter". Pressed one after
  // another: each step is [digit, ms since the last], the tabs it brought.
  const type = (count: number, ...presses: Array<[digit: number, after: number]>) => {
    let held: HeldDigit | null = null
    let at = 1000
    return presses.map(([digit, after]) => {
      at += after
      const r = typeTabNumber(held, digit, count, at)
      held = r.held
      return r.number
    })
  }
  it('takes two digits in a row for a tab past nine, the first one switching at once', () => {
    expect(type(12, [1, 0], [2, 200])).toEqual([1, 12])
    expect(type(12, [1, 0], [0, 200])).toEqual([1, 10])
    expect(type(25, [2, 0], [5, 200])).toEqual([2, 25])
    // A third digit starts over: 1, 2, 1 is tab 12, then tab 1.
    expect(type(12, [1, 0], [2, 200], [1, 200])).toEqual([1, 12, 1])
  })
  it('is two presses, not one number, when no tab has it or the second came late', () => {
    expect(type(11, [1, 0], [2, 200])).toEqual([1, 2])
    expect(type(12, [1, 0], [2, 801])).toEqual([1, 2])
    expect(type(12, [2, 0], [1, 200])).toEqual([2, 1])
    // And that second press may begin a number of its own.
    expect(type(11, [3, 0], [1, 200], [1, 200])).toEqual([3, 1, 11])
  })
  it('leaves ⌘0 the Dashboard, and ⌘9 the last with fewer than nine', () => {
    expect(type(12, [0, 0])).toEqual([null])
    expect(type(9, [1, 0], [0, 200])).toEqual([1, null])
    expect(type(5, [9, 0])).toEqual([5])
    expect(type(12, [9, 0])).toEqual([9])
    expect(type(5, [7, 0])).toEqual([null])
    expect(type(0, [9, 0])).toEqual([null])
  })
  // The pinned tab's ⌘0 and ⌘, are drawn as a tab's ⌘N is, and the
  // form off macOS is the chord that works there.
  it('draws the pinned tab\'s keys as the chord that works off macOS', () => {
    expect(stripKey('0', true)).toBe('⌘0')
    expect(stripKey(',', false)).toBe('Ctrl+Shift+,')
    for (const [ch, code, kind] of [['0', 'Digit0', 'dashboard'], [',', 'Comma', 'settings']] as const) {
      expect(stripKey(ch, false)).toBe(keys(`⌘${ch}`, false))
      expect(matchAppShortcut({ key: ch, code, ctrlKey: true, shiftKey: true, altKey: false, metaKey: false }, false)).toMatchObject({ kind })
    }
  })
  it('is ⌘N on a Mac and the whole chord elsewhere', () => {
    expect(tabKey(3, true)).toBe('⌘3')
    expect(tabKey(3, false)).toBe('Ctrl+Shift+3')
  })
})

describe('zoom keys', () => {
  const k = (key: string, code: string, mods: Partial<KeyLike>) => ({ key, code, metaKey: false, ctrlKey: false, shiftKey: false, altKey: false, ...mods })
  it('maps ⌘= ⌘+ ⌘- ⇧⌘0 on macOS, and ⌘0 to the Dashboard', () => {
    expect(matchAppShortcut(k('=', 'Equal', { metaKey: true }), true)).toEqual({ kind: 'zoom', step: 1 })
    expect(matchAppShortcut(k('+', 'Equal', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'zoom', step: 1 })
    expect(matchAppShortcut(k('-', 'Minus', { metaKey: true }), true)).toEqual({ kind: 'zoom', step: -1 })
    expect(matchAppShortcut(k(')', 'Digit0', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'zoom', step: 0 })
    expect(matchAppShortcut(k('0', 'Digit0', { metaKey: true }), true)).toEqual({ kind: 'dashboard', zero: true })
    expect(matchAppShortcut(k('D', 'KeyD', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'dashboard' })
  })
  it('opens the diff of the session in front on ⇧⌘G, Ctrl+Shift+G elsewhere', () => {
    expect(matchAppShortcut(k('G', 'KeyG', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'changes' })
    expect(matchAppShortcut(k('G', 'KeyG', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'changes' })
    expect(matchAppShortcut(k('g', 'KeyG', { metaKey: true }), true)).toBeNull()
  })
  it('maps Ctrl+Shift elsewhere and leaves Ctrl alone to the terminal', () => {
    expect(matchAppShortcut(k('+', 'Equal', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'zoom', step: 1 })
    expect(matchAppShortcut(k('_', 'Minus', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'zoom', step: -1 })
    expect(matchAppShortcut(k('-', 'Minus', { ctrlKey: true }), false)).toBeNull()
  })
})

// Every shortcut the app lists works on Windows and Linux as it reads there
// (owner, 2026-10-11: "always check Linux and Windows when a shortcut
// changes, or it is an epic fail"). For each single-key chord in SHORTCUTS,
// the macOS chord and the text `keys()` shows off macOS must reach the same
// command.
import { JARVIS_KEY, LINK_CHOOSE_CLICK, LINK_OPEN_CLICK, PHONE_MODE_KEY, SHORTCUTS } from './appkeys'
import { choosesBrowser, opensLink } from './termlinks'
import { AGENT_CANCEL_KEY, AGENT_KEEP_KEY, AGENT_STOP_KEY, agentCloseKey } from './agentClose'
import { HANDOVER_ALWAYS_KEY, HANDOVER_APPROVE_KEY, HANDOVER_DECLINE_KEY, handoverKey, handoverKeyLabel } from './handover'

describe('every listed shortcut, on every OS', () => {
  // Phone mode is a browser tab's key, not an app chord: pressed below
  // through browserKey, as each OS spells it.
  const chords = SHORTCUTS.flatMap(([k]) => k.split(', ')).filter((c) => /^[⇧⌘⌥⌃]+(?:[A-Z0-9,\\.\-=+[\]↑↓←→]|Space)$/.test(c) && c.includes('⌘') && c !== PHONE_MODE_KEY)
  const event = (code: string, key: string, mods: Partial<KeyLike>): KeyLike => ({ key, code, altKey: false, ctrlKey: false, metaKey: false, shiftKey: false, ...mods } as KeyLike)

  // Owner, 2026-10-21: Phone mode for a front-end developer. ⇧⌘M (Chrome's
  // device toolbar) was Mail's then, so it is ⌥⌘R, Safari's Responsive Design Mode;
  // off macOS Ctrl+Alt+Shift+R is GNOME's screencast, so it is D there.
  it(`${PHONE_MODE_KEY} toggles phone mode in a browser tab, as ${keys(PHONE_MODE_KEY, false)} on Windows and Linux, and is no app chord`, () => {
    expect(SHORTCUTS.some(([k]) => k === PHONE_MODE_KEY)).toBe(true)
    expect(keys(PHONE_MODE_KEY, true)).toBe('⌥⌘R')
    const off = keys(PHONE_MODE_KEY, false)
    expect(off).toBe('Ctrl+Alt+Shift+D')
    expect(isPlainKeyLabel(off)).toBe(true)
    // macOS: Option makes R into ®; the code is what counts.
    const mac = event('KeyR', '®', { metaKey: true, altKey: true })
    expect(browserKey(mac, true)).toBe('phone')
    expect(matchAppShortcut(mac, true)).toBeNull()
    // Windows and Linux, pressed as the label spells it.
    const parts = off.split('+')
    const win = event(`Key${parts.at(-1)}`, 'D', { ctrlKey: parts.includes('Ctrl'), altKey: parts.includes('Alt'), shiftKey: parts.includes('Shift') })
    expect(browserKey(win, false)).toBe('phone')
    expect(matchAppShortcut(win, false)).toBeNull()
    expect(ownsTerminalKey(win, false)).toBe(false)
    // Neither spelling is the other OS's, and the near misses are nothing.
    expect(browserKey(win, true)).toBeNull()
    expect(browserKey(mac, false)).toBeNull()
    expect(browserKey(event('KeyR', 'R', { ctrlKey: true, altKey: true, shiftKey: true }), false)).toBeNull()
    expect(browserKey(event('KeyM', 'M', { metaKey: true, shiftKey: true }), true)).toBeNull()
  })
  // Owner, 2026-12-01: the keys of the question before closing a working
  // agent's tab (CloseAgentChoice), pressed as each OS spells them. Stop
  // it's ⌘⌫ is Ctrl+Backspace off macOS, and no app chord on either.
  it(`closing a working agent’s tab: ${AGENT_KEEP_KEY} keeps and ${AGENT_STOP_KEY} stops, as Enter and ${keys(AGENT_STOP_KEY, false)} on Windows and Linux`, () => {
    expect(keys(AGENT_KEEP_KEY, true)).toBe('↩')
    expect(keys(AGENT_STOP_KEY, true)).toBe('⌘⌫')
    expect(keys(AGENT_CANCEL_KEY, true)).toBe('Esc')
    expect(keys(AGENT_KEEP_KEY, false)).toBe('Enter')
    expect(keys(AGENT_STOP_KEY, false)).toBe('Ctrl+Backspace')
    expect(keys(AGENT_CANCEL_KEY, false)).toBe('Esc')
    for (const label of [AGENT_KEEP_KEY, AGENT_STOP_KEY, AGENT_CANCEL_KEY].map((k) => keys(k, false))) expect(isPlainKeyLabel(label), label).toBe(true)
    // Windows and Linux, pressed as the labels spell them.
    const press = (label: string) => {
      const parts = label.split('+')
      const key = parts.at(-1)!
      return event(key, key, { ctrlKey: parts.includes('Ctrl'), shiftKey: parts.includes('Shift'), altKey: parts.includes('Alt') })
    }
    expect(agentCloseKey(press(keys(AGENT_KEEP_KEY, false)), false)).toBe('keep')
    expect(agentCloseKey(press(keys(AGENT_STOP_KEY, false)), false)).toBe('end')
    // macOS.
    expect(agentCloseKey(event('Enter', 'Enter', {}), true)).toBe('keep')
    expect(agentCloseKey(event('Backspace', 'Backspace', { metaKey: true }), true)).toBe('end')
    // Neither OS's chord is the other's, and near misses are nothing.
    expect(agentCloseKey(event('Backspace', 'Backspace', { ctrlKey: true }), true)).toBeNull()
    expect(agentCloseKey(event('Backspace', 'Backspace', { metaKey: true }), false)).toBeNull()
    expect(agentCloseKey(event('Backspace', 'Backspace', {}), false)).toBeNull()
    expect(agentCloseKey(event('Backspace', 'Backspace', { ctrlKey: true, shiftKey: true }), false)).toBeNull()
    expect(agentCloseKey(event('Backspace', 'Backspace', { ctrlKey: true, altKey: true }), false)).toBeNull()
    expect(agentCloseKey(event('Enter', 'Enter', { ctrlKey: true }), false)).toBeNull()
    expect(agentCloseKey(event('Enter', 'Enter', { metaKey: true }), true)).toBeNull()
    // No app chord takes them: with a sheet up they reach the sheet.
    for (const isMac of [true, false]) {
      for (const e of [event('Enter', 'Enter', {}), event('Backspace', 'Backspace', { metaKey: true }), event('Backspace', 'Backspace', { ctrlKey: true })]) {
        expect(matchAppShortcut(e, isMac)).toBeNull()
      }
    }
  })

  // Owner, 2026-12-10: the hand-over card's three buttons have keys. Off
  // macOS Ctrl+Enter is the terminal's new line, so each takes Alt there.
  it(`the hand-over card: ${HANDOVER_APPROVE_KEY}, ${HANDOVER_ALWAYS_KEY}, ${HANDOVER_DECLINE_KEY}, as Ctrl+Alt on Windows and Linux`, () => {
    const all = [HANDOVER_APPROVE_KEY, HANDOVER_ALWAYS_KEY, HANDOVER_DECLINE_KEY]
    expect(all.map((k) => handoverKeyLabel(k, true))).toEqual(['⌘↩', '⇧⌘↩', '⌘.'])
    const off = all.map((k) => handoverKeyLabel(k, false))
    expect(off).toEqual(['Ctrl+Alt+Enter', 'Ctrl+Alt+Shift+Enter', 'Ctrl+Alt+.'])
    for (const label of off) expect(isPlainKeyLabel(label), label).toBe(true)
    // Pressed as each OS spells them, they reach their button.
    const pressOff = (label: string) => {
      const parts = label.split('+')
      const key = parts.at(-1)!
      return event(key === '.' ? 'Period' : key, key, { ctrlKey: parts.includes('Ctrl'), shiftKey: parts.includes('Shift'), altKey: parts.includes('Alt') })
    }
    expect(off.map((l) => handoverKey(pressOff(l), false))).toEqual(['approve', 'always', 'decline'])
    const macs = [event('Enter', 'Enter', { metaKey: true }), event('Enter', 'Enter', { metaKey: true, shiftKey: true }), event('Period', '.', { metaKey: true })]
    expect(macs.map((e) => handoverKey(e, true))).toEqual(['approve', 'always', 'decline'])
    // Neither OS's spelling is the other's; the near misses (a terminal's
    // Ctrl+Enter, a sheet's Ctrl+Shift+Enter, ⌥⌘↩) are nothing.
    for (const e of macs) expect(handoverKey(e, false)).toBeNull()
    for (const l of off) expect(handoverKey(pressOff(l), true)).toBeNull()
    expect(handoverKey(event('Enter', 'Enter', { ctrlKey: true }), false)).toBeNull()
    expect(handoverKey(event('Enter', 'Enter', { ctrlKey: true, shiftKey: true }), false)).toBeNull()
    expect(handoverKey(event('Enter', 'Enter', { metaKey: true, altKey: true }), true)).toBeNull()
    expect(handoverKey(event('Enter', 'Enter', {}), true)).toBeNull()
    // No app chord takes them on either OS, so they never collide with one,
    // and no listed shortcut reads the same.
    for (const e of [...macs, ...off.map(pressOff)]) {
      expect(matchAppShortcut(e, true)).toBeNull()
      expect(matchAppShortcut(e, false)).toBeNull()
    }
    const listed = new Set(SHORTCUTS.flatMap(([k]) => k.split(', ')).flatMap((c) => [keys(c, true), keys(c, false)]))
    for (const l of [...all, ...off]) expect(listed.has(l), l).toBe(false)
  })

  const codeOf = (ch: string) => ch === 'Space' ? 'Space' : (/[A-Z]/.test(ch) ? `Key${ch}` : /[0-9]/.test(ch) ? `Digit${ch}` : ({ ',': 'Comma', '\\': 'Backslash', '.': 'Period', '-': 'Minus', '=': 'Equal', '+': 'Equal', '[': 'BracketLeft', ']': 'BracketRight', '↑': 'ArrowUp', '↓': 'ArrowDown', '←': 'ArrowLeft', '→': 'ArrowRight' } as Record<string, string>)[ch] ?? ch)
  // An arrow's key is its name, as a browser reports it.
  const keyOf = (ch: string) => ({ Space: ' ', '↑': 'ArrowUp', '↓': 'ArrowDown', '←': 'ArrowLeft', '→': 'ArrowRight' } as Record<string, string>)[ch] ?? ch.toLowerCase()

  it('has chords to check, the arrow chords among them', () => {
    expect(chords.length).toBeGreaterThan(10)
    expect(chords).toEqual(expect.arrayContaining(['⌥⌘↓', '⌥⌘↑', '⌥⌘→', '⌥⌘←']))
    expect(chords.some((c) => c.startsWith('⌃⌘'))).toBe(false)
  })

  // A Windows user's screenshot, 2026-10-19: the tabs read "Ctrl@0" and
  // "Ctrl@1". The chip was Ctrl⇧0, and no font Windows draws it with has ⇧.
  // Off macOS no chip may hold a Mac glyph, or an @ that is not the key.
  it('draws no chip off macOS with a Mac glyph or an @ that is not the key', () => {
    const labels = [
      ...SHORTCUTS.map(([k]) => keys(k, false)),
      ...Array.from({ length: 9 }, (_, i) => tabKey(i + 1, false)),
      stripKey('0', false), stripKey(',', false), stripKey('P', false),
      keys('⇧⌘M', false), moveKeysLine(false),
    ]
    for (const label of labels) {
      expect(isPlainKeyLabel(label), label).toBe(true)
      expect(label, label).not.toContain('@')
    }
    // Each tab's chip is the chord that switches to it there.
    for (let d = 1; d <= 9; d++) {
      expect(tabKey(d, false)).toBe(`Ctrl+Shift+${d}`)
      expect(matchAppShortcut(event(`Digit${d}`, '!@#$%^&*('[d - 1]!, { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'tab', index: d - 1 })
    }
    expect(keyChipMode(false)).toBe('on-demand')
    expect(keyChipMode(true)).toBe('always')
    expect(revealClass(true)).toBe('')
    expect(heldClass(false, true)).toBe('')
    expect(heldClass(true, false)).toBe(' app-kbd-held app-kbd-held-start')
  })

  for (const c of chords) {
    it(`${c} reaches the same command as ${keys(c, false)}`, () => {
      if (c === '⌘R') return // the webview's own reload, not an app command
      const ch = c.endsWith('Space') ? 'Space' : c.slice(-1)
      const mac = matchAppShortcut(event(codeOf(ch), keyOf(ch), { metaKey: true, shiftKey: c.includes('⇧'), altKey: c.includes('⌥'), ctrlKey: c.includes('⌃') }), true)
      expect(mac, `${c} on macOS`).not.toBeNull()
      const off = keys(c, false)
      if (off === '' || off === 'F5') return // macOS-only, or the browser's own reload
      const parts = off.split('+')
      const last = parts[parts.length - 1]!
      const k1 = last === 'F5' ? 'F5' : last
      const ev = event(last === 'F5' ? 'F5' : codeOf(k1.toUpperCase().length === 1 ? k1.toUpperCase() : k1), keyOf(k1), { ctrlKey: parts.includes('Ctrl'), shiftKey: parts.includes('Shift'), altKey: parts.includes('Alt') })
      expect(matchAppShortcut(ev, false), `${off} off macOS`).toEqual(mac)
    })
  }

  // The range is one row (⌘1–9); every digit in it is pressed.
  it('⌘1–⌘9 reach the same tab as Ctrl+Shift+1–9', () => {
    for (let d = 1; d <= 9; d++) {
      const mac = matchAppShortcut(event(`Digit${d}`, String(d), { metaKey: true }), true)
      expect(mac).toEqual({ kind: 'tab', index: d - 1 })
      expect(keys(`⌘${d}`, false)).toBe(`Ctrl+Shift+${d}`)
      // With Shift held a digit's key is its symbol; the code is what counts.
      expect(matchAppShortcut(event(`Digit${d}`, '!@#$%^&*('[d - 1]!, { ctrlKey: true, shiftKey: true }), false)).toEqual(mac)
    }
  })

  // Owner, 2026-10-12: ⌥⌘N started a chat "without asking with whom"
  // (translated). The chord is unchanged on every OS; what the list says it
  // does changed with it.
  // Owner, 2026-10-14: Expand needs a key. ⌘B was the deck then, so off
  // macOS the older ⇧⌘B takes Alt as well; it still does.
  it('makes ⌘P the Pipeline tab and back, Ctrl+Shift+P off macOS, and keeps ⇧⌘B as a silent alias', () => {
    expect(SHORTCUTS.find(([k]) => k === '⌘P')?.[1]).toMatch(/^Pipeline, in a tab of its own; there, back to where you were/)
    // The pinned Pipeline tab's chip is the same chord, as the strip spells it.
    expect(stripKey('P', true)).toBe('⌘P')
    expect(stripKey('P', false)).toBe(keys('⌘P', false))
    expect(SHORTCUTS.some(([k]) => k.split(', ').includes('⇧⌘B'))).toBe(false)
    expect(keys('⌘P', false)).toBe('Ctrl+Shift+P')
    expect(matchAppShortcut(event('KeyP', 'p', { metaKey: true }), true)).toEqual({ kind: 'pipeline' })
    expect(matchAppShortcut(event('KeyP', 'P', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'pipeline' })
    // The older key, on both platforms.
    expect(matchAppShortcut(event('KeyB', 'B', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'pipeline' })
    expect(matchAppShortcut(event('KeyB', 'B', { ctrlKey: true, shiftKey: true, altKey: true }), false)).toEqual({ kind: 'pipeline' })
    expect(keys('⌘B', false)).toBe('Ctrl+Shift+B')
    expect(matchAppShortcut(event('KeyB', 'b', { metaKey: true }), true)).toBeNull()
    expect(matchAppShortcut(event('KeyB', 'B', { ctrlKey: true, shiftKey: true }), false)).toBeNull()
    // Ctrl+P and Ctrl+B alone stay the terminal's (previous line; tmux's prefix, back-char).
    expect(matchAppShortcut(event('KeyP', 'p', { ctrlKey: true }), false)).toBeNull()
    expect(matchAppShortcut(event('KeyB', 'b', { ctrlKey: true }), false)).toBeNull()
  })

  // Owner, 2026-10-15, translated: "bind shortcuts to the names: ⌘D
  // Dashboard (keep ⌘0 too)". Off macOS it is Ctrl+Shift+D, never Ctrl+D,
  // a shell's end of input.
  it('makes ⌘D the Dashboard beside ⌘0, Ctrl+Shift+D off macOS, and leaves Ctrl+D to the shell', () => {
    expect(SHORTCUTS.find(([k]) => k === '⌘D, ⌘0')?.[1]).toMatch(/^Dashboard/)
    expect(keys('⌘D, ⌘0', false)).toBe('Ctrl+Shift+D, Ctrl+Shift+0')
    expect(matchAppShortcut(event('KeyD', 'd', { metaKey: true }), true)).toEqual({ kind: 'dashboard' })
    expect(matchAppShortcut(event('Digit0', '0', { metaKey: true }), true)).toEqual({ kind: 'dashboard', zero: true })
    expect(matchAppShortcut(event('KeyD', 'D', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'dashboard' })
    expect(matchAppShortcut(event('KeyD', 'D', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'dashboard' })
    expect(matchAppShortcut(event('KeyD', 'd', { ctrlKey: true }), false)).toBeNull()
    expect(ownsTerminalKey(event('KeyD', 'd', { ctrlKey: true }), false)).toBe(false)
  })

  // ⌘T stays New shell and ⌘W Close, as in every terminal; Reopen closed tab
  // and Work take Shift, and off macOS Alt as well, since Ctrl+Shift+T and
  // Ctrl+Shift+W are ⌘T's and ⌘W's there. The theme moved off ⇧⌘T to ⌥⌘P
  // (owner, 2026-10-20: ⇧⌘T reopens, as in a browser).
  it('makes ⇧⌘T Reopen closed tab and ⇧⌘W Work, Ctrl+Alt+Shift+T and W off macOS, beside New shell and Close', () => {
    expect(SHORTCUTS.find(([k]) => k === '⇧⌘T')?.[1]).toMatch(/^Reopen the last closed tab/)
    expect(SHORTCUTS.find(([k]) => k === '⇧⌘W')?.[1]).toMatch(/^Work on the dashboard/)
    expect(keys('⇧⌘T', false)).toBe('Ctrl+Alt+Shift+T')
    expect(keys('⇧⌘W', false)).toBe('Ctrl+Alt+Shift+W')
    expect(matchAppShortcut(event('KeyT', 'T', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'reopen-tab' })
    expect(matchAppShortcut(event('KeyW', 'W', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'work' })
    expect(matchAppShortcut(event('KeyT', 't', { metaKey: true }), true)).toEqual({ kind: 'new-shell' })
    expect(matchAppShortcut(event('KeyW', 'w', { metaKey: true }), true)).toEqual({ kind: 'detach-tab' })
    expect(matchAppShortcut(event('KeyT', 'T', { ctrlKey: true, shiftKey: true, altKey: true }), false)).toEqual({ kind: 'reopen-tab' })
    expect(matchAppShortcut(event('KeyW', 'W', { ctrlKey: true, shiftKey: true, altKey: true }), false)).toEqual({ kind: 'work' })
    expect(matchAppShortcut(event('KeyT', 'T', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'new-shell' })
    expect(matchAppShortcut(event('KeyW', 'W', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'detach-tab' })
    // Ctrl+Alt+T without Shift (GNOME's terminal) is never ours.
    expect(matchAppShortcut(event('KeyT', 't', { ctrlKey: true, altKey: true }), false)).toBeNull()
  })

  // Jarvis (owner, 2026-11-15): ⇧⌘J beside ⌘J, Next waiting. Off macOS ⌘J
  // is Ctrl+Shift+J, which is also Chrome's DevTools console, so Jarvis
  // takes Alt there: Ctrl+Alt+Shift+J.
  it('makes ⇧⌘J Jarvis, Ctrl+Alt+Shift+J off macOS, beside Next waiting', () => {
    expect(JARVIS_KEY).toBe('⇧⌘J')
    expect(SHORTCUTS.find(([k]) => k === JARVIS_KEY)?.[1]).toMatch(/^Jarvis/)
    expect(keys(JARVIS_KEY, true)).toBe('⇧⌘J')
    expect(keys(JARVIS_KEY, false)).toBe('Ctrl+Alt+Shift+J')
    expect(matchAppShortcut(event('KeyJ', 'J', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'jarvis' })
    expect(matchAppShortcut(event('KeyJ', 'j', { metaKey: true }), true)).toEqual({ kind: 'next-waiting' })
    expect(matchAppShortcut(event('KeyJ', 'J', { ctrlKey: true, shiftKey: true, altKey: true }), false)).toEqual({ kind: 'jarvis' })
    expect(matchAppShortcut(event('KeyJ', 'J', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'next-waiting' })
    // The Mac spelling is nothing off macOS, and the reverse.
    expect(matchAppShortcut(event('KeyJ', 'J', { metaKey: true, shiftKey: true }), false)).toBeNull()
    expect(matchAppShortcut(event('KeyJ', 'J', { ctrlKey: true, shiftKey: true, altKey: true }), true)).toBeNull()
  })

  it('makes ⌥⌘P the theme picker, Ctrl+Alt+Shift+P off macOS, apart from the Pipeline\'s ⌘P', () => {
    expect(THEME_KEY).toBe('⌥⌘P')
    expect(SHORTCUTS.find(([k]) => k === THEME_KEY)?.[1]).toMatch(/^Theme/)
    expect(keys(THEME_KEY, false)).toBe('Ctrl+Alt+Shift+P')
    // Option turns P into π on a Mac: the code is what counts.
    expect(matchAppShortcut(event('KeyP', 'π', { metaKey: true, altKey: true }), true)).toEqual({ kind: 'theme' })
    expect(matchAppShortcut(event('KeyP', 'P', { ctrlKey: true, shiftKey: true, altKey: true }), false)).toEqual({ kind: 'theme' })
    // ⌘P and Ctrl+Shift+P stay the Pipeline; Ctrl+Alt+P without Shift (an AltGr letter somewhere) is nobody's.
    expect(matchAppShortcut(event('KeyP', 'p', { metaKey: true }), true)).toEqual({ kind: 'pipeline' })
    expect(matchAppShortcut(event('KeyP', 'P', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'pipeline' })
    expect(matchAppShortcut(event('KeyP', 'p', { ctrlKey: true, altKey: true }), false)).toBeNull()
    // In a terminal it is the app's, never typed.
    expect(ownsTerminalKey(event('KeyP', 'P', { ctrlKey: true, shiftKey: true, altKey: true }), false)).toBe(true)
  })

  // The two clicks on a terminal link (owner, 2026-10-17). Each row is
  // pressed as macOS and as Windows and Linux spell it, and reaches the same
  // action there: open in the default browser, or the browser chooser.
  it('makes ⌘-click open a link and ⇧⌘-click choose a browser, Ctrl+click and Ctrl+Shift+click off macOS', () => {
    expect(SHORTCUTS.find(([k]) => k === LINK_OPEN_CLICK)?.[1]).toMatch(/default browser/)
    expect(SHORTCUTS.find(([k]) => k === LINK_CHOOSE_CLICK)?.[1]).toMatch(/choose the browser/)
    expect(keys(LINK_OPEN_CLICK, false)).toBe('Ctrl+click')
    expect(keys(LINK_CHOOSE_CLICK, false)).toBe('Ctrl+Shift+click')
    const clickOf = (spelled: string, isMac: boolean) => {
      const mods = spelled.replace(/-?click$/, '')
      return isMac
        ? { metaKey: mods.includes('⌘'), shiftKey: mods.includes('⇧'), altKey: mods.includes('⌥'), ctrlKey: mods.includes('⌃') }
        : { ctrlKey: mods.includes('Ctrl'), shiftKey: mods.includes('Shift'), altKey: mods.includes('Alt'), metaKey: false }
    }
    for (const isMac of [true, false]) {
      const open = clickOf(keys(LINK_OPEN_CLICK, isMac), isMac)
      const pick = clickOf(keys(LINK_CHOOSE_CLICK, isMac), isMac)
      expect(opensLink(open, isMac) && !choosesBrowser(open, isMac), `${keys(LINK_OPEN_CLICK, isMac)} opens`).toBe(true)
      expect(choosesBrowser(pick, isMac), `${keys(LINK_CHOOSE_CLICK, isMac)} chooses`).toBe(true)
    }
    // No click is a key chord: no keyboard shortcut reads the same.
    const keyed = new Set(SHORTCUTS.flatMap(([k]) => k.split(', ')).filter((c) => !c.endsWith('-click')).map((c) => keys(c, false)))
    expect(keyed.has('Ctrl+click') || keyed.has('Ctrl+Shift+click')).toBe(false)
  })

  // Rule 12: no two rows of the list may read the same off macOS.
  it('spells every listed chord differently off macOS', () => {
    const seen = new Map<string, string>()
    for (const [k, does] of SHORTCUTS) {
      for (const c of k.split(', ')) {
        const off = keys(c, false)
        if (!off) continue
        const prev = seen.get(off)
        expect(prev === undefined || prev === does, `${off}: ${prev} and ${does}`).toBe(true)
        seen.set(off, does)
      }
    }
  })

  // Owner, 2026-10-14: Send feedback opens from the keyboard. ⌘F is Find,
  // so off macOS Ctrl+Shift+F stays Find and feedback takes Alt as well.
  it('makes ⇧⌘F Send feedback, Ctrl+Alt+Shift+F off macOS, beside Find', () => {
    expect(SHORTCUTS.find(([k]) => k === '⇧⌘F')?.[1]).toMatch(/^Send feedback/)
    expect(keys('⇧⌘F', false)).toBe('Ctrl+Alt+Shift+F')
    expect(matchAppShortcut(event('KeyF', 'F', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'feedback' })
    expect(matchAppShortcut(event('KeyF', 'f', { metaKey: true }), true)).toEqual({ kind: 'find' })
    expect(matchAppShortcut(event('KeyF', 'F', { ctrlKey: true, shiftKey: true, altKey: true }), false)).toEqual({ kind: 'feedback' })
    expect(matchAppShortcut(event('KeyF', 'F', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'find' })
    // Ctrl+F alone stays the terminal's (readline's forward-char).
    expect(matchAppShortcut(event('KeyF', 'f', { ctrlKey: true }), false)).toBeNull()
  })

  // Owner, 2026-12-10: Mail is an app of its own (ADR-057), so ⇧⌘M, its key
  // since 2026-10-14, is no app chord on any OS. Plain ⌘M stays the window's
  // Minimize; Ctrl+M alone stays the terminal's Enter.
  it('binds nothing to ⇧⌘M or Ctrl+Shift+M, and leaves ⌘M and Ctrl+M alone', () => {
    expect(SHORTCUTS.some(([k]) => k.split(', ').includes('⇧⌘M'))).toBe(false)
    expect(SHORTCUTS.some(([, what]) => /^Mail/.test(what))).toBe(false)
    expect(matchAppShortcut(event('KeyM', 'M', { metaKey: true, shiftKey: true }), true)).toBeNull()
    expect(matchAppShortcut(event('KeyM', 'm', { metaKey: true }), true)).toBeNull()
    expect(matchAppShortcut(event('KeyM', 'M', { ctrlKey: true, shiftKey: true }), false)).toBeNull()
    expect(matchAppShortcut(event('KeyM', 'm', { ctrlKey: true }), false)).toBeNull()
  })

  it('lists ⌥⌘N as starting at once, Ctrl+Alt+Shift+N off macOS', () => {
    expect(SHORTCUTS.find(([k]) => k === '⌥⌘N')?.[1]).toMatch(/starts at once on the model used last/)
    expect(keys('⌥⌘N', false)).toBe('Ctrl+Alt+Shift+N')
    expect(matchAppShortcut(event('KeyN', 'n', { ctrlKey: true, shiftKey: true, altKey: true }), false)).toEqual({ kind: 'quick-chat' })
    expect(matchAppShortcut(event('KeyN', 'n', { ctrlKey: true, shiftKey: true, altKey: true }), true)).toBeNull()
  })
})

// Rule 12, ADR-075: a browser tab's ⌥← ⌥→ are spelled as Windows and Linux
// press them, and the spelled keys are the ones browserKey answers to there.
describe("a browser tab's keys, on every OS", () => {
  it('are listed, and Ctrl+PageUp/PageDown off macOS', () => {
    expect(SHORTCUTS.some(([key]) => key === '⌥←, ⌥→')).toBe(true)
    expect(keys('⌥←, ⌥→', true)).toBe('⌥←, ⌥→')
    expect(keys('⌥←, ⌥→', false)).toBe('Ctrl+PageUp, Ctrl+PageDown')
  })

  it('reach the browser tab as spelled, and are never an app shortcut a terminal would lose', () => {
    expect(browserKey(k('ArrowLeft', { altKey: true }), true)).toBe('prev')
    expect(browserKey(k('ArrowRight', { altKey: true }), true)).toBe('next')
    expect(browserKey(k('PageUp', { ctrlKey: true }), false)).toBe('prev')
    expect(browserKey(k('PageDown', { ctrlKey: true }), false)).toBe('next')
    // In a terminal ⌥← ⌥→ are word jumps, Ctrl+PageUp/PageDown PowerShell's: the app's key map leaves them alone.
    for (const isMac of [true, false]) {
      expect(matchAppShortcut(k('ArrowLeft', { altKey: true }), isMac)).toBeNull()
      expect(matchAppShortcut(k('PageUp', { ctrlKey: true }), isMac)).toBeNull()
      expect(ownsTerminalKey(k('ArrowRight', { altKey: true }), isMac)).toBe(false)
    }
  })
})

// Owner, 2026-10-17 (translated): "a toggle to turn the input field
// highlight on/off ... some simple key combination". ⌥⌘I was the first
// thought and is every Mac browser's inspector, so it is ⌥⌘G.
describe('the input highlight key', () => {
  it('is ⌥⌘G on macOS and Ctrl+Alt+Shift+G elsewhere, listed, and never typed into a terminal', () => {
    expect(SHORTCUTS.some(([key]) => key === INPUT_HIGHLIGHT_KEY)).toBe(true)
    expect(INPUT_HIGHLIGHT_KEY).toBe('⌥⌘G')
    expect(keys(INPUT_HIGHLIGHT_KEY, false)).toBe('Ctrl+Alt+Shift+G')
    // Option is Meta on macOS: ⌥G (Option alone) and ⌥⌘I are not ours.
    expect(matchAppShortcut(k('g', { metaKey: true, altKey: true }), true)).toEqual({ kind: 'input-highlight' })
    expect(ownsTerminalKey(k('g', { metaKey: true, altKey: true }), true)).toBe(true)
    expect(matchAppShortcut(k('g', { altKey: true }), true)).toBeNull()
    expect(matchAppShortcut(k('i', { metaKey: true, altKey: true }), true)).toBeNull()
    // Off macOS: Ctrl+Shift+G stays Changes; Ctrl+Alt+G (AltGr+G) and Ctrl+G stay typing.
    expect(matchAppShortcut(k('G', { ctrlKey: true, shiftKey: true, altKey: true }), false)).toEqual({ kind: 'input-highlight' })
    expect(matchAppShortcut(k('G', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'changes' })
    expect(matchAppShortcut(k('g', { ctrlKey: true, altKey: true }), false)).toBeNull()
    expect(ownsTerminalKey(k('g', { ctrlKey: true }), false)).toBe(false)
  })
})

// Private modules (ADR-076): ⇧⌘1–9 on a Mac (owner, 2026-10-20: Ops on ⇧⌘1;
// ⌥⌘1–9 before), Ctrl+Alt+Shift+1–9 elsewhere, in the sidebar's order, and
// only as many as there are. Without one the chord is nobody's here, so a
// layout whose AltGr is Ctrl+Alt still types its characters in a terminal.
describe('module keys', () => {
  // With Shift held a digit's key is its symbol, and AZERTY's digits are
  // shifted anyway: the code is what is matched.
  const ev = (d: number, mods: Partial<KeyLike>): KeyLike => ({ key: '!@#$%^&*('[d - 1]!, code: `Digit${d}`, altKey: false, ctrlKey: false, metaKey: false, shiftKey: false, ...mods } as KeyLike)
  afterEach(() => setModuleKeyCount(0))

  it('are nobody\'s without a module', () => {
    setModuleKeyCount(0)
    expect(matchAppShortcut(ev(1, { metaKey: true, shiftKey: true }), true)).toBeNull()
    expect(matchAppShortcut(ev(1, { ctrlKey: true, altKey: true, shiftKey: true }), false)).toBeNull()
  })

  it('open the Nth module on every OS, and only as many as there are', () => {
    setModuleKeyCount(2)
    for (const d of [1, 2]) {
      const mac = matchAppShortcut(ev(d, { metaKey: true, shiftKey: true }), true)
      expect(mac).toEqual({ kind: 'module', index: d - 1 })
      expect(keys(moduleKey(d - 1)!, true)).toBe(`⇧⌘${d}`)
      expect(keys(moduleKey(d - 1)!, false)).toBe(`Ctrl+Alt+Shift+${d}`)
      expect(matchAppShortcut(ev(d, { ctrlKey: true, altKey: true, shiftKey: true }), false)).toEqual(mac)
    }
    expect(matchAppShortcut(ev(3, { metaKey: true, shiftKey: true }), true)).toBeNull()
    // ⌥⌘digit is no longer theirs on a Mac.
    expect(matchAppShortcut(ev(1, { metaKey: true, altKey: true }), true)).toBeNull()
    // A key with no code (a synthetic event) is not matched by its symbol.
    expect(matchAppShortcut({ key: '!', metaKey: true, shiftKey: true, altKey: false, ctrlKey: false }, true)).toBeNull()
    // ⌘1 stays the first tab, Ctrl+Shift+1 too.
    expect(matchAppShortcut(ev(1, { metaKey: true }), true)).toEqual({ kind: 'tab', index: 0 })
    expect(matchAppShortcut(ev(1, { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'tab', index: 0 })
    // ⇧⌘0 stays the interface's default size.
    expect(matchAppShortcut({ key: ')', code: 'Digit0', metaKey: true, shiftKey: true, altKey: false, ctrlKey: false }, true)).toEqual({ kind: 'zoom', step: 0 })
  })

  it('stop at nine, and say which three macOS takes for screenshots', () => {
    expect(moduleKey(0)).toBe('⇧⌘1')
    expect(moduleKey(8)).toBe('⇧⌘9')
    expect(moduleKey(9)).toBeUndefined()
    expect([0, 1, 2, 3, 4, 5, 8].map((i) => macTakenModuleKey(i, true))).toEqual([false, false, true, true, true, false, false])
    expect(macTakenModuleKey(2, false)).toBe(false)
    // Every digit spelled off macOS has no Mac glyph and no twin among the tabs.
    for (let i = 0; i < 9; i++) {
      expect(isPlainKeyLabel(keys(moduleKey(i)!, false))).toBe(true)
      expect(keys(moduleKey(i)!, false)).not.toBe(tabKey(i + 1, false))
    }
  })
})

// The Files tab (ADR-089, owner 2026-10-28): ⇧⌘X opens it, Ctrl+Shift+X
// off macOS; inside it ⌥3–⌥8 (Alt+3–8 off macOS) are its actions, and
// neither OS's spelling is an app chord, so the tab receives them.
import { FILES_KEY } from './appkeys'
import { FILES_ACTIONS, filesAction } from './fsapi'

describe('the Files keys, on every OS', () => {
  const ev = (code: string, key: string, mods: Partial<KeyLike>): KeyLike => ({ key, code, altKey: false, ctrlKey: false, metaKey: false, shiftKey: false, ...mods } as KeyLike)
  it('opens Files with ⇧⌘X on a Mac and Ctrl+Shift+X on Windows and Linux, and leaves Ctrl+X to the terminal', () => {
    expect(FILES_KEY).toBe('⇧⌘X')
    expect(keys(FILES_KEY, false)).toBe('Ctrl+Shift+X')
    expect(SHORTCUTS.find(([k]) => k === FILES_KEY)?.[1]).toMatch(/^Files/)
    expect(matchAppShortcut(ev('KeyX', 'X', { metaKey: true, shiftKey: true }), true)).toEqual({ kind: 'files' })
    expect(matchAppShortcut(ev('KeyX', 'X', { ctrlKey: true, shiftKey: true }), false)).toEqual({ kind: 'files' })
    expect(matchAppShortcut(ev('KeyX', 'x', { ctrlKey: true }), false)).toBeNull()
    expect(matchAppShortcut(ev('KeyX', 'x', { metaKey: true }), true)).toBeNull()
    expect(ownsTerminalKey(ev('KeyX', 'x', { ctrlKey: true }), false)).toBe(false)
    // Neither collides: Ctrl+Alt+Shift+F stays feedback off macOS.
    expect(matchAppShortcut(ev('KeyF', 'F', { ctrlKey: true, shiftKey: true, altKey: true }), false)).toEqual({ kind: 'feedback' })
  })
  it('spells the action keys ⌥3 on a Mac and Alt+3 elsewhere, and both reach the tab', () => {
    expect(keys('⌥3–⌥8', true)).toBe('⌥3–⌥8')
    expect(keys('⌥3–⌥8', false)).toBe('Alt+3–Alt+8')
    for (const a of FILES_ACTIONS) {
      expect(keys(a.key, true)).toBe(`⌥${a.digit}`)
      const off = keys(a.key, false)
      expect(off).toBe(`Alt+${a.digit}`)
      expect(isPlainKeyLabel(off)).toBe(true)
      // macOS: Option makes 3 into £; the code is what counts.
      const m = ev(`Digit${a.digit}`, '£', { altKey: true })
      expect(matchAppShortcut(m, true)).toBeNull()
      expect(filesAction(m, true)).toBe(a.id)
      // Windows and Linux, pressed as the label spells it.
      const w = ev(`Digit${a.digit}`, String(a.digit), { altKey: true })
      expect(matchAppShortcut(w, false)).toBeNull()
      expect(filesAction(w, false)).toBe(a.id)
      // The real F-key, where the keyboard sends it.
      expect(filesAction(ev(`F${a.digit}`, `F${a.digit}`, {}), true)).toBe(a.id)
      expect(filesAction(ev(`F${a.digit}`, `F${a.digit}`, {}), false)).toBe(a.id)
      // ⌘ or Ctrl with the digit is a tab, never a Files action.
      expect(filesAction(ev(`Digit${a.digit}`, String(a.digit), { metaKey: true }), true)).toBeNull()
      expect(filesAction(ev(`Digit${a.digit}`, String(a.digit), { ctrlKey: true, shiftKey: true }), false)).toBeNull()
    }
  })
})

