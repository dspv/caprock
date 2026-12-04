/**
 * The UI's regex lookbehinds were rewritten without lookbehind (iOS before
 * 16.4 cannot parse one; lib/notAfter). Each rewrite is checked here against
 * its old lookbehind version, kept below as the oracle (Node has lookbehind;
 * these files never reach a bundle): fixed cases for the edges the
 * lookbehind guarded — the start of the text, each excluded preceding
 * character, letters outside the BMP where `\p{L}` was used, and two matches
 * side by side under the `g` flag — then a few thousand random strings built
 * from the characters that matter.
 */
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { charBefore, matchesNotAfter, replaceNotAfter } from './notAfter'
import { safeHref, trimUrl } from './autolink'
import { docInlines } from '@/components/Prose'
import { wrappedLines } from '@/components/ReviewNotes'
import { applyLearnedFixes, learnFromEdit, resetLearnedMemo } from './dictationLearn'
import { firstSentence } from './sessionNames'
import { devUrlOf, devUrlsIn } from './devservers'
import { mdPathsIn } from './mdreader'
import { Aliaser } from './panelShare'

/** A seeded generator, so a failure names a string that comes back. */
function rng(seed: number) {
  return () => {
    seed = (seed + 0x6d2b79f5) | 0
    let t = Math.imul(seed ^ (seed >>> 15), 1 | seed)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

/** `n` random strings, each up to `max` tokens from `parts`. */
function strings(parts: string[], n = 3000, max = 12, seed = 1): string[] {
  const r = rng(seed)
  const out: string[] = []
  for (let i = 0; i < n; i++) {
    let s = ''
    const len = Math.floor(r() * (max + 1))
    for (let j = 0; j < len; j++) s += parts[Math.floor(r() * parts.length)]
    out.push(s)
  }
  return out
}

/** Index and text of every match. */
const hits = (it: Iterable<RegExpExecArray>) => [...it].map((m) => [m.index, m[0]])
const oracleHits = (text: string, re: RegExp) => [...text.matchAll(re)].map((m) => [m.index, m[0]])

describe('matchesNotAfter', () => {
  it('finds what a negative lookbehind finds, at the start and after an excluded character', () => {
    const text = 'ab xab -ab ab'
    expect(hits(matchesNotAfter(text, /ab/g, /[a-z]/))).toEqual([[0, 'ab'], [8, 'ab'], [11, 'ab']])
    expect(hits(matchesNotAfter(text, /ab/g, /[a-z]/))).toEqual(oracleHits(text, /(?<![a-z])ab/g))
  })

  it('finds two matches side by side, where consuming the preceding character would lose the second', () => {
    // `.x.` not after a letter: the second starts right after the first, and
    // its preceding character is the first one's last.
    const text = '.x..x.'
    expect(hits(matchesNotAfter(text, /\.x\./g, /[a-z]/))).toEqual([[0, '.x.'], [3, '.x.']])
    expect(text.replace(/(^|[^a-z])\.x\./g, '$1#')).toBe('#.x.') // the prefix rewrite misses one
    expect(replaceNotAfter(text, /\.x\./g, /[a-z]/, () => '#')).toBe('##')
  })

  it('goes on from the next character after a refused match, so a match inside it is still found', () => {
    const text = 'yx.x.x'
    expect(hits(matchesNotAfter(text, /x\.x/g, /[a-z]/))).toEqual(oracleHits(text, /(?<![a-z])x\.x/g))
    expect(hits(matchesNotAfter(text, /x\.x/g, /[a-z]/))).toEqual([[3, 'x.x']])
  })

  it('reads the code point before a match in a u pattern, and steps over a surrogate pair', () => {
    expect(charBefore('a\u{1d400}b', 3, true)).toBe('\u{1d400}')
    expect(charBefore('a\u{1d400}b', 3, false)).toBe('\udc00')
    expect(charBefore('ab', 0, true)).toBe('')
    for (const text of ['\u{1d400}ab', 'a\u{1d400}b\u{1d400}b', 'x\u{1d400}\u{1d401}b', '1ab ab']) {
      expect(hits(matchesNotAfter(text, /\p{L}?b/gu, /\p{L}/u))).toEqual(oracleHits(text, /(?<!\p{L})\p{L}?b/gu))
    }
  })

  it('agrees with the lookbehind on random text', () => {
    for (const text of strings(['a', 'b', '.', ' ', '\u{1d400}', 'é', '1'], 2000, 10, 7)) {
      expect(hits(matchesNotAfter(text, /[.b]\p{L}?/gu, /[\p{L}\p{N}]/u)), text).toEqual(oracleHits(text, /(?<![\p{L}\p{N}])[.b]\p{L}?/gu))
      expect(hits(matchesNotAfter(text, /b?/g, /a/)), text).toEqual(oracleHits(text, /(?<!a)b?/g))
    }
  })

  it('wants a global pattern', () => {
    expect(() => [...matchesNotAfter('a', /a/, /b/)]).toThrow(/global/)
  })
})

describe('ReviewNotes wrappedLines, words split at spaces', () => {
  function oldWrapped(p: string, perRow: number): number {
    let rows = 1
    let col = 0
    for (const word of p.split(/(?<= )/)) {
      const bare = word.trimEnd().length
      if (col > 0 && col + bare > perRow) { rows += 1; col = 0 }
      let w = word.length
      while (col === 0 && w - (word.length - bare) > perRow) { rows += 1; w -= perRow }
      col += w
    }
    return rows
  }

  it('counts as before at the edges', () => {
    for (const p of ['', ' ', '  ', 'a', 'a ', ' a', 'a  b', 'aaaa bbbb', 'aaaaaaaaaaaa', '   aaaa   ', 'a b c d e f']) {
      for (const per of [1, 2, 3, 4, 8]) expect(wrappedLines(p, per), `${JSON.stringify(p)} at ${per}`).toBe(oldWrapped(p, per))
    }
  })

  it('agrees with split(/(?<= )/) on random text', () => {
    const r = rng(3)
    for (const p of strings(['a', 'bb', ' ', '  ', 'ccccc'], 3000, 10, 3)) {
      const per = 1 + Math.floor(r() * 9)
      expect(wrappedLines(p, per), `${JSON.stringify(p)} at ${per}`).toBe(oldWrapped(p, per))
    }
  })
})

describe('Prose docInlines, *italic* and _italic_', () => {
  type Opts = { reply?: boolean }
  function oldDocInlines(line: string, opts: Opts = {}) {
    const out: { text: string; [k: string]: unknown }[] = []
    const re = /!\[([^\]]*)\]\(([^)\s]*)(?:\s+"[^"]*")?\)|\[([^\]]+)\]\(([^)\s]+)(?:\s+"[^"]*")?\)|<(https?:\/\/[^>\s]+)>|`([^`]+)`|\*\*([^*]+)\*\*|__([^_]+)__|(?<![\w*])\*([^*\s][^*]*)\*(?!\w)|(?<!\w)_([^_\s][^_]*)_(?!\w)|\b(https?:\/\/[^\s<>"'`]+)|~~([^~\s](?:[^~]*[^~\s])?)~~/gi
    let last = 0
    for (let m = re.exec(line); m; m = re.exec(line)) {
      if (m[12] !== undefined) {
        if (!opts.reply) continue
        if (m.index > last) out.push({ text: line.slice(last, m.index) })
        out.push({ text: m[12], strike: true })
        last = m.index + m[0].length
        continue
      }
      if (m[11] !== undefined) {
        const url = trimUrl(m[11])
        if (!safeHref(url)) continue
        if (m.index > last) out.push({ text: line.slice(last, m.index) })
        out.push({ text: url, href: url })
        last = m.index + url.length
        re.lastIndex = last
        continue
      }
      if (m.index > last) out.push({ text: line.slice(last, m.index) })
      if (m[1] !== undefined) out.push({ text: m[1] || 'image', image: true, src: m[2] ?? '' })
      else if (m[3] !== undefined) out.push({ text: m[3], href: m[4] })
      else if (m[5] !== undefined) out.push({ text: m[5], href: m[5] })
      else if (m[6] !== undefined) out.push({ text: m[6], code: true })
      else if (m[7] !== undefined || m[8] !== undefined) out.push({ text: m[7] ?? m[8] ?? '', bold: true })
      else out.push({ text: m[9] ?? m[10] ?? '', italic: true })
      last = m.index + m[0].length
    }
    if (last < line.length) out.push({ text: line.slice(last) })
    return out
  }

  it('reads emphasis at the start, after a word, after a star and side by side as before', () => {
    const cases: [string, unknown][] = [
      ['*a* b', [{ text: 'a', italic: true }, { text: ' b' }]],
      ['_a_ b', [{ text: 'a', italic: true }, { text: ' b' }]],
      ['x*a* b', [{ text: 'x*a* b' }]],
      ['snake_case_name', [{ text: 'snake_case_name' }]],
      ['**a*b*', [{ text: '**a*b*' }]],
      ['**a** *b*', [{ text: 'a', bold: true }, { text: ' ' }, { text: 'b', italic: true }]],
      ['*a* *b*', [{ text: 'a', italic: true }, { text: ' ' }, { text: 'b', italic: true }]],
      ['_a_ _b_', [{ text: 'a', italic: true }, { text: ' ' }, { text: 'b', italic: true }]],
      ['(*a*) and -_b_-', [{ text: '(' }, { text: 'a', italic: true }, { text: ') and -' }, { text: 'b', italic: true }, { text: '-' }]],
      ['2*3*4', [{ text: '2*3*4' }]],
    ]
    for (const [line, want] of cases) {
      expect(docInlines(line), line).toEqual(want)
      expect(docInlines(line), line).toEqual(oldDocInlines(line))
    }
  })

  it('agrees with the lookbehind version on random lines', () => {
    const parts = ['*', '**', '_', '__', 'a', 'B', '1', ' ', '~~', '`', 'http://x.io', '[t](u)', '![i](p)', '<https://y.io>', '(', ')', '-', '.', 'é']
    for (const [i, line] of strings(parts, 4000, 12, 11).entries()) {
      const opts = { reply: i % 2 === 0 }
      expect(docInlines(line, opts), JSON.stringify(line)).toEqual(oldDocInlines(line, opts))
    }
  })
})

