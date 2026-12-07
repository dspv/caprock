import { describe, expect, it } from 'vitest'
import { questionsOf, tappableQuestion } from './question'

const opts = (...labels: string[]) => labels.map((label) => ({ label, description: '' }))

describe('tappableQuestion', () => {
  it('one single-select question: its options, the recommended one marked, and Other', () => {
    expect(tappableQuestion({ questions: [{ question: ' Which database? ', options: opts('SQLite', 'Postgres (Recommended)') }] })).toEqual({
      question: 'Which database?',
      options: [{ label: 'SQLite', recommended: false }, { label: 'Postgres', recommended: true }],
      other: true,
    })
  })

  it('a question with previews has no Other row', () => {
    expect(tappableQuestion({ questions: [{ question: 'Layout?', options: [{ label: 'Grid', preview: '+--+' }, { label: 'List' }] }] })?.other).toBe(false)
  })

  it('only the terminal answers several questions, a multi-select, none or nine options', () => {
    expect(tappableQuestion({ questions: [{ question: 'A?', options: opts('x') }, { question: 'B?', options: opts('y') }] })).toBeNull()
    expect(tappableQuestion({ questions: [{ question: 'A?', multiSelect: true, options: opts('x', 'y') }] })).toBeNull()
    expect(tappableQuestion({ questions: [{ question: 'A?', options: [] }] })).toBeNull()
    expect(tappableQuestion({ questions: [{ question: 'A?', options: opts('1', '2', '3', '4', '5', '6', '7', '8', '9') }] })).toBeNull()
    expect(tappableQuestion(undefined)).toBeNull()
  })
})

describe('questionsOf', () => {
  it('reads every question and its labels', () => {
    expect(questionsOf({ questions: [{ question: 'A?', options: opts('x', 'y') }, { question: 'B?', options: ['z'] }, { question: '' }] })).toEqual([
      { question: 'A?', options: ['x', 'y'] },
      { question: 'B?', options: ['z'] },
    ])
  })
})
