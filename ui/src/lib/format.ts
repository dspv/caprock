// Number/time formatting shared by every screen. Costs are USD at API list
// price — on a subscription plan they are an API-price equivalent, not money
// out of pocket; the UI labels them so.

import { dateWords } from './dateformat'

const usd2 = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', minimumFractionDigits: 2, maximumFractionDigits: 2 })
const usd4 = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', minimumFractionDigits: 4, maximumFractionDigits: 4 })
// Built once: a NumberFormat costs far more to make than to use, and the
// inspector formats tokens on every render of the workspace.
const int = new Intl.NumberFormat('en-US')

// A dashboard that prints "$∞" or "NaNh NaNm" has stopped being measured, so
// every formatter falls back to an em dash rather than rendering garbage.
// Number.isFinite also rejects a non-number arriving from the wire, which
// Number.isNaN does not.
function finite(v: unknown): number | null {
  return typeof v === 'number' && Number.isFinite(v) ? v : null
}

export function fmtUSD(v: number | undefined | null): string {
  if (finite(v) === null) return '—'
  v = v as number
  if (v !== 0 && Math.abs(v) < 0.01) return usd4.format(v)
  return usd2.format(v)
}

/**
 * A headline dollar figure, short: whole dollars under $1,000 ($159), then
 * $16.8k, $168k, $1.2M. For the big Lifetime figures, where cents on
 * $16,817.45 were noise (owner, 2026-10-11); the exact sum goes in a tooltip.
 */
export function fmtUSDShort(v: number | undefined | null): string {
  if (finite(v) === null) return '—'
  v = v as number
  const abs = Math.abs(v)
  if (abs >= 1_000_000) return `${v < 0 ? '-' : ''}$${trim(abs / 1_000_000, 1)}M`
  if (abs >= 100_000) return `${v < 0 ? '-' : ''}$${Math.round(abs / 1000)}k`
  if (abs >= 1_000) return `${v < 0 ? '-' : ''}$${trim(abs / 1000, 1)}k`
  if (abs >= 1) return `${v < 0 ? '-' : ''}$${Math.round(abs).toLocaleString('en-US')}`
  return fmtUSD(v)
}

/**
 * A headline dollar figure in whole dollars from $100: $7,562, not
 * $7,562.05 — cents on a four-digit total are noise (owner, 2026-11-16). The
 * exact sum goes in a tooltip. Under $100 the cents still say something.
 */
export function fmtUSDWhole(v: number | undefined | null): string {
  if (finite(v) === null) return '—'
  v = v as number
  if (Math.abs(v) < 100) return fmtUSD(v)
  return `${v < 0 ? '-' : ''}$${Math.round(Math.abs(v)).toLocaleString('en-US')}`
}

/** A token count to three significant figures, for a tile: 31.2M, 475M, 13.1B. */
export function fmtTokensShort(v: number | undefined | null): string {
  if (finite(v) === null) return '—'
  v = v as number
  const abs = Math.abs(v)
  const unit = abs >= 1e9 ? [1e9, 'B'] as const : abs >= 1e6 ? [1e6, 'M'] as const : abs >= 1e4 ? [1e3, 'k'] as const : null
  if (!unit) return int.format(v)
  const n = abs / unit[0]
  const digits = n >= 100 ? 0 : n >= 10 ? 1 : 2
  return `${v < 0 ? '-' : ''}${trim(n, digits)}${unit[1]}`
}

/** A count, short where room is tight: 781, 7.8k, 35.2k, 1.2M. */
export function fmtCountShort(v: number | undefined | null): string {
  if (finite(v) === null) return '—'
  v = v as number
  const abs = Math.abs(v)
  if (abs >= 999_950) return `${v < 0 ? '-' : ''}${trim(abs / 1_000_000, 1)}M`
  if (abs >= 1_000) return `${v < 0 ? '-' : ''}${trim(abs / 1000, 1)}k`
  return String(Math.round(v))
}

