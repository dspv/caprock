import { describe, expect, it } from 'vitest'
import type { Event, TypedMessage } from './api'
import { drawnOutgoing, landed, nextChange, OUTGOING_KEEP_MS, outLabel, outState, promptsOf, QUEUED_AFTER_MS, reconcile, RECORD_WAIT_MS, sameText, wordsOnly, TYPED_GRACE_MS, UNRECORDED_LABEL, UNTAKEN_AFTER_MS, UNTAKEN_LABEL, type Outgoing, type Prompt } from './outgoing'

const T0 = Date.parse('2026-12-01T10:00:00Z')

function sent(over: Partial<Outgoing> = {}): Outgoing {
  return { key: 1, text: 'run the tests', phase: 'sent', at: T0, after: 10, ...over }
}

function prompt(id: number, text: string, at = T0 + 1000): Prompt {
  return { id, ts: at, text }
}

function typed(id: number, text: string, at = T0): TypedMessage {
  return { id, text, at: new Date(at).toISOString() }
}

describe('outgoing: the state of a sent message', () => {
  it('says Sending…, then Sent ✓ at an idle prompt, Queued while a turn runs', () => {
    expect(outLabel(outState({ ...sent(), phase: 'sending' }, true, T0))).toBe('Sending…')
    expect(outState(sent(), false, T0 + 100)).toBe('sent')
    expect(outLabel('sent')).toBe('Sent ✓')
    expect(outState(sent(), true, T0 + 100)).toBe('queued')
    expect(outLabel('queued')).toBe('Queued — goes in after the current turn')
    // Not recorded for a while with no turn seen: the agent took it into its own queue.
    expect(outState(sent(), false, T0 + QUEUED_AFTER_MS + 1)).toBe('queued')
    expect(outState({ ...sent(), phase: 'failed' }, false, T0)).toBe('failed')
    expect(outLabel('failed')).toBe('Not sent')
  })

  it('in a session that took no prompt yet, with no turn running, says it was not taken in, never Queued', () => {
    expect(outState(sent(), false, T0 + QUEUED_AFTER_MS + 1, true)).toBe('sent')
    expect(outState(sent(), false, T0 + UNTAKEN_AFTER_MS + 1, true)).toBe('untaken')
    expect(outLabel('untaken')).toBe(UNTAKEN_LABEL)
    // A turn the chat sees running is still what it waits for.
    expect(outState(sent(), true, T0 + UNTAKEN_AFTER_MS + 1, true)).toBe('queued')
    // The timer wakes for the change.
    expect(nextChange([sent({ typedId: 7 })], true, T0 + QUEUED_AFTER_MS + 2, false, true)).toBe(UNTAKEN_AFTER_MS - QUEUED_AFTER_MS - 1)
  })

  it('reads the prompts of the main thread only', () => {
    const ev = (id: number, kind: string, payload: unknown, agent_id?: string) => ({ id, kind, ts: new Date(T0 + id).toISOString(), session_id: 's', payload, ...(agent_id ? { agent_id } : {}) }) as unknown as Event
    expect(promptsOf([ev(1, 'turn.user', { prompt: 'a  b\nc' }), ev(2, 'turn.user', { prompt: 'sub' }, 'ag'), ev(3, 'turn.assistant', {})]))
      .toEqual([{ id: 1, ts: T0 + 1, text: 'a b c', words: 'a b c' }])
  })
})

