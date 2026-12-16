/**
 * An empty session: a `claude` process that started, sat at its prompt and
 * ended without one user turn — no title, no name, no prompt words, no
 * tokens, no tool calls, no subagents. On the owner's machine one appears
 * every one to three minutes in the folders of projects he works in
 * (2026-12-16: status ended, 0 turns, 0 tokens, started and last heard in the
 * same second, "waiting at the prompt"); five of them filled *Recently
 * closed* as *new session*. Their origin is outside Caprock; they are kept in
 * the database and in search, and left out of every list a person reads:
 * the sidebar (and so its counts, the palette and Recently closed's poll),
 * a closing tab's Recently closed entry, Home's ended sessions and a
 * project's Recent list.
 *
 * Only a session whose counters say so (`stats` present, every one zero): a
 * summary that carries no counters is not judged. A live one is left out
 * only when Caprock did not start it (`owned`) — one started here is about to
 * be typed into in its tab — and the sidebar keeps any with a tab or a
 * permission prompt. Pure.
 */
import type { SessionSummary } from './api'

export function isEmptySession(s: SessionSummary): boolean {
  if (s.kind === 'shell') return false
  const st = s.stats
  if (!st) return false
  if (st.turns || st.tool_calls || st.tokens_in || st.tokens_out || st.cache_read || st.cache_write) return false
  if (s.name?.trim() || s.title?.trim() || s.description?.trim()) return false
  if ((s.live_subagents ?? 0) > 0 || s.turn_open || (s.background_work?.length ?? 0) > 0) return false
  return s.status === 'ended' || !s.owned
}
