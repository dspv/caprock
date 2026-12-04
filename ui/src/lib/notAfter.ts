/**
 * A negative lookbehind at the start of a pattern, done by hand.
 *
 * Safari and every iPhone web view before iOS 16.4 do not know regex
 * lookbehind. A literal with one is a syntax error when its module is
 * parsed, so the whole chunk fails to load (the iPhone app showed its error
 * screen on iOS 15); a `new RegExp` with one throws when it runs. The UI's
 * sources are kept free of both (`noLookbehind.test.ts`).
 *
 * `matchesNotAfter(text, re, before)` finds exactly what `re` behind a
 * negative lookbehind for `before` would: a match whose preceding character
 * `before` matches is dropped, and
 * the search goes on from the next character, as the regex engine would after
 * the lookbehind failed there. Nothing is consumed, so two matches side by
 * side are both found, as with the lookbehind. The start of the text has no
 * preceding character. With the `u` flag the preceding character is a whole
 * code point (a letter outside the BMP is two UTF-16 units), as it is for a
 * lookbehind in a `u` pattern.
 */

/** The character just before `i`: one code unit, or with `unicode` one code point. */
export function charBefore(text: string, i: number, unicode: boolean): string {
  if (i <= 0) return ''
  const lo = text.charCodeAt(i - 1)
  if (unicode && i >= 2 && lo >= 0xdc00 && lo <= 0xdfff) {
    const hi = text.charCodeAt(i - 2)
    if (hi >= 0xd800 && hi <= 0xdbff) return text.slice(i - 2, i)
  }
  return text[i - 1]!
}

/** The index after `i`: one code unit on, or with `unicode` one code point, as the engine steps. */
function stepFrom(text: string, i: number, unicode: boolean): number {
  if (!unicode || i + 1 >= text.length) return i + 1
  const hi = text.charCodeAt(i)
  const lo = text.charCodeAt(i + 1)
  return hi >= 0xd800 && hi <= 0xdbff && lo >= 0xdc00 && lo <= 0xdfff ? i + 2 : i + 1
}

/**
 * Every match of the global `re` in `text` that does not follow a character
 * `before` matches (`before` tests one character and must not be global).
 */
export function* matchesNotAfter(text: string, re: RegExp, before: RegExp): Generator<RegExpExecArray> {
  if (!re.global) throw new Error('matchesNotAfter needs a global pattern')
  re.lastIndex = 0
  for (let m = re.exec(text); m; m = re.exec(text)) {
    const at = m.index
    if (at > 0 && before.test(charBefore(text, at, re.unicode))) {
      re.lastIndex = stepFrom(text, at, re.unicode)
      continue
    }
    if (m[0] === '') re.lastIndex = stepFrom(text, at, re.unicode)
    yield m
  }
}

/** `text.replace(re, fn)` with the lookbehind: each match not after `before` replaced with `fn(match)`. */
export function replaceNotAfter(text: string, re: RegExp, before: RegExp, fn: (m: RegExpExecArray) => string): string {
  let out = ''
  let last = 0
  for (const m of matchesNotAfter(text, re, before)) {
    out += text.slice(last, m.index) + fn(m)
    last = m.index + m[0].length
  }
  return out + text.slice(last)
}
