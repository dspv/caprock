/**
 * The one action beside *master failed* in the Release section (owner,
 * 2026-11-30; lib/mainfix): **Fix** on a real failure, **Re-run** on jobs
 * GitHub gave no machine. Drawn as the CI section's folded Fix CI and Rerun
 * are (CockpitCI FoldAction): a small outlined button, a click asks once —
 * *Fix master? / Re-run? Confirm · Cancel* (*Re-run master?* did not fit
 * beside *master not run* at 280 px), the whole sentence on
 * hover, Confirm focused, Escape on Cancel cancels — then *fixing…* /
 * *re-running…* until the line says the checks moved on. Disabled with the
 * reason on hover where it may not act.
 */
import { keys } from '@/lib/appkeys'
import type { useMainFix } from '@/lib/mainfix'

type Fix = ReturnType<typeof useMainFix>

export function MainFixAction({ f, now }: { f: Fix; now: number }) {
  const kind = f.action
  if (!kind) return null
  const g = f.standing(now)
  if (g) {
    const text = g.kind === 'fix' ? 'fixing…' : 're-running…'
    const title = g.kind === 'fix'
      ? `An agent Caprock started is fixing ${f.branch}’s checks on a new branch; it opens a pull request. Said until ${f.branch} has new checks or its session ends.`
      : `Asked GitHub to re-run ${g.jobs ? `${g.jobs} ${g.jobs === 1 ? 'job' : 'jobs'}` : 'the jobs'}; said until the checks run.`
    return <span data-release-main-progress={g.kind} title={title} className="ml-auto shrink-0 whitespace-nowrap text-[11px] text-accent">{text}</span>
  }
  if (f.confirm === kind) {
    return (
      <span data-release-main-confirm={kind} className="ml-auto flex shrink-0 items-center gap-1 whitespace-nowrap text-[11px]">
        <span className="text-fg" title={f.confirmText(kind)}>{kind === 'fix' ? `Fix ${f.branch}?` : 'Re-run?'}</span>
        <button type="button" data-release-main-confirm-yes autoFocus onClick={() => void f.run(kind)} title={f.confirmText(kind)}
          className="rounded-[4px] border border-accent/60 bg-accent/10 px-1 font-medium leading-[15px] text-accent hover:bg-accent/20">Confirm</button>
        <button type="button" onClick={() => f.setConfirm(undefined)} onKeyDown={(e) => { if (e.key === 'Escape') f.setConfirm(undefined) }} title={`Cancel (${keys('Esc')})`}
          className="rounded-[4px] px-1 leading-[15px] text-fg-muted hover:bg-[var(--app-row-hover)] hover:text-fg">Cancel</button>
      </span>
    )
  }
  const no = f.why(kind)
  const tone = kind === 'fix' ? 'border-accent/50 text-accent hover:bg-accent/10' : 'border-norunner/60 text-norunner hover:bg-norunner/10'
  return (
    <button type="button" data-release-main-action={kind} disabled={!!no || f.busy} onClick={() => f.setConfirm(kind)}
      onKeyDown={(e) => { if (e.key === 'Escape') f.setConfirm(undefined) }}
      title={no || f.title(kind)} aria-label={kind === 'fix' ? `Fix ${f.branch}’s failed checks with a new agent` : `Re-run ${f.branch}’s jobs GitHub gave no machine`}
      className={`ml-auto shrink-0 rounded-[4px] border px-1 text-[10.5px] font-medium leading-[15px] ${tone} disabled:cursor-not-allowed disabled:border-[var(--app-hairline)] disabled:font-normal disabled:text-fg-faint`}>
      {kind === 'fix' ? 'Fix' : 'Re-run'}
    </button>
  )
}