/** Thousands with three decimals ($16.818k) — a panel total; plain below $1,000. */
export function fmtUSDk(v: number | undefined | null): string {
  if (finite(v) === null) return '—'
  v = v as number
  if (Math.abs(v) < 1_000) return fmtUSD(v)
  return `${v < 0 ? '-' : ''}$${(Math.abs(v) / 1000).toFixed(3)}k`
}

/**
 * k, M or B with two decimals from 1,000 up: 7.92k, 1.25M, 13.71B; below
 * 1,000 undefined, for the caller's own precision. A value that rounds to
 * 1000.00 of a unit steps up to the next (999,999 → 1.00M).
 */
function compactUnit(v: number): string | undefined {
  const abs = Math.abs(v)
  if (abs < 1_000) return undefined
  const units = [[1e3, 'k'], [1e6, 'M'], [1e9, 'B']] as const
  let i = abs >= 1e9 ? 2 : abs >= 1e6 ? 1 : 0
  while (i < units.length - 1 && Number((abs / units[i]![0]).toFixed(2)) >= 1000) i++
  const [div, unit] = units[i]!
  return `${v < 0 ? '-' : ''}${(abs / div).toFixed(2)}${unit}`
}

/**
 * A big figure in a narrow cell (the cockpit's Spend Numbers, owner,
 * 2026-11-19: "use multipliers k, M… up to two decimals"): $412.30 below
 * $1,000, then $7.92k, $1.25M, $3.40B. The exact sum goes in its title.
 */
export function fmtUSDCompact(v: number | undefined | null): string {
  if (finite(v) === null) return '—'
  const c = compactUnit(v as number)
  if (c === undefined) return fmtUSD(v)
  return c.startsWith('-') ? `-$${c.slice(1)}` : `$${c}`
}

/** A count in a narrow cell: 999, then 182.05k, 1.25M, 13.71B. */
export function fmtCountCompact(v: number | undefined | null): string {
  if (finite(v) === null) return '—'
  return compactUnit(v as number) ?? int.format(Math.round(v as number))
}

function trim(n: number, digits: number): string {
  return n.toFixed(digits).replace(/\.0+$/, '')
}

export function fmtTokens(v: number | undefined | null): string {
  if (finite(v) === null) return '—'
  v = v as number
  const abs = Math.abs(v)
  if (abs >= 1_000_000_000) return `${(v / 1_000_000_000).toFixed(2)}B`
  if (abs >= 1_000_000) return `${(v / 1_000_000).toFixed(2)}M`
  if (abs >= 10_000) return `${(v / 1_000).toFixed(1)}k`
  return int.format(v)
}

/** Bytes, in the units a person reads them in.
 *
 *  Kept separate from fmtTokens because these are not tokens and must never
 *  read as though they were: a tool's output is text that gets billed on the
 *  *next* turn, at a ratio that depends on what the text is. MB and KB say
 *  "this is a size"; a bare "58.7M" beside a token column would not. */
export function fmtBytes(v: number | undefined | null): string {
  if (finite(v) === null) return '—'
  v = v as number
  const abs = Math.abs(v)
  if (abs >= 1_000_000_000) return `${(v / 1_000_000_000).toFixed(1)}GB`
  if (abs >= 1_000_000) return `${(v / 1_000_000).toFixed(1)}MB`
  if (abs >= 1_000) return `${Math.round(v / 1_000)}KB`
  return `${v}B`
}

export function fmtPct(v: number | undefined | null, digits = 0): string {
  if (finite(v) === null) return '—'
  // Round DOWN, not to nearest: a 99.514% cache hit rate shown as "100%" reads
  // as a fabricated score in a product whose whole claim is that its numbers
  // are measured. Flooring also means a percentage never overstates what was
  // actually achieved — 89.9% is 89%, not 90%.
  const n = v as number
  if (digits === 0) {
    const floored = Math.floor(n)
    return `${Number.isFinite(floored) ? floored : 0}%`
  }
  // toFixed throws outside 0-100 digits; clamp rather than crash a render.
  const d = Math.min(100, Math.max(0, Math.trunc(finite(digits) ?? 0)))
  return `${(v as number).toFixed(d)}%`
}

