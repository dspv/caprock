/**
 * The line at the foot of Plan limits on Now, for a Claude sign-in on a Team
 * seat: these limits are the person's own, and Caprock for Teams adds up the
 * developers' agent cost.
 *
 * A Team seat is bought for a group, and Caprock already knows it: Claude
 * Code's .claude.json names it (`suggested_plan`), or the person picked the
 * plan themselves. It reads what Plan limits already loaded and asks the
 * daemon nothing of its own.
 *
 * Only on Now: Cost shows the same panel and has its own Teams line. Never on
 * a computer in a Teams server or before its status is read, on a paired
 * device or in the iOS app. *Hide* is 90 days of silence, noted with
 * notePrompt as TeamsTrialLine does. The link carries `ref=team-seat`, the
 * only attribution (rule 4).
 */
import { isPairedDevice, type Settings, type Subscription } from '@/lib/api'
import { openExternal, TEAMS_SEAT_URL } from '@/lib/nudges'
import { notePrompt, usePromptDue, type PromptKind } from '@/lib/prompts'
import { extProps } from '@/lib/externalLinks'
import { sellsHere } from '@/native/platform'
import { signIns } from '@/lib/subscriptions'

const KIND: PromptKind = 'teams-seat-hidden'

const isTeamSeat = (label: string | undefined) => label === 'Team Standard' || label === 'Team Premium'

/** Whether a Claude sign-in is a Team seat: by Claude Code's report, or by the
 *  plan the person chose for it (its own, or the main one for the own
 *  sign-in). */
export function onTeamSeat(all: readonly Subscription[], plan: Settings | undefined): boolean {
  return signIns(all.filter((s) => s.agent === 'claude' && s.signed_in)).some((s) =>
    isTeamSeat(s.suggested_plan) ||
    isTeamSeat(s.plan ? s.plan.label : s.default && plan?.plan_kind === 'flat' ? plan.plan_label : undefined))
}

export function TeamSeatLine({ all, plan, several, enrolled, now }: {
  all: readonly Subscription[]
  plan: Settings | undefined
  /** The panel shows more than one sign-in's limits. */
  several: boolean
  enrolled: boolean
  now: number
}) {
  const due = usePromptDue(KIND, now)
  if (!due || enrolled || !sellsHere() || isPairedDevice() || !onTeamSeat(all, plan)) return null
  return (
    <div data-share-skip data-team-seat className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-t border-border px-3 py-2 text-[11.5px] leading-relaxed">
      <span className="min-w-0 flex-1 text-fg-muted">
        You are on a Claude Team seat. These limits are your {several ? "own sign-ins'" : "sign-in's"} alone.
        Caprock for Teams adds up what every developer's agents cost, on a server your team runs.
      </span>
      <button type="button" className="whitespace-nowrap text-accent hover:text-accent-strong" {...extProps()}
        onClick={() => openExternal(TEAMS_SEAT_URL)}>
        Free for up to 5 developers
      </button>
      <button type="button" className="text-fg-faint hover:text-fg" title="Hide this for 90 days"
        onClick={() => notePrompt(KIND, now)}>
        Hide
      </button>
    </div>
  )
}
