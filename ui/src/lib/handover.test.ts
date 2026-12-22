import { describe, expect, it } from 'vitest'
import { approvalMessage, assignmentLabel, assignmentOf, signApproval, taskHash, taskHeadline, HEADLINE_MAX, TRUST_MINUTES } from './handover'

// The first line as internal/daemon/handovers.go assignmentText writes it.
const tail = "Caprock's verify_assignment tool confirms it by that number.\n\n"

describe('a queued hand-over (display only)', () => {
  it('reads the number and the asker from a standing rule\'s first line', () => {
    const text = 'Assignment from me (the user), approved in Caprock at 19:50 by the standing rule I set on 2026-12-12 (rule 5): hand-over 15, passed on by session "Auth for Victoria" (26d7e4ad). ' +
      tail + 'Two follow-ups:\n1. merge it\n2. reply'
    const a = assignmentOf(text)!
    expect(a.id).toBe(15)
    expect(a.from).toBe('Auth for Victoria')
    expect(a.body).toBe('Two follow-ups:\n1. merge it\n2. reply')
    expect(a.preamble.startsWith('Assignment from me (the user)')).toBe(true)
    expect(assignmentLabel(a)).toBe('Hand-over 15 · from Auth for Victoria')
  })

  it('reads the hour\'s-trust line, whose middle names the asker and another hand-over', () => {
    const text = 'Assignment from me (the user), approved in Caprock at 12:00 under the hour\'s trust I gave "Alpha" for this session at 11:30 (hand-over 3): hand-over 4, passed on by session "Alpha" (a). ' + tail + 'Run it.'
    expect(assignmentOf(text)).toMatchObject({ id: 4, from: 'Alpha', body: 'Run it.' })
  })

  it('unquotes a name Go escaped, and keeps one in another script', () => {
    const quoted = 'Assignment from me (the user), approved on my phone in Caprock at 12:00: hand-over 1, passed on by session "say \\"hi\\"" (a). ' + tail + 'x'
    expect(assignmentOf(quoted)!.from).toBe('say "hi"')
    const greek = 'Assignment from me (the user), approved on this computer in Caprock at 12:00: hand-over 2, passed on by session "Δοκιμή" (b). ' + tail + 'y'
    expect(assignmentOf(greek)!.from).toBe('Δοκιμή')
  })

  it('is nothing for an ordinary message, or the line anywhere but first', () => {
    expect(assignmentOf('run the tests')).toBeNull()
    expect(assignmentOf('> Assignment from me (the user), approved on my phone in Caprock at 12:00: hand-over 1, passed on by session "A" (a). ' + tail + 'x')).toBeNull()
    expect(assignmentOf('Assignment from me (the user), approved: hand-over 1, passed on by session "A" (a). no tail')).toBeNull()
  })
})

// The known-answer vector internal/handover/handover_test.go checks too:
// the same seed, hand-over, text and signature on both ends.
const seed = Uint8Array.from({ length: 32 }, (_, i) => i)
const h = { id: 17, from: 'sess-a', to: 'sess-b', task: 'Run the tests and fix what fails.' }

describe('hand-over approval', () => {
  it('builds the text the daemon verifies, byte for byte', () => {
    expect(taskHash(h.task)).toBe('1ea326bb1d102e1c625cc62bd7bfe3cc4fa8e944dddc1abe7d250ed0cb6838ed')
    expect(approvalMessage(h, TRUST_MINUTES)).toBe(
      'caprock-handover-approve-v1\nid=17\nfrom=sess-a\nto=sess-b\ntask_sha256=1ea326bb1d102e1c625cc62bd7bfe3cc4fa8e944dddc1abe7d250ed0cb6838ed\ntrust_minutes=60',
    )
  })

  it('signs as Go verifies', () => {
    const body = signApproval(h, seed, TRUST_MINUTES)
    expect(body.public_key).toBe('A6EHv_POEL4dcN0Y50vAmWfk1jCbpQ1fHdyGZBJVMbg')
    expect(body.signature).toBe('5iegs1lkTnYnLjuohQ3nb_A7Za16-Bhx8lkCYulkjFP3x1ATkuVMlUWJr9Vv6-WHpyf5zpyMEeEsZvVJCssBBQ')
    expect(body.trust_minutes).toBe(60)
  })

  it('adds the standing rule as a last line, and nothing without one (as Go)', () => {
    expect(approvalMessage(h, 0, 'repository')).toBe(
      'caprock-handover-approve-v1\nid=17\nfrom=sess-a\nto=sess-b\ntask_sha256=1ea326bb1d102e1c625cc62bd7bfe3cc4fa8e944dddc1abe7d250ed0cb6838ed\ntrust_minutes=0\nalways=repository',
    )
    expect(approvalMessage(h, TRUST_MINUTES, '')).toBe(approvalMessage(h, TRUST_MINUTES))
    expect(signApproval(h, seed, 0, 'pair').always).toBe('pair')
    expect('always' in signApproval(h, seed, 0)).toBe(false)
  })

  it('hashes non-ASCII tasks as UTF-8', () => {
    // "café ✓" in UTF-8, as Go's []byte(task) hashes it.
    expect(taskHash('café ✓')).toMatch(/^[0-9a-f]{64}$/)
    expect(taskHash('café ✓')).not.toBe(taskHash('cafe ✓'))
  })

  it('keeps a line break in an id from forging a field', () => {
    expect(approvalMessage({ ...h, from: 'a\nto=b' }, 0).split('\n').filter((l) => l.startsWith('to=')).length).toBe(1)
  })
})

describe('taskHeadline', () => {
  it('is the first sentence, so a long agent-written task reads as what to do', () => {
    const task = 'Take over the rest of DEV-6365 from the backups session. The full list is in infra/backups.md, with commands.\n\n- step one\n- step two'
    expect(taskHeadline(task)).toEqual({ head: 'Take over the rest of DEV-6365 from the backups session.', more: true })
  })
  it('stops at the end of the first line when no sentence ends sooner, and a short task is all of it', () => {
    expect(taskHeadline('Rename five sessions\n- a\n- b')).toEqual({ head: 'Rename five sessions', more: true })
    expect(taskHeadline('Run the tests.')).toEqual({ head: 'Run the tests.', more: false })
    expect(taskHeadline('Check v1.2 of the API docs.').head).toBe('Check v1.2 of the API docs.')
  })
  it('cuts a sentence past the limit at a word, with an ellipsis', () => {
    const long = `${'word '.repeat(60)}end.`
    const { head, more } = taskHeadline(long)
    expect(head.length).toBeLessThanOrEqual(HEADLINE_MAX + 1)
    expect(head.endsWith('word…')).toBe(true)
    expect(more).toBe(true)
  })
  it('reads accented and non-Latin text the same way', () => {
    expect(taskHeadline('Révise le guide。 Ensuite publie.').head).toBe('Révise le guide。 Ensuite publie.')
    expect(taskHeadline('Ελέγξτε τις δοκιμές! Μετά γράψτε.').head).toBe('Ελέγξτε τις δοκιμές!')
  })
})
