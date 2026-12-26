/**
 * The work report (ADR-134, .ai/04-ui.md § Work report): one page a
 * developer can show whoever pays for the agents — the pull requests merged
 * in a period, what one cost on average, by repository and agent, and the
 * spend tied to none.
 *
 * The page on screen is the page that leaves: the picture is drawn from the
 * same node, in full. The person takes out repositories and titles first, and
 * nothing is sent from here: Copy image, Save image and Copy as text hand it
 * to them. No social buttons, unlike the share cards: this names repositories.
 *
 * Opened from the Pipeline's head only, where a pull request's cost already
 * shows; never suggested, never on a paired device (the daemon does not serve
 * it there).
 */
import { useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { api, errText, isPairedDevice } from '@/lib/api'
import { copyImage } from '@/lib/attachments'
import { renderCardPNG } from '@/lib/cardimage'
import { DRAW_TIMEOUT_TEXT, DrawTimeout, withDrawLimit } from '@/lib/drawLimit'
import { copyText } from '@/lib/mdreader'
import { TEAMS_REPORT_URL } from '@/lib/nudges'
import { useEnrolledSeen } from '@/lib/teamsSeen'
import { money } from '@/lib/week'
import {
  PR_ROWS, REPO_ROWS, REPORT_COUNT_NOTE, REPORT_DAYS, REPORT_PRICE_NOTE, REPORT_TEAM_LINE, REPORT_TITLE,
  cost, loadReportChoice, prCost, repoName, reportDay, reportFigures, reportText, saveReportChoice,
  type ReportChoice, type ReportDays, type ReportFigures, type WorkReport,
} from '@/lib/workReport'
import { CloseButton, DialogBackdrop } from './Dialog'
import { download } from './ShareActions'

/** While GitHub is still being read, the report is asked again this often, this many times. */
const REREAD_MS = 5000
const REREADS = 24

export function WorkReportButton() {
  const [open, setOpen] = useState(false)
  if (isPairedDevice()) return null
  return (
    <>
      <button type="button" data-work-report onClick={() => setOpen(true)}
        className="inline-flex items-center rounded-full border border-border px-2.5 py-[3px] text-[12px] text-fg transition-colors hover:border-border-strong hover:bg-panel-2"
        title="One page to show whoever pays for your agents: your merged pull requests and what they cost">
        Work report
      </button>
      {open && <WorkReportDialog onClose={() => setOpen(false)} />}
    </>
  )
}

export function WorkReportDialog({ onClose }: { onClose: () => void }) {
  const [days, setDays] = useState<ReportDays>(30)
  const [rep, setRep] = useState<WorkReport>()
  const [failed, setFailed] = useState('')
  const [choice, setChoice] = useState<ReportChoice>(loadReportChoice)
  const [busy, setBusy] = useState(false)
  const [note, setNote] = useState('')
  const enrolled = useEnrolledSeen()
  const page = useRef<HTMLDivElement>(null)

  useEffect(() => {
    let live = true
    let timer: ReturnType<typeof setTimeout> | undefined
    setRep(undefined); setFailed('')
    const ask = (left: number) => {
      api.workReport(days).then((r) => {
        if (!live) return
        setRep(r); setFailed('')
        if (r.reading && left > 0) timer = setTimeout(() => ask(left - 1), REREAD_MS)
      }).catch((e) => { if (live) setFailed(errText(e)) })
    }
    ask(REREADS)
    return () => { live = false; if (timer) clearTimeout(timer) }
  }, [days])

  const choose = (c: ReportChoice) => { setChoice(c); saveReportChoice(c); setNote('') }
  const toggle = (key: string) => choose({ ...choice, hidden: choice.hidden.includes(key) ? choice.hidden.filter((k) => k !== key) : [...choice.hidden, key] })
  const f = useMemo(() => (rep ? reportFigures(rep, choice.hidden) : undefined), [rep, choice.hidden])
  // Not for a computer already in a Teams server: its lead has the page.
  const team = enrolled !== true
  const empty = !f || f.repos.length === 0

  const picture = async (then: (b: Blob) => Promise<string>) => {
    const node = page.current
    if (busy || !node) return
    setBusy(true); setNote('')
    try {
      const b = await withDrawLimit(renderCardPNG(node, { w: node.offsetWidth, h: node.offsetHeight }, 2))
      setNote(b ? await then(b) : 'Could not draw the picture here.')
    } catch (e) {
      setNote(e instanceof DrawTimeout ? DRAW_TIMEOUT_TEXT : 'Could not draw the picture here.')
    } finally { setBusy(false) }
  }
  const quiet = 'inline-flex items-center rounded-md border border-border px-3 py-1.5 text-[13px] text-fg transition-colors hover:border-border-strong hover:bg-panel-2 disabled:opacity-50'
  const seg = (on: boolean) => `rounded-[5px] px-2.5 py-1 text-[12px] transition-colors ${on ? 'bg-panel text-fg font-medium shadow-sm' : 'text-fg-muted hover:text-fg'}`
  const check = 'inline-flex cursor-pointer items-center gap-1.5 text-[12.5px] text-fg'

  return (
    <DialogBackdrop onClose={onClose} className="fixed inset-0 z-30 flex items-start justify-center overflow-y-auto bg-black/55 px-4 py-[4vh]"
      role="dialog" aria-modal="true" aria-label="Work report">
      <div data-work-report-sheet className="w-[920px] max-w-full rounded-[var(--radius-panel)] border border-border-strong bg-panel shadow-[var(--shadow-panel)]">
        <header className="flex items-center border-b border-border py-1.5 pl-4 pr-2">
          <h2 className="text-[13px] font-medium text-fg">Work report</h2>
          <CloseButton onClick={onClose} className="ml-auto" />
        </header>
        <div className="grid min-w-0 gap-3 px-4 py-4 sm:px-5">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <div className="inline-flex items-center gap-0.5 rounded-md border border-border bg-panel-2 p-0.5" role="group" aria-label="Period">
              {REPORT_DAYS.map((d) => (
                <button key={d} type="button" onClick={() => setDays(d)} aria-pressed={days === d} className={seg(days === d)}>{d} days</button>
              ))}
            </div>
            <label className={check}>
              <input type="checkbox" checked={choice.titles} onChange={(e) => choose({ ...choice, titles: e.target.checked })} />
              Pull request titles
            </label>
          </div>
          {rep && rep.repos.length > 0 && (
            <fieldset data-work-report-repos className="flex max-h-[132px] flex-wrap gap-x-4 gap-y-1.5 overflow-y-auto">
              <legend className="mb-1 text-[12px] text-fg-muted">In the report. Untick what should not be in it.</legend>
              {rep.repos.map((r) => (
                <label key={r.key} className={check} title={r.key || 'Sessions started outside a repository'}>
                  <input type="checkbox" checked={!choice.hidden.includes(r.key)} onChange={() => toggle(r.key)} />
                  {repoName(r)}
                </label>
              ))}
            </fieldset>
          )}
          <div className="flex flex-wrap items-center gap-2">
            <button type="button" disabled={busy || empty} className="inline-flex items-center rounded-md bg-accent px-3.5 py-1.5 text-[13px] font-semibold text-bg transition hover:brightness-110 disabled:opacity-50"
              onClick={() => void picture(async (b) => (await copyImage(b) ? 'Copied. Paste it into a chat or an email.' : 'Copying was refused. Use Save image.'))}>
              {busy ? 'Drawing…' : 'Copy image'}
            </button>
            <button type="button" disabled={busy || empty} className={quiet}
              onClick={() => void picture(async (b) => { download(b, `work-report-${rep?.end ?? ''}.png`); return 'Saved to your downloads.' })}>
              Save image
            </button>
            <button type="button" disabled={empty} className={quiet}
              onClick={() => void (async () => { if (f) setNote(await copyText(reportText(f, { titles: choice.titles, teamURL: team ? TEAMS_REPORT_URL : undefined })) ? 'Copied as text.' : 'Copying was refused.') })()}>
              Copy as text
            </button>
            <span role="status" aria-live="polite" className="text-[12px] text-fg-muted">{note || 'Made on this computer and sent nowhere. You pass it on yourself.'}</span>
          </div>
          {failed ? <p className="text-[13px] text-warn">Could not read the figures: {failed}</p>
            : !f ? <p className="text-[13px] text-fg-muted">Counting the last {days} days…</p>
              : empty ? <p className="text-[13px] text-fg-muted">{rep?.repos.length ? 'Every repository is unticked.' : `No agent work recorded in the last ${days} days.`}</p>
                : (
                  <div className="overflow-x-auto rounded-[8px] border border-border bg-white">
                    <div ref={page} style={{ width: PAGE_W }}><ReportPage f={f} titles={choice.titles} team={team} /></div>
                  </div>
                )}
        </div>
      </div>
    </DialogBackdrop>
  )
}

/** The page's width in CSS pixels; the picture is twice that. */
const PAGE_W = 860
// The page is paper on every theme: it is read outside Caprock.
const INK = '#1f2328'
const MUTED = '#59636e'
const LINE = '#d9dee3'
const num: CSSProperties = { textAlign: 'right', fontVariantNumeric: 'tabular-nums', whiteSpace: 'nowrap' }
const clip: CSSProperties = { overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }

export function ReportPage({ f, titles, team }: { f: ReportFigures; titles: boolean; team: boolean }) {
  const repos = f.repos.slice(0, REPO_ROWS)
  const prs = f.prs.slice(0, PR_ROWS)
  return (
    <div data-work-report-page style={{ background: '#ffffff', color: INK, padding: '36px 40px 28px', fontFamily: 'var(--font-sans)', fontSize: 14, lineHeight: 1.45 }}>
      <div style={{ fontSize: 26, fontWeight: 700, lineHeight: 1.2 }}>{REPORT_TITLE}</div>
      <div style={{ color: MUTED, marginTop: 4 }}>{f.range}</div>
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 24, margin: '26px 0 4px' }}>
        <Figure value={String(f.merged)} label={f.merged === 1 ? 'pull request merged' : 'pull requests merged'} />
        <Figure value={cost(f.average)} label="average cost of one" />
        <Figure value={money(f.noPR)} label={`of ${money(f.spend)} spent is tied to no pull request`} />
      </div>
      <Table head={['Repository', 'Merged', 'Average', 'Spend', 'No pull request']} cols="minmax(0,1fr) 90px 90px 90px 130px"
        rows={repos.map((r) => [r.name, r.merged ?? '–', cost(r.average), cost(r.spend), cost(r.noPR)])}
        more={f.repos.length - repos.length} />
      <Table head={['Agent', 'Pull requests', 'Cost of those', 'Spend']} cols="minmax(0,1fr) 120px 120px 130px"
        rows={f.agents.map((a) => [a.name, a.prs, cost(a.onPRs), cost(a.spend)])} />
      {prs.length > 0 && (
        <Table head={['Merged pull requests, newest first', 'Merged', 'Cost']} cols={`minmax(0,1fr) 90px ${prs.some((p) => p.cloud) ? 130 : 90}px`}
          rows={prs.map((p) => [<><span style={{ color: MUTED }}>{p.repo} #{p.number}</span>{titles && p.title ? ` ${p.title}` : ''}</>, reportDay(p.at), prCost(p)])}
          more={f.prs.length - prs.length} />
      )}
      <div style={{ color: MUTED, fontSize: 12, marginTop: 24, display: 'grid', gap: 3 }}>
        <div style={{ color: INK }}>{REPORT_PRICE_NOTE}</div>
        <div>{REPORT_COUNT_NOTE}</div>
        {f.notes.map((n) => <div key={n} data-work-report-note>{n}</div>)}
      </div>
      <div style={{ color: MUTED, fontSize: 12, marginTop: 18, paddingTop: 12, borderTop: `1px solid ${LINE}` }}>
        {team ? `${REPORT_TEAM_LINE} caprock.dev/teams` : 'Made with Caprock'}
      </div>
    </div>
  )
}

function Figure({ value, label }: { value: string; label: string }) {
  return (
    <div>
      <div style={{ fontSize: 34, fontWeight: 700, lineHeight: 1.1, fontVariantNumeric: 'tabular-nums' }}>{value}</div>
      <div style={{ color: MUTED, marginTop: 4 }}>{label}</div>
    </div>
  )
}

function Table({ head, rows, cols, more = 0 }: { head: string[]; rows: ReactNode[][]; cols: string; more?: number }) {
  const row: CSSProperties = { display: 'grid', gridTemplateColumns: cols, gap: 12, padding: '6px 0', borderTop: `1px solid ${LINE}` }
  return (
    <div role="table" style={{ marginTop: 24 }}>
      <div role="row" style={{ ...row, borderTop: 'none', color: MUTED, fontSize: 12 }}>
        {head.map((h, i) => <div key={h} role="columnheader" style={i ? num : clip}>{h}</div>)}
      </div>
      {rows.map((r, n) => (
        <div key={n} role="row" style={row}>{r.map((c, i) => <div key={i} role="cell" style={i ? num : clip}>{c}</div>)}</div>
      ))}
      {more > 0 && <div style={{ ...row, color: MUTED }}>and {more} more</div>}
    </div>
  )
}
