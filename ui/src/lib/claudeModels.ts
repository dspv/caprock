/**
 * The Claude models Caprock offers: at a session's start (New agent, New
 * session, New chat) and, by family, on a running session's model chip.
 */

// Ordered most capable first, and labelled with the axis someone actually
// picks on: price relative to the others. The ranking is pricing.json's, per
// million output tokens — the figures the Cost screen bills these sessions
// with, not a remembered ordering.
//
// scripts/pricing-propose.py moves a family's line to its newest priced model,
// so keep one entry a line in this shape.
//
// Each label stays within 25 characters: the New agent sheet gives the model
// half a row, in a monospace face, and a longer one was cut off mid-word
// (owner, 2026-10-09). A test holds every label to that width.
//
// Each label carries the exact version. "Opus 5" read as "the current Opus"
// to the owner, who picked it on 2026-10-07 and got the older model while
// Opus 5.5 was out and missing from this list. A family name without its
// version is a promise about recency the list cannot keep; the test against
// pricing.json fails the build when a newer model of a family is priced but
// not offered here.
//
// Fable 5 was missing entirely, which is the same failure the Gemini list
// above already made once: a list written from what came to mind rather than
// from what the machine can run. `claude --help` names `fable` alongside
// `opus` and `sonnet` as the aliases for the latest models, pricing.json
// carries `claude-fable-5`, and it answered a real prompt on this machine.
// `claude-mythos-5` is in pricing.json too and is deliberately NOT here: the
// real binary rejects it with "may not exist or you may not have access to
// it". Being in the pricing table means we can cost a model, never that this
// account can call it — the only proof that belongs in this list is a live
// answer from the real `claude`.
export const MODELS: [value: string, label: string][] = [
  ['claude-fable-5-2', 'Fable 5.2 · top, priciest'],
  ['claude-opus-5-6', 'Opus 5.6 · all-rounder'],
  ['claude-sonnet-5-6', 'Sonnet 5.6 · fast, cheap'],
  ['claude-haiku-5-5', 'Haiku 5.5 · cheapest'],
]

/** The word Claude Code's own menu and aliases use: "claude-opus-5-6" → "opus". */
export function modelFamily(id: string | undefined): string {
  return /^claude-(fable|opus|sonnet|haiku)-/.exec(id ?? '')?.[1] ?? ''
}

/** The model a Claude session starts on: the newest Opus offered. */
export const DEFAULT_CLAUDE_MODEL = MODELS.find(([v]) => modelFamily(v) === 'opus')![0]

/**
 * A saved Claude pick as it starts today: itself while it is offered, else the
 * newest of its family. A pick names an exact version, so without this someone
 * who once picked Opus 5.5 stayed on it after Opus 5.6 took its place in the
 * list (owner, 2026-12-27).
 */
export function newestClaudeModel(id: string): string {
  if (MODELS.some(([v]) => v === id)) return id
  const family = modelFamily(id) || id
  return MODELS.find(([v]) => modelFamily(v) === family)?.[0] ?? DEFAULT_CLAUDE_MODEL
}
