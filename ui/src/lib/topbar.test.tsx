import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render } from '@testing-library/react'
import { useRef } from 'react'
import { TOP_BAR_ATTR, useTopBar } from './topbar'

function Bar() {
  const ref = useRef<HTMLDivElement>(null)
  useTopBar(ref)
  return <div ref={ref}>DimaS-MBP</div>
}

afterEach(cleanup)

describe('useTopBar', () => {
  it('marks the page while the bar is drawn, so the headers under it stop paying the inset, and unmarks it when the bar goes', () => {
    const root = document.documentElement
    expect(root.hasAttribute(TOP_BAR_ATTR)).toBe(false)
    const { unmount } = render(<Bar />)
    expect(root.hasAttribute(TOP_BAR_ATTR)).toBe(true)
    // jsdom lays nothing out: the height is 0px here, the bar's own in a browser.
    expect(root.style.getPropertyValue('--top-chrome')).toBe('0px')
    unmount()
    expect(root.hasAttribute(TOP_BAR_ATTR)).toBe(false)
    expect(root.style.getPropertyValue('--top-chrome')).toBe('')
  })
})
