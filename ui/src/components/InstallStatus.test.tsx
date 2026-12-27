import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, render, screen } from '@testing-library/react'
import type { CatalogEntry, LocalSetupRun } from '@/lib/api'
import { INSTALL_LOOKS, INSTALL_POLL_MS } from '@/lib/installhere'
import { ShowShellContext } from '@/lib/setupShell'

const h = vi.hoisted(() => ({ run: {} as LocalSetupRun, installed: false }))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api,
    setupRun: async () => ({ ...h.run, state: 'running', line: undefined }),
    setupRuns: async () => ({ runs: [h.run] }),
    agentCatalog: async () => ({ agents: [{ id: 'claude', label: 'Claude Code', installed: h.installed }] }),
  } }
})

import { AgentSetupNote } from './AgentSetup'
import { ClaudeSetupProblem } from './ClaudeSetupProblem'

const entry = { id: 'claude', label: 'Claude Code', installed: false, setup: { reason: 'not_installed', text: 'Claude Code is not installed on this machine.', command: 'curl x | bash' } } as unknown as CatalogEntry
const WHY = 'curl: (6) Could not resolve host: claude.ai'
const beat = async (n = 1) => { for (let i = 0; i < n; i++) await act(async () => { await vi.advanceTimersByTimeAsync(INSTALL_POLL_MS) }) }

beforeEach(() => {
  vi.useFakeTimers()
  h.run = { key: 'agent:claude', shell: 'sh-1', state: 'finished', line: WHY, started_at: 1 }
  h.installed = false
})
afterEach(() => { vi.useRealTimers() })

// A first run on a clean Linux, 2026-12-27: the install could not reach the
// server, and the note said "Finished" and named a tab nobody could find.
describe('how an install went', () => {
  it.each([
    ['the agent pickers and Home', <AgentSetupNote key="a" entry={entry} />, 'Install'],
    ['Settings', <ClaudeSetupProblem key="b" s={{ claude_available: false, platform: 'linux/amd64' }} />, 'Install Claude Code'],
  ])('%s: one that failed says so, with its last line and its terminal', async (_, ui, button) => {
    const show = vi.fn()
    render(<ShowShellContext.Provider value={show}>{ui}</ShowShellContext.Provider>)
    fireEvent.click(screen.getByRole('button', { name: button }))
    await beat(1 + INSTALL_LOOKS)
    expect(screen.getByText('Claude Code did not install: it is still not found on this computer.')).toBeInTheDocument()
    expect(screen.getByText(WHY)).toBeInTheDocument()
    expect(screen.queryByText(/Finished/)).toBeNull()
    expect(screen.getByRole('button', { name: 'Try again' })).toBeEnabled()
    fireEvent.click(screen.getByRole('button', { name: 'Show output' }))
    expect(show).toHaveBeenCalledWith('sh-1', 'Install Claude Code')
  })

  it('one that worked says it is installed, and nothing of a failure', async () => {
    h.run.line = 'Installation complete!'
    render(<AgentSetupNote entry={entry} />)
    fireEvent.click(screen.getByRole('button', { name: 'Install' }))
    h.installed = true
    await beat(2)
    expect(screen.getByText('Claude Code is installed.')).toBeInTheDocument()
    expect(screen.queryByText(/did not install/)).toBeNull()
  })

  it('a browser has no tabs: the last line, and no Show output', async () => {
    render(<AgentSetupNote entry={entry} />)
    fireEvent.click(screen.getByRole('button', { name: 'Install' }))
    await beat(1 + INSTALL_LOOKS)
    expect(screen.getByText(WHY)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Show output' })).toBeNull()
  })
})
