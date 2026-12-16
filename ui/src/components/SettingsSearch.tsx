/**
 * The search over Settings (lib/settingsSearch.ts): a field at the top of the
 * Settings menu, and above the sections where the menu is not drawn (under
 * the `xl` breakpoint). Typing filters the sections live — by title and by
 * every text inside them — and marks the words; Enter, or a click on a
 * result in the menu, scrolls to the control that matched and lights it for
 * a moment. Esc clears. ⌘F (Ctrl+Shift+F off macOS, the app's Find; plain
 * Ctrl+F too, which nothing on this page holds) puts the cursor in it.
 */
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from 'react'
import { SectionIcon } from './SettingsIcons'
import { REVEAL_EVENT, openSettings } from '@/lib/settingsOpen'
import { SETTINGS_FIND_EVENT, findTarget, flash, highlight, indexPage, searchSections, settingsIndex, type SectionMatch } from '@/lib/settingsSearch'
import { cardInfo, type SettingsContext } from '@/lib/settingsRegistry'
import { keys, matchAppShortcut } from '@/lib/appkeys'
import { isMacPlatform } from '@/lib/appmode'

export interface SettingsSearchState {
  query: string
  setQuery: (q: string) => void
  /** The sections the query finds, best first; empty for an empty query. */
  matches: SectionMatch[]
  jump: (m: SectionMatch) => void
}

/** The ids of the sections shown while a query is typed; null shows every one. */
export const SettingsFilterContext = createContext<Set<string> | null>(null)

/** Whether a section is hidden by the search (SettingsParts' Section). */
export function useFilteredOut(id: string): boolean {
  const shown = useContext(SettingsFilterContext)
  return !!shown && !shown.has(id)
}

/**
 * The search over every section drawn here (`ctx`, the page's own gates): the
 * page's sections by everything they draw, and the sections on other cards
 * by the registry (lib/settingsSearch's settingsIndex). `page` is absent on
 * the home, which draws no sections. A result on this page is jumped to; one
 * on another card opens that card and lands there (openSettings).
 */
export function useSettingsSearch(page: RefObject<HTMLElement | null>, ctx: SettingsContext, view = ''): SettingsSearchState {
  const [query, setQuery] = useState('')
  const [matches, setMatches] = useState<SectionMatch[]>([])
  const { owner, app, tauri, teams } = ctx
  // Another page starts with an empty field: a result followed to its card
  // shows that card whole, not filtered by the words that found it.
  useEffect(() => { setQuery('') }, [view])

  // Read the page again as it changes: sections arrive with their data, and
  // one unfolded shows the texts it had hidden.
  useEffect(() => {
    const el = page.current
    const here = { owner, app, tauri, teams }
    let t = 0
    const read = () => {
      const next = searchSections(settingsIndex(el ? indexPage(el) : [], here), query)
      setMatches((prev) => (prev.length === next.length && prev.every((p, i) => p.id === next[i]!.id && p.hit === next[i]!.hit) ? prev : next))
    }
    read()
    if (!el) return
    const mo = new MutationObserver(() => { window.clearTimeout(t); t = window.setTimeout(read, 120) })
    mo.observe(el, { childList: true, subtree: true, characterData: true })
    return () => { mo.disconnect(); window.clearTimeout(t) }
  }, [page, query, owner, app, tauri, teams, view])

  // Mark the words once the filter has drawn.
  useEffect(() => {
    highlight(page.current, query)
  }, [page, query, matches])
  useEffect(() => () => highlight(null, ''), [])

  const jump = useCallback((m: SectionMatch) => {
    const root = page.current
    const s = document.getElementById(m.id)
    // On another card (or the home): open it there.
    if (!s || !root || !root.contains(s)) { openSettings(m.id, { hit: m.hit }); return }
    const land = (tries: number) => {
      // A folded section unfolds first; its body draws a beat later.
      if (s.querySelector('header [aria-expanded="false"]')) {
        window.dispatchEvent(new CustomEvent(REVEAL_EVENT, { detail: m.id }))
        if (tries < 10) { window.setTimeout(() => land(tries + 1), 30); return }
      }
      flash(findTarget(s, m.hit))
    }
    land(0)
  }, [page])

  return { query, setQuery, matches, jump }
}

