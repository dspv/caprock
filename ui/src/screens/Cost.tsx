import { useContext, useEffect, useRef, useState } from 'react'
import { api, isPairedDevice, type DailyStat } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { NOW_LIVE_MS, ScreenShown } from '@/lib/refresh'
import { landOn, onLandingAsked } from '@/lib/screenPlace'
import { settingsLink } from '@/lib/settingsOpen'
import { cacheLevel } from '@/lib/cachelevel'
import { fmtModel, fmtPct, fmtTokens, fmtTokensShort, fmtUSD, fmtUSDWhole } from '@/lib/format'
import { volumeCount, volumeLine } from '@/lib/perRequest'
import { foldRows, groupProjects } from '@/lib/projectGroups'
import { Empty, Panel, Skeleton, Stat, openPanel } from '@/components/ui'
import { ShareWith } from '@/components/PanelShare'
import { mdTable } from '@/lib/panelShare'
import { BarChart, BarReadout } from '@/components/BarChart'
import { localDay } from '@/lib/shareprompt'
import { DayGrid, wholeWindow } from '@/components/DayGrid'
import { PlanValue } from '@/components/PlanValue'
import { usePlan } from '@/components/PlanPicker'
import { costBasis, costBasisLong, costLabel } from '@/components/CostBasis'
import { CostHeroSub } from '@/components/PlanAsk'
import { PlanShare } from '@/components/PlanShare'
import { asSpendParts } from '@/lib/planShare'
import { PlanLimitsPanel } from '@/components/PlanLimits'
import { TeamsBanner } from '@/components/TeamsBanner'
import { TeamsTrialLine } from '@/components/TeamsTrialLine'
import { SpendCap } from '@/components/SpendCap'
import { GeminiPanel } from '@/components/Gemini'
import { ModelCost, UnpricedNote, modelCostState, modelCostText } from '@/components/Unpriced'
import { CutDonut, ShareBar, SliceDot, cutSegments, sliceColors } from '@/components/Donut'
import { WorkMix } from '@/components/WorkMix'
import { HermesSpendPanel } from '@/components/HermesSpend'
import { CursorSpendPanel } from '@/components/CursorSpend'
import { CompactionsPanel } from '@/components/CompactionsPanel'
import { CostAcrossPanel, CostScopeToggle, useCostScope } from '@/components/CostAcross'
import { thisComputer } from '@/components/RemoteAgentSheet'
import { dateWords } from '../lib/dateformat'

type Range = 'today' | '7d' | '30d' | 'all'

