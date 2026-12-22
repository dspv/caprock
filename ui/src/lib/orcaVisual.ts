/**
 * Orca's inline visuals in a reply (.ai/04-ui.md § Chat, *Orca visuals*): an
 * agent Orca started saves an HTML page in its chat's scratch folder and puts
 * `::orca-visual{file="x.html" title="…"}` on a line of its own. Caprock
 * showed the line raw where Orca shows the page (the first Orca user's
 * report, 2026-12-22). The grammar is Orca's (github.com/stablyai/orca, MIT;
 * src/shared/native-chat/visuals/native-chat-visual-directive.ts, read
 * 2026-12-22): the whole line, case-sensitive, up to three leading spaces
 * and trailing blanks; lowercase keys with plain quoted values; `file`
 * required, `title` optional, a repeated key refused, an unknown one
 * ignored; never inside a fenced code block; at most 8 a reply.
 * `::orca-webhook{hook="wh_…"}` is a card of Orca's own connectors, which
 * Caprock has no way to read: its line is dropped.
 */

/** A piece of a reply: its words, or a visual to show in their place. */
export type ReplyPart =
  | { kind: 'text'; text: string }
  | { kind: 'visual'; file: string; title: string }

export const MAX_VISUALS = 8
const MAX_LINE = 512
const MAX_FILE = 128
const MAX_TITLE = 120
const FILE_NAME = /^[\p{L}\p{N}][\p{L}\p{M}\p{N}._-]*\.html$/u
const DEVICE = /^(?:con|prn|aux|nul|com[0-9\u00B9\u00B2\u00B3]|lpt[0-9\u00B9\u00B2\u00B3]|conin\$|conout\$)$/i
const FENCE = /^ {0,3}(`{3,}|~{3,})/

/** A visual's file name as Orca allows it: a bare .html name, never a path. */
export function visualFileName(name: string): boolean {
  if (!name || name.length > MAX_FILE || !FILE_NAME.test(name) || name.includes('..')) return false
  return !DEVICE.test(name.slice(0, name.indexOf('.')))
}

function attributes(body: string): Map<string, string> | null {
  const out = new Map<string, string>()
  let rest = body.trim()
  while (rest) {
    const m = /^([a-z]+)="([^"]*)"/.exec(rest)
    if (!m) return null
    const [whole, key, value] = m
    if (out.has(key!) || /[\u0000-\u001f\u007f\\]/.test(value!)) return null
    out.set(key!, value!)
    rest = rest.slice(whole!.length)
    if (rest && !/^[ \t]/.test(rest)) return null
    rest = rest.trimStart()
  }
  return out
}

type Directive = { kind: 'visual'; file: string; title: string } | { kind: 'webhook' }

/** The directive a line is, or null. */
export function directiveOf(line: string): Directive | null {
  const l = line.replace(/\r$/, '')
  if (l.length > MAX_LINE) return null
  const m = /^( {0,3})::orca-(visual|webhook)\{(.*)\}[ \t]*$/.exec(l)
  if (!m) return null
  const attrs = attributes(m[3]!)
  if (!attrs) return null
  if (m[2] === 'webhook') return attrs.get('hook') ? { kind: 'webhook' } : null
  const file = attrs.get('file') ?? ''
  if (!visualFileName(file)) return null
  return { kind: 'visual', file, title: (attrs.get('title') ?? '').slice(0, MAX_TITLE) }
}

/**
 * A reply split at its directive lines, in order. A reply with none is one
 * text part, the same string, so the caller can skip the split.
 */
export function replyParts(text: string): ReplyPart[] {
  if (!text.includes('::orca-')) return [{ kind: 'text', text }]
  const out: ReplyPart[] = []
  let buf: string[] = []
  let fence = ''
  let visuals = 0
  const flush = () => {
    const t = buf.join('\n')
    if (t.trim()) out.push({ kind: 'text', text: t })
    buf = []
  }
  for (const line of text.split('\n')) {
    const f = FENCE.exec(line)
    if (f) {
      const mark = f[1]!
      if (!fence) fence = mark
      else if (mark[0] === fence[0] && mark.length >= fence.length) fence = ''
      buf.push(line)
      continue
    }
    const d = fence ? null : directiveOf(line)
    if (!d || (d.kind === 'visual' && visuals >= MAX_VISUALS)) {
      buf.push(line)
      continue
    }
    flush()
    if (d.kind === 'visual') {
      visuals++
      out.push(d)
    }
  }
  flush()
  return out.length ? out : [{ kind: 'text', text: '' }]
}
