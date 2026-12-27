/**
 * The pulse model. What matters here is that a bar means exactly what the
 * legend says it means, and that the repeat count cannot be inflated by calls
 * that carry no intent — the mockup's first version reported every session as
 * looping and was worthless because of it.
 */
import { describe, expect, it } from 'vitest'
import { buildPulse, costTier, medianCost, signature, slimPulseEvent, trackState, PULSE_MINUTES, REPEAT_FLOOR } from './pulse'
import type { Event } from './api'

const NOW = Date.parse('2026-08-21T12:00:00Z')

function ev(over: Partial<Event> & { kind: string }, minutesAgo = 0): Event {
  return {
    id: Math.random(),
    ts: new Date(NOW - minutesAgo * 60_000).toISOString(),
    session_id: 's',
    source: 'hook',
    payload: {},
    ...over,
  } as Event
}

describe('buildPulse', () => {
  it('puts an event in the minute it happened', () => {
    const p = buildPulse([ev({ kind: 'turn.assistant' }, 5)], NOW, 60)
    const filled = p.bars.map((b, i) => (b.n > 0 ? i : -1)).filter((i) => i >= 0)
    expect(filled).toHaveLength(1)
    // 5 minutes ago in a 60-minute window ending now: bucket 55 of 0..59.
    expect(filled[0]).toBe(55)
  })

  it('separates model turns from tool calls, because they are drawn differently', () => {
    const p = buildPulse(
      [ev({ kind: 'turn.assistant' }, 1), ev({ kind: 'tool.pre' }, 1), ev({ kind: 'tool.post' }, 1)],
      NOW,
      60,
    )
    const bar = p.bars.find((b) => b.n > 0)!
    expect(bar.n).toBe(3)
    expect(bar.turns).toBe(1)
    expect(bar.tools).toBe(2)
  })

  it('ignores events older than the window rather than piling them into the first bar', () => {
    // Clamping instead of dropping would draw a spike that never happened.
    const p = buildPulse([ev({ kind: 'turn.assistant' }, 500)], NOW, 60)
    expect(p.bars.every((b) => b.n === 0)).toBe(true)
  })

  it('survives an event with an unparseable timestamp', () => {
    const bad = { ...ev({ kind: 'turn.assistant' }), ts: 'not a date' } as Event
    expect(() => buildPulse([bad], NOW, 60)).not.toThrow()
  })

  it('is not confused by events arriving out of order', () => {
    // A live frame routinely lands before the backfill that precedes it.
    const events = [ev({ kind: 'turn.assistant' }, 1), ev({ kind: 'turn.assistant' }, 30)]
    const forwards = buildPulse(events, NOW, 60)
    const backwards = buildPulse([...events].reverse(), NOW, 60)
    expect(backwards.bars).toEqual(forwards.bars)
  })

  it('returns a full window of bars even with no events at all', () => {
    const p = buildPulse([], NOW)
    expect(p.bars).toHaveLength(PULSE_MINUTES)
    expect(p.repeats).toBe(0)
  })
})

describe('repeat counting', () => {
  function toolCall(command: string, minutesAgo: number): Event {
    return ev({ kind: 'tool.pre', tool: 'Bash', payload: { tool_input: { command } } as never }, minutesAgo)
  }

  it('counts the same call with the same arguments', () => {
    const events = Array.from({ length: 12 }, (_, i) => toolCall('go test ./...', 5 - i * 0.2))
    const p = buildPulse(events, NOW, 60)
    expect(p.repeats).toBe(12)
    expect(p.repeatSample).toContain('go test')
  })

  it('does not count different calls as repeats', () => {
    const events = Array.from({ length: 12 }, (_, i) => toolCall(`echo run-${i}`, 5 - i * 0.2))
    expect(buildPulse(events, NOW, 60).repeats).toBe(1)
  })

  it('ignores placeholder commands entirely', () => {
    // An agent calls `Bash true` as a no-op hundreds of times — 665 of 31,490
    // Bash calls on the author's machine. Counting those reported every
    // session as looping, which is how the first mockup was useless.
    const events = Array.from({ length: 40 }, (_, i) => toolCall('true', 5 - i * 0.1))
    expect(buildPulse(events, NOW, 60).repeats).toBe(0)
  })

  it('forgets repeats that fall outside the six-minute window', () => {
    // Ten identical calls spread over an hour is not the same as ten in a row.
    const spread = Array.from({ length: 10 }, (_, i) => toolCall('go build ./...', 55 - i * 6))
    expect(buildPulse(spread, NOW, 60).repeats).toBeLessThan(REPEAT_FLOOR)
  })

  it('forgets repeats from before the hour on show', () => {
    const old = Array.from({ length: 12 }, () => toolCall('go build ./...', 3 * 24 * 60))
    expect(buildPulse(old, NOW, 60).repeats).toBe(0)
  })

  it('does not count model turns as repeats', () => {
    const turns = Array.from({ length: 20 }, (_, i) => ev({ kind: 'turn.assistant' }, 5 - i * 0.2))
    expect(buildPulse(turns, NOW, 60).repeats).toBe(0)
  })
})

