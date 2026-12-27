// Dates in words, from formatters that are kept.
//
// `date.toLocaleTimeString([], { hour: '2-digit', … })` builds a whole
// Intl.DateTimeFormat for one string and drops it. In WebKit, the app's
// window, that is about 31 µs and 13 KB each time against 0.4 µs for a kept
// one, and the workspace writes dates on every event of a working agent: a
// window left open made some 185 a second and held 7,000 at once
// (measured 2026-12-27). dateformat.test.ts keeps the direct calls out.

type Locale = string | [] | undefined

const kept = new Map<string, Intl.DateTimeFormat>()
let zone = NaN

/**
 * What `toLocaleString` with the same locale and options says. The options
 * must name at least one field: that is what makes the three `toLocale…`
 * methods and `Intl.DateTimeFormat` agree.
 */
export function dateWords(at: Date | number, locale: Locale, options: Intl.DateTimeFormatOptions): string {
  const d = typeof at === 'number' ? new Date(at) : at
  if (Number.isNaN(d.getTime())) return 'Invalid Date'
  // A formatter keeps the time zone it was built in; a laptop travels.
  const now = new Date().getTimezoneOffset()
  if (now !== zone) {
    kept.clear()
    zone = now
  }
  const key = `${locale ?? ''}|${JSON.stringify(options)}`
  let f = kept.get(key)
  if (!f) kept.set(key, (f = new Intl.DateTimeFormat(locale, options)))
  return f.format(d)
}
