/**
 * The scrolling rule's acceptance (WP-11): 200 messages streamed while the
 * reader is scrolled up leave the first visible row within ±1 px; at the edge
 * the list follows. jsdom does no layout, so each row is given a fixed height
 * and the container a real scrollTop; the hook only ever reads geometry, so
 * this exercises the same arithmetic a browser would hand it.
 */
import { act, render } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { useStickToBottom, type LiveEdge } from './useStickToBottom'

const ROW = 20
const VIEW = 100

function List({ ids, total, edge, onStick }: { ids: number[]; total: number; edge: LiveEdge; onStick: (s: ReturnType<typeof useStickToBottom>) => void }) {
  const stick = useStickToBottom({ edge, total })
  onStick(stick)
  return (
    <div data-testid="box" ref={(el) => { if (el) geometry(el); stick.ref(el) }}>
      {ids.map((id) => <div key={id} data-row={id}>row {id}</div>)}
    </div>
  )
}

/**
 * The box's height, and px the last row grew by layout alone (no node
 * changed): set by a test, reset before each.
 */
const box = { view: VIEW, grown: 0 }
const tops = new WeakMap<HTMLElement, { v: number }>()
function geometry(el: HTMLElement) {
  if (tops.has(el)) return
  const st = { v: 0 }
  tops.set(el, st)
  const height = () => el.children.length * ROW + box.grown
  Object.defineProperty(el, 'clientHeight', { configurable: true, get: () => box.view })
  Object.defineProperty(el, 'scrollHeight', { configurable: true, get: height })
  Object.defineProperty(el, 'scrollTop', {
    configurable: true,
    get: () => st.v,
    set: (v: number) => { st.v = Math.max(0, Math.min(v, height() - box.view)) },
  })
}

const realRect = Element.prototype.getBoundingClientRect
beforeEach(() => {
  box.view = VIEW
  box.grown = 0
  Element.prototype.getBoundingClientRect = function (this: Element) {
    const parent = this.parentElement as HTMLElement | null
    if (this instanceof HTMLElement && this.dataset.row !== undefined && parent) {
      const i = Array.from(parent.children).indexOf(this)
      const top = i * ROW - parent.scrollTop
      return { top, bottom: top + ROW, height: ROW, left: 0, right: 100, width: 100, x: 0, y: top, toJSON: () => ({}) } as DOMRect
    }
    return { top: 0, bottom: VIEW, height: VIEW, left: 0, right: 100, width: 100, x: 0, y: 0, toJSON: () => ({}) } as DOMRect
  }
})
afterEach(() => { Element.prototype.getBoundingClientRect = realRect })

function firstVisible(box: HTMLElement): { id: string; top: number } {
  for (const c of Array.from(box.children) as HTMLElement[]) {
    const r = c.getBoundingClientRect()
    if (r.bottom > 0) return { id: c.dataset.row!, top: r.top }
  }
  throw new Error('nothing visible')
}

function scrollBy(box: HTMLElement, to: number) {
  box.scrollTop = to
  box.dispatchEvent(new Event('scroll'))
}

const range = (from: number, n: number) => Array.from({ length: n }, (_, i) => from + i)

