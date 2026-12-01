import { afterEach, describe, expect, it } from 'vitest'
import { TAB_COLORS, TAB_COLOR_PREFIX, TabColorAllocator, browserColorStore, type ColorStore } from './tabcolors'

/** A store in memory, so each test starts with nothing kept. */
function memory(seed: Record<string, string> = {}): ColorStore & { data: Map<string, string> } {
  const data = new Map(Object.entries(seed))
  return { data, get: (k) => data.get(k) ?? null, set: (k, v) => { data.set(k, v) } }
}

const names = (m: Map<string, number>) => Object.fromEntries([...m].map(([k, i]) => [k, TAB_COLORS[i]!.name]))
const projects = (n: number) => Array.from({ length: n }, (_, i) => `p${i}`)

describe('tab colours', () => {
  afterEach(() => { localStorage.clear() })

  it('has ten distinct colours, handed out in the agreed order', () => {
    expect(TAB_COLORS.map((c) => c.name)).toEqual(['amber', 'sky', 'green', 'rose', 'violet', 'teal', 'orange', 'lime', 'indigo', 'magenta'])
    expect(new Set(TAB_COLORS.map((c) => c.hue)).size).toBe(10)
  })

  it('repeats no colour while ten or fewer projects are open, whatever their ids', () => {
    for (let n = 1; n <= 10; n++) {
      const got = new TabColorAllocator(memory()).assign(projects(n))
      expect(new Set(got.values()).size).toBe(n)
    }
    // Ids that used to hash to one blue.
    const got = new TabColorAllocator(memory()).assign(['caprock-teams', 'zen-onboard', 'caprock'])
    expect(names(got)).toEqual({ 'caprock-teams': 'amber', 'zen-onboard': 'sky', caprock: 'green' })
  })

  it('counts a project once however many of its tabs are open', () => {
    const got = new TabColorAllocator(memory()).assign(['a', 'a', 'b', 'a'])
    expect(names(got)).toEqual({ a: 'amber', b: 'sky' })
  })

  it('keeps a colour per viewer: the same project gets it back next time', () => {
    const store = memory()
    new TabColorAllocator(store).assign(['a', 'b', 'c'])
    expect(store.data.get(`${TAB_COLOR_PREFIX}c`)).toBe('green')
    // Opened alone on a new page: still green, not the first free colour.
    expect(names(new TabColorAllocator(store).assign(['c']))).toEqual({ c: 'green' })
  })

  it('gives a newcomer a fresh colour when its stored one is worn by a project already open', () => {
    const store = memory({ [`${TAB_COLOR_PREFIX}b`]: 'amber' })
    const a = new TabColorAllocator(store)
    expect(names(a.assign(['a']))).toEqual({ a: 'amber' })
    // b was amber once; a wears it now, so b gives it up — and keeps the new one.
    expect(names(a.assign(['a', 'b']))).toEqual({ a: 'amber', b: 'sky' })
    expect(store.data.get(`${TAB_COLOR_PREFIX}b`)).toBe('sky')
  })

  it('never recolours a project already on the strip', () => {
    const store = memory()
    const a = new TabColorAllocator(store)
    expect(names(a.assign(['x']))).toEqual({ x: 'amber' })
    // Another page (or a reset) stored amber for y as well.
    store.set(`${TAB_COLOR_PREFIX}y`, 'amber')
    // y opens before x in strip order: x, shown already, stays amber.
    expect(names(a.assign(['y', 'x']))).toEqual({ y: 'sky', x: 'amber' })
    // A stored value changed under a shown project is not read back either.
    store.set(`${TAB_COLOR_PREFIX}x`, 'violet')
    expect(names(a.assign(['y', 'x']))).toEqual({ y: 'sky', x: 'amber' })
  })

  it('hands back a closed project\'s colour to the next newcomer', () => {
    const a = new TabColorAllocator(memory())
    a.assign(['a', 'b', 'c'])
    expect(names(a.assign(['a', 'c', 'd']))).toEqual({ a: 'amber', c: 'green', d: 'sky' })
  })

  it('with all ten worn, the eleventh takes the least worn, the first of those in order', () => {
    const a = new TabColorAllocator(memory())
    a.assign(projects(10))
    const got = a.assign([...projects(10), 'p10'])
    expect(TAB_COLORS[got.get('p10')!]!.name).toBe('amber')
    // The twelfth: amber is worn twice now, sky once — sky is next.
    const more = a.assign([...projects(10), 'p10', 'p11'])
    expect(TAB_COLORS[more.get('p11')!]!.name).toBe('sky')
    // And nothing already shown moved.
    for (const k of projects(10)) expect(more.get(k)).toBe(got.get(k))
  })

  it('ignores a stored name that is not a colour of the palette', () => {
    const got = new TabColorAllocator(memory({ [`${TAB_COLOR_PREFIX}a`]: 'chartreuse' })).assign(['a'])
    expect(names(got)).toEqual({ a: 'amber' })
  })

  it('keeps colours in localStorage under caprock.tabColor.<key>, and goes on when storage throws', () => {
    new TabColorAllocator().assign(['proj-1', 'mac-mini/site'])
    expect(localStorage.getItem('caprock.tabColor.proj-1')).toBe('amber')
    expect(localStorage.getItem('caprock.tabColor.mac-mini/site')).toBe('sky')
    const get = Storage.prototype.getItem
    const set = Storage.prototype.setItem
    Storage.prototype.getItem = () => { throw new Error('blocked') }
    Storage.prototype.setItem = () => { throw new Error('blocked') }
    try {
      expect(browserColorStore.get('x')).toBeNull()
      expect(() => browserColorStore.set('x', 'amber')).not.toThrow()
      expect(names(new TabColorAllocator().assign(['a', 'b']))).toEqual({ a: 'amber', b: 'sky' })
    } finally {
      Storage.prototype.getItem = get
      Storage.prototype.setItem = set
    }
  })
})
