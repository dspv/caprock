import { renderHook } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { EDGE_PX, GAP_PX, placeAbove, useAbove } from './placeAbove'

const item = (left: number, width = 90) => ({ left, top: 774, width, height: 18 })

describe('placeAbove', () => {
  it('puts the card on the item left edge, just above it', () => {
    const p = placeAbove(item(600), 360, 1280, 800)
    expect(p.left).toBe(600)
    expect(p.width).toBe(360)
    expect(p.bottom).toBe(800 - 774 + GAP_PX)
    expect(p.maxHeight).toBe(774 - GAP_PX - EDGE_PX)
  })

  it('moves a card from a right-most item left until it fits, 8px in', () => {
    const p = placeAbove(item(1230, 40), 320, 1280, 800)
    expect(p.left).toBe(1280 - EDGE_PX - 320)
    expect(p.left + p.width).toBe(1280 - EDGE_PX)
  })

  it('never starts left of the window margin', () => {
    expect(placeAbove(item(2), 300, 1280, 800).left).toBe(EDGE_PX)
  })

  it('narrows a card wider than the window', () => {
    const p = placeAbove(item(100), 462, 400, 800)
    expect(p.width).toBe(400 - 2 * EDGE_PX)
    expect(p.left).toBe(EDGE_PX)
  })

  it('places a card for an item with no box over the strip at the right', () => {
    const p = placeAbove({ left: 0, top: 0, width: 0, height: 0 }, 300, 1280, 800)
    expect(p.left).toBe(1280 - EDGE_PX - 300)
    expect(p.maxHeight).toBeGreaterThan(0)
  })
})

describe('useAbove', () => {
  const anchorAt = (left: number) => {
    const el = document.createElement('button')
    el.getBoundingClientRect = () => ({ left, top: 700, right: left + 80, bottom: 718, width: 80, height: 18, x: left, y: 700, toJSON: () => ({}) })
    return { current: el }
  }

  it('fixes the card over its item', () => {
    const anchor = anchorAt(300)
    const { result } = renderHook(() => useAbove(anchor, 320))
    expect(result.current).toMatchObject({ position: 'fixed', left: 300, width: 320, bottom: window.innerHeight - 700 + GAP_PX })
    expect(result.current?.visibility).toBeUndefined()
  })

  it('keeps a closed card fixed and hidden, so it never takes room in the strip', () => {
    const anchor = anchorAt(300)
    const { result, rerender } = renderHook(({ open }) => useAbove(anchor, 320, open), { initialProps: { open: false } })
    expect(result.current).toEqual({ position: 'fixed', visibility: 'hidden' })
    rerender({ open: true })
    expect(result.current).toMatchObject({ position: 'fixed', left: 300 })
    rerender({ open: false })
    expect(result.current).toEqual({ position: 'fixed', visibility: 'hidden' })
  })

  it('gives no style without an anchor', () => {
    const { result } = renderHook(() => useAbove(undefined, 320))
    expect(result.current).toBeUndefined()
  })
})