export function CostScreen({ section }: { section?: string } = {}) {
  // 30d, matching the Projects panel on Now. On `today` the plan multiple
  // divides a single heavy day by 1/30th of a monthly fee and reads 87x where
  // the honest monthly figure is 37x — a headline that halves when you click
  // another tab is indistinguishable from an invented one.
  const [range, setRange] = useState<Range>('30d')
  // Only used to judge whether a reset clock is plausible, so a value read at
  // render is enough — a ticking clock would repaint the whole screen to move
  // a staleness threshold that is eight days wide.
  const now = Date.now()
  // This Mac / All computers (ADR-067, Phase 3): offered only with another
  // computer linked; All asks the same summary with ?machines=all.
  const [scope, setScope, canAcross] = useCostScope()
  const across = canAcross && scope === 'all'
  const summary = useApi(() => api.summary(range, undefined, across ? 'all' : undefined), [range, across], { intervalMs: 5000, liveMs: NOW_LIVE_MS, keepUnchanged: true })
  const daily = useApi(() => api.daily(30), [], { intervalMs: 30000 })
  // Whether this machine has Cursor at all, so its panel (and the switch for
  // its hooks) shows before the range has a Cursor turn.
  const status = useApi(() => api.status(), [], { live: false, intervalMs: 60000 })
  const [plan, savePlan] = usePlan()
  const [activeDay, setActiveDay] = useState<string | null>(null)
  const [dayView, setDayView] = useState<'calendar' | 'bars'>('calendar')
  const s = summary.data
  const modelSegs = cutSegments((s?.models ?? []).map((m) => ({ key: m.model, label: m.model ? fmtModel(m.model) : 'unknown', value: m.cost_usd })), fmtUSD)
  const modelColors = sliceColors(modelSegs)
  const projects = groupProjects(s?.projects ?? [])
  const projectSegs = cutSegments(projects.map((p) => ({ key: p.project, label: p.label, value: p.cost_usd })), fmtUSD)
  const [modelsOpen, setModelsOpen] = useState(false)
  const [projectsOpen, setProjectsOpen] = useState(false)
  const modelFold = foldRows(s?.models ?? [], modelsOpen)
  const projectFold = foldRows(projects, projectsOpen)
  const projectColors = sliceColors(projectSegs)
  // Arriving from the plan-limit alert: bring its explanation into view once
  // there is something to show, rather than leaving the reader at the top.
  // The loop alert's "Set a spending cap…" lands on the cap the same way.
  // On every tap, not only the first: this screen is kept mounted, so a later
  // tap from Home left its section unchanged and put back wherever the reader
  // had scrolled — Codex's limits, Claude's above the view (owner,
  // 2026-11-29). A landing waits for the screen to be in front and settles as
  // the sign-ins and panels load (lib/screenPlace.ts landOn).
  const shown = useContext(ScreenShown)
  const [asked, setAsked] = useState(0)
  const pending = useRef(false)
  const landed = useRef<string | undefined | null>(null)
  useEffect(() => onLandingAsked(() => { pending.current = true; setAsked((n) => n + 1) }), [])
  useEffect(() => {
    if (section !== landed.current) { landed.current = section; pending.current = true }
    if (!s || !shown || !pending.current) return
    pending.current = false
    const id = section === 'limits' ? 'plan-limits' : section === 'cap' ? 'spend-cap' : ''
    // A link that names the limits opens them: a remembered fold would
    // otherwise land the reader on a closed row under the Teams offer.
    if (section === 'limits') openPanel('plan-limits')
    if (id) return landOn(id)
  }, [section, !!s, shown, asked])
  // Before anything has been captured the API returns Go zero values, so this
  // screen rendered a board of $0.00 / 0 with a warn-toned "0% hit rate" — a
  // fault light for a cache that has never been used.
  const measured = !!s && s.turns > 0
  const spent = groupDays(daily.data ?? [])
  const days = wholeWindow(spent, localDay(now), 30)
  const firstSpent = spent[0]?.day
  // Twice the median day, rounded — the same arithmetic as internal/cap's
  // Suggest, because a suggestion that differs between the screen offering it
  // and the daemon storing it is two different promises.
  const capSuggestion = suggestCap(days.map((d) => d.cost))
  return (
    <div className="grid gap-3">
      <div className="flex flex-wrap items-center gap-1">
        {(['today', '7d', '30d', 'all'] as Range[]).map((r) => (
          <button key={r} onClick={() => setRange(r)} className={`px-2 py-1 text-[12px] rounded-sm ${range === r ? 'bg-panel-2 text-fg' : 'text-fg-muted hover:text-fg'}`}>{r}</button>
        ))}
        {canAcross && <CostScopeToggle scope={scope} onChange={setScope} />}
        <span className="ml-auto text-[11px] text-fg-faint">{costBasisLong(plan)}{s ? ` (table ${s.pricing_version})` : ''}</span>
      </div>
      {across && <CostAcrossPanel summary={s} range={range} />}
      {summary.error && !s && <Empty title="Cannot reach the daemon">{summary.error.message}</Empty>}
      {/* Not on `today`: one day of one machine is too thin a fact to open
        * an offer with. Teams on this screen: it is the screen
        * about where the money went per project — the question the team
        * version answers across machines (see TeamsBanner). */}
      {range !== 'today' && s && section !== 'limits' && (
        <TeamsBanner
          fact={{
            costUSD: s.cost_usd,
            projects: s.projects.filter((p) => p.cost_usd > 0).length,
            window: range === 'all' ? 'all time' : `in the last ${range === '7d' ? '7' : '30'} days`,
          }}
          now={now}
        />
      )}

      {/* Limits first: what is left of the plan, and the cap on the day, are
        * what this screen is opened to check (owner, 2026-10-11, translated:
        * "raise spend limits to the top, it's very, very important"). */}
      {s && (
        // The same panel as Now's, words and all, with an anchor: the
        // plan-limit alert links here (#/cost?section=limits), and landing at
        // the top of Cost left the owner looking for it.
        <PlanLimitsPanel id="plan-limits" limits={s.rate_limits} codex={s.codex_rate_limits} now={now} empty={
          <div className="px-3 py-3 text-sm text-fg-muted">
            Pro and Max plans have Anthropic's 5-hour and weekly limits, which Claude Code reports on its
            status line. Nothing yet: {isPairedDevice()
              ? <>turn the status line on in Caprock on that computer</>
              : <>turn it on in{' '}
                <a {...settingsLink('settings-statusline')} className="text-accent hover:underline" data-limits-statusline>Settings → Agents → Status line</a></>},
            and your limits appear here once a Pro or Max session answers. API billing has no windows.
          </div>
        } />
      )}
      {/* Rendered even with no data. The panel used to vanish when Claude Code
        * was not feeding the status line, so the one screen that could have
        * explained why there are no limits showed nothing at all — the same
        * shape as the spawn button that hid the dialog explaining itself. */}
      {/* The cap sits beside the limits it complements: one is Anthropic's
        * ceiling, the other is yours. Free, live for everyone (2026-11-27). */}
      {/* Both panels are controls — one stops sessions, one spends on a key —
        * and a paired device reads (ADR-029). */}
      {!isPairedDevice() && (
        <div id="spend-cap">
          <SpendCap suggestion={capSuggestion} />
        </div>
      )}

      <PlanValue summary={s} plan={plan} days={rangeDays(range, s?.from_ms)} machines={across ? 'all' : undefined} />
      <Panel fold="cost.totals" title={`Totals · ${range}${across ? ` · ${thisComputer()}` : ''}`} share={`Totals · ${range}`}>
        {measured && <ShareWith toText={() => `${costBasis(plan)}.\n\n${mdTable(['Figure', 'Value'], [
          [costLabel(plan), fmtUSD(s!.cost_usd)], ['Burn now', `${fmtUSD(s!.burn.usd_per_hour)}/h`], ['Sessions', s!.sessions], ['Turns', s!.turns],
          ['Input', fmtTokens(s!.tokens_in)], ['Output', fmtTokens(s!.tokens_out)], ['Cache read', `${fmtTokens(s!.cache_read)} · ${fmtPct(s!.savings.hit_rate * 100)} hit rate`],
          ['Cache write', fmtTokens(s!.cache_write)],
        ])}`} />}
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 divide-x divide-border">
          {/* The basis belongs on the tile, not only in the corner note above:
              the misreading happens where the number is. */}
          {/* The basis belongs on the tile, not only in the corner note above:
              the misreading happens where the number is. The session count used
              to live here and now does not — appended to the basis it pushed
              the line past the column and truncated the part that matters. */}
          {/* What the same work was of the plan, under the figure it explains
              (components/PlanShare); nothing on a metered or unstated plan. */}
          <Stat label={costLabel(plan)} value={measured ? <span title={fmtUSD(s!.cost_usd)}>{fmtUSDWhole(s!.cost_usd)}</span> : '—'} trend={measured ? <PlanShare parts={asSpendParts(s!.cost_parts)} className="mt-0.5" /> : undefined} sub={<CostHeroSub plan={plan} onSave={savePlan} limits={s?.rate_limits} measured={measured} basis={<span title={costBasisLong(plan)}>{measured ? costBasis(plan) : 'nothing measured in this range'}</span>} />} tone="info" size="hero" />
          <Stat label="Burn now" value={measured ? `${fmtUSD(s!.burn.usd_per_hour)}/h` : '—'} sub={measured ? `${fmtTokens(Math.round(s!.burn.tokens_per_min))} tok/min · ${s!.sessions.toLocaleString('en-US')} sessions` : undefined}  />
          <Stat label="Input" value={measured ? <span title={s!.tokens_in.toLocaleString('en-US')}>{fmtTokensShort(s!.tokens_in)}</span> : '—'} sub="fresh, full price" />
          <Stat label="Output" value={measured ? <span title={s!.tokens_out.toLocaleString('en-US')}>{fmtTokensShort(s!.tokens_out)}</span> : '—'} sub={measured ? `${s!.turns.toLocaleString('en-US')} turns` : undefined} />
          {/* The word goes in the sub-line here, not beside the value: on
            * this screen the headline figure is the token count and the hit
            * rate is already the caption. Same bands as everywhere else. */}
          <Stat
            label="Cache read"
            value={measured ? <span title={s!.cache_read.toLocaleString('en-US')}>{fmtTokensShort(s!.cache_read)}</span> : '—'}
            sub={
              measured ? (
                <span className="inline-flex items-baseline gap-1.5">
                  <span>{fmtPct(s!.savings.hit_rate * 100)} hit rate</span>
                  {(() => {
                    const lvl = cacheLevel(s!.savings.hit_rate * 100)
                    return lvl ? <span className={lvl.color || 'text-fg-faint'}>{lvl.label}</span> : null
                  })()}
                </span>
              ) : undefined
            }
          />
          <Stat label="Cache write" value={measured ? <span title={s!.cache_write.toLocaleString('en-US')}>{fmtTokensShort(s!.cache_write)}</span> : '—'} sub={measured ? `${fmtPct(s!.savings.cut_pct)} input cost cut by cache` : undefined} />
        </div>
        {/* The money screen is exactly where an incomplete total misleads. */}
        <UnpricedNote u={s?.unpriced} background={s?.background} className="mx-3 mb-2.5" />
      </Panel>
      <HermesSpendPanel h={s?.hermes} range={range} />
      <CursorSpendPanel c={s?.cursor} range={range} present={!!status.data?.cursor || !!status.data?.cursor_available} />
      <CompactionsPanel window={{ range }} title={`Compactions · ${range}`} fold="cost.compactions" />
      {/* Three cuts of one question — by model, by kind of work, by project —
          so they sit as equals in one row rather than leaving the third
          orphaned at half width beside dead space. They collapse to two
          columns and then to one as the viewport narrows. */}
      <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        <Panel fold="cost.models" title="Model mix" right={<span>by cost</span>} share="Model mix">
          {s && <ShareWith toText={() => `By cost, ${range}.\n\n${mdTable(['Model', 'Turns', 'Tokens', 'Cost', 'Share'], s.models.map((m) => {
            const unpriced = modelCostState(m, s.unpriced) === 'unpriced'
            return [m.model ? fmtModel(m.model) : 'unknown', volumeCount(m), fmtTokens(m.tokens), modelCostText(m, s.unpriced), !unpriced && s.cost_usd > 0 ? fmtPct((m.cost_usd / s.cost_usd) * 100) : '—']
          }))}`} />}
          {!s ? <Skeleton rows={4} /> : s.models.length === 0 && <Empty title="No priced turns in range" />}
          <CutDonut segments={modelSegs} what="model" />
          <div className="overflow-x-auto">
            {/* Scrolls inside itself on a narrow screen: the table is wide, and a
            * body that scrolls sideways takes every other panel with it. */}
            <table className="w-full text-[12px]">
              {/* Named columns. Four figures in a row with nothing over them is a
                * puzzle, and "by cost" in the corner describes the sort order
                * rather than the columns. */}
              <thead>
                <tr className="text-[10px] uppercase tracking-[0.08em] text-fg-faint">
                  <th className="px-3 pb-1 text-left font-normal">model</th>
                  <th className="hidden px-3 pb-1 text-right font-normal min-[2200px]:table-cell">turns</th>
                  <th className="hidden px-3 pb-1 text-right font-normal min-[2200px]:table-cell">tokens</th>
                  <th className="px-3 pb-1 text-right font-normal">cost</th>
                  <th className="px-3 pb-1 text-right font-normal">share</th>
                </tr>
              </thead>
              <tbody>
                {modelFold.shown.map((m) => (
                  <tr key={m.model} className="border-b border-border/60 last:border-0">
                    <td className="px-3 py-1 mono w-full max-w-0" title={m.model || undefined}><div className="truncate"><SliceDot color={modelColors.get(m.model)} />{m.model ? fmtModel(m.model) : 'unknown'}</div></td>
                    <td className="hidden px-3 py-1 num text-right text-fg-muted whitespace-nowrap min-[2200px]:table-cell">{m.requests ? <span title={volumeLine(m)}>{volumeCount(m)}</span> : m.turns.toLocaleString('en-US')}</td>
                    <td className="hidden px-3 py-1 num text-right text-fg-muted whitespace-nowrap min-[2200px]:table-cell">{fmtTokens(m.tokens)}</td>
                    {/* An unpriced model summed to 0 and rendered "$0.00",
                        which reads as free. It has no price, so it shows none;
                        a partly priced one shows its priced part + unpriced. */}
                    <td className="px-3 py-1 num text-right whitespace-nowrap"><ModelCost m={m} u={s?.unpriced} /></td>
                    <td className="px-3 py-1 text-right text-fg-faint w-[5.5rem] whitespace-nowrap">{s && s.cost_usd > 0 && modelCostState(m, s.unpriced) !== 'unpriced' ? <ShareBar value={m.cost_usd} total={s.cost_usd} color={modelColors.get(m.model)} /> : '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <FoldRow hidden={modelFold.hidden.length} what="model" cost={modelFold.hidden.reduce((a, m) => a + m.cost_usd, 0)} open={modelsOpen} onToggle={() => setModelsOpen((o) => !o)} />
          </div>
        </Panel>
        {/* The third cut of "where did the money go": by model, by project, and
            by the KIND of work each turn did. It sits with its siblings rather
            than on a screen of its own because it answers the same question. */}
        <WorkMix summary={s} />
        <Panel fold="cost.projects" title="Per project" right={<span>by cost</span>} share="Per project">
          {s && <ShareWith names={() => projects.flatMap((p) => p.members.map((value) => ({ kind: 'project' as const, value })))}
            toText={(alias) => `By cost, ${range}.\n\n${mdTable(['Project', 'Tokens', 'Cost', 'Share'], projects.map((p) => [
              p.members.length === 1 ? (p.project ? alias('project', p.project) : 'unknown') : p.project.startsWith('\0') ? p.label : `${p.members.length} agent folders`, fmtTokens(p.tokens), fmtUSD(p.cost_usd), s.cost_usd > 0 ? fmtPct((p.cost_usd / s.cost_usd) * 100) : '—']))}`} />}
          {!s ? <Skeleton rows={4} /> : s.projects.length === 0 && <Empty title="No priced turns in range" />}
          <CutDonut segments={projectSegs} what="project" />
          <div className="overflow-x-auto">
            {/* Scrolls inside itself on a narrow screen: the table is wide, and a
            * body that scrolls sideways takes every other panel with it. */}
            <table className="w-full text-[12px]">
              <thead>
                <tr className="text-[10px] uppercase tracking-[0.08em] text-fg-faint">
                  <th className="px-3 pb-1 text-left font-normal">project</th>
                  <th className="hidden px-3 pb-1 text-right font-normal min-[2200px]:table-cell">tokens</th>
                  <th className="px-3 pb-1 text-right font-normal">cost</th>
                  <th className="px-3 pb-1 text-right font-normal">share</th>
                </tr>
              </thead>
              <tbody>
                {projectFold.shown.map((p) => (
                  <tr key={p.project} className="border-b border-border/60 last:border-0">
                    <td className="px-3 py-1 w-full max-w-0" title={p.members.length > 1 ? p.members.join('\n') : p.project || undefined}>
                      <div className="truncate"><SliceDot color={projectColors.get(p.project)} />{p.label}{p.members.length > 1 && <span className="ml-1.5 text-fg-faint">{p.members.length}</span>}</div>
                    </td>
                    <td className="hidden px-3 py-1 num text-right text-fg-muted whitespace-nowrap min-[2200px]:table-cell">{fmtTokens(p.tokens)}</td>
                    <td className="px-3 py-1 num text-right whitespace-nowrap">{fmtUSD(p.cost_usd)}</td>
                    <td className="px-3 py-1 text-right text-fg-faint w-[5.5rem] whitespace-nowrap">{s && s.cost_usd > 0 ? <ShareBar value={p.cost_usd} total={s.cost_usd} color={projectColors.get(p.project)} /> : '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <FoldRow hidden={projectFold.hidden.length} what="project" cost={projectFold.hidden.reduce((a, p) => a + p.cost_usd, 0)} open={projectsOpen} onToggle={() => setProjectsOpen((o) => !o)} />
          </div>
        </Panel>
      </div>
      {/* The month and the limits share a row: the chart does not need full
          width to be read, and the two limit rows left most of theirs empty.
          Side by side each one is the size of what it has to say. */}
      <div className="grid gap-3 lg:grid-cols-3">
        <Panel
          fold="cost.month"
          className="lg:col-span-2"
          title="Last 30 days"
          share="Last 30 days"
          right={
            <span className="flex items-center gap-3">
              <BarReadout bars={days} active={activeDay} total={days.reduce((a, d) => a + d.cost, 0)} />
              {/* Two readings of the same month: the calendar shows the rhythm
                * — which weekdays you work — and the bars show the amounts. */}
              <span className="flex items-center gap-1" data-share-skip>
                {(['calendar', 'bars'] as const).map((v) => (
                  <button
                    key={v}
                    onClick={() => setDayView(v)}
                    className={`px-1.5 py-0.5 rounded-sm text-[11px] ${dayView === v ? 'bg-panel-2 text-fg' : 'text-fg-faint hover:text-fg'}`}
                  >
                    {v}
                  </button>
                ))}
              </span>
            </span>
          }
        >
          {!daily.data ? <Skeleton rows={2} /> : days.length === 0 && <Empty title="No history yet" />}
          {days.length > 0 &&
            (dayView === 'calendar' ? (
              <DayGrid bars={days} active={activeDay} onActive={setActiveDay} />
            ) : (
              <BarChart bars={days} active={activeDay} onActive={setActiveDay} />
            ))}
          {firstSpent && firstSpent > days[0]!.day && (
            <p className="px-3 pb-3 text-[11px] text-fg-faint">Nothing recorded before {fmtDay(firstSpent)}.</p>
          )}
        </Panel>
      {/* Gemini sits on the money screen because that is what it is about
        * here: a second model whose cost lands in the same totals above. */}
      {!isPairedDevice() && <GeminiPanel />}

      </div>
      <div className="text-[11px] text-fg-faint">
        {s && s.throttles > 0
          ? `${s.throttles} rate-limit / overloaded event${s.throttles === 1 ? "" : "s"} observed in this range (from Claude Code's StopFailure hook).`
          : "No rate-limit events observed in this range."}
      </div>
      {/* The quiet way to the team trial, after real use: the desktop app has
        * no footer, and the Teams card above needs a team signal most
        * installs never give (components/TeamsTrialLine). Days with spend
        * come from the 30-day history this screen already reads; until
        * the status is read it counts as enrolled, so a Teams computer never
        * sees it flash. */}
      <TeamsTrialLine daysWithSpend={days.filter((d) => d.cost > 0).length} enrolled={!status.data || !!status.data.teams} now={now} />
    </div>
  )
}

/** The line under a folded list: "Show 38 more · $72", and "Show fewer" once open. */
function FoldRow({ hidden, what, cost, open, onToggle }: { hidden: number; what: string; cost: number; open: boolean; onToggle: () => void }) {
  if (!open && hidden === 0) return null
  return (
    <button type="button" onClick={onToggle} aria-expanded={open} className="w-full px-3 py-1.5 text-left text-[12px] text-fg-muted hover:text-fg">
      {open ? 'Show fewer' : <>Show {hidden} more {what}{hidden === 1 ? '' : 's'} <span className="num text-fg-faint">· {fmtUSD(cost)}</span></>}
    </button>
  )
}

/** 2026-12-17 as "Dec 17". */
function fmtDay(iso: string): string {
  return dateWords(new Date(`${iso}T00:00:00Z`), 'en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' })
}

export function groupDays(rows: DailyStat[]): { day: string; cost: number; tokens: number; sessions: number }[] {
  const m = new Map<string, { day: string; cost: number; tokens: number; sessions: number }>()
  for (const r of rows) {
    const d = m.get(r.day) ?? { day: r.day, cost: 0, tokens: 0, sessions: 0 }
    d.cost += r.cost_usd
    d.tokens += r.tokens_total
    d.sessions += r.sessions
    m.set(r.day, d)
  }
  return [...m.values()].sort((a, b) => a.day.localeCompare(b.day))
}

// rangeDays is how many days the selected range covers, used to scale a monthly
// plan fee to the same window. "all" is treated as 30 so the comparison stays a
// like-for-like month rather than a number that grows with retention.
// rangeDays is how many days the selected range covers, used to scale a monthly
// plan fee to the same window. "all" is derived from the summary's own start so
// the comparison stays like-for-like: hardcoding 30 divided all-time usage by a
// 30-day fee and inflated the headline multiple by however much history exceeds
// a month, while the caption claimed the denominator was 30 days.
function rangeDays(range: Range, fromMs?: number): number {
  switch (range) {
    case 'today': return 1
    case '7d': return 7
    case '30d': return 30
    default:
      if (!fromMs) return 30
      return Math.max(1, Math.ceil((Date.now() - fromMs) / 86_400_000))
  }
}

/**
 * A daily cap worth offering: twice the median day, rounded to something a
 * person would type.
 *
 * The median rather than the mean, because one runaway day would drag an
 * average up and produce a ceiling that never fires — which is precisely the
 * day the feature exists for. Twice it, because a cap set *at* the median fires
 * half the time by definition, and a cap that interrupts ordinary work is one
 * people switch off within a week.
 *
 * Mirrors Suggest in internal/cap. Both round the same way: $147.83 as a
 * proposed ceiling reads as a computation rather than a decision.
 */
function suggestCap(costs: number[]): number {
  const days = costs.filter((c) => c > 0).sort((a, b) => a - b)
  if (days.length < 3) return 0 // too little history to claim a typical day
  const median = days[Math.floor(days.length / 2)]!
  const v = median * 2
  const step = v < 10 ? 1 : v < 100 ? 5 : 10
  return Math.round(v / step) * step
}
