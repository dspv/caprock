/**
 * A tab's jump letter (lib/tabjump.ts), laid over the left edge of its tab
 * in the strip and of its sidebar row, only while ⇧⌘Space has the letters
 * shown. What was typed of a two-letter hint is dimmed; a hint it rules out
 * goes. Its parent is positioned (`relative`).
 */
import { useJumpHint } from '@/lib/tabjump'

export function JumpBadge({ tabId, row = false }: { tabId: string; /** A sidebar row: in its left gutter, clear of the title. */ row?: boolean }) {
  const hint = useJumpHint(tabId)
  if (!hint) return null
  const rest = hint.code.slice(hint.typed.length)
  return (
    <kbd data-jump-letter={hint.code} aria-hidden className={`app-jump-badge pointer-events-none absolute top-1/2 z-20 -translate-y-1/2 ${row ? '-left-1.5' : 'left-1'}`}>
      {hint.typed && <span className="opacity-45">{hint.typed.toUpperCase()}</span>}
      {rest.toUpperCase()}
    </kbd>
  )
}
