/**
 * Says, in a chat with no turn yet, that its agent has no sign-in, and shows
 * where to sign in (.ai/04-ui.md § Chat, *An agent that is not signed in*).
 *
 * Claude Code and Codex start without one and ask on a screen of their own,
 * which only the terminal draws: the chat over it said *No messages yet* for
 * as long as anyone looked (2026-12-26). The button brings that terminal
 * forward; signing in stays between the user and the agent.
 *
 * What it knows is what `/v1/subscriptions` reads: files, never a credential.
 * A Codex that keeps its sign-in in the OS keyring leaves no file, so the
 * note says that none was *found*, waits WAIT_MS for a first turn, and blocks
 * nothing.
 */
import { useEffect, useState } from 'react'
import { api, type Subscription, type SubscriptionsResponse } from '@/lib/api'
import { hasSubscriptions } from '@/lib/subscriptions'
import { useApi } from '@/lib/useApi'
import { agentDisplayName } from '@/lib/chatActivity'

/** How long a chat may take to show its first turn before the note says anything. */
export const WAIT_MS = 4_000
/** How often it looks again: a sign-in made elsewhere takes the note away. */
const LOOK_MS = 5_000

/** The session's sign-in when none was found for it; undefined when there is one, or when that is not known. */
export function missingSignIn(res: SubscriptionsResponse | undefined, agent: string, subscription = ''): Subscription | undefined {
  const a = res?.agents.find((x) => x.agent === agent)
  const own = a?.subscriptions.find((s) => (subscription ? s.id === subscription : s.default))
  if (!a || !own || own.provider || own.signed_in) return undefined
  // The user's own runs on a key or a cloud provider the shell sets.
  if (own.default && (a.ignored_env?.length ?? 0) > 0) return undefined
  return own
}

export function ChatSignIn({ agent = '', subscription, onOpenTerminal }: {
  agent?: string
  subscription?: string
  onOpenTerminal: () => void
}) {
  const id = agent || 'claude'
  const [waited, setWaited] = useState(false)
  useEffect(() => {
    const t = window.setTimeout(() => setWaited(true), WAIT_MS)
    return () => window.clearTimeout(t)
  }, [])
  const ask = waited && hasSubscriptions(id)
  const res = useApi(() => (ask ? api.subscriptions() : Promise.resolve(undefined)), [ask], { live: false, intervalMs: ask ? LOOK_MS : 0 })
  if (!ask || !missingSignIn(res.data, id, subscription)) return null
  const name = agentDisplayName(id)
  return (
    <div role="note" aria-label={`${name} sign-in`} data-chat-signin={id} className="my-2 grid gap-2 rounded-[10px] border border-border-strong bg-panel-2 px-3.5 py-3">
      <p className="text-[14px] leading-snug text-fg">No sign-in was found for {name}.</p>
      <p className="text-[12.5px] leading-snug text-fg-muted">It asks in its own terminal. Sign in there, then come back to this chat.</p>
      <button type="button" onClick={onOpenTerminal} className="h-9 w-fit rounded-[8px] bg-accent px-3.5 text-[13.5px] font-medium text-panel hover:brightness-110 max-sm:min-h-11">
        Sign in
      </button>
    </div>
  )
}
