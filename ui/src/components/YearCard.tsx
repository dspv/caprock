/**
 * The year card, "My year with agents" (issue #1178): the Week card's look
 * (WeekCard.css, its looks and its bars) at 1200x675, for one calendar year.
 *
 * Two big figures (pull requests merged, sessions), twelve bars by month with
 * the tallest the brightest, and a side column: the agents used, the busiest
 * day, the days with sessions. No money, repository, path or session name:
 * the rules are lib/yearcard.ts, every figure GET /v1/week?period=2026.
 */
import { forwardRef } from 'react'
import type { Week } from '@/lib/api'
import { busiestDay, monthBars, yearCrew, yearEyebrow, yearFootNote, yearHeroes, YEAR } from '@/lib/yearcard'
import { AgentCharacter, CaprockMark } from './Characters'
import type { CardLook } from './ShareCard'
import { Bars, heroSize } from './WeekCard'
import './WeekCard.css'
import './YearCard.css'

export const YEAR_CARD_SIZE = { w: 1200, h: 675 } as const

export const YearCard = forwardRef<HTMLElement, { week: Week; look?: CardLook }>(function YearCard({ week, look }, ref) {
  const heroes = yearHeroes(week)
  const bars = monthBars(week)
  const busiest = busiestDay(week)
  const members = yearCrew(week).slice(0, 4)
  const label = `My year with agents, ${YEAR}: ${heroes.map((h) => `${h.figure} ${h.label}`).join(', ')}; ${week.active_days} days with sessions.`
  return (
    <section ref={ref} data-year-card className={`wk-card wk-land yr-card${look ? ` wk-look-${look}` : ''}`} role="img" aria-label={label}>
      <div className="wk-top">
        <div className="wk-brand"><CaprockMark size={26} /><span>cap<b>rock</b></span></div>
        <div className="wk-eyebrow wk-date">{YEAR}</div>
      </div>
      <div className="wk-eyebrow yr-eyebrow">{yearEyebrow(week)}</div>
      <h1 className="wk-headline yr-headline">My year with agents</h1>
      <div className="yr-main">
        <div className="yr-left">
          <div className="wk-heroes">
            {heroes.map((h) => (
              <div className="wk-hero" key={h.label}>
                <div className="wk-fig" style={{ fontSize: Math.min(112, heroSize(h.figure, 'land')) }}>{h.figure}</div>
                <div className="wk-hl">{h.label}</div>
              </div>
            ))}
          </div>
          <div className="wk-bars yr-bars">
            <div className="wk-cap"><span>{bars.label}</span><span>Jan → Dec</span></div>
            <Bars values={bars.values} ticks={bars.ticks} format={(v) => String(v)} />
          </div>
        </div>
        <div className="yr-side">
          {members.length > 0 && (
            <div className="yr-block">
              <div className="yr-k">Agents used</div>
              <div className="yr-crew">
                {members.map((m) => (
                  <div className="yr-who" key={m.name}>
                    <AgentCharacter who={m.who} size={40} />
                    <span>{m.name}</span>
                  </div>
                ))}
              </div>
            </div>
          )}
          {busiest && (
            <div className="yr-block">
              <div className="yr-k">Busiest day</div>
              <div className="yr-v">{busiest.label}</div>
              <div className="yr-s">{busiest.count === 1 ? '1 PR opened' : `${busiest.count.toLocaleString('en-US')} PRs opened`}</div>
            </div>
          )}
          <div className="yr-block">
            <div className="yr-k">Days with sessions</div>
            <div className="yr-v">{week.active_days.toLocaleString('en-US')}</div>
          </div>
        </div>
      </div>
      <div className="wk-foot">
        <span><span className="wk-url">caprock.dev</span> · <b className="wk-ask">What&apos;s yours?</b></span>
        <span>{yearFootNote(week)}</span>
      </div>
    </section>
  )
})
