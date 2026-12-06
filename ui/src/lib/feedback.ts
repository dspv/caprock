/**
 * Turning a few words into a message to Caprock, or a filed issue.
 *
 * Two ways out, both only on the user's click. **Send** posts the words to
 * caprock.dev through the daemon (`POST /v1/feedback`, ADR-126): the text, the
 * kind, an email if typed, and the version line while diagnostics are kept —
 * nothing else, and never a screenshot. It exists because a person without a
 * GitHub account, or who wants no public issue, sent nothing at all. **Open
 * as a GitHub issue** composes a GitHub issue URL and opens it; the user sees
 * the whole thing, edits it if they want, and presses Submit themselves, with
 * the full diagnostics and the screenshots.
 *
 * There is deliberately no rewriting of what the user typed. Making prose out
 * of "button is crooked" needs a model, and Caprock has no API calls; adding
 * one would mean asking for a key or posting their words to a model's
 * server. Structure does the same job: their
 * words verbatim (the first line as the title), a kind, and a diagnostics
 * block underneath.
 *
 * Screenshots cannot travel in a URL, and uploading them anywhere would be
 * the thing we are avoiding, so they go the way a person would carry them:
 * on the clipboard, one at a time, into GitHub's own comment box
 * (`lib/attachments.ts`).
 */
import type { Status } from './api'
import { isWorkspaceHash } from './appmode'
import { parseHash, type Route } from './router'
import { moduleName } from './modules'

export type FeedbackKind = 'bug' | 'idea' | 'question'

/**
 * Bug, Idea or Question, chosen under *Details* in the one-box form; Bug
 * unless changed, because that is what most reports are. Each maps to a
 * label that exists on dspv/caprock (`gh label list`): a label that does not
 * exist is dropped by GitHub without a word, so the mapping is pinned by a
 * test. "Unclear" and "other" were folded into Question: both already went
 * out with the `question` label.
 */
export const KINDS: { id: FeedbackKind; label: string; gh: string }[] = [
  { id: 'bug', label: 'Bug', gh: 'bug' },
  { id: 'idea', label: 'Idea', gh: 'enhancement' },
  { id: 'question', label: 'Question', gh: 'question' },
]

/** Where issues go. */
const REPO = 'dspv/caprock'

/**
 * context is exactly what gets attached, and it is a short list on purpose.
 *
 * Version and platform make a report reproducible. Scale (events, sessions)
 * separates "it broke immediately" from "it broke on a large history". Hooks
 * and orchestration decide which code path was even running.
 *
 * Deliberately absent: project names, file paths, and cost. Those are the
 * user's repositories and the user's money, and neither helps us fix a
 * crooked button. The data directory path is left out for the same reason —
 * it contains their username.
 */
export function context(status: Status | undefined, screen: string): string[] {
  if (!status) return [`Screen: ${screen}`]
  const hooks = status.hooks
  const hooksState = !hooks
    ? 'unknown'
    : (hooks.missing?.length ?? 0) > 0
      ? 'partly installed'
      : hooks.shim_exists
        ? 'installed'
        : 'not installed'
  return [
    `Caprock ${status.version}${status.platform ? ` (${status.platform})` : ''}`,
    `Screen: ${screen}`,
    `${status.events.toLocaleString('en-US')} events${status.owned_active ? ` · ${status.owned_active} owned session(s) running` : ''}`,
    `Hooks: ${hooksState} · Orchestration: ${status.orchestration ? 'on' : 'off'}`,
  ]
}

/**
 * The issue title is the user's own title, trimmed to one line. GitHub caps a
 * title at 256 characters; past that the form refuses to submit, so a pasted
 * paragraph is cut here with an ellipsis rather than there with an error.
 */
export function title(text: string): string {
  const line = text.trim().split('\n')[0]?.trim() ?? ''
  return line.length > maxTitle ? `${line.slice(0, maxTitle - 1)}…` : line
}

const maxTitle = 200

export interface Report {
  kind: FeedbackKind
  title: string
  /** The description, verbatim. May be empty: the title can be the whole report. */
  text: string
  /** The diagnostics lines, or null when the user left them out. */
  ctx: string[] | null
  /** Screenshots attached in the dialog: they travel by clipboard, not in the URL. */
  shots: number
  /** ⌘V or Ctrl+V, for the line that says where the screenshots go. */
  pasteKey?: string
}

/**
 * body is the issue text: their words first, diagnostics second (when kept),
 * and a last line asking for the screenshots, which a URL cannot carry. The
 * line is last because pasting under it is the next thing the user does.
 */
export function body(r: Report): string {
  const heading = r.kind === 'bug' ? 'What happened' : r.kind === 'idea' ? 'The idea' : 'The question'
  const trimmed = r.text.trim()
  const clipped =
    trimmed.length > maxText
      ? `${trimmed.slice(0, maxText)}\n\n_[…truncated — the rest did not fit in the link; paste it below]_`
      : trimmed
  const out = [`### ${heading}`, '', clipped || '_(see the title)_', '']
  if (r.ctx && r.ctx.length > 0) out.push('### Diagnostics', '', ...r.ctx.map((c) => `- ${c}`), '')
  out.push(
    '<sub>Filed from the Caprock dashboard. Nothing was sent automatically — this issue was opened in your browser for you to review.</sub>',
  )
  if (r.shots > 0) {
    out.push('', `**Screenshots: ${r.shots} — paste ${r.shots === 1 ? 'it' : 'them'} here (${r.pasteKey ?? '⌘V'}).**`, '')
  }
  return out.join('\n')
}