describe('dictationLearn applyLearnedFixes, whole words only', () => {
  beforeEach(() => {
    localStorage.clear()
    resetLearnedMemo()
    learnFromEdit('deploy cap rock', 'deploy Caprock', 1)
    learnFromEdit('restart cap rock', 'restart Caprock', 2)
  })
  afterEach(() => {
    localStorage.clear()
    resetLearnedMemo()
  })
  const oracle = (s: string) => s.replace(/(?<![\p{L}\p{N}])cap[^\p{L}\p{N}]+rock(?![\p{L}\p{N}])/giu, 'Caprock')

  it('fixes at the start, side by side and after a mark, never after a letter, a digit or a letter outside the BMP', () => {
    const cases: [string, string][] = [
      ['cap rock', 'Caprock'],
      ['cap rock cap rock', 'Caprock Caprock'],
      ['cap rock,cap rock', 'Caprock,Caprock'],
      ['(Cap Rock)', '(Caprock)'],
      ['xcap rock', 'xcap rock'],
      ['écap rock', 'écap rock'],
      ['\u{1d400}cap rock', '\u{1d400}cap rock'],
      ['9cap rock', '9cap rock'],
      ['\u{1f600}cap rock', '\u{1f600}Caprock'],
    ]
    for (const [s, want] of cases) {
      expect(applyLearnedFixes(s), s).toBe(want)
      expect(applyLearnedFixes(s), s).toBe(oracle(s))
    }
  })

  it('agrees with the lookbehind version on random text', () => {
    for (const s of strings(['cap', 'rock', ' ', '-', 'x', 'é', '\u{1d400}', '1', '\u{1f600}', 'CAP', '.'], 3000, 10, 5)) {
      expect(applyLearnedFixes(s), JSON.stringify(s)).toBe(oracle(s))
    }
  })
})

