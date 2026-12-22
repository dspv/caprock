import { describe, expect, it } from 'vitest'
import { directiveOf, replyParts, visualFileName } from './orcaVisual'

describe('directiveOf', () => {
  it('reads Orca\'s visual line as Orca does', () => {
    expect(directiveOf('::orca-visual{file="snegir-3-stilya-22dec.html" title="Bullfinch: three styles"}'))
      .toEqual({ kind: 'visual', file: 'snegir-3-stilya-22dec.html', title: 'Bullfinch: three styles' })
    expect(directiveOf('   ::orca-visual{file="a.html"}  \r')).toEqual({ kind: 'visual', file: 'a.html', title: '' })
    // An unknown key is a newer agent's: ignored.
    expect(directiveOf('::orca-visual{file="a.html" size="wide"}')).toEqual({ kind: 'visual', file: 'a.html', title: '' })
    expect(directiveOf('::orca-webhook{hook="wh_1"}')).toEqual({ kind: 'webhook' })
  })

  it('refuses what Orca refuses', () => {
    for (const line of [
      'see ::orca-visual{file="a.html"}', // not the whole line
      '    ::orca-visual{file="a.html"}', // four spaces: code
      '::Orca-visual{file="a.html"}',
      '::orca-visual{title="no file"}',
      '::orca-visual{file="../a.html"}',
      '::orca-visual{file="dir/a.html"}',
      '::orca-visual{file="a.htm"}',
      '::orca-visual{file="a.html" file="b.html"}',
      '::orca-visual{file=a.html}',
      '::orca-visual{file="a.html"title="x"}',
      '::orca-visual{file="con.html"}',
    ]) expect(directiveOf(line), line).toBeNull()
  })

  it('names a file as Orca allows', () => {
    expect(visualFileName('σχέδιο-1.html')).toBe(true)
    expect(visualFileName('a b.html')).toBe(false)
    expect(visualFileName('.x.html')).toBe(false)
  })
})

describe('replyParts', () => {
  it('puts each visual where its line was, the words around it kept', () => {
    const text = 'Three frames.\n\n::orca-visual{file="s.html" title="Styles"}\n\nI would take plasticine.'
    expect(replyParts(text)).toEqual([
      { kind: 'text', text: 'Three frames.\n' },
      { kind: 'visual', file: 's.html', title: 'Styles' },
      { kind: 'text', text: '\nI would take plasticine.' },
    ])
  })

  it('leaves a reply without one as it is, and a line in a code block as text', () => {
    expect(replyParts('plain')).toEqual([{ kind: 'text', text: 'plain' }])
    const code = '```\n::orca-visual{file="s.html"}\n```'
    expect(replyParts(code)).toEqual([{ kind: 'text', text: code }])
  })

  it('drops a webhook card and shows at most eight visuals', () => {
    expect(replyParts('a\n::orca-webhook{hook="wh_1"}\nb')).toEqual([{ kind: 'text', text: 'a' }, { kind: 'text', text: 'b' }])
    const many = Array.from({ length: 9 }, (_, i) => `::orca-visual{file="v${i}.html"}`).join('\n')
    const parts = replyParts(many)
    expect(parts.filter((p) => p.kind === 'visual')).toHaveLength(8)
    expect(parts.at(-1)).toEqual({ kind: 'text', text: '::orca-visual{file="v8.html"}' })
  })
})
