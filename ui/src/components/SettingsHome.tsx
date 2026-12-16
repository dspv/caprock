/**
 * Settings' home (#/settings; owner, 2026-12-16, translated: "Settings is a
 * huge list you have to dig through" — he loved the mockup of a big search
 * and six picture cards, and feared losing things).
 *
 * Top to bottom: the problems, if any (StatusScreen passes them); a large
 * search over every setting, whose results replace the cards while a query is
 * typed, each as "Card › Section" with the line that matched; the six cards
 * (lib/settingsRegistry.ts), each a small picture, a title, one line and a
 * status where the page already knows it; five shortcuts into the settings
 * people come for most; and *All settings A–Z*, every section on one page.
 *
 * The grid counts its own width, not the window's (a container query): in the
 * app the dashboard's box is narrower than the window, beside the sidebar.
 */
import type { ReactNode } from 'react'
import type { Status } from '@/lib/api'
import type { SettingsCard } from '@/lib/router'
import { cardsHere, settingsEntry, shownHere, type SettingsContext } from '@/lib/settingsRegistry'
import { openSettings } from '@/lib/settingsOpen'
import { isMacPlatform } from '@/lib/appmode'
import { usePlan } from './PlanPicker'
import { openPhoneSettings } from './Pairing'
import { SectionIcon } from './SettingsIcons'
import { NothingMatches, SearchResults, SettingsSearchField, type SettingsSearchState } from './SettingsSearch'

/** Each card's colour, from the palette every theme defines. */
export const CARD_HUE: Record<SettingsCard, string> = {
  agents: 'var(--color-progress)',
  devices: 'var(--color-ok)',
  apps: 'var(--color-merged)',
  'second-brain': 'var(--color-premium)',
  look: 'var(--color-warn)',
  updates: 'var(--color-accent)',
}

/** The card's picture: a few plain shapes in its colour (the approved mockup's). */
function CardArt({ card }: { card: SettingsCard }) {
  const c = CARD_HUE[card]
  const line = { stroke: c, strokeWidth: 3, fill: 'none', strokeLinecap: 'round' as const, strokeLinejoin: 'round' as const }
  let body: ReactNode
  switch (card) {
    case 'agents':
      body = (
        <>
          <rect x="40" y="26" width="90" height="60" rx="10" {...line} />
          <path d="M58 48l12 9-12 9M78 68h24" {...line} />
          <rect x="150" y="18" width="110" height="20" rx="6" fill={c} opacity=".25" />
          <rect x="150" y="46" width="80" height="20" rx="6" fill={c} opacity=".45" />
          <rect x="150" y="74" width="100" height="20" rx="6" fill={c} opacity=".65" />
        </>
      )
      break
    case 'devices':
      body = (
        <>
          <rect x="34" y="22" width="110" height="68" rx="8" {...line} />
          <path d="M24 96h130" {...line} />
          <rect x="196" y="20" width="44" height="76" rx="9" {...line} />
          <circle cx="218" cy="86" r="3" fill={c} />
          <path d="M152 56h40" {...line} strokeDasharray="4 6" />
          <circle cx="89" cy="56" r="6" fill={c} />
        </>
      )
      break
    case 'apps':
      body = (
        <>
          <circle cx="150" cy="56" r="20" {...line} />
          <circle cx="66" cy="30" r="12" {...line} />
          <circle cx="66" cy="84" r="12" {...line} />
          <circle cx="234" cy="30" r="12" {...line} />
          <circle cx="234" cy="84" r="12" {...line} />
          <path d="M78 34l54 14M78 80l54-14M222 34l-54 14M222 80l-54-14" {...line} />
        </>
      )
      break
    case 'second-brain':
      body = (
        <>
          <path d="M70 40L120 70L165 32L205 74L240 38M120 70L100 92M165 32L205 74" stroke={c} strokeWidth="2" opacity=".6" fill="none" />
          <g fill={c}>
            <circle cx="70" cy="40" r="7" />
            <circle cx="120" cy="70" r="9" />
            <circle cx="165" cy="32" r="6" />
            <circle cx="205" cy="74" r="10" />
            <circle cx="240" cy="38" r="6" />
            <circle cx="100" cy="92" r="5" />
          </g>
        </>
      )
      break
    case 'look':
      body = (
        <>
          <circle cx="110" cy="56" r="34" {...line} />
          <circle cx="98" cy="44" r="5" fill={c} />
          <circle cx="122" cy="42" r="5" fill={c} opacity=".6" />
          <circle cx="96" cy="68" r="5" fill={c} opacity=".35" />
          <rect x="170" y="30" width="80" height="16" rx="4" fill={c} opacity=".35" />
          <rect x="170" y="54" width="60" height="16" rx="4" fill={c} opacity=".6" />
          <rect x="170" y="78" width="70" height="8" rx="4" fill={c} opacity=".25" />
        </>
      )
      break
    case 'updates':
      body = (
        <>
          <path d="M150 16l40 14v26c0 22-16 36-40 42-24-6-40-20-40-42V30z" {...line} />
          <path d="M134 58l12 12 22-24" {...line} strokeWidth={3.5} />
        </>
      )
      break
  }
  return (
    <svg aria-hidden viewBox="0 0 300 112" preserveAspectRatio="xMidYMid meet" className="h-full w-full">
      {body}
    </svg>
  )
}

