/**
 * A batch of `codex exec` runs in Now's subagent tree (ADR-120; .ai/04-ui.md
 * § Inspector; owner, 2026-12-01, picked from a clickable mockup): under the
 * subagent that started them, or at the tree's root for the main thread's,
 * one row *Codex × 43 · 4 in parallel* with how many are done (and, from
 * three done on while some run, when the rest should be, an estimate). It
 * folds like every entry of the tree; opened, its runs as a grid of squares
 * or as worker lanes over time (*Squares · Lanes*, kept per viewer), the
 * batch's tokens, cost and retries, and a click on a run shows its times,
 * tokens and cost with *Open Codex session ›*.
 */
import { useContext, useId, useState } from 'react'
import type { CodexBatch as Batch, CodexRun } from '@/lib/api'
import { fmtTokensShort, fmtUSD } from '@/lib/format'
import { fmtRun } from '@/lib/cockpit'
import { PipelineHostContext } from '@/lib/pipelineHost'
import { openSession } from '@/lib/sessionJump'
import { RUN_FILL, RUN_WORD, batchEta, batchProgress, batchTitle, batchTotals, clock, laneBlocks, runMs, setCodexView, useCodexView } from '@/lib/codexBatch'
import { AgentGlyph } from './AgentMarks'
import { Chevron, Segmented } from './NowParts'

/** A state's ink, for the word in a run's detail. */
const RUN_INK: Record<CodexRun['state'], string> = {
  done: 'text-ok',
  running: 'text-warn',
  retried: 'text-merged',
  failed: 'text-danger',
}

export function CodexBatchEntry({ b, now }: { b: Batch; now: number }) {
  // Open while a run works, as the tree's own header is; a click decides after.
  const [opened, setOpened] = useState<boolean | null>(null)
  const open = opened ?? b.running > 0
  const [sel, setSel] = useState<string | null>(null)
  const look = useCodexView()
  const panel = `codex-${useId()}`
  const eta = batchEta(b, now)
  const selIdx = sel ? b.runs.findIndex((r) => r.session_id === sel) : -1
  const pick = (id: string) => setSel((s) => (s === id ? null : id))
  const name = (r: CodexRun, i: number) => `Run ${i + 1}: ${RUN_WORD[r.state]}`
  return (
    <li data-codex-batch={b.id} data-agent={b.agent_id || undefined} data-open={open ? 'true' : undefined} className="grid min-w-0">
      <button type="button" aria-expanded={open} aria-controls={open ? panel : undefined} onClick={() => setOpened(!open)}
        title={[`Codex exec runs: ${b.count}`, b.parallel > 1 ? `at most ${b.parallel} at once` : '', b.cwd, eta ? `estimate: the runs at work done by about ${clock(eta)}` : ''].filter(Boolean).join(' — ')}
        className="grid min-w-0 grid-cols-[12px_13px_minmax(0,1fr)_auto] items-center gap-1.5 rounded-[6px] px-1.5 py-[3px] text-left text-[12px] leading-[16px] outline-none hover:bg-[var(--app-row-hover)] focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]">
        <Chevron open={open} />
        <AgentGlyph agent="codex" size={12} />
        <span className="min-w-0 truncate">
          <span className="font-medium text-fg">Codex</span>
          <span data-codex-title className="ml-1.5 text-fg-muted">{batchTitle(b)}</span>
        </span>
        <span data-codex-progress className="num shrink-0 text-[11px] text-fg-muted">{batchProgress(b)}</span>
        {/* Its own line, so the row's title is never cut for it. */}
        {eta !== undefined && (
          <span className="col-start-3 col-end-5 truncate text-[11px] text-fg-faint">
            done by <span data-codex-eta className="num">≈ {clock(eta)} est.</span>
          </span>
        )}
      </button>
      {open && (
        <div id={panel} data-codex-inside className="ml-[11px] grid min-w-0 gap-1.5 border-l border-[var(--app-hairline)] py-1 pl-2">
          <Segmented label="How the Codex runs are drawn" value={look} onPick={setCodexView}
            options={[['squares', 'Squares', 'A square per run'], ['lanes', 'Lanes', 'One lane per worker, over time']] as const} />
          {look === 'squares'
            ? (
              <div role="group" aria-label="Codex runs" data-codex-squares className="grid grid-cols-[repeat(15,minmax(0,1fr))] gap-[2px]">
                {b.runs.map((r, i) => (
                  <button key={r.session_id} type="button" data-run={r.session_id} data-state={r.state} aria-label={name(r, i)} aria-pressed={sel === r.session_id}
                    title={name(r, i)} onClick={() => pick(r.session_id)}
                    className={`aspect-square min-w-0 rounded-[2px] outline-none focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] ${RUN_FILL[r.state]} ${sel === r.session_id ? 'outline-2 outline-offset-1 outline-fg' : ''}`} />
                ))}
              </div>
            )
            : <Lanes b={b} now={now} sel={sel} onPick={pick} name={name} />}
          <div data-codex-totals className="text-[11px] text-fg-muted">{batchTotals(b)}</div>
          {selIdx >= 0 && <RunDetail r={b.runs[selIdx]!} i={selIdx} now={now} />}
        </div>
      )}
    </li>
  )
}

