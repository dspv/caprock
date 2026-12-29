/**
 * The pieces the Settings screen is built from.
 *
 * Plain on purpose. Each section has a title a person would use for it
 * ("Appearance", not "light tone"), and each option says in one line what
 * happens when it is on — not how it works, not why it exists. The how and
 * why live in the code comments and .ai/04-ui.md; the screen is for deciding.
 */
import { createContext, useContext, useLayoutEffect, useState, type ReactNode } from 'react'
import { SectionIcon, hasSectionIcon } from './SettingsIcons'
import { useFilteredOut } from './SettingsSearch'
import { REVEAL_EVENT, revealSection } from '@/lib/settingsOpen'
import type { TileStatus } from '@/lib/settingsTiles'

/** A section's anchor: its own id, else one made from its title. */
export function sectionId(title: string): string {
  return `settings-${title.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')}`
}

const FOLDS_KEY = 'caprock-settings-folds'

/** The window event that unfolds a section by id: a link landing on it (lib/settingsOpen's revealSection). */
export { REVEAL_EVENT }

function readFolds(): Set<string> {
  try { return new Set(JSON.parse(localStorage.getItem(FOLDS_KEY) ?? '[]') as string[]) } catch { return new Set() }
}

/**
 * True on a card's page (#/settings/agents …): each section is drawn as a big
 * tile (owner, 2026-12-16, translated: "big strokes, pictures, little text")
 * — its icon in a tinted box, its title, one status word — folded until a
 * click on it, a link, a search result or the side menu opens it, in place,
 * under its own tile. Nothing of it is kept: the page reads as tiles on every
 * visit. #/settings/all and anywhere else draw the plain section, open unless
 * the viewer folded it.
 */
export const FoldByDefault = createContext(false)

/** A section's status word on its tile (lib/settingsTiles.ts), or null where the page does not know one. */
export const TileStatusContext = createContext<(id: string) => TileStatus | null>(() => null)

/** A short status in a rounded pill, a dot before it when it is on (ok) or wants a look (warn). */
export function Pill({ children, tone }: { children: ReactNode; tone?: 'ok' | 'warn' }) {
  return (
    <span className="inline-flex items-center gap-1.5 rounded-full bg-panel-2 px-2.5 py-0.5 text-[12.5px] text-fg-muted">
      {tone && <span aria-hidden className={`h-[7px] w-[7px] rounded-full ${tone === 'ok' ? 'bg-ok' : 'bg-warn'}`} />}
      {children}
    </span>
  )
}

/**
 * A section: its icon and title large, the controls, and the explanations
 * only on demand (owner, 2026-10-11, translated: "everything large — big
 * buttons; nobody wants to read all this; quick settings and numbers in view;
 * maybe a fold toggle"). The title folds the section, kept per viewer; *?*
 * shows this section's explanations when the page hides them
 * (`data-settings-explain`, StatusScreen). On a card's page it is a tile
 * instead (FoldByDefault).
 */
