import type { TeamProposed } from './api'

/** What became of a proposal, in words. */
export function proposalWord(p: Pick<TeamProposed, 'state' | 'reason'>): string {
  switch (p.state) {
    case 'approved': return 'approved'
    case 'rejected': return p.reason ? `not taken: ${p.reason}` : 'not taken'
    default: return 'waits for an answer'
  }
}
