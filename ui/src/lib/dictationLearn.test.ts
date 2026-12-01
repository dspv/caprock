import { beforeEach, describe, expect, it } from 'vitest'
import {
  FIX_AFTER, MAX_TERMS, applyLearnedFixes, clearLearned, correctionsIn, learnFromEdit, learnedCount, learnedTerms, resetLearnedMemo,
} from './dictationLearn'

const KEY = 'caprock.dictation.learned.v1'

describe('learning from what the user corrected', () => {
  beforeEach(() => {
    localStorage.clear()
    resetLearnedMemo()
  })

  // Fixtures: what the recogniser wrote, then what the user sent.
  it.each([
    ['check the cap rock dashboard', 'check the Caprock dashboard', [{ heard: 'cap rock', typed: 'Caprock' }]],
    ['ask clod code to rebase', 'ask Claude Code to rebase', [{ heard: 'clod', typed: 'Claude' }]],
    ['open the work tree for voxday.', 'open the worktree for VoxDei.', [{ heard: 'work tree', typed: 'worktree' }, { heard: 'voxday', typed: 'VoxDei' }]],
  ])('finds the replaced words in %j', (dictated, sent, want) => {
    expect(correctionsIn(dictated, sent)).toEqual(want)
  })

  it.each([
    ['words only added', 'run the tests', 'run the tests and push'],
    ['words only deleted', 'run the tests and push', 'run the tests'],
    ['case and punctuation only', 'run the tests', 'Run the tests.'],
    ['a rewrite, not a correction', 'run the tests now please', 'ship it'],
    ['a long replacement', 'run the tests', 'run every single unit and end to end suite'],
    ['nothing dictated', '', 'typed by hand'],
  ])('learns nothing from %s', (_why, dictated, sent) => {
    expect(correctionsIn(dictated, sent)).toEqual([])
  })

  it('keeps the typed words as learned terms, newest first, on this phone', () => {
    learnFromEdit('check the cap rock dashboard', 'check the Caprock dashboard', 1)
    learnFromEdit('ask clod to look', 'ask Claude to look', 2)
    expect(learnedTerms()).toEqual(['Claude', 'Caprock'])
    expect(JSON.parse(localStorage.getItem(KEY)!).terms).toHaveLength(2)
    resetLearnedMemo()
    expect(learnedTerms()).toEqual(['Claude', 'Caprock'])
  })

  it(`keeps at most ${MAX_TERMS} terms, the least recently learned dropped`, () => {
    for (let i = 0; i <= MAX_TERMS; i++) learnFromEdit(`say word${i} now`, `say Term${i} now`, i)
    const t = learnedTerms()
    expect(t).toHaveLength(MAX_TERMS)
    expect(t[0]).toBe(`Term${MAX_TERMS}`)
    expect(t).not.toContain('Term0')
  })

  it(`applies a fix only once the same correction was made ${FIX_AFTER} times`, () => {
    learnFromEdit('deploy cap rock', 'deploy Caprock', 1)
    expect(applyLearnedFixes('open cap rock now')).toBe('open cap rock now')
    learnFromEdit('restart cap rock', 'restart Caprock', 2)
    expect(applyLearnedFixes('open Cap Rock now, cap rocks stay')).toBe('open Caprock now, cap rocks stay')
  })

  it('starts counting again when the same words were corrected differently', () => {
    learnFromEdit('ping clod', 'ping Claude', 1)
    learnFromEdit('ping clod', 'ping Cloud', 2)
    expect(applyLearnedFixes('ping clod')).toBe('ping clod')
  })

  it('forgets everything on clear', () => {
    learnFromEdit('deploy cap rock', 'deploy Caprock', 1)
    learnFromEdit('restart cap rock', 'restart Caprock', 2)
    expect(learnedCount()).toBe(1)
    clearLearned()
    expect(learnedCount()).toBe(0)
    expect(localStorage.getItem(KEY)).toBeNull()
    expect(applyLearnedFixes('open cap rock')).toBe('open cap rock')
  })

  it('survives a storage that throws', () => {
    const real = Storage.prototype.setItem
    Storage.prototype.setItem = () => { throw new Error('quota') }
    try {
      expect(() => learnFromEdit('deploy cap rock', 'deploy Caprock', 1)).not.toThrow()
      expect(learnedTerms()).toEqual(['Caprock'])
    } finally {
      Storage.prototype.setItem = real
    }
  })

  it('reads a damaged store as empty', () => {
    localStorage.setItem(KEY, '{not json')
    expect(learnedTerms()).toEqual([])
    expect(applyLearnedFixes('anything')).toBe('anything')
  })
})