describe('outgoing: never shown twice', () => {
  it('goes when a later prompt carries its words, spacing aside, joined with others', () => {
    expect(landed(sent({ text: 'run  the\ntests' }), [prompt(11, 'first message run the tests')])).toBe(true)
    // An older prompt with the same words is not its record.
    expect(landed(sent(), [prompt(9, 'run the tests')])).toBe(false)
    expect(reconcile([sent()], [], [prompt(11, 'run the tests')], T0 + 2000)).toEqual([])
  })

  it('a message the daemon typed is read back after a reload, and goes once recorded', () => {
    const list = reconcile([], [typed(7, 'deploy it')], [], T0 + 500)
    expect(list).toHaveLength(1)
    expect(list[0]).toMatchObject({ text: 'deploy it', phase: 'sent', typedId: 7 })
    // Its record, by time: one from before it was typed is not it.
    expect(reconcile(list, [typed(7, 'deploy it')], [prompt(3, 'deploy it', T0 - 60_000)], T0 + 600)).toHaveLength(1)
    expect(reconcile(list, [typed(7, 'deploy it')], [prompt(3, 'deploy it', T0 + 400)], T0 + 600)).toEqual([])
  })

  it('a bubble sent here and the daemon\'s copy of it are one bubble', () => {
    const mine = sent({ typedId: 7 })
    const list = reconcile([mine], [typed(7, 'run the tests')], [], T0 + 100)
    expect(list).toEqual([mine])
    // Recorded here before the daemon's list let it go: not read back again.
    const settled = new Set<number>()
    const after = reconcile(list, [typed(7, 'run the tests')], [prompt(11, 'run the tests')], T0 + 200, settled)
    expect(after).toEqual([])
    expect(settled.has(7)).toBe(true)
    // The daemon's list still carries it (its frame lags): not drawn again,
    // even with a prompt whose time does not fit.
    expect(reconcile(after, [typed(7, 'run the tests')], [prompt(11, 'run the tests', T0 - 99_000)], T0 + 300, settled)).toEqual([])
  })

  it('a send still on its way is not doubled by the daemon\'s list overtaking its answer', () => {
    const list = reconcile([sent({ phase: 'sending' })], [typed(7, 'run the tests')], [], T0 + 50)
    expect(list).toHaveLength(1)
    // The answer names it: the copy read back meanwhile gives way.
    const both = [sent({ typedId: 7 }), { ...sent({ typedId: 7 }), key: -7 }]
    expect(reconcile(both, [typed(7, 'run the tests')], [], T0 + 60).map((o) => o.key)).toEqual([1])
  })

  it('stays a few seconds after the daemon lets it go, for its prompt event to arrive', () => {
    const list = reconcile([sent({ typedId: 7 })], [], [], T0 + 1000)
    expect(list[0]?.gone).toBe(T0 + 1000)
    expect(outState(list[0]!, true, T0 + 1000)).toBe('sent')
    expect(reconcile(list, [], [], T0 + 1000 + TYPED_GRACE_MS)).toHaveLength(1)
    expect(reconcile(list, [], [], T0 + 1001 + TYPED_GRACE_MS)).toEqual([])
    // Listed again (a frame out of order): waiting again.
    expect(reconcile(list, [typed(7, 'run the tests')], [], T0 + 2000)[0]?.gone).toBeUndefined()
  })
})

describe('outgoing: a message taken in mid-turn (2026-12-01 follow-up)', () => {
  it('waits for its record to show once the daemon settled it, instead of going after a few seconds', () => {
    // The daemon's lists no longer carry it and it is not unrecorded: a
    // record carries it (a queued_command attachment), on its way here.
    const lists = { typed: [], unrecorded: [] }
    const list = reconcile([sent({ typedId: 7 })], lists, [], T0 + 1000)
    expect(list[0]?.gone).toBe(T0 + 1000)
    expect(outState(list[0]!, true, T0 + 1000)).toBe('sent')
    expect(reconcile(list, lists, [], T0 + 1000 + TYPED_GRACE_MS + 1)).toHaveLength(1)
    expect(nextChange(list, true, T0 + 7000, true)).toBe(1000 + RECORD_WAIT_MS + 1 - 7000)
    expect(reconcile(list, lists, [], T0 + 1001 + RECORD_WAIT_MS)).toEqual([])
    // The record lands (mid-turn, the attachment's turn.user): it gives way.
    expect(reconcile(list, lists, [prompt(11, 'run the tests', T0 + 900)], T0 + 2000)).toEqual([])
  })

  it('ends as Sent — not shown in the transcript when its turn ended with no record', () => {
    const list = reconcile([sent({ typedId: 7 })], { typed: [], unrecorded: [typed(7, 'run the tests')] }, [], T0 + 20_000)
    expect(list).toHaveLength(1)
    expect(list[0]?.unrecorded).toBe(true)
    expect(outState(list[0]!, true, T0 + 20_000)).toBe('unrecorded')
    expect(outLabel('unrecorded')).toBe(UNRECORDED_LABEL)
    expect(UNRECORDED_LABEL).toBe('Sent — not shown in the transcript')
    // It is an end state: the clock never takes it away.
    expect(nextChange(list, true, T0 + 20_000, true)).toBeNull()
    expect(reconcile(list, { typed: [], unrecorded: [typed(7, 'run the tests')] }, [], T0 + 3_600_000)).toBe(list)
    // A late record still takes its place; the daemon dropping it (a newer
    // prompt) lets it go after the wait for a record.
    expect(reconcile(list, { typed: [], unrecorded: [typed(7, 'run the tests')] }, [prompt(11, 'run the tests')], T0 + 21_000)).toEqual([])
  })

  it('reads an unrecorded message back after a reload, unless it was dismissed', () => {
    const lists = { typed: [], unrecorded: [typed(9, 'deploy it')] }
    const list = reconcile([], lists, [], T0 + 30_000)
    expect(list).toHaveLength(1)
    expect(list[0]).toMatchObject({ typedId: 9, unrecorded: true, text: 'deploy it' })
    expect(reconcile([], lists, [], T0 + 30_000, new Set([9]))).toEqual([])
  })
})