/** The GitHub "new issue" URL, prefilled. */
export function issueURL(r: Report): string {
  const k = KINDS.find((x) => x.id === r.kind) ?? KINDS[0]!
  const q = new URLSearchParams({
    title: title(r.title),
    body: body(r),
    labels: k.gh,
  })
  return `https://github.com/${REPO}/issues/new?${q.toString()}`
}

/**
 * maxText bounds what travels in the URL. GitHub silently truncates a prefilled
 * issue past roughly 8k characters, and losing the end of someone's report
 * without telling them is worse than asking them to trim it — measured, a
 * 20,000-character report produced a 20,386-character URL.
 */
const maxText = 6000

/**
 * The one box split into an issue: its first line is the title, the rest the
 * description. A first line too long for a title goes into the description
 * whole, so nothing typed is lost to the cut. A report that is only a
 * screenshot is titled after the screen it came from.
 */
export function fromBox(box: string, screen: string): { title: string; text: string } {
  const lines = box.trim().split('\n')
  const first = lines[0]?.trim() ?? ''
  if (!first) return { title: `Screenshot from ${screen}`, text: '' }
  const rest = lines.slice(1).join('\n').trim()
  return { title: title(first), text: first.length > maxTitle ? box.trim() : rest }
}

/** Worth filing: a few characters of text, or a screenshot with none. */
export function isSendable(box: string, shots = 0): boolean {
  return box.trim().length >= 3 || (shots > 0 && box.trim() === '')
}

/**
 * The most a message sent directly may hold, in UTF-16 code units — a JS
 * string's length, which is how caprock.dev counts it (it refuses over 5,000;
 * the rest is room for the version line). The daemon checks the same
 * (internal/api/feedback.go).
 */
export const DIRECT_MAX = 4800

/** Worth sending directly: a few characters of text (a screenshot cannot go). */
export function isDirectSendable(box: string): boolean {
  return box.trim().length >= 3
}

/** The message as the daemon takes it (`POST /v1/feedback`). */
export interface DirectMessage {
  text: string
  kind: FeedbackKind
  email?: string
  /** Adds the version line, "Caprock <version> (<OS>)", the daemon writes. */
  diagnostics?: boolean
}

/**
 * Why the message cannot go directly yet, or null when it can. The daemon
 * checks the same and the email's shape more strictly; its answer is shown
 * as it comes.
 */
export function directProblem(box: string, email: string): string | null {
  const text = box.trim()
  if (text.length < 3) return 'Write a few words first.'
  if (text.length > DIRECT_MAX) return `At most ${DIRECT_MAX.toLocaleString('en-US')} characters go directly — shorten it, or open it as a GitHub issue.`
  const e = email.trim()
  if (e && (e.length > 254 || !/^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]+$/.test(e))) return 'That email does not look like an address.'
  return null
}

/** The body the daemon is sent: the email only when typed, diagnostics only when kept. */
export function directBody(box: string, kind: FeedbackKind, email: string, diagnostics: boolean): DirectMessage {
  const e = email.trim()
  return {
    text: box.trim(),
    kind,
    ...(e ? { email: e } : {}),
    ...(diagnostics ? { diagnostics: true } : {}),
  }
}

/** The quiet line in the thank-you, once a message went: the one place it asks. */
export const STAR_LINE = { before: 'If Caprock helps you, ', link: 'a star on GitHub', after: ' helps others find it.' } as const

/** A human name for a dashboard screen, for a report's title and context. */
export function screenName(r: Route): string {
  switch (r.name) {
    case 'now': return 'Home'
    case 'session': return 'Session detail'
    case 'cost': return 'Cost'
    case 'history': return 'Lifetime'
    case 'week': return 'Week'
    case 'tasks': return 'Tasks'
    case 'graph': return 'Graph'
    case 'notes': return 'Memory'
    case 'settings': return 'Settings'
    case 'start': return 'Start work'
    case 'mail': return 'Mail'
    case 'brain': return '2nd Brain'
    case 'pipeline': return 'Pipeline'
    case 'work': return 'Work'
    case 'jarvis': return 'Jarvis'
    case 'files': return 'Files'
    case 'chats': return 'Chats'
    case 'chat': return 'Chat'
    case 'talks': return 'Talks'
    case 'talk': return 'Talk'
    case 'module': return moduleName(r.id)
    case 'machine': return r.session ? 'Another computer’s session' : 'Another computer'
    case 'machines': return 'All computers'
  }
}

/** The screen in front, from the location hash: the app's tabs, or a dashboard screen. */
export function currentScreen(hash: string, app: boolean): string {
  return app && isWorkspaceHash(hash) ? 'App tabs' : screenName(parseHash(hash))
}