describe('useStickToBottom — a list that grows downwards', () => {
  it('leaves the reader where they are while 200 messages stream in, and counts them', async () => {
    let stick!: ReturnType<typeof useStickToBottom>
    let ids = range(0, 50)
    const view = render(<List ids={ids} total={ids.length} edge="bottom" onStick={(s) => { stick = s }} />)
    const box = view.getByTestId('box')
    expect(box.scrollTop).toBe(50 * ROW - VIEW) // opened at the bottom
    await act(async () => scrollBy(box, 300))
    const before = firstVisible(box)
    for (let i = 0; i < 200; i++) {
      ids = [...ids, 50 + i]
      view.rerender(<List ids={ids} total={ids.length} edge="bottom" onStick={(s) => { stick = s }} />)
      await act(async () => {})
    }
    const after = firstVisible(box)
    expect(after.id).toBe(before.id)
    expect(Math.abs(after.top - before.top)).toBeLessThanOrEqual(1)
    expect(Math.abs(box.scrollTop - 300)).toBeLessThanOrEqual(1)
    expect(stick.atEdge).toBe(false)
    expect(stick.newCount).toBe(200)
  }, 30_000)

  it('keeps the first visible row when the start of a capped list is trimmed', async () => {
    let ids = range(0, 60)
    const view = render(<List ids={ids} total={60} edge="bottom" onStick={() => {}} />)
    const box = view.getByTestId('box')
    await act(async () => scrollBy(box, 600))
    const before = firstVisible(box)
    // Ten rows arrive and the cap drops ten off the top.
    ids = [...ids.slice(10), ...range(60, 10)]
    view.rerender(<List ids={ids} total={70} edge="bottom" onStick={() => {}} />)
    await act(async () => {})
    const after = firstVisible(box)
    expect(after.id).toBe(before.id)
    expect(Math.abs(after.top - before.top)).toBeLessThanOrEqual(1)
  })

  it('follows at the bottom, and the pill jumps back to following', async () => {
    let stick!: ReturnType<typeof useStickToBottom>
    let ids = range(0, 20)
    const view = render(<List ids={ids} total={ids.length} edge="bottom" onStick={(s) => { stick = s }} />)
    const box = view.getByTestId('box')
    ids = [...ids, 20, 21, 22]
    view.rerender(<List ids={ids} total={ids.length} edge="bottom" onStick={(s) => { stick = s }} />)
    await act(async () => {})
    expect(box.scrollTop).toBe(ids.length * ROW - VIEW)
    // 4 px short of the bottom still counts as the bottom.
    await act(async () => scrollBy(box, ids.length * ROW - VIEW - 4))
    ids = [...ids, 23]
    view.rerender(<List ids={ids} total={ids.length} edge="bottom" onStick={(s) => { stick = s }} />)
    await act(async () => {})
    expect(box.scrollTop).toBe(ids.length * ROW - VIEW)
    // Scrolled up, then the pill.
    await act(async () => scrollBy(box, 40))
    ids = [...ids, 24, 25]
    view.rerender(<List ids={ids} total={ids.length} edge="bottom" onStick={(s) => { stick = s }} />)
    await act(async () => {})
    expect(stick.newCount).toBe(2)
    await act(async () => stick.jump())
    expect(box.scrollTop).toBe(ids.length * ROW - VIEW)
    expect(stick.newCount).toBe(0)
  })
})

describe('useStickToBottom — a newest-first feed', () => {
  it('keeps the reader’s row when 200 rows arrive above it', async () => {
    let stick!: ReturnType<typeof useStickToBottom>
    let ids = range(1000, 50).reverse()
    let total = 0
    const view = render(<List ids={ids} total={total} edge="top" onStick={(s) => { stick = s }} />)
    const box = view.getByTestId('box')
    expect(box.scrollTop).toBe(0)
    await act(async () => scrollBy(box, 300))
    const before = firstVisible(box)
    for (let i = 0; i < 200; i++) {
      ids = [2000 + i, ...ids]
      total += 1
      view.rerender(<List ids={ids} total={total} edge="top" onStick={(s) => { stick = s }} />)
      await act(async () => {})
    }
    const after = firstVisible(box)
    expect(after.id).toBe(before.id)
    expect(Math.abs(after.top - before.top)).toBeLessThanOrEqual(1)
    expect(stick.newCount).toBe(200)
  }, 30_000)

  it('at the top, shows the newest row as it arrives', async () => {
    let ids = range(0, 30)
    const view = render(<List ids={ids} total={0} edge="top" onStick={() => {}} />)
    const box = view.getByTestId('box')
    ids = [99, ...ids]
    view.rerender(<List ids={ids} total={1} edge="top" onStick={() => {}} />)
    await act(async () => {})
    expect(box.scrollTop).toBe(0)
    expect(firstVisible(box).id).toBe('99')
  })
})

/** jsdom has no ResizeObserver: one that reports a resize of the elements it watches, on demand. */
class FakeResizeObserver {
  static all = new Set<FakeResizeObserver>()
  targets = new Set<Element>()
  constructor(private cb: ResizeObserverCallback) { FakeResizeObserver.all.add(this) }
  observe(el: Element) { this.targets.add(el) }
  unobserve(el: Element) { this.targets.delete(el) }
  disconnect() { this.targets.clear(); FakeResizeObserver.all.delete(this) }
  static resized(el: Element) {
    for (const o of FakeResizeObserver.all) if (o.targets.has(el)) o.cb([], o as unknown as ResizeObserver)
  }
}

