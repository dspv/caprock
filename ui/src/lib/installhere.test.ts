import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from './api'
import { canInstallHere, installError, startInstall, WHY_INSTALL } from './installhere'

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

afterEach(() => { vi.restoreAllMocks() })

describe('Install here', () => {
  it('says why in plain words', () => {
    expect(WHY_INSTALL).toBe('Caprock runs the agents you install on this computer; it doesn’t include them.')
  })

  it('is offered for a built-in agent that is not installed and has a command, never a custom one', () => {
    const setup = { reason: 'not_installed' as const, text: 'x', command: 'npm install -g @openai/codex' }
    expect(canInstallHere({ id: 'codex', setup })).toBe(true)
    expect(canInstallHere({ id: 'codex', setup: { ...setup, command: undefined } })).toBe(false)
    expect(canInstallHere({ id: 'opencode', setup: { ...setup, reason: 'no_provider' as const } })).toBe(false)
    expect(canInstallHere({ id: 'custom:aider', setup })).toBe(false)
    expect(canInstallHere({ id: 'claude' })).toBe(false)
  })

  it('asks this computer’s checklist to run the agent’s own install: the step and the agent, never a command', async () => {
    const calls: [string, RequestInit | undefined][] = []
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      calls.push([String(input), init])
      return json({ key: 'agent:claude', shell: 'sh-1', state: 'running', started_at: 1 })
    })
    const run = await startInstall('claude')
    expect(run.shell).toBe('sh-1')
    expect(calls).toHaveLength(1)
    expect(calls[0]![0]).toBe('/v1/setup/run')
    expect(calls[0]![1]?.method).toBe('POST')
    expect(JSON.parse(String(calls[0]![1]?.body))).toEqual({ step: 'agent', agent: 'claude' })
  })

  it('switches a row that is off on, then asks once more', async () => {
    const calls: string[] = []
    let runs = 0
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const u = String(input)
      calls.push(`${init?.method ?? 'GET'} ${u}`)
      if (u === '/v1/setup/run') return ++runs === 1 ? json({ error: 'off' }, 409) : json({ key: 'agent:codex', shell: 'sh-2', state: 'running', started_at: 1 })
      return json({ items: [], agents: [] })
    })
    await startInstall('codex')
    expect(calls).toEqual(['POST /v1/setup/run', 'PUT /v1/setup/agents/codex', 'POST /v1/setup/run'])
  })

  it('says plainly why it would not start', () => {
    expect(installError(new ApiError(501, 'x'))).toMatch(/copy the command into a terminal/)
    expect(installError(new ApiError(403, 'x'))).toMatch(/Only the computer itself/)
    expect(installError(new Error('boom'))).toBe('Could not start the install: boom')
  })
})
