import { describe, expect, it } from 'vitest'
import { addedProjects, allDone, qualifiesAsNewcomer, startHereState, stepsSeen, type StepKey } from './starthere'

const none: Record<StepKey, boolean> = { agent: false, message: false, two: false, phone: false }
const owned = (over: { status?: string; turns?: number; detached?: boolean } = {}) =>
  ({ owned: true, status: over.status ?? 'active', detached: over.detached, stats: { turns: over.turns ?? 0 } })

describe('who is a newcomer', () => {
  it('a fresh install with no project and no session Caprock started', () => {
    expect(qualifiesAsNewcomer({ fresh: true, projects: 0, ownedSessions: 0, secondary: false })).toBe(true)
  })
  it('never an upgraded install, whatever else is true', () => {
    expect(qualifiesAsNewcomer({ fresh: false, projects: 0, ownedSessions: 0, secondary: false })).toBe(false)
  })
  it('never one with a project or a session Caprock started', () => {
    expect(qualifiesAsNewcomer({ fresh: true, projects: 1, ownedSessions: 0, secondary: false })).toBe(false)
    expect(qualifiesAsNewcomer({ fresh: true, projects: 0, ownedSessions: 1, secondary: false })).toBe(false)
  })
  it('never a computer that joined another to run its agents', () => {
    expect(qualifiesAsNewcomer({ fresh: true, projects: 0, ownedSessions: 0, secondary: true })).toBe(false)
  })
})

describe('the projects that count', () => {
  it('ones found in past Claude Code sessions do not; added, made or cloned ones do', () => {
    expect(addedProjects([{ source: 'session' }, { source: 'session' }])).toBe(0)
    expect(addedProjects([{ source: 'session' }, { source: 'folder' }, { source: 'new' }, { source: 'clone' }, {}])).toBe(4)
  })
})

describe('what the checklist sees done', () => {
  it('nothing on a computer with only sessions the user started in a terminal', () => {
    expect(stepsSeen([{ owned: false, status: 'active', stats: { turns: 9 } }, { owned: false, status: 'active' }], 0)).toEqual(none)
  })
  it('an agent, then its first message, then two at once', () => {
    expect(stepsSeen([owned()], 0)).toEqual({ ...none, agent: true })
    expect(stepsSeen([owned({ turns: 1 })], 0)).toEqual({ ...none, agent: true, message: true })
    expect(stepsSeen([owned({ turns: 1 }), owned()], 0)).toEqual({ ...none, agent: true, message: true, two: true })
  })
  it('two at once only while both are alive', () => {
    expect(stepsSeen([owned(), owned({ status: 'ended' })], 0).two).toBe(false)
    expect(stepsSeen([owned(), owned({ detached: true })], 0).two).toBe(false)
  })
  it('a paired phone', () => {
    expect(stepsSeen([], 1).phone).toBe(true)
  })
})

describe('home and checklist', () => {
  const base = { marked: true, here: true, hidden: false, done: none }
  it('a newcomer with no agent yet gets the one box and no checklist', () => {
    expect(startHereState(base)).toEqual({ home: true, checklist: false })
  })
  it('after the first agent: the usual home, with the checklist', () => {
    expect(startHereState({ ...base, done: { ...none, agent: true } })).toEqual({ home: false, checklist: true })
  })
  it('the checklist leaves for good when every step is done, or on Hide', () => {
    const all = { agent: true, message: true, two: true, phone: true }
    expect(allDone(all)).toBe(true)
    expect(startHereState({ ...base, done: all })).toEqual({ home: false, checklist: false })
    expect(startHereState({ ...base, hidden: true, done: { ...none, agent: true } })).toEqual({ home: false, checklist: false })
  })
  it('nothing for an install that was never marked, or off this computer’s wide screen', () => {
    expect(startHereState({ ...base, marked: false })).toEqual({ home: false, checklist: false })
    expect(startHereState({ ...base, here: false })).toEqual({ home: false, checklist: false })
  })
})
