/**
 * The Caprock for Teams line at the foot of Cost: the desktop app's way to
 * the team trial for someone who uses Caprock and may work in a team.
 *
 * The browser dashboard has its footer (SiteFooter: "Want this for your
 * team?"); the desktop app draws no footer, so until this line its only way
 * to the team page was the Teams card, which needs two committers in the
 * listed repositories — and most installs list none. This line asks instead
 * of claiming: "Working in a team?" is true of nobody in particular, so it
 * needs no team signal (rule 11: the team version is presented as the
 * product).
 *
 * Quiet on purpose: one line of small type under the figures, no picture, no
 * slot in the one-offer queue (lib/nudges.ts), never on top of anything. It
 * shows after real use (teamsLineEligible: seven days with spend in the last
 * 30), never on a computer already in a Teams server, never on a paired
 * device or in the iOS app; *Hide* is 90 days of silence, noted with
 * notePrompt so it answers no strip and starts no one-a-day pause. No price, no
 * figure of the reader's here: the Cost screen above it is that figure.
 *
 * The link carries `ref=app-cost` and lands on the page's plans (`#pricing`):
 * the only attribution (rule 4).
 */
import { isPairedDevice } from '@/lib/api'
import { openExternal, teamsLineEligible, TEAMS_TRIAL_URL } from '@/lib/nudges'
import { notePrompt, usePromptDue, type PromptKind } from '@/lib/prompts'
import { extProps } from '@/lib/externalLinks'
import { sellsHere } from '@/native/platform'

const KIND: PromptKind = 'teams-line-hidden'

export function TeamsTrialLine({ daysWithSpend, enrolled, now }: { daysWithSpend: number; enrolled: boolean; now: number }) {
  const due = usePromptDue(KIND, now)
  if (!due || !sellsHere() || isPairedDevice() || !teamsLineEligible(daysWithSpend, enrolled)) return null
  return (
    <div data-share-skip className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-t border-border px-1 pt-3 text-[12px] leading-snug">
      <span className="min-w-0 flex-1 text-fg-muted">
        <span className="text-fg">Working in a team?</span>{' '}
        Caprock for Teams adds up every developer's Claude Code, Codex and OpenCode cost by repository and branch,
        with the commits from those sessions, on a server your team runs. Laptops send only sums.
      </span>
      <button type="button" className="whitespace-nowrap text-accent hover:text-accent-strong" {...extProps()}
        onClick={() => openExternal(TEAMS_TRIAL_URL)}>
        Free for up to 5 developers; bigger teams get 30 days free
      </button>
      <button type="button" className="text-fg-faint hover:text-fg" title="Hide this for 90 days"
        onClick={() => notePrompt(KIND, now)}>
        Hide
      </button>
    </div>
  )
}
