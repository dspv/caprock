import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import type { HooksStatus } from '@/lib/api'

const install = vi.hoisted(() => ({ result: { hooks: { missing: [] as string[] } } as unknown, calls: 0 }))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, installHooks: async () => { install.calls++; return install.result } } }
})

import { ClaudeSetupProblem, claudeInstallCommand, claudeProblem } from './ClaudeSetupProblem'

const hooks = (missing: string[]): HooksStatus =>
  ({ settings_path: '/tmp/h/.claude/settings.json', installed: [], missing, shim_exists: true }) as unknown as HooksStatus

const HOOKS_TITLE = 'Live activity is a few seconds late'
const CLAUDE_TITLE = "Claude Code isn't installed on this computer"

describe('the Claude Code problem on Settings', () => {
  beforeEach(() => {
    install.calls = 0
    install.result = { hooks: { missing: [] } }
  })

  it('picks one problem for each state', () => {
    expect(claudeProblem({ claude_available: false, hooks: hooks(['Stop']) })).toBe('claude-missing')
    expect(claudeProblem({ claude_available: false, hooks: hooks([]) })).toBe('claude-missing')
    expect(claudeProblem({ claude_available: true, hooks: hooks(['Stop']) })).toBe('hooks-missing')
    expect(claudeProblem({ claude_available: true, hooks: hooks([]) })).toBeNull()
    expect(claudeProblem({ claude_available: true })).toBeNull()
  })

  it('without Claude Code shows one banner — how to install it, then Connect — and no hooks banner', async () => {
    render(<ClaudeSetupProblem s={{ claude_available: false, hooks: hooks(['Stop', 'PreToolUse']), platform: 'darwin/arm64' }} />)
    expect(screen.getByText(CLAUDE_TITLE)).toBeTruthy()
    expect(screen.queryByText(HOOKS_TITLE)).toBeNull()
    expect(screen.queryByText(/caprock hooks install/)).toBeNull()
    expect(screen.getByText('$ curl -fsSL https://claude.ai/install.sh | bash')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Connect' }))
    expect(await screen.findByText(/connects to it by itself once it is installed/)).toBeTruthy()
    expect(install.calls).toBe(1)
    expect(screen.queryByRole('button', { name: 'Connect' })).toBeNull()
  })

  it('without Claude Code but with the hooks in place, says it connects by itself', () => {
    render(<ClaudeSetupProblem s={{ claude_available: false, hooks: hooks([]), platform: 'linux/amd64' }} />)
    expect(screen.getByText(CLAUDE_TITLE)).toBeTruthy()
    expect(screen.getByText(/connects to it by itself/)).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Connect' })).toBeNull()
  })

  // A non-developer, 2026-12-24 (translated): "The app asked me to install
  // Claude … through a terminal … and I didn't understand why."
  it('says why Claude Code is needed and offers Install for this computer', async () => {
    const posts: unknown[] = []
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      if (String(input) === '/v1/setup/run') posts.push(JSON.parse(String(init?.body)))
      return new Response(JSON.stringify({ key: 'agent:claude', shell: 's', state: 'running', started_at: 1 }), { status: 200, headers: { 'Content-Type': 'application/json' } })
    })
    render(<ClaudeSetupProblem s={{ claude_available: false, hooks: hooks([]), platform: 'darwin/arm64' }} />)
    expect(screen.getByText('Caprock runs the agents you install on this computer; it doesn’t include them.')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Install Claude Code' }))
    expect(await screen.findByRole('button', { name: 'Installing…' })).toBeTruthy()
    expect(posts).toEqual([{ step: 'agent', agent: 'claude' }])
    // The command stays, to copy.
    expect(screen.getByText('$ curl -fsSL https://claude.ai/install.sh | bash')).toBeTruthy()
    vi.restoreAllMocks()
  })

  it('a paired device is told the command, with no Install', () => {
    render(<ClaudeSetupProblem owner={false} s={{ claude_available: false, hooks: hooks([]), platform: 'darwin/arm64' }} />)
    expect(screen.queryByRole('button', { name: 'Install Claude Code' })).toBeNull()
    expect(screen.getByText('Install it from a terminal:')).toBeTruthy()
  })

  it('names the Windows installer on Windows', () => {
    expect(claudeInstallCommand('windows/amd64')).toBe('irm https://claude.ai/install.ps1 | iex')
    expect(claudeInstallCommand(undefined)).toBe('curl -fsSL https://claude.ai/install.sh | bash')
  })

  it('with Claude Code and hooks missing shows the hooks banner with an install button', async () => {
    render(<ClaudeSetupProblem s={{ claude_available: true, hooks: hooks(['Stop']) }} />)
    expect(screen.getByText(HOOKS_TITLE)).toBeTruthy()
    expect(screen.queryByText(CLAUDE_TITLE)).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Install hooks' }))
    expect(await screen.findByText('Hooks installed')).toBeTruthy()
    expect(install.calls).toBe(1)
  })

  it('on a paired device names the command instead of a button', () => {
    render(<ClaudeSetupProblem owner={false} s={{ claude_available: true, hooks: hooks(['Stop']) }} />)
    expect(screen.getByText(HOOKS_TITLE)).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Install hooks' })).toBeNull()
    expect(screen.getByText('caprock hooks install')).toBeTruthy()
  })

  it('shows nothing when all is well', () => {
    const { container } = render(<ClaudeSetupProblem s={{ claude_available: true, hooks: hooks([]) }} />)
    expect(container.textContent).toBe('')
  })
})
