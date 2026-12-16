/**
 * New agent on the phone: what its sheet offers first, what it opens on,
 * and who may press it (lib/phoneAgent.ts; .ai/04-ui.md § The phone home).
 */
import { describe, expect, it } from 'vitest'
import { agentChoices, computerChoices, defaultAgent, newAgentAccess, REOPEN_NEW_AGENT, searchProjects, startLabel, VIEW_ONLY_WHY } from './phoneAgent'
import { openFromHash } from './phonehome'

describe('agentChoices', () => {
  it('puts Claude Code and Codex first and the other installed agents under More', () => {
    expect(agentChoices(['gemini', 'codex', 'claude', 'opencode'])).toEqual({ main: ['claude', 'codex'], more: ['gemini', 'opencode'] })
  })
  it('shows only the main agent that is installed', () => {
    expect(agentChoices(['codex'])).toEqual({ main: ['codex'], more: [] })
  })
  it('shows the others at once when neither main agent is installed', () => {
    expect(agentChoices(['gemini', 'grok'])).toEqual({ main: ['gemini', 'grok'], more: [] })
  })
  it('offers nothing when nothing is installed', () => {
    expect(agentChoices([])).toEqual({ main: [], more: [] })
  })
})

describe('defaultAgent', () => {
  it('opens on the agent last started from here while it is installed', () => {
    expect(defaultAgent('codex', ['claude', 'codex'])).toBe('codex')
  })
  it('falls back to Claude Code, then Codex, then the first installed', () => {
    expect(defaultAgent('gemini', ['claude', 'codex'])).toBe('claude')
    expect(defaultAgent(undefined, ['codex', 'gemini'])).toBe('codex')
    expect(defaultAgent('', ['gemini', 'grok'])).toBe('gemini')
    expect(defaultAgent('claude', [])).toBe('')
  })
})

describe('searchProjects', () => {
  const list = [
    { name: 'caprock', root: '/home/me/dev/caprock' },
    { name: 'caprock-web', root: '/home/me/dev/caprock-web' },
    { name: 'notes', root: '/home/me/Documents/notes' },
  ]
  it('keeps the order given and every project when nothing is typed', () => {
    expect(searchProjects(list, '  ').map((p) => p.name)).toEqual(['caprock', 'caprock-web', 'notes'])
  })
  it('matches each word in the name or the folder, any case', () => {
    expect(searchProjects(list, 'WEB').map((p) => p.name)).toEqual(['caprock-web'])
    expect(searchProjects(list, 'documents').map((p) => p.name)).toEqual(['notes'])
    expect(searchProjects(list, 'cap dev').map((p) => p.name)).toEqual(['caprock', 'caprock-web'])
    expect(searchProjects(list, 'zzz')).toEqual([])
  })
})

describe('newAgentAccess', () => {
  it('lets a controller press it with nothing said', () => {
    expect(newAgentAccess(true)).toEqual({ enabled: true, why: '' })
  })
  it('keeps it off on a view-only phone, with the one line that says where control is granted', () => {
    expect(newAgentAccess(false)).toEqual({ enabled: false, why: VIEW_ONLY_WHY })
    expect(VIEW_ONLY_WHY).toContain('Allow control')
  })
})

describe('computerChoices', () => {
  const m = (id: string, current = false, paired = true) => ({ id, name: id, current, paired })
  it('draws no Computer row for one computer or none', () => {
    expect(computerChoices(undefined)).toEqual([])
    expect(computerChoices([m('mac', true)])).toEqual([])
  })
  it('lists the paired computers when there are two or more', () => {
    expect(computerChoices([m('mac', true), m('pc')]).map((x) => x.id)).toEqual(['mac', 'pc'])
  })
  it('leaves out a computer this phone holds no token for', () => {
    expect(computerChoices([m('mac', true), m('old', false, false)])).toEqual([])
    expect(computerChoices([m('mac', true), m('pc'), m('old', false, false)]).map((x) => x.id)).toEqual(['mac', 'pc'])
  })
  it('reopens the sheet on the computer switched to', () => {
    expect(openFromHash(REOPEN_NEW_AGENT)).toBe('agent')
  })
})

describe('startLabel', () => {
  it('names the agent and the place', () => {
    expect(startLabel('Claude Code', 'alpha')).toBe('Start Claude Code in alpha')
    expect(startLabel('Codex', '')).toBe('Start Codex')
    expect(startLabel('', '')).toBe('Start agent')
  })
})
