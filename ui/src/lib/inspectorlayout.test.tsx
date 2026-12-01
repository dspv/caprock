import { act, render } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'
import { DEFAULT_LOOKS, LOOKS_KEY, getLooks, resetLooksForTest, setLook } from './cockpitlooks'
import { DEFAULT_ORDER, ORDER_KEY, getOrder, moveSection, resetOrderForTest } from './cockpitorder'
import { resetSpendPrefsForTest, getSpendPrefs } from './spendview'
import {
  LAYOUTS_KEY, LAYOUT_CAP, LayoutSession, layoutFor, makeDefaultLayout, ownLayout, resetPanelLayout, resetPanelLayoutsForTest,
  setPanelCIView, setPanelLook, setPanelOrder, setPanelSpend, touchPanelLayout, usePanelCIView, usePanelLooks, usePanelOrder,
} from './inspectorlayout'

function fresh() {
  localStorage.clear()
  resetLooksForTest()
  resetOrderForTest()
  resetSpendPrefsForTest()
  resetPanelLayoutsForTest()
}

beforeEach(fresh)

// Owner, 2026-12-02 (translated): "For different sessions I may set up the
// right panel my own way … switched together with switching sessions. But it
// must be fast: not loading, shown at once as configured."
describe('the right panel’s layout per session', () => {
  it('falls back to the global layout while a session has none of its own', () => {
    setLook('ci', 'compact')
    expect(ownLayout('a')).toBeUndefined()
    expect(layoutFor('a').looks.ci).toBe('compact')
    expect(layoutFor('b').order).toEqual(DEFAULT_ORDER)
  })

  it('keeps a copy from the first change, and later changes go to it only', () => {
    setPanelLook('a', 'ci', 'compact')
    expect(layoutFor('a').looks.ci).toBe('compact')
    // The global layout and every other session are as they were.
    expect(getLooks().ci).toBe('full')
    expect(layoutFor('b').looks.ci).toBe('full')
    expect(localStorage.getItem(LOOKS_KEY)).toBeNull()
    // The copy took the global layout as it stood, with the change on top.
    setLook('tools', 'compact')
    setPanelOrder('a', moveSection(DEFAULT_ORDER, 'ci', -1))
    expect(layoutFor('a').looks.tools).toBe('full')
    expect(layoutFor('a').order.indexOf('ci')).toBe(DEFAULT_ORDER.indexOf('ci') - 1)
    expect(getOrder()).toEqual(DEFAULT_ORDER)
    expect(localStorage.getItem(ORDER_KEY)).toBeNull()
    setPanelSpend('a', { folded: true })
    setPanelCIView('a', 'ring')
    expect(layoutFor('a').spend.folded).toBe(true)
    expect(layoutFor('a').ciView).toBe('ring')
    expect(getSpendPrefs().folded).toBe(false)
    expect(layoutFor('b').ciView).toBe('dots')
  })

  it('changes the global layout when no session is named', () => {
    setPanelLook(undefined, 'now', 'compact')
    expect(getLooks().now).toBe('compact')
    expect(ownLayout('a')).toBeUndefined()
  })

  it('is read back from storage, once, as stored', () => {
    setPanelLook('a', 'changes', 'compact')
    setPanelCIView('a', 'grid')
    expect(localStorage.getItem(LAYOUTS_KEY)).toContain('"a"')
    resetPanelLayoutsForTest()
    expect(layoutFor('a').looks.changes).toBe('compact')
    expect(layoutFor('a').ciView).toBe('grid')
  })

  it('survives a stored value that makes no sense', () => {
    localStorage.setItem(LAYOUTS_KEY, '{"a":{"at":1,"layout":{"looks":{"ci":"huge"},"order":["nope","ci"],"ciView":"x"}},"b":7}')
    resetPanelLayoutsForTest()
    expect(layoutFor('a').looks).toEqual(DEFAULT_LOOKS)
    expect(layoutFor('a').order).toHaveLength(DEFAULT_ORDER.length)
    expect(layoutFor('a').ciView).toBe('dots')
    expect(ownLayout('b')).toBeUndefined()
    localStorage.setItem(LAYOUTS_KEY, 'not json')
    resetPanelLayoutsForTest()
    expect(ownLayout('a')).toBeUndefined()
  })

  it(`keeps only the ${LAYOUT_CAP} used last`, () => {
    const stored: Record<string, unknown> = {}
    for (let i = 0; i < LAYOUT_CAP; i++) stored[`s${i}`] = { at: 1000 + i, layout: { looks: { ci: 'compact' } } }
    localStorage.setItem(LAYOUTS_KEY, JSON.stringify(stored))
    resetPanelLayoutsForTest()
    // s0 is the oldest; shown now, it is the newest, and s1 goes first.
    touchPanelLayout('s0')
    setPanelLook('new', 'ci', 'compact')
    expect(ownLayout('new')).toBeDefined()
    expect(ownLayout('s0')).toBeDefined()
    expect(ownLayout('s1')).toBeUndefined()
    expect(Object.keys(JSON.parse(localStorage.getItem(LAYOUTS_KEY)!))).toHaveLength(LAYOUT_CAP)
  })

  it('Reset drops the copy: the session draws the global layout again', () => {
    setPanelLook('a', 'ci', 'compact')
    resetPanelLayout('a')
    expect(ownLayout('a')).toBeUndefined()
    expect(layoutFor('a').looks.ci).toBe('full')
    expect(localStorage.getItem(LAYOUTS_KEY)).toBeNull()
  })

  it('Make default makes the copy the global layout and drops it', () => {
    setPanelLook('a', 'ci', 'compact')
    setPanelCIView('a', 'ring')
    makeDefaultLayout('a')
    expect(ownLayout('a')).toBeUndefined()
    expect(getLooks().ci).toBe('compact')
    expect(layoutFor('b').looks.ci).toBe('compact')
    expect(layoutFor('b').ciView).toBe('ring')
  })
})

