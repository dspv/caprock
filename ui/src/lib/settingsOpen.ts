/**
 * Landing on a Settings section from anywhere: a strip's link, the palette,
 * a search result on the home. Settings is six cards (lib/settingsRegistry.ts)
 * and a section is drawn only on its card's page, so every link goes through
 * `openSettings(id)`: the registry names the page, and the section is
 * unfolded, scrolled to and lit once that page has drawn it.
 */
import { settingsHref } from './settingsRegistry'
import { findTarget, flash } from './settingsSearch'

/** The window event that unfolds a section by id: a link landing on it (revealSection). */
export const REVEAL_EVENT = 'caprock:settings-reveal'

/**
 * Open Settings on one section, by its DOM id: its card's page (every
 * section A–Z for one the registry does not list), the section unfolded, in
 * view and lit. `hit` is a line inside it — a search result's — lit too once
 * the section has drawn it; `inner` an element id inside it to scroll to
 * (#/settings/brain's backup).
 */
export function openSettings(id: string, opts: { hit?: string; inner?: string } = {}): void {
  const to = settingsHref(id)
  if (location.hash !== to) location.hash = to
  revealWhenDrawn(id, opts.inner, opts.hit)
}

/**
 * A link's props into one section: the card's address (a new tab, a copied
 * link), and a click that lands on the section itself. `then` runs first (a
 * dialog closing itself).
 */
export function settingsLink(id: string, then?: () => void): { href: string; onClick: (e: { preventDefault(): void; metaKey?: boolean; ctrlKey?: boolean; shiftKey?: boolean }) => void } {
  return {
    href: settingsHref(id),
    onClick: (e) => {
      if (e.metaKey || e.ctrlKey || e.shiftKey) return
      e.preventDefault()
      then?.()
      openSettings(id)
    },
  }
}

/**
 * Reveal the section with this id as soon as it is on the page (up to two
 * seconds: a card's page draws once Settings has read the daemon's status);
 * with `inner`, then scroll that part of it into view, drawn once the section
 * unfolds; with `hit`, light the line that says it.
 */
export function revealWhenDrawn(id: string, inner?: string, hit?: string): void {
  let tries = 0
  const look = () => {
    // The page can be gone before the section renders (a test's teardown).
    if (typeof document === 'undefined') return
    const el = document.getElementById(id)
    if (el) {
      revealSection(el)
      if (inner) scrollWhenDrawn(inner)
      else if (hit) flashWhenDrawn(el, hit)
    } else if (++tries < 80) setTimeout(look, 25)
  }
  setTimeout(look, 0)
}

/** Light the line in a section that says `hit`, once the unfolded section has drawn it. */
function flashWhenDrawn(section: HTMLElement, hit: string): void {
  let tries = 0
  const look = () => {
    if (typeof document === 'undefined' || !section.isConnected) return
    const el = findTarget(section, hit)
    if (el !== section) flash(el)
    else if (++tries < 40) setTimeout(look, 25)
  }
  setTimeout(look, 0)
}

function scrollWhenDrawn(id: string): void {
  let tries = 0
  const look = () => {
    if (typeof document === 'undefined') return
    const el = document.getElementById(id)
    if (el) el.scrollIntoView?.({ block: 'start' })
    else if (++tries < 40) setTimeout(look, 25)
  }
  setTimeout(look, 0)
}

/** Unfold a Settings section, scroll it to the top and light its edge briefly. */
export function revealSection(el: HTMLElement): void {
  window.dispatchEvent(new CustomEvent(REVEAL_EVENT, { detail: el.id }))
  el.scrollIntoView?.({ block: 'start' })
  el.dataset.settingsLit = ''
  el.style.transition = 'box-shadow 700ms ease-out'
  el.style.boxShadow = '0 0 0 2px var(--color-accent)'
  setTimeout(() => { el.style.boxShadow = '' }, 1400)
  setTimeout(() => { delete el.dataset.settingsLit; el.style.transition = '' }, 2200)
}
