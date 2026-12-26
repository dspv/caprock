/**
 * The line under the Pipeline's pull request list: why a teammate's rows have
 * no agent cost, and the way to the team server that adds everyone's up.
 *
 * It answers a question the screen raises, so it shows only when the rows on
 * screen raise it (teammateWithoutCost), on the repository's tabs with no
 * filter on (the list's own check). Never on a computer already in a Teams
 * server or before a status says it is not (lib/teamsSeen), on a paired
 * device or in the iOS app. It reads only what is already loaded. It says
 * nothing about whether a teammate used an agent: that is not known.
 *
 * *Hide* is 90 days of silence, noted with notePrompt as TeamsTrialLine does.
 * The link carries `ref=team-prs`: the only attribution (rule 4).
 */
import { isPairedDevice } from '@/lib/api'
import { extProps } from '@/lib/externalLinks'
import { openExternal, TEAMS_PRS_URL } from '@/lib/nudges'
import { costText, type PRSpend } from '@/lib/prboard'
import { notePrompt, usePromptDue, type PromptKind } from '@/lib/prompts'
import { useEnrolledSeen } from '@/lib/teamsSeen'
import { sellsHere } from '@/native/platform'

const KIND: PromptKind = 'teams-prs-hidden'

/** GitHub's bot logins, the daemon's own list (internal/projects/authors.go), and Copilot's agent. */
function isBotLogin(login: string): boolean {
  const l = login.toLowerCase()
  return l.includes('[bot]') || l === 'web-flow' || l === 'github' || l === 'copilot'
}

/**
 * Two or more people wrote the rows shown, some row has a cost, and one of the
 * people has none. A row with no `spend` was not priced at all (merged before
 * the board's window), so its dash says nothing about sessions: its author
 * counts as a person but never as the one without a cost on its account.
 */
export function teammateWithoutCost(rows: readonly { author?: string; spend?: PRSpend; cloud_agent?: string }[]): boolean {
  const priced = new Set<string>()
  const bare = new Set<string>()
  const people = new Set<string>()
  let anyCost = false
  for (const r of rows) {
    const cost = !!r.spend && costText(r.spend) !== ''
    if (cost) anyCost = true
    if (!r.author || isBotLogin(r.author)) continue
    people.add(r.author)
    if (cost) priced.add(r.author)
    // A cloud agent's work explains its missing cost, not a teammate's computer.
    else if (r.spend && !r.cloud_agent) bare.add(r.author)
  }
  return anyCost && people.size >= 2 && [...bare].some((a) => !priced.has(a))
}

export function TeamPRsLine({ rows, now }: { rows: readonly { author?: string; spend?: PRSpend; cloud_agent?: string }[]; now: number }) {
  const due = usePromptDue(KIND, now)
  const enrolled = useEnrolledSeen()
  if (!due || enrolled !== false || !sellsHere() || isPairedDevice() || !teammateWithoutCost(rows)) return null
  return (
    <div data-prs-team-line data-share-skip className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-t border-border px-3 py-2.5 text-[12px] leading-snug">
      <span className="min-w-0 flex-1 text-fg-muted">
        A dash: no agent cost on this computer. Caprock for Teams adds up the whole team's.
      </span>
      <button type="button" className="whitespace-nowrap text-accent hover:text-accent-strong" {...extProps()}
        onClick={() => openExternal(TEAMS_PRS_URL)}>
        Free for up to 5 developers
      </button>
      <button type="button" className="text-fg-faint hover:text-fg" title="Hide this for 90 days"
        onClick={() => notePrompt(KIND, now)}>
        Hide
      </button>
    </div>
  )
}
