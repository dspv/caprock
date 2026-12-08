import { describe, expect, it } from 'vitest'
import { approvalMessage, signApproval, taskHash, TRUST_MINUTES } from './handover'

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