describe('sessionNames firstSentence', () => {
  const oracle = (s: string) => s.split(/(?<=[.!?])\s|[;:]\s|\s[—–-]\s/)[0] ?? ''

  it('cuts after the mark, at the start and with breaks side by side', () => {
    const cases: [string, string][] = [
      ['Fix it. Then ship', 'Fix it.'],
      ['Fix it! ', 'Fix it!'],
      ['. a', '.'],
      ['; a', ''],
      [' - a', ''],
      ['a.b c', 'a.b c'],
      ['a? b. c', 'a?'],
      ['a: b. c', 'a'],
      ['a — b', 'a'],
      ['a.. b', 'a..'],
      ['no break', 'no break'],
      ['', ''],
    ]
    for (const [s, want] of cases) {
      expect(firstSentence(s), s).toBe(want)
      expect(firstSentence(s), s).toBe(oracle(s))
    }
  })

  it('agrees with the lookbehind split on random text', () => {
    for (const s of strings(['a', '.', '!', '?', ';', ':', ' ', '\n', '—', '–', '-'], 4000, 10, 13)) {
      expect(firstSentence(s), JSON.stringify(s)).toBe(oracle(s))
    }
  })
})

describe('devservers devUrlsIn, a bare host and port', () => {
  const HOST = String.raw`(?:localhost|127(?:\.\d{1,3}){3}|0\.0\.0\.0|\[::1?\]|(?:[a-z0-9-]+\.)+localhost)`
  const WITH_SCHEME = new RegExp(String.raw`\bhttps?://${HOST}(?![\w.-])(?::\d{1,5})?(?:[/?#][^\s"'<>\`]*)?`, 'gi')
  const OLD_BARE = new RegExp(String.raw`(?<![\w/.:@-])${HOST}:\d{2,5}(?:/[^\s"'<>\`]*)?`, 'gi')
  function oldDevUrlsIn(line: string) {
    if (!/localhost|127\.\d|0\.0\.0\.0|\[::/i.test(line)) return []
    const out: { text: string; url: string; start: number; end: number }[] = []
    const taken: [number, number][] = []
    for (const re of [WITH_SCHEME, OLD_BARE]) {
      re.lastIndex = 0
      for (let m = re.exec(line); m; m = re.exec(line)) {
        const text = m[0].replace(/[.,;:!?)\]}'"]+$/, '')
        const start = m.index
        const end = start + text.length
        if (taken.some(([a, b]) => start < b && end > a)) continue
        const url = devUrlOf(text)
        if (!url) continue
        taken.push([start, end])
        out.push({ text, url, start, end })
      }
    }
    return out.sort((a, b) => a.start - b.start)
  }

  it('finds an address at the start and side by side, never after a word, a path, a dot, a colon, an @ or a dash', () => {
    const cases: [string, string[]][] = [
      ['localhost:3000', ['localhost:3000']],
      ['localhost:3000 127.0.0.1:8080', ['localhost:3000', '127.0.0.1:8080']],
      ['xlocalhost:3000', []],
      ['/localhost:3000', []],
      ['.localhost:3000', []],
      [':localhost:3000', []],
      ['@localhost:3000', []],
      ['-localhost:3000', []],
      ['(localhost:3000)', ['localhost:3000']],
      ['a.localhost:5173', ['a.localhost:5173']],
    ]
    for (const [line, want] of cases) {
      expect(devUrlsIn(line).map((h) => h.text), line).toEqual(want)
      expect(devUrlsIn(line), line).toEqual(oldDevUrlsIn(line))
    }
  })

  it('agrees with the lookbehind version on random lines', () => {
    const parts = ['localhost:3000', '127.0.0.1:80', 'x.localhost:5173', '[::1]:8080', '0.0.0.0:9000', 'http://', 'a', '/', '.', ':', '@', '-', ' ', '1', 'é']
    for (const line of strings(parts, 3000, 8, 17)) {
      expect(devUrlsIn(line), JSON.stringify(line)).toEqual(oldDevUrlsIn(line))
    }
  })
})

