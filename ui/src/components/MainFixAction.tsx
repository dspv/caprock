/**
 * The one action beside *master failed* in the Release section (owner,
 * 2026-11-30; lib/mainfix): **Fix** on a real failure, **Re-run** on jobs
 * GitHub gave no machine. Drawn as the CI section's folded Fix CI and Rerun
 * are (CockpitCI FoldAction): a small outlined button at the right of the
 * words' line (`place="inline"`). A click asks once on its own line under
 * them (`place="below"`), naming who gets it — *Ask caprock to fix master’s
 * CI?*, *New agent to fix master’s CI?*, or the whole reason a new agent
 * would start instead (owner, 2026-12-01) — the whole sentence on hover,
 * Confirm focused, Escape on Cancel cancels. Then that line says where the
 * fix went (*Sent to caprock* / *Sent to caprock — it starts after its
 * current turn*), a toast saying the same with Show (components/SentToast),
 * or the button's place says *fixing…* (a new agent) /
 * *re-running…*, until the line says the checks moved on. Disabled with the
 * reason on hover where it may not act; a refusal is said on the line. The
 * same button stands beside a release build that stopped (owner, 2026-12-30).
 */
import { keys } from '@/lib/appkeys'
import type { useMainFix } from '@/lib/mainfix'
import { AskText } from './AskText'

type Fix = ReturnType<typeof useMainFix>

export function MainFixAction({ f, now, place = 'inline' }: { f: Fix; now: number; place?: 'inline' | 'below' }) {
  const kind = f.action
  if (!kind) return null
  const g = f.standing(now)
  const asking = !g && f.confirm === kind
  if (place === 'below') {
    if (g?.text) {
      return (
        // Where it went, plain to read: accent while it waits for the
        // session's turn, green once typed in (owner, 2026-12-02).
        <span role="status" data-release-main-progress={g.kind} data-release-main-sent={g.pending !== undefined ? 'queued' : 'sent'}
          title={`${g.text}. Said until ${f.name} has new checks or that session ends.`}
          className={`block min-w-0 text-[11.5px] font-medium ${g.pending !== undefined ? 'text-accent' : 'text-ok'} [overflow-wrap:anywhere]`}>{g.text}</span>
      )
    }
    if (asking) {
      return (
        <span data-release-main-confirm={kind} className="flex w-full min-w-0 items-center gap-1 whitespace-nowrap text-[11px]">
          <AskText data-release-main-confirm-text ask={f.ask(kind)} title={f.confirmText(kind)} />
          <button type="button" onClick={() => f.setConfirm(undefined)} onKeyDown={(e) => { if (e.key === 'Escape') f.setConfirm(undefined) }} title={`Cancel (${keys('Esc')})`}
            className="shrink-0 rounded-[4px] px-1 leading-[15px] text-fg-muted hover:bg-[var(--app-row-hover)] hover:text-fg">Cancel</button>
          <button type="button" data-release-main-confirm-yes autoFocus onClick={() => void f.run(kind)} title={f.confirmText(kind)}
            className="shrink-0 rounded-[4px] border border-accent/60 bg-accent/10 px-1 font-medium leading-[15px] text-accent hover:bg-accent/20">Confirm</button>
        </span>
      )
    }
    if (f.failed) return <span role="alert" data-release-main-failed className="block min-w-0 text-[11px] text-danger [overflow-wrap:anywhere]">{f.failed}</span>
    return null
  }
  if (g) {
    if (g.text) return null
    const text = g.kind === 'fix' ? 'fixing…' : 're-running…'
    const title = g.kind === 'fix'
      ? `An agent Caprock started is fixing ${f.what} on a new branch; it opens a pull request. Said until ${f.name} has new checks or its session ends.`
      : `Asked GitHub to re-run ${g.jobs ? `${g.jobs} ${g.jobs === 1 ? 'job' : 'jobs'}` : 'the jobs'}; said until the checks run.`
    return <span data-release-main-progress={g.kind} title={title} className="ml-auto shrink-0 whitespace-nowrap text-[11px] text-accent">{text}</span>
  }
  if (asking) return null
  const no = f.why(kind)
  const tone = kind === 'fix' ? 'border-accent/50 text-accent hover:bg-accent/10' : 'border-norunner/60 text-norunner hover:bg-norunner/10'
  const label = kind === 'fix'
    ? f.plan.mode === 'queue' ? `Fix ${f.what}: ask this session` : `Fix ${f.what} with a new agent`
    : `Re-run ${f.name}’s jobs GitHub gave no machine`
  return (
    <button type="button" data-release-main-action={kind} disabled={!!no || f.busy} onClick={() => f.setConfirm(kind)}
      onKeyDown={(e) => { if (e.key === 'Escape') f.setConfirm(undefined) }}
      title={no || f.title(kind)} aria-label={label}
      className={`ml-auto shrink-0 rounded-[4px] border px-1 text-[10.5px] font-medium leading-[15px] ${tone} disabled:cursor-not-allowed disabled:border-[var(--app-hairline)] disabled:font-normal disabled:text-fg-faint`}>
      {kind === 'fix' ? 'Fix' : 'Re-run'}
    </button>
  )
}
