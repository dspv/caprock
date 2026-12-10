/**
 * The rules of the Inspector's Connectors section (components/CockpitConnectors,
 * issue #1345, variant A): a session's MCP servers and claude.ai connectors as
 * `claude mcp list` reports them (GET /v1/sessions/{id}/mcp, .ai/03-contracts.md
 * § A session's MCP servers and connectors). Pure, so the order, the words and
 * the commands are unit-tested apart from the drawing.
 */
import type { CodexHelper, MCPServer } from './api'

type State = MCPServer['state']

/** Where a claude.ai connector is connected: on claude.ai, never by Caprock. */
export const CONNECTORS_URL = 'https://claude.ai/settings/connectors'

/** A row that wants the user: it is sorted first and opens the section by itself. */
export function needsAttention(state: State): boolean {
  return state === 'needs-auth' || state === 'pending' || state === 'failed'
}

/** The order rows stand in: the ones needing the user first, then the working, then the rest. */
const RANK: Record<State, number> = { 'needs-auth': 0, failed: 1, pending: 2, connected: 3, unknown: 4, disabled: 5 }

/** The rows, attention first; Claude Code's own order within each state. */
export function sortServers(servers: readonly MCPServer[]): MCPServer[] {
  return servers.map((s, i) => ({ s, i })).sort((a, b) => (RANK[a.s.state] ?? 4) - (RANK[b.s.state] ?? 4) || a.i - b.i).map((x) => x.s)
}

/** The word a row's state is said in. */
export const STATE_WORD: Record<State, string> = {
  connected: 'connected',
  'needs-auth': 'needs sign-in',
  pending: 'pending',
  failed: 'failed',
  disabled: 'disabled',
  unknown: 'unknown',
}

/** The 7px dot's tone: green working, amber waiting on the user, red failed, grey otherwise. */
export function stateTone(state: State): 'ok' | 'warn' | 'danger' | 'faint' {
  if (state === 'connected') return 'ok'
  if (state === 'needs-auth' || state === 'pending') return 'warn'
  if (state === 'failed') return 'danger'
  return 'faint'
}

/** A claude.ai connector by its own name: "claude.ai Google Drive" is "Google Drive". */
export function displayName(s: Pick<MCPServer, 'name' | 'kind'>): string {
  if (s.kind === 'connector' && s.name.startsWith('claude.ai ')) return s.name.slice('claude.ai '.length).trim() || s.name
  return s.name
}

/** One part of the heading's right side: its words and its tone. */
export interface SummaryPart { text: string; tone: 'muted' | 'warn' | 'danger' }

/**
 * The heading's right side: *3 connected* when nothing wants the user, else
 * what does — *1 needs sign-in*, *1 pending*, *1 failed* — in its tone.
 * *none* with no servers at all.
 */
export function summaryParts(servers: readonly MCPServer[]): SummaryPart[] {
  const n = (st: State) => servers.filter((s) => s.state === st).length
  const parts: SummaryPart[] = []
  const auth = n('needs-auth')
  const pending = n('pending')
  const failed = n('failed')
  if (auth) parts.push({ text: `${auth} needs sign-in`, tone: 'warn' })
  if (pending) parts.push({ text: `${pending} pending`, tone: 'warn' })
  if (failed) parts.push({ text: `${failed} failed`, tone: 'danger' })
  if (parts.length > 0) return parts
  if (servers.length === 0) return [{ text: 'none', tone: 'muted' }]
  return [{ text: `${n('connected')} connected`, tone: 'muted' }]
}

/**
 * The heading's wordings, widest first, for a narrow panel (FitSummary):
 * the whole words, then *1 sign-in*, then one *2 need you* — red when a
 * failure is among them, else amber.
 */
export function summaryVariants(servers: readonly MCPServer[]): SummaryPart[][] {
  const full = summaryParts(servers)
  const need = servers.filter((s) => needsAttention(s.state)).length
  if (need === 0) return [full]
  const short = full.map((p) => ({ ...p, text: p.text.replace(' needs sign-in', ' sign-in') }))
  const one: SummaryPart = { text: `${need} need you`, tone: servers.some((s) => s.state === 'failed') ? 'danger' : 'warn' }
  return need > 1 && full.length > 1 ? [full, short, [one]] : [full, short]
}

/** A name quoted for a POSIX shell's double quotes: \ " $ and ` escaped. */
function quoted(name: string): string {
  return `"${name.replace(/[\\"$`]/g, (c) => `\\${c}`)}"`
}

/**
 * What signs a server in from a terminal on the session's computer: Claude
 * Code prints the sign-in link instead of opening a browser there, and takes
 * the address the browser lands on pasted back (03-contracts.md, Claude
 * Code's side). Typed, never run: the user presses Enter.
 */
export function loginCommand(name: string): string {
  return `claude mcp login ${quoted(name)} --no-browser`
}

/** The *Codex as a helper* row's one line (issue #1351). */
export const CODEX_HELPER_HINT = 'Claude can ask Codex (your ChatGPT) for help in this project. Takes effect in a new session.'

/**
 * What the *Codex as a helper* row offers: its switch while Codex is ready
 * on the session's computer, else **Install** or **Sign in** — with that
 * computer's setup checklist command to type here, or, for a session on
 * another computer (`remote`), that computer's own checklist step run there
 * (POST /v1/setup/run `agent` `codex`: Codex's install, or its sign-in by a
 * one-time code shown here).
 */
export type CodexHelperAction =
  | { kind: 'switch'; on: boolean }
  | { kind: 'install' | 'sign-in'; command?: string; remote: boolean }

export function codexHelperAction(h: CodexHelper, remote: boolean): CodexHelperAction {
  if (h.codex === 'ready') return { kind: 'switch', on: h.on }
  const kind = h.codex === 'not_installed' ? 'install' : 'sign-in'
  if (remote) return { kind, remote: true }
  const command = kind === 'install' ? h.install : h.sign_in
  return command ? { kind, command, remote: false } : { kind, remote: false }
}

/** The setup run there that is Codex's install or sign-in (`agent:codex`). */
export const CODEX_SETUP_KEY = 'agent:codex'