/** The runs as K worker tracks over the batch's span, fit to the panel's width. */
function Lanes({ b, now, sel, onPick, name }: { b: Batch; now: number; sel: string | null; onPick: (id: string) => void; name: (r: CodexRun, i: number) => string }) {
  const { lanes, from, to } = laneBlocks(b, now)
  const order = new Map(b.runs.map((r, i) => [r.session_id, i]))
  return (
    <div role="group" aria-label="Codex runs by worker" data-codex-lanes className="grid min-w-0 gap-[3px]">
      {lanes.map((lane, w) => (
        <div key={w} data-lane={w} className="grid min-w-0 grid-cols-[18px_minmax(0,1fr)] items-center gap-1.5">
          <span className="mono text-[10px] text-fg-faint" title={`Worker ${w + 1}`}>w{w + 1}</span>
          <div className="relative h-3 min-w-0 rounded-[2px] bg-[var(--app-hairline)]">
            {lane.map(({ run, left, width }) => (
              <button key={run.session_id} type="button" data-run={run.session_id} data-state={run.state}
                aria-label={name(run, order.get(run.session_id) ?? 0)} aria-pressed={sel === run.session_id}
                title={name(run, order.get(run.session_id) ?? 0)} onClick={() => onPick(run.session_id)}
                style={{ left: `${left}%`, width: `${width}%` }}
                className={`absolute inset-y-px rounded-[2px] outline-none focus-visible:ring-1 focus-visible:ring-[var(--color-accent)] ${RUN_FILL[run.state]} ${sel === run.session_id ? 'outline-2 outline-fg' : ''}`} />
            ))}
          </div>
        </div>
      ))}
      <div className="mono flex justify-between pl-6 text-[10px] text-fg-faint">
        <span>{clock(from)}</span>
        <span>{clock(from + (to - from) / 2)}</span>
        <span>{b.ended_at ? clock(to) : 'now'}</span>
      </div>
    </div>
  )
}

/** One run opened: its times, tokens and cost, and the way to its own session. */
function RunDetail({ r, i, now }: { r: CodexRun; i: number; now: number }) {
  const host = useContext(PipelineHostContext)
  return (
    <div data-codex-run={r.session_id} className="grid min-w-0 gap-0.5 rounded-[6px] border border-[var(--app-hairline)] px-2 py-1.5 text-[11.5px] leading-[16px]">
      <div className="flex justify-between gap-2">
        <span className="font-medium text-fg">Run {i + 1} · worker {r.lane + 1}</span>
        <span className={RUN_INK[r.state]}>{RUN_WORD[r.state]}</span>
      </div>
      <div className="flex justify-between gap-2 text-fg-muted">
        <span className="num">{clock(r.started_at)} → {r.ended_at ? clock(r.ended_at) : '…'}</span>
        <span className="num">{fmtRun(runMs(r, now))}</span>
      </div>
      <div className="flex justify-between gap-2 text-fg-muted">
        <span className="num">{fmtTokensShort(r.tokens)} tokens</span>
        <span className="num" title="At list price, from the pricing table">{r.cost_usd !== undefined ? fmtUSD(r.cost_usd) : ''}</span>
      </div>
      <button type="button" onClick={() => openSession(host.onOpenSession, r.session_id, false)}
        className="w-fit rounded-[4px] text-left text-[11.5px] text-accent outline-none hover:underline focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]">
        Open Codex session ›
      </button>
    </div>
  )
}
