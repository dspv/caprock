/**
 * The message a chat was started with, until the session records it (.ai/04-ui.md
 * § Chat, *What you send*). It goes to the agent on its command line, not
 * through the queue, so nothing on the page held it: a Codex that stood on
 * its own sign-in screen showed *No messages yet*, and the typed task was
 * nowhere (2026-12-26). Kept in this browser so a reload keeps it too, and
 * forgotten once the conversation has its first turn.
 */
export interface FirstMessage { text: string; at: number }

const KEY = 'caprock.chat.first'
/** The newest starts only: a chat that never took its message in is rare. */
const KEEP = 20

function read(): Record<string, FirstMessage> {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) ?? '{}') as unknown
    return v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, FirstMessage>) : {}
  } catch {
    return {}
  }
}

function write(all: Record<string, FirstMessage>) {
  try {
    if (Object.keys(all).length === 0) localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, JSON.stringify(all))
  } catch { /* storage refused: the chat opens empty, as before */ }
}

export function rememberFirstMessage(sessionId: string, text: string, now = Date.now()) {
  if (!text.trim()) return
  const all = read()
  delete all[sessionId]
  write(Object.fromEntries([...Object.entries(all).slice(-(KEEP - 1)), [sessionId, { text: text.trim(), at: now }]]))
}

export function firstMessage(sessionId: string): FirstMessage | undefined {
  const m = read()[sessionId]
  return m && typeof m.text === 'string' && typeof m.at === 'number' ? m : undefined
}

export function forgetFirstMessage(sessionId: string) {
  const all = read()
  if (!(sessionId in all)) return
  delete all[sessionId]
  write(all)
}
