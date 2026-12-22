/**
 * Tool calls in a run, folded into one line (.ai/04-ui.md § Chat, *Steps
 * folded*): a reply that took fourteen calls read as fourteen lines of
 * `› Bash cd /home/dev/…` between two sentences, a screen of noise for
 * someone who is not a developer (the first Orca user's report, 2026-12-22).
 * Two or more calls in a row are one line saying what they did — *14 steps ·
 * read 5 files, ran 4 commands, used Zencreator 5 times* — and a click opens
 * them, each as before.
 */
import type { ChatMessage } from './chat'
import { toolKind } from './cockpit'

/** Calls in a row, from this many, are one line. */
export const FOLD_FROM = 2

export type ChatRow =
  | { kind: 'message'; m: ChatMessage }
  | { kind: 'steps'; id: number; calls: ChatMessage[] }

/** The messages, each run of FOLD_FROM or more tool calls made one row. */
export function foldSteps(messages: readonly ChatMessage[]): ChatRow[] {
  const out: ChatRow[] = []
  let run: ChatMessage[] = []
  const flush = () => {
    if (run.length >= FOLD_FROM) out.push({ kind: 'steps', id: run[0]!.id, calls: run })
    else for (const m of run) out.push({ kind: 'message', m })
    run = []
  }
  for (const m of messages) {
    if (m.kind === 'tool') {
      run.push(m)
      continue
    }
    flush()
    out.push({ kind: 'message', m })
  }
  flush()
  return out
}

/** An MCP tool's server as a person knows it: mcp__claude_ai_Zencreator__get_me → Zencreator. */
export function mcpServer(tool: string): string {
  const server = tool.split('__')[1] ?? ''
  return server.replace(/^claude_ai_/, '').replace(/^plugin_[^_]+_/, '').replace(/_/g, ' ') || 'a tool'
}

const n = (k: number, one: string, many: string) => (k === 1 ? one : `${k} ${many}`)

/** What a run of calls did, in plain words: "read 5 files, ran 4 commands, used Zencreator 5 times". */
export function stepsSummary(calls: readonly ChatMessage[]): string {
  const order: string[] = []
  const count = new Map<string, number>()
  const add = (key: string) => {
    if (!count.has(key)) order.push(key)
    count.set(key, (count.get(key) ?? 0) + 1)
  }
  for (const c of calls) {
    const tool = c.tool ?? ''
    const kind = toolKind(tool)
    add(kind === 'mcp' ? `mcp:${mcpServer(tool)}` : kind === 'other' ? `other:${tool}` : kind === 'web' && /search/i.test(tool) ? 'websearch' : kind)
  }
  return order.map((key) => {
    const k = count.get(key)!
    if (key.startsWith('mcp:')) return `used ${key.slice(4)} ${n(k, 'once', 'times')}`
    if (key.startsWith('other:')) return `used ${key.slice(6) || 'a tool'}${k > 1 ? ` ${k} times` : ''}`
    switch (key) {
      case 'read': return `read ${n(k, 'a file', 'files')}`
      case 'edit': return `edited ${n(k, 'a file', 'files')}`
      case 'run': return `ran ${n(k, 'a command', 'commands')}`
      case 'search': return k === 1 ? 'searched' : `searched ${k} times`
      case 'web': return `opened ${n(k, 'a web page', 'web pages')}`
      case 'websearch': return k === 1 ? 'searched the web' : `searched the web ${k} times`
      case 'agent': return `handed off ${n(k, 'a task', 'tasks')}`
      case 'plan': return 'updated its plan'
      case 'ask': return 'asked you'
      default: return key
    }
  }).join(', ')
}

/** Calls of the run still waiting for their result. */
export function runningCount(calls: readonly ChatMessage[]): number {
  return calls.filter((c) => c.result === undefined && !c.interrupted).length
}