describe('outgoing: what is drawn', () => {
  it('leaves out a sent bubble in the very render its record arrives, before reconcile runs', () => {
    const mine = sent()
    const readBack = { ...sent({ key: -7, typedId: 7, after: 0 }), since: T0 - 2000 }
    const failed = sent({ key: 3, phase: 'failed' })
    const list = [mine, readBack, failed]
    expect(drawnOutgoing(list, [])).toBe(list)
    expect(drawnOutgoing(list, [prompt(11, 'run the tests')])).toEqual([failed])
    // An older prompt with the same words is not its record: still drawn.
    expect(drawnOutgoing([mine], [prompt(9, 'run the tests')])).toEqual([mine])
  })
})

describe('outgoing: mixed versions', () => {
  it('a daemon with no typed list keeps a sent bubble two minutes, as before', () => {
    const list = [sent()]
    expect(reconcile(list, null, [], T0 + OUTGOING_KEEP_MS)).toBe(list)
    expect(reconcile(list, null, [], T0 + OUTGOING_KEEP_MS + 1)).toEqual([])
    expect(nextChange(list, false, T0 + QUEUED_AFTER_MS + 5)).toBe(OUTGOING_KEEP_MS - QUEUED_AFTER_MS - 4)
  })

  it('a newer daemon that typed a slash command keeps it only briefly', () => {
    const list = [sent({ text: '/compact' })]
    expect(reconcile(list, [], [], T0 + TYPED_GRACE_MS)).toBe(list)
    expect(reconcile(list, [], [], T0 + TYPED_GRACE_MS + 1)).toEqual([])
  })

  it('leaves sending and failed bubbles to the view', () => {
    const list = [sent({ phase: 'sending' }), sent({ key: 2, phase: 'failed' })]
    expect(reconcile(list, [], [prompt(11, 'run the tests')], T0 + OUTGOING_KEEP_MS * 2)).toBe(list)
    expect(nextChange(list, true, T0)).toBeNull()
  })
})

describe('a record that adds around the words still carries them', () => {
  const typed = '[24.12.2026 12:34] R e d F o x 💄: Θέλω και μπλουζάκια \nΚαι τσάντες — και κάρτες\n> τι θέλεις να δείξεις στους πίνακες;'
  const o = { text: typed, after: 10 }
  const prompt = (text: string, id = 11) => ({ id, ts: 0, text: sameText(text), words: wordsOnly(text) })

  it('photos ahead as [Image #N] and the words in a paste’s tags (a stand’s chat, 2026-12-24)', () => {
    const rec = `[Image #1] [Image #2] [Image #3] [Image #4] \n\n<pasted_content id="99f3">\n${typed}\n</pasted_content id="99f3">\n`
    expect(landed(o, [prompt(rec)])).toBe(true)
  })

  it('an emoji or a dash changed, or the paste split in two', () => {
    expect(landed(o, [prompt('[24.12.2026 12:34] R e d F o x ??: Θέλω και μπλουζάκια Και τσάντες - και κάρτες > τι θέλεις να δείξεις στους πίνακες;')])).toBe(true)
    expect(landed(o, [prompt('<pasted_content id="a">[24.12.2026 12:34] R e d F o x 💄: Θέλω και μπλουζάκια</pasted_content id="a"><pasted_content id="b">Και τσάντες — και κάρτες\n> τι θέλεις να δείξεις στους πίνακες;</pasted_content id="b">')])).toBe(true)
  })

  it('not by a prompt without the words, nor one from before it; a lone emoji by its text', () => {
    expect(landed(o, [prompt('[Image #1] something else')])).toBe(false)
    expect(landed(o, [prompt(typed, 9)])).toBe(false)
    expect(landed({ text: '👍', after: 0 }, [prompt('👍', 1)])).toBe(true)
    expect(landed({ text: '👍', after: 0 }, [prompt('👎', 1)])).toBe(false)
  })
})
