/**
 * The colour of a project's name on the top tab strip (components/TerminalTabs.tsx
 * TabProject). It was a hue hashed from the project's id, and two projects
 * could land on the same blue (owner, 2026-12-01, translated: "the main thing
 * is that they don't repeat when several sessions in different folders are
 * open"). Now a project takes one of ten fixed colours the first time it shows
 * on the strip and keeps it: the first one no open project wears, and only
 * with all ten worn the one worn least. The strip is the only place these
 * show; the sidebar has none.
 *
 * Each colour is a hue only: lightness and chroma are the theme's
 * (`--tab-project-l`, `--tab-project-c` in design/tokens.css), the same for all
 * ten, so none reads louder than another and each clears 4.5:1 on the tab.
 */

/** A palette entry: its stored name and its OKLCH hue. */
export interface TabColor {
  readonly name: string
  readonly hue: number
}

/**
 * The ten, in the order they are handed out: neighbours as far apart as the
 * wheel allows, so the first few projects open are the easiest to tell apart.
 */
export const TAB_COLORS: readonly TabColor[] = [
  { name: 'amber', hue: 80 },
  { name: 'sky', hue: 230 },
  { name: 'green', hue: 150 },
  { name: 'rose', hue: 15 },
  { name: 'violet', hue: 300 },
  { name: 'teal', hue: 185 },
  { name: 'orange', hue: 50 },
  { name: 'lime', hue: 120 },
  { name: 'indigo', hue: 268 },
  { name: 'magenta', hue: 340 },
]

/** Where a project's colour is kept, per viewer: `caprock.tabColor.<key>`. */
export const TAB_COLOR_PREFIX = 'caprock.tabColor.'

/** The viewer's store; reads and writes that can fail (private window, blocked storage) do nothing. */
export interface ColorStore {
  get(key: string): string | null
  set(key: string, value: string): void
}

export const browserColorStore: ColorStore = {
  get: (key) => {
    try { return globalThis.localStorage?.getItem(key) ?? null } catch { return null }
  },
  set: (key, value) => {
    try { globalThis.localStorage?.setItem(key, value) } catch { /* not kept: the colour holds for this page */ }
  },
}

function indexOf(name: string | null): number {
  return name === null ? -1 : TAB_COLORS.findIndex((c) => c.name === name)
}

/**
 * Hands out the strip's colours. It remembers what each project on the strip
 * wears, so a project already shown never changes colour while it stays
 * there: a stored colour that clashes is the newcomer's to give up.
 */
export class TabColorAllocator {
  private shown = new Map<string, number>()

  constructor(private readonly store: ColorStore = browserColorStore) {}

  /**
   * The colour (an index into TAB_COLORS) of every project on the strip, by
   * its key: a project id, or `<machine>/<folder>` for a tab on another
   * computer. `keys` is the strip's projects in order; repeats are fine.
   */
  assign(keys: readonly string[]): Map<string, number> {
    const open = [...new Set(keys)]
    const next = new Map<string, number>()
    const worn = new Array<number>(TAB_COLORS.length).fill(0)
    const wear = (key: string, i: number) => { next.set(key, i); worn[i]!++ }
    // Already on the strip: kept, whatever else is open.
    for (const key of open) {
      const i = this.shown.get(key)
      if (i !== undefined) wear(key, i)
    }
    // New to the strip: its stored colour, when no project open wears it.
    const pending: string[] = []
    for (const key of open) {
      if (next.has(key)) continue
      const i = indexOf(this.store.get(TAB_COLOR_PREFIX + key))
      if (i >= 0 && worn[i] === 0) wear(key, i)
      else pending.push(key)
    }
    // The rest: the first colour nobody wears, else the one worn least.
    for (const key of pending) {
      let best = 0
      for (let i = 1; i < worn.length; i++) if (worn[i]! < worn[best]!) best = i
      wear(key, best)
      this.store.set(TAB_COLOR_PREFIX + key, TAB_COLORS[best]!.name)
    }
    this.shown = next
    return next
  }
}