/** Whether a match is a section drawn inside `root` (the page searched), not one on another card. */
export function isOnPage(root: HTMLElement | null, m: SectionMatch): boolean {
  if (!root) return false
  const s = document.getElementById(m.id)
  return !!s && root.contains(s)
}

/** The ids a search shows, for SettingsFilterContext; null with no query. */
export function useShownIds(search: SettingsSearchState): Set<string> | null {
  const { query, matches } = search
  return useMemo(() => (query.trim() ? new Set(matches.map((m) => m.id)) : null), [query, matches])
}

/**
 * The results a search finds, each as "Card › Section" and the line inside
 * that matched: the home's list, and a card page's *Elsewhere in Settings*.
 */
export function SearchResults({ search, matches, label }: { search: SettingsSearchState; matches: SectionMatch[]; label: string }) {
  const q = search.query.trim()
  if (!q || matches.length === 0) return null
  return (
    <ul aria-label={label} data-settings-keep="" data-settings-results="" className="grid grid-cols-1 gap-1">
      {matches.map((m) => (
        <li key={m.id}>
          <button type="button" onClick={() => search.jump(m)}
            className="grid w-full grid-cols-1 gap-0.5 rounded-[10px] border border-border bg-panel px-4 py-2.5 text-left hover:border-accent">
            <span className="flex min-w-0 flex-wrap items-center gap-x-1.5 text-[15px] text-fg">
              <SectionIcon title={m.title} size={16} />
              {m.card && <span className="text-fg-muted">{cardInfo(m.card).title} ›</span>}
              <span className="min-w-0 font-medium"><Marked text={m.title} query={q} /></span>
            </span>
            {m.hit && <span className="min-w-0 truncate pl-[22px] text-[13px] text-fg-muted"><Marked text={m.hit} query={q} /></span>}
          </button>
        </li>
      ))}
    </ul>
  )
}

/**
 * ⌘F on the Settings page: the visible search field gets the cursor. In the
 * desktop app the shell holds the key and says so with SETTINGS_FIND_EVENT;
 * in a browser the page hears it itself.
 */
export function useFindKey(focus: () => void) {
  const ref = useRef(focus)
  useEffect(() => { ref.current = focus })
  useEffect(() => {
    const mac = isMacPlatform()
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented) return
      const plainCtrlF = !mac && e.ctrlKey && !e.shiftKey && !e.altKey && !e.metaKey && e.key.toLowerCase() === 'f'
      if (matchAppShortcut(e, mac)?.kind !== 'find' && !plainCtrlF) return
      e.preventDefault()
      ref.current()
    }
    const onFind = () => ref.current()
    window.addEventListener('keydown', onKey)
    window.addEventListener(SETTINGS_FIND_EVENT, onFind)
    return () => {
      window.removeEventListener('keydown', onKey)
      window.removeEventListener(SETTINGS_FIND_EVENT, onFind)
    }
  }, [])
}

function SearchIcon({ big }: { big?: boolean }) {
  const size = big ? 20 : 15
  return (
    <svg aria-hidden width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={`pointer-events-none absolute text-fg-muted ${big ? 'left-4' : 'left-2.5'}`}>
      <circle cx="11" cy="11" r="7" />
      <path d="M20 20l-3.5-3.5" />
    </svg>
  )
}

/**
 * The search field. `big` is the home's: the first thing on it, large, with
 * the words a person would type ("Find a setting"); the others sit in the
 * menu or above a card's sections.
 */