/** Records what each render read, so a render with the wrong layout is caught. */
function Probe({ seen }: { seen: string[] }) {
  const looks = usePanelLooks()
  const order = usePanelOrder()
  const view = usePanelCIView()
  seen.push(`${looks.ci}/${order[0]}/${view}`)
  return null
}

describe('switching sessions', () => {
  it('draws the session’s layout on the very first render after the switch', () => {
    setPanelLook('a', 'ci', 'compact')
    setPanelOrder('a', ['ci', ...DEFAULT_ORDER.filter((x) => x !== 'ci')])
    setPanelCIView('a', 'grid')
    const seen: string[] = []
    const { rerender } = render(<LayoutSession.Provider value="b"><Probe seen={seen} /></LayoutSession.Provider>)
    expect(seen).toEqual(['full/now/dots'])
    seen.length = 0
    rerender(<LayoutSession.Provider value="a"><Probe seen={seen} /></LayoutSession.Provider>)
    expect(seen[0]).toBe('compact/ci/grid')
    expect(new Set(seen)).toEqual(new Set(['compact/ci/grid']))
    seen.length = 0
    rerender(<LayoutSession.Provider value="b"><Probe seen={seen} /></LayoutSession.Provider>)
    expect(new Set(seen)).toEqual(new Set(['full/now/dots']))
  })

  it('redraws a shown panel when its session’s layout changes, and leaves another alone', () => {
    const a: string[] = []
    const b: string[] = []
    render(<>
      <LayoutSession.Provider value="a"><Probe seen={a} /></LayoutSession.Provider>
      <LayoutSession.Provider value="b"><Probe seen={b} /></LayoutSession.Provider>
    </>)
    act(() => setPanelLook('a', 'ci', 'compact'))
    expect(a[a.length - 1]).toBe('compact/now/dots')
    expect(b[b.length - 1]).toBe('full/now/dots')
    // A global change reaches the session without a layout of its own only.
    act(() => setLook('ci', 'compact'))
    act(() => setPanelLook('a', 'ci', 'full'))
    expect(a[a.length - 1]).toBe('full/now/dots')
    expect(b[b.length - 1]).toBe('compact/now/dots')
  })
})