export function fmtAgo(iso: string | number | undefined, now = Date.now()): string {
  if (!iso) return '—'
  const t = typeof iso === 'number' ? iso : Date.parse(iso)
  if (Number.isNaN(t)) return '—'
  const s = Math.max(0, Math.round((now - t) / 1000))
  if (s < 5) return 'now'
  if (s < 60) return `${s}s ago`
  const m = Math.floor(s / 60)
  if (m < 60) return `${m}m ago`
  const h = Math.floor(m / 60)
  if (h < 48) return `${h}h ago`
  return `${Math.floor(h / 24)}d ago`
}

export function fmtDuration(ms: number): string {
  // Was the only formatter with no guard: an empty range makes avg_session_sec
  // a 0/0 on the Go side, and the stat tile rendered a literal "NaNh NaNm".
  if (finite(ms) === null) return '—'
  if (ms < 1000) return `${Math.round(ms)}ms`
  const s = Math.round(ms / 1000)
  if (s < 60) return `${s}s`
  const m = Math.floor(s / 60)
  if (m < 60) return `${m}m ${s % 60}s`
  const h = Math.floor(m / 60)
  return `${h}h ${m % 60}m`
}

export function shortId(id: string): string {
  return id.length > 8 ? id.slice(0, 8) : id
}

export function basename(p: string): string {
  const t = p.replace(/[\\/]+$/, '')
  const i = Math.max(t.lastIndexOf('/'), t.lastIndexOf('\\'))
  return i >= 0 ? t.slice(i + 1) : t
}

// fmtTool shortens a tool name for display. MCP tools arrive as
// `mcp__<server>__<tool>`; the `mcp__` prefix is noise and the full name blows
// past the column, so render it as `<server>·<tool>`. Non-MCP names pass through.
export function fmtTool(name: string): string {
  const m = /^mcp__(.+?)__(.+)$/.exec(name)
  return m ? `${m[1]}·${m[2]}` : name
}

// fmtModel drops a model's trailing snapshot date, which is the only part that
// wraps: `claude-haiku-4-5-20251001` is the same model as `claude-haiku-4-5`,
// and the eight digits push the name onto a second line where every sibling
// fits on one. Only a trailing run of 6+ digits goes — a version like `4-5` is
// what distinguishes two models and always stays.
//
// The full id is not lost, it moves to the row's tooltip: someone reconciling
// against an invoice needs the snapshot, and everyone else needs the column to
// line up.
export function fmtModel(id: string): string {
  return id.replace(/-\d{6,}$/, '…')
}

/** A moment as a reader names it: "12 Sep 14:03", with the year only when it
 *  is not this one. For ended sessions, where "3d ago" alone makes a list of
 *  old sessions impossible to place. */
/**
 * When a session was worked in, as one span: "29 Sep 14:02–16:40", or with
 * both dates when it crossed midnight. An end alone said nothing after a
 * restart — every session closed by it ended at the same minute (FB-037).
 */
export function fmtSpan(from: number, to: number, now = Date.now()): string {
  if (!to) return ''
  if (!from || from >= to) return fmtWhen(to, now)
  const a = new Date(from)
  const b = new Date(to)
  if (a.toDateString() === b.toDateString()) {
    const t = (d: Date) => dateWords(d, 'en-GB', { hour: '2-digit', minute: '2-digit' })
    return `${fmtWhen(from, now)}–${t(b)}`
  }
  return `${fmtWhen(from, now)} – ${fmtWhen(to, now)}`
}

export function fmtWhen(ms: number, now = Date.now()): string {
  if (!ms) return ''
  const d = new Date(ms)
  const sameYear = d.getFullYear() === new Date(now).getFullYear()
  const date = dateWords(d, 'en-GB', sameYear ? { day: 'numeric', month: 'short' } : { day: 'numeric', month: 'short', year: 'numeric' })
  const time = dateWords(d, 'en-GB', { hour: '2-digit', minute: '2-digit' })
  return `${date} ${time}`
}
