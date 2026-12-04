import { describe, expect, it } from 'vitest'
import { asRunTime, runTimeLabel } from './citime'

describe('the CI run time beside the cost', () => {
  it('says the last green run’s time, every run on hover with its result and time', () => {
    const rt = asRunTime({
      ms: 750_000,
      runs: [
        { id: 3, attempt: 2, status: 'completed', conclusion: 'success', started_at: 3, ms: 750_000 },
        { id: 2, status: 'completed', conclusion: 'failure', started_at: 2, ms: 4_000 },
        { id: 1, status: 'completed', conclusion: 'timed_out', started_at: 1 },
      ],
    })
    const l = runTimeLabel(rt, 'ci.yml')!
    expect(l.text).toBe('12m 30s')
    expect(l.title.split('\n')).toEqual([
      'CI time 12m 30s: the last green ci.yml run, from its start to its end (GitHub’s own times)',
      'All 3 runs, newest first:',
      'success · 12m 30s · re-run, attempt 2',
      'failure · 4s',
      'timed out · no end time',
      'A re-run shows its latest attempt: GitHub lists the earlier attempts’ times separately, and they are not read.',
    ])
  })

  it('says nothing without a finished green run: a run still going has no time, none made up', () => {
    const running = asRunTime({ runs: [{ id: 1, status: 'in_progress', started_at: 1 }] })
    expect(running?.ms).toBeUndefined()
    expect(runTimeLabel(running, 'ci.yml')).toBeUndefined()
    expect(runTimeLabel(asRunTime({ ms: 0, runs: [] }), 'ci.yml')).toBeUndefined()
    expect(runTimeLabel(asRunTime(undefined), 'ci.yml')).toBeUndefined()
    expect(runTimeLabel(asRunTime('odd'), 'ci.yml')).toBeUndefined()
  })

  it('names a release’s one run', () => {
    const l = runTimeLabel(asRunTime({ ms: 421_000, runs: [{ id: 9, status: 'completed', conclusion: 'success', ms: 421_000 }] }), 'release.yml')!
    expect(l.text).toBe('7m 01s')
    expect(l.title).toBe('CI time 7m 01s: the last green release.yml run, from its start to its end (GitHub’s own times)\nIts run:\nsuccess · 7m 01s')
  })
})
