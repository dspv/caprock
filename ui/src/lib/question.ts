/**
 * A question an agent asks with options (Claude Code's AskUserQuestion), as
 * its input carries it, and whether its card in the chat can answer it with
 * a tap (ADR-096, re-homed onto the session chat 2026-12-07). The daemon
 * reads the screen before it types and refuses anything else (409/422); this
 * only decides what the card offers.
 */

export interface AskedQuestion {
  question: string
  options: string[]
}

/** What AskUserQuestion asks: each question and its options' labels. */
export function questionsOf(input: unknown): AskedQuestion[] {
  const qs = (input && typeof input === 'object' ? (input as { questions?: unknown }).questions : undefined)
  if (!Array.isArray(qs)) return []
  return qs.flatMap((q: unknown) => {
    if (!q || typeof q !== 'object') return []
    const { question, options } = q as { question?: unknown; options?: unknown }
    if (typeof question !== 'string' || !question.trim()) return []
    const opts = Array.isArray(options)
      ? options.map((o: unknown) => (typeof o === 'string' ? o : o && typeof o === 'object' ? String((o as { label?: unknown }).label ?? '') : '')).filter((s) => s.trim() !== '')
      : []
    return [{ question: question.trim(), options: opts }]
  })
}

/** One option on a tappable card. */
export interface TapOption {
  /** Its label without the agent's "(Recommended)" marker. */
  label: string
  recommended: boolean
}

/** A question a tap can answer: one question, single-select, 1–8 options. */
export interface Tappable {
  question: string
  options: TapOption[]
  /** Free text can go on the Other row; a question with previews has none. */
  other: boolean
}

const RECOMMENDED = /\s*\(recommended\)\s*/i

/**
 * The question a tap can answer, or null when only the terminal can: several
 * questions in one dialog, a multi-select, or no options (the daemon's own
 * rule, agents.QuestionDialog.Answerable).
 */
export function tappableQuestion(input: unknown): Tappable | null {
  const qs = (input && typeof input === 'object' ? (input as { questions?: unknown }).questions : undefined)
  if (!Array.isArray(qs) || qs.length !== 1) return null
  const q = qs[0] as { question?: unknown; multiSelect?: unknown; options?: unknown } | null
  if (!q || typeof q !== 'object' || typeof q.question !== 'string' || !q.question.trim() || q.multiSelect === true || !Array.isArray(q.options)) return null
  let previews = false
  const options: TapOption[] = []
  for (const o of q.options as unknown[]) {
    const raw = typeof o === 'string' ? o : o && typeof o === 'object' ? String((o as { label?: unknown }).label ?? '') : ''
    if (!raw.trim()) continue
    if (o && typeof o === 'object' && (o as { preview?: unknown }).preview != null) previews = true
    options.push({ label: raw.replace(RECOMMENDED, ' ').trim() || raw.trim(), recommended: RECOMMENDED.test(raw) })
  }
  if (options.length === 0 || options.length > 8) return null
  return { question: q.question.trim(), options, other: !previews }
}