export function SettingsSearchField({ search, className = '', big = false }: { search: SettingsSearchState; className?: string; big?: boolean }) {
  const { query, setQuery, matches, jump } = search
  const key = keys('⌘F')
  if (big) {
    return (
      <div data-settings-keep="" className={`@container relative flex items-center ${className}`}>
        <SearchIcon big />
        <input
          type="search"
          data-settings-search=""
          data-settings-search-big=""
          aria-label="Search settings"
          placeholder="Find a setting"
          title={`Search settings (${key})`}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Escape') {
              e.preventDefault()
              e.stopPropagation()
              if (query) setQuery('')
              else e.currentTarget.blur()
            } else if (e.key === 'Enter' && matches[0]) {
              e.preventDefault()
              jump(matches[0])
            }
          }}
          className="h-14 w-full min-w-0 rounded-[14px] border border-border bg-panel pl-12 pr-16 text-[17px] text-fg shadow-[var(--shadow-panel)] placeholder:text-fg-faint focus:border-accent focus:outline-none [&::-webkit-search-cancel-button]:hidden"
        />
        {query ? (
          <button type="button" aria-label="Clear the search" title="Clear (Esc)" onClick={() => setQuery('')}
            className="absolute right-3 inline-flex h-8 items-center rounded-[6px] px-2 text-[13px] text-fg-muted hover:text-fg">
            Esc
          </button>
        ) : (
          <kbd data-settings-search-key="" className="pointer-events-none absolute right-4 hidden whitespace-nowrap rounded-[6px] border border-border px-1.5 py-0.5 text-[12px] text-fg-muted @[22rem]:block">{key}</kbd>
        )}
      </div>
    )
  }
  // The key only where it fits beside the placeholder. Off macOS it is the
  // twelve characters of Ctrl+Shift+F, wider than what the 224px menu has
  // left after "Search settings", and it was drawn over those words (first
  // run on a Windows PC, 2026-11-20). The field measures itself (a container
  // query), so the wide one above the sections still shows it; where it is
  // left out, the field's tooltip says it.
  const keyFits = key.length > 3 ? '@[17rem]:block' : '@[11rem]:block'
  return (
    <div data-settings-keep="" className={`@container relative flex items-center ${className}`}>
      <SearchIcon />
      <input
        type="search"
        data-settings-search=""
        aria-label="Search settings"
        placeholder="Search settings"
        title={`Search settings (${key})`}
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            // Esc clears; on an empty field it lets go of the cursor, and the
            // next Esc leaves Settings as from anywhere else on the page.
            e.preventDefault()
            e.stopPropagation()
            if (query) setQuery('')
            else e.currentTarget.blur()
          } else if (e.key === 'Enter' && matches[0]) {
            e.preventDefault()
            jump(matches[0])
          }
        }}
        className="h-9 w-full min-w-0 rounded-[8px] border border-[var(--app-hairline-strong)] bg-panel pl-8 pr-14 text-[14px] text-fg placeholder:text-fg-faint focus:border-accent focus:outline-none [&::-webkit-search-cancel-button]:hidden"
      />
      {query ? (
        <button type="button" aria-label="Clear the search" title="Clear (Esc)" onClick={() => setQuery('')}
          className="absolute right-1.5 inline-flex h-6 items-center rounded-[5px] px-1.5 text-[12px] text-fg-muted hover:text-fg">
          Esc
        </button>
      ) : (
        <kbd data-settings-search-key="" className={`pointer-events-none absolute right-2 hidden whitespace-nowrap rounded-[4px] border border-[var(--app-hairline-strong)] px-1 text-[11px] text-fg-faint ${keyFits}`}>{key}</kbd>
      )}
    </div>
  )
}

/** "Nothing matches “x”": the one line a search that finds nothing leaves. */
export function NothingMatches({ query, className = '' }: { query: string; className?: string }) {
  return <p role="status" data-settings-keep="" className={`text-[13.5px] text-fg-muted ${className}`}>Nothing matches “{query.trim()}”</p>
}

/** A title with the query's words marked, for the menu's results. */
export function Marked({ text, query }: { text: string; query: string }) {
  const terms = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (terms.length === 0) return <>{text}</>
  const lower = text.toLowerCase()
  const marks: [number, number][] = []
  for (const t of terms) {
    for (let i = lower.indexOf(t); i >= 0; i = lower.indexOf(t, i + t.length)) marks.push([i, i + t.length])
  }
  if (marks.length === 0) return <>{text}</>
  marks.sort((a, b) => a[0] - b[0])
  const out: ReactNode[] = []
  let at = 0
  for (const [a, b] of marks) {
    if (a < at) continue
    if (a > at) out.push(text.slice(at, a))
    out.push(<mark key={a} className="rounded-[2px] bg-accent/25 text-inherit">{text.slice(a, b)}</mark>)
    at = b
  }
  out.push(text.slice(at))
  return <>{out}</>
}
