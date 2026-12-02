/**
 * What a session's page draws while its own read is on the way (.ai/04-ui.md
 * § From a phone, *Opening a session*).
 *
 * The owner, 2026-12-02, translated: "the loading on the phone looks awful,
 * make it beautiful". It was a muted *loading…* in the top-left corner of an
 * empty screen. Now (his variant A) the header is drawn at once from what the
 * phone already knows of the session (lib/sessionPeek), the conversation's
 * place holds four grey message bubbles under a soft shimmer, and the field
 * is drawn where it will be — so when the session lands, its messages take
 * the bubbles' place and nothing else moves.
 */
import { SessionCharacter } from './SessionFace'
import { SubscriptionTag } from './SubscriptionPicker'
import type { SessionPeek } from '@/lib/sessionPeek'

/** Left: the agent's replies; right: one of the user's. Widths in % of the column. */
const BUBBLES: { me?: boolean; w: number; lines: number[] }[] = [
  { w: 78, lines: [92, 64] },
  { me: true, w: 52, lines: [86] },
  { w: 88, lines: [96, 90, 94, 48] },
  { w: 62, lines: [90, 70] },
]

/** The four bubbles. Decorative: the region around them says what is loading. */
export function ChatSkeleton({ className = '' }: { className?: string }) {
  return (
    <div aria-hidden data-chat-skeleton className={`flex flex-col gap-3 ${className}`}>
      {BUBBLES.map((b, i) => (
        <div
          key={i}
          data-me={b.me ? '' : undefined}
          className={`chat-skeleton-bubble chat-shimmer grid gap-2 rounded-[12px] px-3 py-3 ${b.me ? 'self-end rounded-br-[4px]' : 'self-start rounded-bl-[4px]'}`}
          style={{ width: `${b.w}%` }}
        >
          {b.lines.map((l, j) => <span key={j} className="chat-skeleton-line block h-2.5 rounded-full" style={{ width: `${l}%` }} />)}
        </div>
      ))}
    </div>
  )
}

/** The phone's message field, drawn in its place and inert until the session lands. */
export function ComposerSkeleton() {
  return (
    <div aria-hidden data-composer-skeleton className="flex items-end gap-1.5 border-t border-border px-2 pt-2 pb-[max(8px,env(safe-area-inset-bottom))] opacity-70">
      <span className="h-11 w-11 shrink-0 rounded-full border border-border-strong bg-panel-2" />
      <span className="h-11 min-w-0 flex-1 rounded-[22px] border border-border-strong bg-panel-2" />
      <span className="h-11 w-11 shrink-0 rounded-full border border-border-strong bg-panel-2" />
    </div>
  )
}

/** The bar's portrait: the session's own face when its agent is known, else a quiet circle. */
export function SessionBarFace({ id, peek }: { id: string; peek?: SessionPeek }) {
  if (!peek) return <span aria-hidden data-face-placeholder className="chat-shimmer h-6 w-6 shrink-0 rounded-full bg-panel-2" />
  return <SessionCharacter agent={peek.agent} sessionId={id} size={24} className="shrink-0" />
}

/** The bar's second line: the project, and the subscription when there is one to name. */
export function SessionBarSub({ peek }: { peek: Pick<SessionPeek, 'project' | 'subscription' | 'agent'> }) {
  return (
    <>
      {peek.project || 'unknown project'}
      <SubscriptionTag id={peek.subscription} agent={peek.agent ?? 'claude'} />
    </>
  )
}
