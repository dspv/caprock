/**
 * The line at the foot of Settings → Computers' list, once two or more
 * computers are listed: these are the person's computers, and Caprock for
 * Teams shows every developer's agents on every machine.
 *
 * It reads only what the section already loaded (the count of computers, and
 * whether a status said this one is in a Teams server: lib/teamsSeen) and asks
 * the daemon nothing of its own. Never on a computer in a Teams server or
 * before that is known, on a paired device or in the iOS app (sellsHere).
 * *Hide* is 90 days of silence, noted with notePrompt as TeamSeatLine does.
 * The link carries `ref=app-computers`, the only attribution (rule 4).
 */
import { isPairedDevice } from '@/lib/api'
import { openExternal, TEAMS_COMPUTERS_URL } from '@/lib/nudges'
import { notePrompt, usePromptDue, type PromptKind } from '@/lib/prompts'
import { extProps } from '@/lib/externalLinks'
import { sellsHere } from '@/native/platform'

const KIND: PromptKind = 'teams-computers-hidden'

export function ComputersTeamLine({ computers, enrolled, now }: {
  /** Every computer listed, this one included, servers left out. */
  computers: number
  /** True while unknown too: nothing is shown before a status says it is not. */
  enrolled: boolean
  now: number
}) {
  const due = usePromptDue(KIND, now)
  if (!due || computers < 2 || enrolled || !sellsHere() || isPairedDevice()) return null
  return (
    <div data-share-skip data-computers-team className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-t border-border px-1 pt-3 text-[11.5px] leading-relaxed">
      <span className="min-w-0 flex-1 text-fg-muted">
        These are your computers. Caprock for Teams shows every developer's agents on every machine, on a server your company runs.
      </span>
      <button type="button" className="whitespace-nowrap text-accent hover:text-accent-strong" {...extProps()}
        onClick={() => openExternal(TEAMS_COMPUTERS_URL)}>
        Free for up to 5 developers
      </button>
      <button type="button" className="text-fg-faint hover:text-fg" title="Hide this for 90 days"
        onClick={() => notePrompt(KIND, now)}>
        Hide
      </button>
    </div>
  )
}
