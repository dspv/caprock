import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const reads = vi.hoisted(() => ({
  sessions: vi.fn(),
  names: vi.fn(),
  projects: vi.fn(),
}))
vi.mock('./api', () => ({
  api: {
    sessionsWithTotal: reads.sessions,
    brainDictation: reads.names,
  },
}))
vi.mock('./projects', () => ({ projectsApi: { list: reads.projects } }))

import {
  BRAIN_BUDGET, CONTEXT_BUDGET, FIXED_TERMS, MAX_PHRASES, buildVocabulary, cleanPhrase, contextPhrases,
  gatherVocabulary, resetVocabularyReads, spokenBranch, spokenName,
} from './dictationVocab'
import { clearLearned, learnFromEdit, resetLearnedMemo } from './dictationLearn'

const many = (prefix: string, n: number) => Array.from({ length: n }, (_, i) => `${prefix}${i}`)

describe('the dictation vocabulary', () => {
  it('drops empty, blank and over-long phrases and keeps short ones as written', () => {
    expect(cleanPhrase('')).toBe('')
    expect(cleanPhrase('   ')).toBe('')
    expect(cleanPhrase('---')).toBe('')
    expect(cleanPhrase('  Claude   Code ')).toBe('Claude Code')
    expect(cleanPhrase('Fix the login bug on the phone')).toBe('')
    expect(cleanPhrase('x'.repeat(41))).toBe('')
    expect(cleanPhrase('2nd Brain')).toBe('2nd Brain')
    expect(cleanPhrase('1234')).toBe('')
  })

  it('says names and branches as they are spoken', () => {
    expect(spokenName('caprock-web')).toBe('caprock web')
    expect(spokenBranch('feat/ios-dictation-vocabulary')).toBe('ios dictation vocabulary')
    expect(spokenBranch('worktree-agent-a03798b14dc7b6e2d')).toBe('')
    expect(spokenBranch('master')).toBe('')
    expect(spokenBranch('')).toBe('')
  })

  it('dedupes regardless of case, keeping the first spelling', () => {
    expect(buildVocabulary([{ phrases: ['Caprock', 'caprock', 'CAPROCK', 'Codex'] }])).toEqual(['Caprock', 'Codex'])
  })

  it(`never hands over more than ${MAX_PHRASES}, nor an empty string`, () => {
    const v = buildVocabulary([{ phrases: ['', '  ', ...many('fixed', 80)] }, { phrases: many('brain', 80) }])
    expect(v).toHaveLength(MAX_PHRASES)
    expect(v.every((p) => p.trim() !== '')).toBe(true)
  })

  it('orders by priority, each budgeted tier capped until the later tiers had their turn', () => {
    const v = buildVocabulary([
      { phrases: ['Caprock'] },
      { phrases: many('brain', 50), budget: 3 },
      { phrases: many('project', 5), budget: 2 },
      { phrases: ['learned'] },
    ], 10)
    // Fixed, three of the brain, two projects, the learned word; then the
    // room left goes to the brain's overflow before the projects'.
    expect(v).toEqual(['Caprock', 'brain0', 'brain1', 'brain2', 'project0', 'project1', 'learned', 'brain3', 'brain4', 'brain5'])
  })

  it('puts the current project, branch and session first among the context', () => {
    const c = contextPhrases({
      current: { project: 'caprock', git_branch: 'feat/ios-dictation', name: 'Phone voice', title: '', model_display: 'Opus 5.5' },
      sessions: [{ session_id: 'b', project: 'caprock-web', name: '', title: 'Landing copy', model_display: 'Sonnet 5' }],
      projects: ['zen-onboard'],
    })
    expect(c.slice(0, 4)).toEqual(['caprock', 'ios dictation', 'Phone voice', 'Opus 5.5'])
    expect(c).toContain('zen onboard')
    expect(c).toContain('caprock web')
    expect(c).toContain('Landing copy')
  })
})

describe('gathering the vocabulary for a dictation', () => {
  beforeEach(() => {
    resetVocabularyReads()
    localStorage.clear()
    resetLearnedMemo()
    reads.sessions.mockResolvedValue({
      items: [
        { session_id: 's1', project: 'caprock', git_branch: 'feat/phone-voice', name: 'Voice fixes', title: '', model_display: 'Opus 5.5' },
        { session_id: 's2', project: 'zen-onboard', git_branch: 'main', name: '', title: 'Onboarding', model_display: 'Sonnet 5' },
      ],
      total: 2,
    })
    reads.projects.mockResolvedValue([{ name: 'caprock' }, { name: 'zen-onboard' }])
    reads.names.mockResolvedValue({ names: [{ name: 'VoxDei', type: 'product', uses: 3, here: true }, { name: 'Hetzner', type: 'company', uses: 9 }] })
  })
  afterEach(() => {
    clearLearned()
    vi.clearAllMocks()
  })

  it('takes the fixed terms, then 2nd Brain for the current project, then the projects, then the corrections', async () => {
    learnFromEdit('deploy to cap rock now', 'deploy to Caprock Cloud now')
    const v = await gatherVocabulary('s1')
    expect(reads.names).toHaveBeenCalledWith('caprock', BRAIN_BUDGET)
    expect(v.slice(0, FIXED_TERMS.length)).toEqual([...FIXED_TERMS])
    const at = (p: string) => v.indexOf(p)
    expect(at('VoxDei')).toBe(FIXED_TERMS.length)
    expect(at('Hetzner')).toBe(FIXED_TERMS.length + 1)
    expect(at('caprock')).toBe(-1) // "Caprock" is a fixed term already
    expect(at('phone voice')).toBeGreaterThan(at('Hetzner'))
    expect(at('Voice fixes')).toBeGreaterThan(at('phone voice'))
    expect(at('zen onboard')).toBeGreaterThan(at('Voice fixes'))
    expect(at('Caprock Cloud')).toBeGreaterThan(at('zen onboard'))
    expect(v.length).toBeLessThanOrEqual(MAX_PHRASES)
    expect(CONTEXT_BUDGET).toBeGreaterThan(0)
  })

  it('reads each source at most once in five minutes', async () => {
    await gatherVocabulary('s1', 1_000)
    await gatherVocabulary('s1', 2_000)
    expect(reads.sessions).toHaveBeenCalledTimes(1)
    expect(reads.names).toHaveBeenCalledTimes(1)
  })

  it('leaves out a source that fails, and still dictates', async () => {
    reads.names.mockRejectedValue(new Error('offline'))
    reads.projects.mockRejectedValue(new Error('offline'))
    const v = await gatherVocabulary('s1')
    expect(v).toContain('Claude Code')
    expect(v).toContain('phone voice')
    expect(v).not.toContain('VoxDei')
  })
})
