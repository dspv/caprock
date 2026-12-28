/**
 * The line at the foot of Plan limits on Now, for a Claude sign-in on a Team
 * seat, or a Codex sign-in on a ChatGPT Business or Enterprise seat: these
 * limits are the person's own, and Caprock for Teams adds up the developers'
 * agent cost.
 *
 * A Team seat is bought for a group, and Caprock already knows it: Claude
 * Code's .claude.json names it (`suggested_plan`), Codex's sign-in names its
 * ChatGPT plan the same way, or the person picked the plan themselves. It reads what Plan limits already loaded and asks the
 * daemon nothing of its own.
 *
 * Only on Now: Cost shows the same panel and has its own Teams line. Never on
 * a computer in a Teams server or before its status is read, on a paired
 * device or in the iOS app. *Hide* is 90 days of silence, noted with
 * notePrompt as TeamsTrialLine does. The link carries `ref=team-seat` (with a
 * Claude seat) or `ref=codex-seat` (a Codex seat alone), the only attribution
 * (rule 4).
 */
import { isPairedDevice, type Settings, type Subscription } from '@/lib/api'
import { openExternal, TEAMS_CODEX_SEAT_URL, TEAMS_SEAT_URL } from '@/lib/nudges'
import { notePrompt, usePromptDue, type PromptKind } from '@/lib/prompts'
import { extProps } from '@/lib/externalLinks'
import { sellsHere } from '@/native/platform'
import { signIns } from '@/lib/subscriptions'

const KIND: PromptKind = 'teams-seat-hidden'

const isTeamSeat = (label: string | undefined) => label === 'Team Standard' || label === 'Team Premium'

const isCodexSeat = (label: string | undefined) => label === 'ChatGPT Business' || label === 'ChatGPT Enterprise'

/** Whether a signed-in Codex sign-in is a ChatGPT Business or Enterprise seat:
 *  by its own sign-in's plan, or by the plan the person chose for that
 *  sign-in (the main plan is Claude's, never Codex's). */
export function onCodexSeat(all: readonly Subscription[]): boolean {
  return signIns(all.filter((s) => s.agent === 'codex' && s.signed_in)).some((s) =>
    isCodexSeat(s.suggested_plan) || isCodexSeat(s.plan?.label))
}

/** Whether a Claude sign-in is a Team seat: by Claude Code's report, or by the
 *  plan the person chose for it (its own, or the main one for the own
 *  sign-in). */
export function onTeamSeat(all: readonly Subscription[], plan: Settings | undefined): boolean {
  return signIns(all.filter((s) => s.agent === 'claude' && s.signed_in)).some((s) =>
    isTeamSeat(s.suggested_plan) ||
    isTeamSeat(s.plan ? s.plan.label : s.default && plan?.plan_kind === 'flat' ? plan.plan_label : undefined))
}

export function TeamSeatLine({ all, plan, enrolled, now }: {
  all: readonly Subscription[]
  plan: Settings | undefined
  enrolled: boolean
  now: number
}) {
  const due = usePromptDue(KIND, now)
  const claudeSeat = onTeamSeat(all, plan)
  if (!due || enrolled || !sellsHere() || isPairedDevice() || !(claudeSeat || onCodexSeat(all))) return null
  return (
    <div data-share-skip data-team-seat className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-t border-border px-3 py-2 text-[11.5px] leading-relaxed">
      <span className="min-w-0 flex-1 text-fg-muted">
        These limits are yours alone. Caprock for Teams adds up the whole team's agent cost.
      </span>
      <button type="button" className="whitespace-nowrap text-accent hover:text-accent-strong" {...extProps()}
        onClick={() => openExternal(claudeSeat ? TEAMS_SEAT_URL : TEAMS_CODEX_SEAT_URL)}>
        Free for up to 5 developers
      </button>
      <button type="button" className="text-fg-faint hover:text-fg" title="Hide this for 90 days"
        onClick={() => notePrompt(KIND, now)}>
        Hide
      </button>
    </div>
  )
}
