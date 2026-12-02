import { describe, expect, it } from 'vitest'
import { diffSummary, draftUsage, lineDiff } from './instructionsDraft'

describe('a draft against the instructions now', () => {
  it('keeps the lines both have and marks the rest removed or added, in order', () => {
    const d = lineDiff('- A.\n- B.\n\n- C.', '- A.\n- B, now.\n- C.\n- D.')
    expect(d).toEqual([
      { kind: 'same', text: '- A.' },
      { kind: 'del', text: '- B.' },
      { kind: 'add', text: '- B, now.' },
      { kind: 'same', text: '- C.' },
      { kind: 'add', text: '- D.' },
    ])
    expect(diffSummary(d)).toBe('2 added · 1 removed')
  })

  it('from none, every line is added; the same text is no change', () => {
    expect(diffSummary(lineDiff('', '- A.\n- B.'))).toBe('2 added')
    expect(diffSummary(lineDiff('- A.\n', '  - A.'))).toBe('No changes')
  })

  it('names the reader and only what it reported', () => {
    expect(draftUsage({ text: '', reasons: [], drafted: true, base: '', reader: 'codex', usage: true, tokens_in: 12_000, tokens_out: 400 })).toBe('Codex · 12.4k tokens')
    expect(draftUsage({ text: '', reasons: [], drafted: true, base: '', reader: 'gemini' })).toBe('Gemini CLI')
  })
})
