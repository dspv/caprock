/**
 * The dashboard's top menu, without a layout (lib/dashnav.ts; .ai/04-ui.md
 * § The dashboard's menu): which items it names, which one is current, when
 * the header names the page in words, how many pills fit and where the menu
 * goes when they do not. The widths at real fonts are ui/e2e/dashboard-menu-fits.spec.ts.
 */
import { describe, expect, it } from 'vitest'
import { MIN_IN_ROW, PRIMARY, SECONDARY, fitCount, headerLayout, isCurrent, moreLabel, needsTitle, rowWidth } from './dashnav'
import { href, parseHash, type Route } from './router'

describe('the items', () => {
  it('names six screens and keeps every other dashboard screen under More, each once', () => {
    expect(PRIMARY.map((i) => i.label)).toEqual(['Home', 'Work', 'Chats', 'Cost', 'Pipeline', '2nd Brain'])
    expect(SECONDARY.map((i) => i.label)).toEqual(['Lifetime', 'Week', 'Memory', 'Talks', 'Tasks'])
    const names = [...PRIMARY, ...SECONDARY].map((i) => i.route.name)
    expect(new Set(names).size).toBe(names.length)
  })

  it('every item links to a route that parses back to itself', () => {
    for (const i of [...PRIMARY, ...SECONDARY]) expect(parseHash(href(i.route)).name).toBe(i.route.name)
  })
})

describe('the current item', () => {
  const lit = (r: Route) => [...PRIMARY, ...SECONDARY].filter((i) => isCurrent(i.route, r)).map((i) => i.label)
  it.each<[Route, string[]]>([
    [{ name: 'now' }, ['Home']],
    [{ name: 'session', id: 'x' }, ['Home']],
    [{ name: 'chat', id: 'x' }, ['Chats']],
    [{ name: 'newChat' }, ['Chats']],
    [{ name: 'talk', id: 'x' }, ['Talks']],
    [{ name: 'history' }, ['Lifetime']],
    [{ name: 'pipeline', repo: '/r' }, ['Pipeline']],
    [{ name: 'settings' }, []],
    [{ name: 'graph' }, []],
  ])('%o lights %o', (r, want) => {
    expect(lit(r)).toEqual(want)
  })

  it('a module is current only on its own page', () => {
    const ops: Route = { name: 'module', id: 'ops' }
    expect(isCurrent(ops, { name: 'module', id: 'ops' })).toBe(true)
    expect(isCurrent(ops, { name: 'module', id: 'other' })).toBe(false)
  })
})

describe('the page named in words', () => {
  const items = [...PRIMARY, ...SECONDARY, { route: { name: 'module', id: 'ops' } as Route, label: 'Ops' }]
  it('only where no item is the page itself', () => {
    for (const r of [{ name: 'session', id: 'x' }, { name: 'graph' }, { name: 'start' }, { name: 'machines' }, { name: 'module', id: 'other' }] as Route[]) expect(needsTitle(r, items), r.name).toBe(true)
    for (const r of [{ name: 'now' }, { name: 'cost' }, { name: 'week' }, { name: 'settings' }, { name: 'module', id: 'ops' }] as Route[]) expect(needsTitle(r, items), r.name).toBe(false)
  })
})

describe('the fold', () => {
  const w = [50, 48, 52, 46, 66, 74]
  it('shows every item while nothing is measured', () => {
    expect(fitCount(w, 60, 0, 2)).toBe(6)
    expect(fitCount(w, 60, Number.NaN, 2)).toBe(6)
  })

  it('keeps the most items from the start that fit beside More', () => {
    const all = rowWidth(w, 6, 60, 2, 0)
    expect(fitCount(w, 60, all, 2)).toBe(6)
    expect(fitCount(w, 60, all - 1, 2)).toBe(5)
    expect(fitCount(w, 60, rowWidth(w, 4, 60, 2, 0), 2)).toBe(4)
  })

  it('never folds Home', () => {
    expect(fitCount(w, 60, 10, 2)).toBe(1)
  })

  it('More says the page it holds while that page is in front', () => {
    expect(moreLabel(SECONDARY, { name: 'week' })).toEqual({ label: 'Week', current: true })
    expect(moreLabel(SECONDARY, { name: 'cost' })).toEqual({ label: 'More', current: false })
    expect(moreLabel(PRIMARY.slice(4), { name: 'brain' })).toEqual({ label: '2nd Brain', current: true })
  })
})

describe('the header layout', () => {
  const navMin = 300
  it('is one row with every item while not measured', () => {
    expect(headerLayout({ width: 0, left: 80, right: 500, navMin, gaps: 32 })).toEqual({ row: true, avail: 0 })
    expect(headerLayout({ width: 1200, left: 80, right: 500, navMin: 0, gaps: 32 })).toEqual({ row: true, avail: 0 })
  })

  it('is one row while the first MIN_IN_ROW items fit beside the mark and the tools; the menu folds into what is left', () => {
    expect(MIN_IN_ROW).toBe(4)
    expect(headerLayout({ width: 1200, left: 80, right: 500, navMin, gaps: 32 })).toEqual({ row: true, avail: 588 })
    expect(headerLayout({ width: 912, left: 80, right: 500, navMin, gaps: 32 })).toEqual({ row: true, avail: 300 })
  })

  it('puts the menu on a row of its own, the full width, when they do not', () => {
    expect(headerLayout({ width: 911, left: 80, right: 500, navMin, gaps: 32 })).toEqual({ row: false, avail: 911 })
    expect(headerLayout({ width: 366, left: 16, right: 330, navMin, gaps: 32 })).toEqual({ row: false, avail: 366 })
  })
})
