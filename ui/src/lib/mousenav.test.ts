import { afterEach, describe, expect, it } from 'vitest'
import { blockSideButtons, isSideButton } from './mousenav'

describe('side mouse buttons', () => {
  let undo: () => void = () => {}
  afterEach(() => undo())

  it('tells Back and Forward from the other buttons', () => {
    expect(isSideButton({ button: 3 })).toBe(true)
    expect(isSideButton({ button: 4 })).toBe(true)
    for (const button of [0, 1, 2]) expect(isSideButton({ button })).toBe(false)
  })

  it('swallows Back and Forward and leaves every other click alone', () => {
    undo = blockSideButtons(window)
    for (const type of ['mousedown', 'mouseup', 'auxclick']) {
      const back = new MouseEvent(type, { button: 3, bubbles: true, cancelable: true })
      document.body.dispatchEvent(back)
      expect(back.defaultPrevented).toBe(true)
      const left = new MouseEvent(type, { button: 0, bubbles: true, cancelable: true })
      document.body.dispatchEvent(left)
      expect(left.defaultPrevented).toBe(false)
    }
  })

  it('stops swallowing once undone', () => {
    blockSideButtons(window)()
    const fwd = new MouseEvent('mouseup', { button: 4, bubbles: true, cancelable: true })
    document.body.dispatchEvent(fwd)
    expect(fwd.defaultPrevented).toBe(false)
  })
})