export function Pill({ children, tone }: { children: ReactNode; tone?: 'ok' | 'warn' }) {
  return (
    <span className="inline-flex items-center gap-1.5 rounded-full bg-panel-2 px-2.5 py-0.5 text-[12.5px] text-fg-muted">
      {tone && <span aria-hidden className={`h-[7px] w-[7px] rounded-full ${tone === 'ok' ? 'bg-ok' : 'bg-warn'}`} />}
      {children}
    </span>
  )
}

/** The plan, as Settings → Agents → Plan has it; the computer Caprock runs on only. */
function PlanPill() {
  const [plan] = usePlan()
  const label = plan?.plan_kind ? (plan.plan_label || (plan.plan_kind === 'metered' ? 'API' : '')) : ''
  return label ? <Pill>{label}</Pill> : null
}

/** What a card can say about itself from what the page already read: no request of its own. */
function CardStatus({ card, s, ctx }: { card: SettingsCard; s: Status; ctx: SettingsContext }) {
  const pills: ReactNode[] = []
  if (card === 'agents' && ctx.owner) pills.push(<PlanPill key="plan" />)
  if (card === 'apps' && s.teams) pills.push(<Pill key="teams" tone="ok">Teams</Pill>)
  if (card === 'second-brain' && s.memory && s.memory.repos > 0) pills.push(<Pill key="mem" tone="ok">Memory in {s.memory.repos} {s.memory.repos === 1 ? 'folder' : 'folders'}</Pill>)
  if (card === 'updates') pills.push(<Pill key="v">Caprock {s.version}</Pill>)
  if (pills.length === 0) return null
  return <div className="flex flex-wrap gap-1.5">{pills}</div>
}

interface Shortcut { id: string; label: string; hit?: string; open?: () => void }

/** The five settings people come here for most, each a link into its card. */
function shortcuts(): Shortcut[] {
  return [
    { id: 'settings-keep-awake', label: isMacPlatform() ? 'Keep this Mac awake' : 'Keep this computer awake', hit: 'Stay awake' },
    { id: 'settings-new-sessions', label: 'New sessions start in', hit: 'Start in' },
    { id: 'limit-reached', label: 'When a limit is reached' },
    // A click, so it may show a pairing code (openSettingsSection): the palette's *Open Caprock on your phone*.
    { id: 'settings-phone', label: 'Connect a phone', open: openPhoneSettings },
    { id: 'settings-appearance', label: 'Theme' },
  ]
}

export function SettingsHome({ s, ctx, search, heading, children }: {
  s: Status
  ctx: SettingsContext
  search: SettingsSearchState
  heading: ReactNode
  /** The problems, drawn above the search. */
  children?: ReactNode
}) {
  const q = search.query.trim()
  const cards = cardsHere(ctx)
  const quick = shortcuts().filter((x) => { const e = settingsEntry(x.id); return !!e && shownHere(e, ctx) })
  return (
    <div data-settings-page="" data-settings-view="home" className="@container mx-auto grid w-full max-w-5xl gap-5">
      {heading}
      {children}
      <div className="grid gap-1.5">
        <SettingsSearchField search={search} big />
        {!q && <p className="px-1 text-[13px] text-fg-faint">Try “sleep”, “theme” or “Telegram”.</p>}
      </div>
      {q ? (
        search.matches.length > 0
          ? <SearchResults search={search} matches={search.matches} label="Settings found" />
          : <NothingMatches query={q} className="px-1" />
      ) : (
        <>
          <div data-settings-cards="" className="grid grid-cols-1 gap-4 @[36rem]:grid-cols-2 @[56rem]:grid-cols-3">
            {cards.map((c) => (
              <a key={c.id} href={`#/settings/${c.id}`} data-settings-card={c.id}
                className="flex min-w-0 flex-col gap-3 rounded-[18px] border border-border bg-panel p-4 text-fg no-underline shadow-[var(--shadow-panel)] transition-[border-color,transform] duration-150 hover:-translate-y-0.5 hover:border-accent focus-visible:border-accent focus-visible:outline-none">
                <div className="h-[104px] overflow-hidden rounded-[12px] bg-panel-2">
                  <CardArt card={c.id} />
                </div>
                <h2 className="text-[19px] font-semibold tracking-[-0.005em]">{c.title}</h2>
                <p className="-mt-1.5 text-[14px] leading-snug text-fg-muted">{c.blurb}</p>
                <CardStatus card={c.id} s={s} ctx={ctx} />
              </a>
            ))}
          </div>
          {quick.length > 0 && (
            <nav aria-label="Quick settings" className="grid gap-2">
              <p className="px-1 text-[13px] font-medium text-fg-muted">Go straight to</p>
              <div className="flex flex-wrap gap-2">
                {quick.map((x) => (
                  <button key={x.id} type="button" data-settings-shortcut={x.id}
                    onClick={() => (x.open ? x.open() : openSettings(x.id, { hit: x.hit }))}
                    className="inline-flex min-h-9 items-center gap-2 rounded-full border border-border bg-panel px-3.5 py-1.5 text-[14px] text-fg hover:border-accent">
                    <SectionIcon title={settingsEntry(x.id)!.title} size={15} />
                    {x.label}
                  </button>
                ))}
              </div>
            </nav>
          )}
          <div className="border-t border-border px-1 pt-3">
            <a href="#/settings/all" data-settings-all="" className="text-[14px] text-fg-muted hover:text-fg">All settings A–Z</a>
          </div>
        </>
      )}
    </div>
  )
}
