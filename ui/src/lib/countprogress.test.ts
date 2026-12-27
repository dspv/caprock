import { describe, expect, it } from 'vitest'
import { countWords, leftWords } from './countprogress'

const at = (done: number, total: number, elapsed_ms: number, counting = true) => ({ counting, done, total, elapsed_ms })

describe('countWords', () => {
  it('claims no share before the size of the work is known', () => {
    expect(countWords(undefined)).toEqual({ step: 'Reading what your agents ran…' })
    expect(countWords(at(0, 0, 300))).toEqual({ step: 'Opening your history…' })
    expect(countWords(at(0, 0, 0, false)).share).toBeUndefined()
  })

  it('says what is read, and the time left once a twentieth is read', () => {
    expect(countWords(at(400, 40_000, 2000)).left).toBeUndefined()
    expect(countWords(at(10_000, 40_000, 500)).left).toBeUndefined()
    expect(countWords(at(10_000, 40_000, 2000))).toEqual({
      share: 0.25, step: '10,000 of 40,000 agent calls read', left: 'about 6 s left',
    })
  })

  it('has a last step when everything is read', () => {
    expect(countWords(at(40_000, 40_000, 9000))).toEqual({ share: 1, step: 'Adding it up…' })
  })
})

describe('leftWords', () => {
  it('never says zero, and turns to minutes', () => {
    expect(leftWords(10)).toBe('about 1 s left')
    expect(leftWords(89_000)).toBe('about 89 s left')
    expect(leftWords(150_000)).toBe('about 3 min left')
  })
})