describe('mdreader mdPathsIn', () => {
  const OLD = /(?<![\w/\\.~%-])(?:[A-Za-z]:[\\/]|~[\\/]|\.{1,2}[\\/]|[\\/])?(?:[\w.@+-]+[\\/])*[\w@+-][\w.@+-]*\.(?:md|mdx|markdown)(?::\d+)?(?![\w/\\-])/g
  function oldMdPathsIn(text: string) {
    const out: { start: number; end: number; path: string }[] = []
    OLD.lastIndex = 0
    for (let m = OLD.exec(text); m; m = OLD.exec(text)) {
      const at = m[0].startsWith('@') ? 1 : 0
      out.push({ start: m.index + at, end: m.index + m[0].length, path: m[0].slice(at).replace(/:\d+$/, '') })
    }
    return out
  }

  it('finds a path at the start and side by side, never after a word, a slash, a dot, a tilde, a percent or a dash', () => {
    const cases: [string, string[]][] = [
      ['a.md', ['a.md']],
      ['a.md b.md', ['a.md', 'b.md']],
      ['a.md,b.md', ['a.md', 'b.md']],
      ['@a.md', ['a.md']],
      ['x%a.md', []],
      ['%2Fa.md', []],
      ['~a.md', []],
      ['x-a.md', ['x-a.md']],
      ['%-a.md', []],
      ['b/a.md', ['b/a.md']],
      ['é.a.md', []],
      ['é/a.md', ['/a.md']],
      ['é//a.md', []],
      ['https://h.io/a.md', []],
    ]
    for (const [text, want] of cases) {
      expect(mdPathsIn(text).map((h) => h.path), text).toEqual(want)
      expect(mdPathsIn(text), text).toEqual(oldMdPathsIn(text))
    }
  })

  it('agrees with the lookbehind version on random text', () => {
    const parts = ['a.md', 'b.mdx', 'docs/', './', '~/', 'C:\\', '@', '/', '.', '-', '%', '~', ' ', 'x', '.markdown', ':12', '\\', ',']
    for (const text of strings(parts, 4000, 8, 19)) {
      expect(mdPathsIn(text), JSON.stringify(text)).toEqual(oldMdPathsIn(text))
    }
  })
})