describe('signature', () => {
  it('ignores fields that carry no intent', () => {
    const a = signature(ev({ kind: 'tool.pre', tool: 'Bash', payload: { tool_input: { command: 'ls', description: 'one' } } as never }))
    const b = signature(ev({ kind: 'tool.pre', tool: 'Bash', payload: { tool_input: { command: 'ls', description: 'another' } } as never }))
    expect(a!.sig).toBe(b!.sig)
  })

  it('returns null for anything that is not a tool call', () => {
    expect(signature(ev({ kind: 'turn.assistant' }))).toBeNull()
    expect(signature(ev({ kind: 'tool.pre' }))).toBeNull() // no tool name
  })

  it('labels a Codex exec with the command it ran', () => {
    const s = signature(ev({ kind: 'tool.pre', tool: 'exec', payload: { tool_input: { command: "const r = await tools.exec_command({cmd:\"git status --short\",\"workdir\":\"/p\",\"max_output_tokens\":500});text(r.output)\n" } } as never }))
    expect(s!.label).toBe('exec git status --short')
  })

  it('does not throw on a hostile payload', () => {
    for (const payload of [null, 'text', 42, [], { tool_input: 'not an object' }, { tool_input: { a: [1, { b: 2 }] } }]) {
      expect(() => signature(ev({ kind: 'tool.pre', tool: 'Bash', payload: payload as never }))).not.toThrow()
    }
  })
})

describe('trackState', () => {
  it('reports a repeat count as a count, never as a verdict', () => {
    // Polling a file with repeated Reads is legitimate and looks identical to
    // being stuck; only the person working knows which it was.
    const s = trackState({ bars: [{ n: 1, turns: 0, tools: 1, cost: 0 }], repeats: 48, repeatSample: 'Read /tmp/x' })
    expect(s.kind).toBe('repeat')
    expect(s.label).toBe('×48 same call')
    expect(s.label.toLowerCase()).not.toContain('stuck')
    expect(s.label.toLowerCase()).not.toContain('loop')
  })

  it('says quiet when nothing happened', () => {
    expect(trackState({ bars: [{ n: 0, turns: 0, tools: 0, cost: 0 }], repeats: 0, repeatSample: '' }).kind).toBe('quiet')
  })

  it('says working for ordinary activity', () => {
    expect(trackState({ bars: [{ n: 5, turns: 2, tools: 3, cost: 0 }], repeats: 3, repeatSample: '' }).kind).toBe('working')
  })
})

