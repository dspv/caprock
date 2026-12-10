import { describe, expect, it } from 'vitest'
import type { MCPServer } from './api'
import { codexHelperAction, displayName, loginCommand, sortServers, summaryParts, summaryVariants } from './connectors'

const srv = (name: string, state: MCPServer['state'], kind: MCPServer['kind'] = 'stdio'): MCPServer => ({ name, kind, state })

describe('connectors', () => {
  it('names a claude.ai connector by its own name only', () => {
    expect(displayName(srv('claude.ai Google Drive', 'connected', 'connector'))).toBe('Google Drive')
    expect(displayName(srv('claude.ai tools', 'connected', 'stdio'))).toBe('claude.ai tools')
  })

  it('puts the rows needing the user first and keeps the order within a state', () => {
    const order = sortServers([srv('a', 'connected'), srv('b', 'disabled'), srv('c', 'pending'), srv('d', 'failed'), srv('e', 'needs-auth'), srv('f', 'connected')])
    expect(order.map((x) => x.name)).toEqual(['e', 'd', 'c', 'a', 'f', 'b'])
  })

  it('sums up what needs the user, else how many are connected', () => {
    expect(summaryParts([srv('a', 'connected'), srv('b', 'disabled')])).toEqual([{ text: '1 connected', tone: 'muted' }])
    expect(summaryParts([])).toEqual([{ text: 'none', tone: 'muted' }])
    expect(summaryParts([srv('a', 'needs-auth'), srv('b', 'failed'), srv('c', 'failed'), srv('d', 'pending')]))
      .toEqual([{ text: '1 needs sign-in', tone: 'warn' }, { text: '1 pending', tone: 'warn' }, { text: '2 failed', tone: 'danger' }])
  })

  it('offers shorter wordings for a narrow panel', () => {
    const v = summaryVariants([srv('a', 'needs-auth'), srv('b', 'failed'), srv('c', 'connected')])
    expect(v.map((parts) => parts.map((p) => p.text).join(' · '))).toEqual(['1 needs sign-in · 1 failed', '1 sign-in · 1 failed', '2 need you'])
    expect(v[2]![0]!.tone).toBe('danger')
    expect(summaryVariants([srv('a', 'connected')])).toEqual([[{ text: '1 connected', tone: 'muted' }]])
  })

  it('offers the Codex helper switch only while Codex is ready, else what it lacks', () => {
    expect(codexHelperAction({ on: true, codex: 'ready' }, false)).toEqual({ kind: 'switch', on: true })
    expect(codexHelperAction({ on: false, codex: 'ready' }, true)).toEqual({ kind: 'switch', on: false })
    expect(codexHelperAction({ on: false, codex: 'not_installed', install: 'npm install -g @openai/codex' }, false))
      .toEqual({ kind: 'install', command: 'npm install -g @openai/codex', computerPage: false })
    expect(codexHelperAction({ on: false, codex: 'signed_out', sign_in: 'codex login' }, false))
      .toEqual({ kind: 'sign-in', command: 'codex login', computerPage: false })
    expect(codexHelperAction({ on: false, codex: 'signed_out' }, false)).toEqual({ kind: 'sign-in', computerPage: false })
    // On another computer: that computer's page, whose checklist does both.
    expect(codexHelperAction({ on: false, codex: 'signed_out', sign_in: 'codex login' }, true)).toEqual({ kind: 'sign-in', computerPage: true })
  })

  it('quotes the name in the sign-in command', () => {
    expect(loginCommand('claude.ai Slack')).toBe('claude mcp login "claude.ai Slack" --no-browser')
    expect(loginCommand('a"b$c')).toBe('claude mcp login "a\\"b\\$c" --no-browser')
  })
})