export function Section({ id, title, aside, children, explained }: { id?: string; title: string; aside?: ReactNode; children: ReactNode; /** Always shows its prose: a problem is its explanation. */ explained?: boolean }) {
  const sid = id ?? sectionId(title)
  const tile = useContext(FoldByDefault)
  const statusOf = useContext(TileStatusContext)
  const [folded, setFolded] = useState(() => tile || readFolds().has(sid))
  const [explain, setExplain] = useState(false)
  // Settings search (SettingsSearch): a section the query does not find is
  // hidden, not unmounted, so its text stays readable to the index.
  const filteredOut = useFilteredOut(sid)
  // A link that lands here (#/settings/phone) opens a folded section: being
  // sent somewhere and finding a closed lid was the complaint. A layout
  // effect: revealWhenDrawn looks for the section on a timer, which on a slow
  // computer ran between the section's drawing and a plain effect, and the
  // event found nobody listening.
  useLayoutEffect(() => {
    const on = (e: Event) => {
      if ((e as CustomEvent<string>).detail !== sid) return
      setFolded(false)
      if (tile) return
      try {
        const all = readFolds()
        if (all.delete(sid)) localStorage.setItem(FOLDS_KEY, JSON.stringify([...all]))
      } catch { /* private window */ }
    }
    window.addEventListener(REVEAL_EVENT, on)
    return () => window.removeEventListener(REVEAL_EVENT, on)
  }, [sid, tile])
  const fold = () => {
    const next = !folded
    setFolded(next)
    try {
      const all = readFolds()
      if (next) all.add(sid); else all.delete(sid)
      localStorage.setItem(FOLDS_KEY, JSON.stringify([...all]))
    } catch { /* private window */ }
  }
  const help = !folded && !explained && (
    <button type="button" data-explain-toggle onClick={() => setExplain((v) => !v)} aria-pressed={explain}
      title={explain ? 'Hide the explanations' : 'What do these do?'}
      className={`flex h-8 w-8 items-center justify-center rounded-full border text-[15px] font-semibold ${explain ? 'border-accent text-accent' : 'border-border-strong text-fg-muted hover:text-fg'}`}>
      ?
    </button>
  )
  const body = !folded && <div className="grid grid-cols-[minmax(0,1fr)] gap-4 px-5 pb-5 pt-3.5 text-[15px] leading-normal">{children}</div>

  if (tile) {
    const st = statusOf(sid)
    // Open: scrolled to and lit, as a link landing on it is (the page's
    // columns close up around it, so it may have moved).
    const toggle = (e: { currentTarget: HTMLElement }) => {
      const el = e.currentTarget.closest('section')
      if (folded && el) revealSection(el)
      else setFolded((f) => !f)
    }
    return (
      <section id={sid} hidden={filteredOut || undefined} data-settings-section={title} data-open={folded ? undefined : ''} data-explain={explain || explained ? 'on' : undefined}
        className={`min-w-0 scroll-mt-[var(--settings-top,4rem)] rounded-[18px] border bg-panel shadow-[var(--shadow-panel)] transition-[border-color] duration-150 ${folded ? 'border-border hover:border-accent' : 'border-border-strong'}`}>
        <header className="flex flex-wrap items-center gap-x-3 gap-y-2 p-4">
          <button type="button" data-settings-tile={sid} onClick={toggle} aria-expanded={!folded}
            className="group flex min-h-14 min-w-0 flex-1 items-center gap-4 text-left focus-visible:outline-none">
            <span aria-hidden className="grid h-14 w-14 shrink-0 place-items-center rounded-[16px] bg-[color-mix(in_srgb,var(--tile-hue,var(--color-accent))_14%,transparent)]">
              {hasSectionIcon(title)
                ? <SectionIcon title={title} size={28} className="text-[var(--tile-hue,var(--color-accent))]" />
                : <span className="h-3 w-3 rounded-full bg-[var(--tile-hue,var(--color-accent))]" />}
            </span>
            <span className="grid min-w-0 flex-1 justify-items-start gap-1">
              <h2 className="break-words text-[16.5px] font-semibold leading-snug tracking-[-0.005em] text-fg">{title}</h2>
              {st && <span data-settings-tile-status=""><Pill tone={st.tone}>{st.text}</Pill></span>}
            </span>
            <span aria-hidden className={`shrink-0 text-[20px] leading-none text-fg-faint transition-transform group-hover:text-accent ${folded ? '' : 'rotate-90'}`}>›</span>
          </button>
          {/* Folded, the pill says it: the aside waits for the section to open. */}
          {!folded && (aside || help) && <span className="flex items-center gap-2">{aside}{help}</span>}
        </header>
        {body}
      </section>
    )
  }

  return (
    <section id={sid} hidden={filteredOut || undefined} data-settings-section={title} data-explain={explain || explained ? 'on' : undefined} className="min-w-0 scroll-mt-[var(--settings-top,4rem)] rounded-[var(--radius-panel)] border border-border bg-panel shadow-[var(--shadow-panel)]">
      {/* Wraps rather than squeezing: on a phone the status beside a long
        * title drops under it instead of pushing the page sideways. */}
      <header className={`flex min-h-[52px] flex-wrap items-center justify-between gap-x-3 gap-y-1 px-5 ${folded ? 'py-3' : 'pt-4'}`}>
        <button type="button" onClick={fold} aria-expanded={!folded} className="flex min-h-9 min-w-0 items-center gap-3 text-left">
          <span aria-hidden className={`text-[16px] leading-none text-fg-muted transition-transform ${folded ? '' : 'rotate-90'}`}>›</span>
          <SectionIcon title={title} size={20} />
          <h2 className="text-[19px] font-semibold tracking-[-0.005em] text-fg">{title}</h2>
        </button>
        <span className="flex items-center gap-2">
          {aside}
          {help}
        </span>
      </header>
      {body}
    </section>
  )
}

/**
 * A checkbox with its label and one plain line about what it does. Drawn as
 * a switch (the phone's: tokens.css § Settings, readable), still a checkbox
 * to the keyboard, screen readers and tests.
 */
export function Toggle({
  checked,
  onChange,
  label,
  hint,
  keep = false,
}: {
  checked: boolean
  onChange: (on: boolean) => void
  label: string
  hint: ReactNode
  /** Shown even while the section's explanations are hidden: a switch that sends something says what, always (rule 4). */
  keep?: boolean
}) {
  return (
    <label className="flex min-h-9 cursor-pointer items-start gap-3">
      <input
        type="checkbox"
        className="mt-[1px] h-[18px] w-[18px] shrink-0 accent-[var(--color-accent)]"
        checked={checked}
        onChange={(e) => onChange(e.target.checked)}
      />
      <span className="min-w-0">
        <span className="block text-[15.5px] font-medium leading-snug text-fg">{label}</span>
        <span data-help data-keep={keep || undefined} className="mt-0.5 block text-[14px] leading-normal text-fg-muted">{hint}</span>
      </span>
    </label>
  )
}

/** A choice of a few named values, as a row of buttons that wraps. */
export function Choice<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string
  value: T
  options: { value: T; label: string }[]
  onChange: (v: T) => void
}) {
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2" role="radiogroup" aria-label={label}>
      <span className="w-40 shrink-0 text-[15.5px] font-medium text-fg">{label}</span>
      <span className="inline-flex flex-wrap gap-1 rounded-[10px] border border-border bg-panel-2 p-1">
        {options.map((o) => (
          <button
            key={o.value}
            type="button"
            role="radio"
            aria-checked={value === o.value}
            onClick={() => onChange(o.value)}
            className={`min-h-9 rounded-[7px] px-4 py-1.5 text-[15px] ${
              value === o.value ? 'bg-accent font-medium text-panel' : 'text-fg hover:bg-panel hover:text-accent'
            }`}
          >
            {o.label}
          </button>
        ))}
      </span>
    </div>
  )
}

/** Something most people never need, one click away rather than on screen. */
export function Details({ summary, children }: { summary: string; children: ReactNode }) {
  return (
    <details className="group min-w-0">
      <summary className="flex min-h-8 cursor-pointer list-none select-none items-center gap-1.5 text-[14.5px] font-medium text-fg-muted hover:text-fg [&::-webkit-details-marker]:hidden">
        <span className="inline-block transition-transform group-open:rotate-90" aria-hidden>›</span> {summary}
      </summary>
      <div className="mt-3 grid min-w-0 grid-cols-[minmax(0,1fr)] gap-3.5">{children}</div>
    </details>
  )
}