describe('cost colouring', () => {
  it('accumulates what a minute cost', () => {
    const priced = (usd: number, minutesAgo: number) =>
      ({ ...ev({ kind: 'turn.assistant' }, minutesAgo), cost_usd: usd }) as Event
    const p = buildPulse([priced(0.5, 3), priced(0.25, 3)], NOW, 60)
    const bar = p.bars.find((b) => b.n > 0)!
    expect(bar.cost).toBeCloseTo(0.75)
  })

  it('separates an expensive minute from a cheap one', () => {
    // Colour used to encode turns-vs-tools, which sits near 1:2 almost every
    // minute — adjacent identical-looking minutes came out different colours
    // and the legend explained a distinction nobody could see. Cost varies
    // eight-fold across an hour on a real session, so it is what colour says.
    const median = 1.0
    expect(costTier(2.5, median)).toBe('high')
    expect(costTier(1.1, median)).toBe('mid')
    expect(costTier(0.2, median)).toBe('low')
  })

  it('does not claim a tier when nothing was priced', () => {
    expect(costTier(0, 0)).toBe('mid')
    expect(medianCost([{ n: 3, turns: 1, tools: 2, cost: 0 }])).toBe(0)
  })

  it('takes the median of minutes that cost something, ignoring silent ones', () => {
    const bars = [
      { n: 0, turns: 0, tools: 0, cost: 0 },
      { n: 5, turns: 1, tools: 4, cost: 1 },
      { n: 5, turns: 1, tools: 4, cost: 3 },
      { n: 5, turns: 1, tools: 4, cost: 2 },
    ]
    expect(medianCost(bars)).toBe(2)
  })
})

describe('track state follows the daemon, not the bars', () => {
  const busy = buildPulse(
    Array.from({ length: 10 }, (_, i) => ev({ kind: 'turn.assistant' }, 5 - i * 0.3)),
    NOW,
    60,
  )

  it('says "waiting on you" when Claude has finished and is waiting', () => {
    // The case that made this necessary: the bars showed a busy hour and the
    // track said "working" while Claude sat waiting for the user to type.
    // The bars describe the past hour; health describes this moment.
    expect(trackState(busy, 'waiting-on-you')).toEqual({ kind: 'waiting', label: 'waiting on you' })
    expect(trackState(busy, 'done')).toEqual({ kind: 'quiet', label: 'done' })
  })

  it('reports an error rather than calling it work', () => {
    expect(trackState(busy, 'error').kind).toBe('error')
  })

  it('calls an ended session ended, however busy its hour was', () => {
    expect(trackState(busy, 'ended').kind).toBe('quiet')
  })

  it('still surfaces a high repeat count above the daemon health', () => {
    // The one thing the bars know that health does not.
    const repeated = { bars: busy.bars, repeats: 40, repeatSample: 'Read /tmp/x' }
    expect(trackState(repeated, 'working').label).toBe('×40 same call')
  })

  it('falls back to the bars when health is unknown', () => {
    expect(trackState(busy, undefined).kind).toBe('working')
    expect(trackState({ bars: [{ n: 0, turns: 0, tools: 0, cost: 0 }], repeats: 0, repeatSample: '' }, undefined).kind).toBe('quiet')
  })
})

describe('slimPulseEvent', () => {
  const body = 'line\n'.repeat(20_000)
  const events = [
    ev({ kind: 'turn.assistant', cost_usd: 0.4, payload: { message: { content: body } } }, 3),
    ev({ kind: 'tool.pre', tool: 'Write', payload: { tool_input: { file_path: '/w/a.go', content: body } } }, 3),
    ev({ kind: 'tool.post', tool: 'Write', payload: { tool_response: { originalFile: body, content: body } } }, 3),
    ...Array.from({ length: 9 }, (_, i) => ev({ kind: 'tool.pre', tool: 'Bash', payload: { tool_input: { command: 'go test ./...', description: `run ${i}` }, cwd: '/w' } }, 2)),
    ev({ kind: 'tool.post', tool: 'Bash', payload: { tool_response: { stdout: body } } }, 1),
  ]

  it('draws the same bars and repeat count as the events it came from', () => {
    expect(buildPulse(events.map(slimPulseEvent), NOW)).toEqual(buildPulse(events, NOW))
    expect(buildPulse(events.map(slimPulseEvent), NOW).repeats).toBe(9)
  })

  it('keeps none of a result and only the compared prefix of a body', () => {
    const slim = events.map(slimPulseEvent)
    expect(JSON.stringify(slim).length).toBeLessThan(5_000)
    expect(signature(slim[1]!)).toEqual(signature(events[1]!))
  })
})