describe('panelShare Aliaser.sweep, a name where it stands whole', () => {
  const names = [
    { kind: 'project' as const, value: 'ui' },
    { kind: 'project' as const, value: 'café' },
    { kind: 'session' as const, value: 'a-b' },
    { kind: 'folder' as const, value: '\u{1d400}x' },
  ]
  function oldSweep(a: Aliaser, text: string): string {
    const pairs = a.pairs()
    const esc = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
    const re = new RegExp(`(?<![\\p{L}\\p{N}_-])(?:${pairs.map(([v]) => esc(v)).join('|')})(?![\\p{L}\\p{N}_-])`, 'giu')
    return text.replace(re, (m) => pairs.find(([v]) => v === m.toLowerCase())?.[1] ?? m)
  }

  it('hides a name at the start and side by side, never inside a word or after _, - or a letter outside the BMP', () => {
    const a = new Aliaser(true, names)
    const cases: [string, string][] = [
      ['ui', 'project 1'],
      ['ui ui', 'project 1 project 1'],
      ['ui/ui.ui', 'project 1/project 1.project 1'],
      ['uiui', 'uiui'],
      ['build', 'build'],
      ['_ui', '_ui'],
      ['-ui', '-ui'],
      ['ü ui', 'ü project 1'],
      ['\u{1d400}ui', '\u{1d400}ui'],
      ['CAFÉ', 'project 2'],
      ['\u{1d400}x \u{1d400}\u{1d400}x', 'folder 1 \u{1d400}\u{1d400}x'],
      ['a-b xa-b a-b-c', 'session 1 xa-b a-b-c'],
    ]
    for (const [s, want] of cases) {
      expect(a.sweep(s), s).toBe(want)
      expect(a.sweep(s), s).toBe(oldSweep(a, s))
    }
  })

  it('agrees with the lookbehind version on random text', () => {
    const a = new Aliaser(true, names)
    for (const s of strings(['ui', 'UI', 'café', 'CAFÉ', 'a-b', '\u{1d400}x', '\u{1d400}', '_', '-', ' ', '/', '.', 'b', '1', 'é'], 4000, 10, 23)) {
      expect(a.sweep(s), JSON.stringify(s)).toBe(oldSweep(a, s))
    }
  })
})