describe('useStickToBottom — the content changing under a view that follows', () => {
  const real = globalThis.ResizeObserver
  beforeEach(() => { globalThis.ResizeObserver = FakeResizeObserver as unknown as typeof ResizeObserver })
  afterEach(() => { globalThis.ResizeObserver = real; FakeResizeObserver.all.clear() })

  // The phone's chat in the iOS app, 2026-11-29: the keyboard rises and the
  // chat's height eases down with it. Each step the box is followed, then the
  // browser's scroll event for that step arrives after the next one has made
  // the box shorter still: off the bottom, though nobody scrolled. It let go,
  // and the long reply after it was never shown.
  it('a scroll event from a box that got shorter does not let go', async () => {
    let stick!: ReturnType<typeof useStickToBottom>
    let ids = range(0, 50)
    const view = render(<List ids={ids} total={ids.length} edge="bottom" onStick={(s) => { stick = s }} />)
    const el = view.getByTestId('box')
    expect(el.scrollTop).toBe(50 * ROW - VIEW)
    box.view = VIEW - 40
    await act(async () => { el.dispatchEvent(new Event('scroll')) })
    expect(stick.following()).toBe(true)
    expect(el.scrollTop).toBe(50 * ROW - box.view)
    ids = [...ids, 50, 51]
    view.rerender(<List ids={ids} total={ids.length} edge="bottom" onStick={(s) => { stick = s }} />)
    await act(async () => {})
    expect(el.scrollTop).toBe(52 * ROW - box.view)
    expect(stick.newCount).toBe(0)
  })

  // The keyboard going down, 2026-12-12: the box eases taller, so the browser
  // pulls scrollTop up to keep it in range, and the last reply grows by layout
  // before that scroll event arrives. Off the bottom with scrollTop up, yet the
  // visible area's bottom never moved: it is not the reader, and it follows.
  it('a scroll event from a box that got taller, with a row grown since, does not let go', async () => {
    let stick!: ReturnType<typeof useStickToBottom>
    const view = render(<List ids={range(0, 50)} total={50} edge="bottom" onStick={(s) => { stick = s }} />)
    const el = view.getByTestId('box')
    expect(el.scrollTop).toBe(50 * ROW - VIEW)
    box.view = VIEW + 40
    el.scrollTop = 50 * ROW - VIEW // the browser clamps it to the taller box
    expect(el.scrollTop).toBe(50 * ROW - VIEW - 40)
    box.grown = 200
    await act(async () => { el.dispatchEvent(new Event('scroll')) })
    expect(stick.following()).toBe(true)
    expect(el.scrollTop).toBe(50 * ROW + 200 - box.view)
  })

  it('the reader scrolling up still lets go, and the pill counts', async () => {
    let stick!: ReturnType<typeof useStickToBottom>
    let ids = range(0, 50)
    const view = render(<List ids={ids} total={ids.length} edge="bottom" onStick={(s) => { stick = s }} />)
    const el = view.getByTestId('box')
    await act(async () => scrollBy(el, 50 * ROW - VIEW - 30))
    expect(stick.following()).toBe(false)
    ids = [...ids, 50]
    view.rerender(<List ids={ids} total={ids.length} edge="bottom" onStick={(s) => { stick = s }} />)
    await act(async () => {})
    expect(el.scrollTop).toBe(50 * ROW - VIEW - 30)
    expect(stick.newCount).toBe(1)
  })

  // A reply that grows by layout alone — a picture loading, a font
  // arriving — changes no node, so only its own size says so.
  it('follows a row that grows by layout alone', async () => {
    const view = render(<List ids={range(0, 50)} total={50} edge="bottom" onStick={() => {}} />)
    const el = view.getByTestId('box')
    const last = el.lastElementChild!
    box.grown = 200
    await act(async () => FakeResizeObserver.resized(last))
    expect(el.scrollTop).toBe(50 * ROW + 200 - VIEW)
  })

  it('watches rows that arrive later, and stops watching rows that go', async () => {
    let ids = range(0, 50)
    const view = render(<List ids={ids} total={ids.length} edge="bottom" onStick={() => {}} />)
    const el = view.getByTestId('box')
    const first = el.firstElementChild!
    ids = [...ids.slice(1), 50]
    view.rerender(<List ids={ids} total={ids.length} edge="bottom" onStick={() => {}} />)
    await act(async () => {})
    const watched = [...FakeResizeObserver.all].flatMap((o) => [...o.targets])
    expect(watched).toContain(el.lastElementChild)
    expect(watched).not.toContain(first)
  })
})
