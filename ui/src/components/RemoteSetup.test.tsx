import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { RemoteSetup, moreShown } from './RemoteSetup'
import { AppActionsContext, type SetupReport } from '@/lib/setup'
import { nextAuto, remoteSteps, stepCounts, type CarryState, type SetupRun } from '@/lib/remotesetup'

const ID = 'winPC1000000000000000000000000000000000000AB'

// The owner's Windows PC on 2026-11-26: Git and Claude Code there, nothing
// else of what he walked to it for.
const pc: SetupReport = {
  os: 'windows',
  items: [
    { key: 'git', state: 'ok', label: 'Git', detail: 'Installed.' },
    { key: 'agent', state: 'ok', label: 'Agents', detail: 'Claude Code ready.' },
    { key: 'link', state: 'ok', label: 'Link to your laptop', detail: 'MacBook can start agents here.' },
    { key: 'project', state: 'not_needed', label: 'Projects here', detail: 'Optional.', optional: true },
  ],
  agents: [
    { id: 'claude', label: 'Claude Code', on: true, state: 'ok', detail: 'Signed in. Ready.' },
    { id: 'codex', label: 'Codex', on: false, state: 'not_needed', detail: 'Off.' },
  ],
  tools: [
    { id: 'node', label: 'Node.js', state: 'missing', detail: 'Install runs winget there.', command: 'winget install --id OpenJS.NodeJS.LTS -e --source winget' },
    { id: 'gh', label: 'GitHub CLI', state: 'ok', detail: 'Installed.' },
    { id: 'gh_auth', label: 'Sign in to GitHub', state: 'missing', detail: 'By a one-time code.', command: 'gh auth login --web' },
    { id: 'bypass', label: 'Bypass warning', state: 'missing', detail: 'Claude Code asks once.' },
    { id: 'chrome_default', label: 'Claude in Chrome on by default', state: 'missing', detail: 'Enabled by default.' },
  ],
}

const allDone: SetupReport = { ...pc, tools: pc.tools!.map((t) => ({ ...t, state: 'ok' as const, command: undefined })) }

describe('More', () => {
  it('shows its rows when opened, and always while one of them runs', () => {
    expect(moreShown(false, [{ mark: 'todo' }])).toBe(false)
    expect(moreShown(true, [{ mark: 'todo' }])).toBe(true)
    expect(moreShown(false, [{ mark: 'todo' }, { mark: 'running' }])).toBe(true)
    expect(moreShown(false, [])).toBe(false)
  })
})

describe('remoteSteps', () => {
  it('lists Git, the agents switched on, the tools and the two steps of its own screen, in order', () => {
    const steps = remoteSteps(pc)
    expect(steps.map((s) => s.key)).toEqual(['git', 'agent:claude', 'node', 'gh', 'gh_auth', 'bypass', 'chrome_default', 'chrome_extension', 'site_sign_ins'])
    expect(stepCounts(steps)).toEqual({ done: 3, total: 9, left: 6 })
    expect(steps.find((s) => s.key === 'node')?.action).toEqual({ kind: 'run', step: 'node', word: 'Install' })
    expect(steps.find((s) => s.key === 'gh_auth')?.action).toEqual({ kind: 'run', step: 'gh_auth', word: 'Sign in' })
    expect(steps.filter((s) => s.screen).map((s) => s.key)).toEqual(['chrome_extension', 'site_sign_ins'])
  })

  it('counts marks kept here and runs there', () => {
    const runs: SetupRun[] = [{ key: 'node', step: 'node', shell: 'sh-1', state: 'running', line: '45%', started_at: 1 }]
    const steps = remoteSteps(pc, ['chrome_extension'], runs)
    expect(steps.find((s) => s.key === 'node')?.mark).toBe('running')
    expect(steps.find((s) => s.key === 'chrome_extension')?.mark).toBe('done')
    // A run of a step since done is not drawn over it.
    expect(remoteSteps(allDone, [], runs).find((s) => s.key === 'node')?.mark).toBe('done')
  })

  it('leaves out what an older Caprock there does not report, and Chrome without Claude Code', () => {
    const old: SetupReport = { ...pc, tools: undefined }
    expect(remoteSteps(old).map((s) => s.key)).toEqual(['git', 'agent:claude'])
    const noClaude: SetupReport = { ...pc, tools: pc.tools!.filter((t) => t.id !== 'bypass' && t.id !== 'chrome_default') }
    expect(remoteSteps(noClaude).some((s) => s.screen)).toBe(false)
  })

  it('brings this computer’s sign-ins instead of asking, and keeps GitLab short', () => {
    const r: SetupReport = { ...pc, tools: [
      ...pc.tools!.slice(0, 3),
      { id: 'git_identity', label: 'Git name and email', state: 'missing', detail: 'Commits there need a name.' },
      { id: 'glab', label: 'GitLab CLI', state: 'missing', detail: 'Install.', command: 'winget install --id GLab.GLab' },
      { id: 'glab_auth', label: 'Sign in to GitLab', state: 'missing', detail: 'Install the GitLab CLI first.' },
      { id: 'ssh_key', label: 'SSH key for git', state: 'missing', detail: 'An Ed25519 key.' },
      ...pc.tools!.slice(3),
    ] }
    const carry: CarryState = { auto: true, offer: { git: { name: 'Ada', email: 'ada@example.com' }, github: { host: 'github.com', user: 'octo' }, gitlab: [] }, sent: [] }
    const steps = remoteSteps(r, [], [], carry)
    const by = (k: string) => steps.find((s) => s.key === k)!
    expect(by('gh_auth')).toMatchObject({ who: 'auto', action: { kind: 'carry', what: 'github' }, after: ['gh'] })
    expect(by('git_identity')).toMatchObject({ who: 'auto', action: { kind: 'carry', what: 'git' } })
    expect(by('glab').optional).toBe(true)
    expect(by('glab_auth').optional).toBe(true)
    expect(by('ssh_key').optional).toBe(true)
    expect(by('bypass').who).toBe('you')
    // GitLab and the SSH key are not counted.
    expect(stepCounts(steps)).toEqual({ done: 3, total: 10, left: 7 })
    // Without a sign-in here, GitHub is the device code, the person's.
    expect(remoteSteps(r, [], [], { ...carry, offer: { gitlab: [] } }).find((s) => s.key === 'gh_auth')?.who).toBe('you')
    // Off in Settings: each is a click.
    expect(remoteSteps(r, [], [], { ...carry, auto: false }).find((s) => s.key === 'gh_auth')?.who).toBe('click')
    // A sign-in brought: the SSH key is made by itself after it.
    const brought = remoteSteps(r, [], [], { ...carry, sent: [{ what: 'github', host: 'github.com', detail: 'signed in', at: 1 }] })
    expect(brought.find((s) => s.key === 'ssh_key')).toMatchObject({ who: 'auto', optional: false, after: ['gh_auth'] })
    // An older Caprock there (no git_identity row) cannot take a sign-in.
    expect(remoteSteps(pc, [], [], carry).find((s) => s.key === 'gh_auth')?.who).toBe('you')
    // GitLab here: its rows are counted, and its sign-in brought.
    const gl = remoteSteps(r, [], [], { ...carry, offer: { ...carry.offer, gitlab: [{ host: 'git.example.org', user: 'ada' }] } })
    expect(gl.find((s) => s.key === 'glab_auth')).toMatchObject({ who: 'auto', action: { kind: 'carry', what: 'gitlab', host: 'git.example.org' } })
    expect(gl.find((s) => s.key === 'glab_auth')?.optional).toBeFalsy()
  })

  it('runs one step by itself at a time, each once, in order, after what it needs', () => {
    const steps = remoteSteps(pc)
    expect(nextAuto(steps, new Set())?.key).toBe('node')
    expect(nextAuto(steps, new Set(['node']))?.key).toBe('chrome_default')
    expect(nextAuto(steps, new Set(['node', 'chrome_default']))).toBeUndefined()
    const runs: SetupRun[] = [{ key: 'node', step: 'node', shell: 'sh-1', state: 'running', started_at: 1 }]
    expect(nextAuto(remoteSteps(pc, [], runs), new Set())).toBeUndefined()
    const install: SetupReport = { ...pc, agents: [{ id: 'codex', label: 'Codex', on: true, state: 'missing', step: 'install', detail: 'Not installed.', command: 'npm install -g @openai/codex' }] }
    // Codex installs with npm: after Node.js.
    expect(nextAuto(remoteSteps(install), new Set(['node']))?.key).toBe('chrome_default')
    // Its own build through caprock (Linux, no npm) does not wait for it.
    const standalone: SetupReport = { ...pc, agents: [{ ...install.agents![0]!, command: "'/home/me/.local/bin/caprock' setup install codex" }] }
    expect(remoteSteps(standalone).find((s) => s.key === 'agent:codex')?.after).toBeUndefined()
    expect(nextAuto(remoteSteps(standalone), new Set(['node']))?.key).toBe('agent:codex')
  })

  it('offers a Codex sign-in it cannot read behind More, uncounted', () => {
    const r: SetupReport = { ...pc, agents: [{ id: 'codex', label: 'Codex', on: true, state: 'unknown', step: 'signin', detail: 'Caprock cannot tell.', command: 'codex login' }] }
    const s = remoteSteps(r).find((x) => x.key === 'agent:codex')!
    expect(s).toMatchObject({ label: 'Sign in to Codex', mark: 'todo', who: 'you', optional: true, action: { kind: 'run', step: 'agent', agent: 'codex', signin: true } })
    expect(nextAuto(remoteSteps(r), new Set(['node', 'chrome_default']))).toBeUndefined()
  })

  it('makes an agent sign-in open its terminal', () => {
    const r: SetupReport = { ...pc, agents: [{ id: 'claude', label: 'Claude Code', on: true, state: 'missing', step: 'signin', detail: 'Not signed in.', command: 'claude auth login' }] }
    expect(remoteSteps(r).find((s) => s.key === 'agent:claude')?.action).toEqual({ kind: 'run', step: 'agent', agent: 'claude', word: 'Sign in', signin: true })
  })
})

type Handler = (method: string, path: string, body: unknown) => unknown

function answer(by: Handler) {
  return vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const u = new URL(String(input), 'http://x')
    const path = u.pathname.replace(/^\/v1\/m\/[^/]+/, '')
    const body = init?.body ? JSON.parse(String(init.body)) : undefined
    const out = by(init?.method ?? 'GET', path, body)
    return out === undefined ? new Response('{}', { status: 404 }) : new Response(JSON.stringify(out), { status: 200 })
  })
}

describe('Set up this computer', () => {
  afterEach(() => { cleanup(); vi.restoreAllMocks() })

  it('runs what it can there by itself, and leaves the device code to the person', async () => {
    let runs: SetupRun[] = []
    const posted: unknown[] = []
    answer((method, path, body) => {
      if (path === '/v1/setup') return pc
      if (path === '/v1/setup/runs') return { runs }
      if (path === `/v1/machines/${ID}/carry`) return { auto: true, offer: { gitlab: [] }, sent: [] }
      if (path === '/v1/setup/run' && method === 'POST') {
        posted.push(body)
        const step = (body as { step: string }).step
        if (step === 'chrome_default') return pc
        const run: SetupRun = step === 'gh_auth'
          ? { key: 'gh_auth', step: 'gh_auth', shell: 'sh-9', state: 'running', line: 'Press Enter…', code: 'AB12-CD34', started_at: 1 }
          : { key: step, step, shell: 'sh-1', state: 'finished', started_at: 1 }
        runs = [...runs.filter((r) => r.key !== run.key), run]
        return run
      }
      return undefined
    })
    render(<RemoteSetup m={{ id: ID, name: 'Win PC1' }} />)
    const section = await screen.findByRole('region', { name: 'Set up this computer' })
    await waitFor(() => expect(posted).toEqual([{ step: 'node' }, { step: 'chrome_default' }]))
    expect(section).toHaveTextContent('2 need you')
    const needs = section.querySelector('[data-remote-setup-needs]') as HTMLElement
    expect(needs.querySelector('[data-next]')).toHaveAttribute('data-remote-step', 'gh_auth')
    // Node.js finished without being done: Run again, never by itself.
    const node = section.querySelector('[data-remote-step="node"]') as HTMLElement
    await waitFor(() => expect(within(node).getByRole('button', { name: 'Run again' })).toBeInTheDocument())
    const row = section.querySelector('[data-remote-step="gh_auth"]') as HTMLElement
    fireEvent.click(within(row).getByRole('button', { name: 'Sign in' }))
    await waitFor(() => expect(row.querySelector('[data-device-code-value]')).toHaveTextContent('AB12-CD34'))
    expect(posted).toEqual([{ step: 'node' }, { step: 'chrome_default' }, { step: 'gh_auth' }])
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    fireEvent.click(within(row).getByRole('button', { name: 'Copy and open' }))
    expect(open).toHaveBeenCalledWith('https://github.com/login/device', '_blank', 'noopener')
  })

  it('brings Git and the GitHub sign-in by itself, says what went, and removes it there', async () => {
    let tools = pc.tools!.map((t) => (t.id === 'node' || t.id === 'chrome_default' ? { ...t, state: 'ok' as const, command: undefined } : t))
    tools = [...tools.slice(0, 3), { id: 'git_identity', label: 'Git name and email', state: 'missing', detail: 'none' }, ...tools.slice(3)]
    const sent: { what: string; host?: string; detail: string; at: number; removed?: number }[] = []
    const carried: unknown[] = []
    answer((method, path, body) => {
      if (path === '/v1/setup') return { ...pc, tools }
      if (path === '/v1/setup/runs') return { runs: [] }
      if (path === `/v1/machines/${ID}/carry` && method === 'GET') return { auto: true, offer: { git: { name: 'Ada', email: 'ada@example.com' }, github: { host: 'github.com', user: 'octo' }, gitlab: [] }, sent }
      if (path === `/v1/machines/${ID}/carry` && method === 'POST') {
        carried.push(body)
        const b = body as { what: string }
        const s = b.what === 'git' ? { what: 'git', detail: 'Ada <ada@example.com>', at: 1 } : { what: 'github', host: 'github.com', detail: 'signed in to github.com as octo', at: 1 }
        sent.push(s)
        tools = tools.map((t) => (t.id === (b.what === 'git' ? 'git_identity' : 'gh_auth') ? { ...t, state: 'ok' as const } : t))
        return { sent: s }
      }
      if (path === `/v1/machines/${ID}/carry/remove`) { carried.push({ remove: body }); Object.assign(sent[1]!, { removed: 2 }); return { sent: sent[1] } }
      return undefined
    })
    render(<RemoteSetup m={{ id: ID, name: 'Win PC1' }} />)
    const section = await screen.findByRole('region', { name: 'Set up this computer' })
    await waitFor(() => expect(carried).toEqual([{ what: 'github', auto: true }, { what: 'git', auto: true }]))
    const brought = await within(section).findByText('GitHub: signed in to github.com as octo, from this computer')
    expect(section).toHaveTextContent('Git: Ada <ada@example.com>, from this computer')
    fireEvent.click(within(brought.closest('li') as HTMLElement).getByRole('button', { name: 'Remove from Win PC1' }))
    await waitFor(() => expect(carried).toContainEqual({ remove: { what: 'github', host: 'github.com' } }))
  })

  it('opens an agent’s sign-in page here once it prints one, after its click', async () => {
    let runs: SetupRun[] = []
    const r: SetupReport = { ...pc, tools: pc.tools!.map((t) => ({ ...t, state: 'ok' as const, command: undefined })), agents: [{ id: 'claude', label: 'Claude Code', on: true, state: 'missing', step: 'signin', detail: 'Not signed in.', command: 'claude auth login' }] }
    answer((method, path) => {
      if (path === '/v1/setup') return r
      if (path === '/v1/setup/runs') return { runs }
      if (path === `/v1/machines/${ID}/carry`) return { auto: true, offer: { gitlab: [] }, sent: [] }
      if (path === '/v1/setup/run' && method === 'POST') {
        runs = [{ key: 'agent:claude', step: 'agent', agent: 'claude', shell: 'sh-5', state: 'running', url: 'https://claude.ai/oauth/authorize?code=true', started_at: 1 }]
        return runs[0]
      }
      return undefined
    })
    const openRemote = vi.fn()
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    render(<AppActionsContext.Provider value={{ openRemote }}><RemoteSetup m={{ id: ID, name: 'Win PC1', setup_done: ['chrome_extension', 'site_sign_ins'] }} /></AppActionsContext.Provider>)
    const section = await screen.findByRole('region', { name: 'Set up this computer' })
    const row = section.querySelector('[data-remote-step="agent:claude"]') as HTMLElement
    expect(row).toHaveAttribute('data-next', 'true')
    fireEvent.click(within(row).getByRole('button', { name: 'Sign in' }))
    await waitFor(() => expect(openRemote).toHaveBeenCalledWith(ID, 'sh-5', 'Claude Code on Win PC1'))
    await waitFor(() => expect(open).toHaveBeenCalledWith('https://claude.ai/oauth/authorize?code=true', '_blank', 'noopener'))
    expect(open).toHaveBeenCalledTimes(1)
    expect(within(row).getByRole('button', { name: 'Open sign-in page on this computer' })).toBeInTheDocument()
  })

  it('shows Codex’s one-time code here, as GitHub’s, with its page', async () => {
    let runs: SetupRun[] = []
    const r: SetupReport = { ...allDone, agents: [{ id: 'codex', label: 'Codex', on: true, state: 'missing', step: 'signin', detail: 'Not signed in.', command: 'codex login' }] }
    answer((method, path) => {
      if (path === '/v1/setup') return r
      if (path === '/v1/setup/runs') return { runs }
      if (path === `/v1/machines/${ID}/carry`) return { auto: true, offer: { gitlab: [] }, sent: [] }
      if (path === '/v1/setup/run' && method === 'POST') {
        runs = [{ key: 'agent:codex', step: 'agent', agent: 'codex', shell: 'sh-7', state: 'running', url: 'https://auth.openai.com/codex/device', code: 'ABCD-EFGH', started_at: 1 }]
        return runs[0]
      }
      return undefined
    })
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    render(<AppActionsContext.Provider value={{ openRemote: vi.fn() }}><RemoteSetup m={{ id: ID, name: 'Linux box', setup_done: ['chrome_extension', 'site_sign_ins'] }} /></AppActionsContext.Provider>)
    const section = await screen.findByRole('region', { name: 'Set up this computer' })
    const row = section.querySelector('[data-remote-step="agent:codex"]') as HTMLElement
    fireEvent.click(within(row).getByRole('button', { name: 'Sign in' }))
    await waitFor(() => expect(row.querySelector('[data-device-code-value]')).toHaveTextContent('ABCD-EFGH'))
    expect(row).toHaveTextContent('Enter this code on the sign-in page')
    // The device page, not a "paste the code into the terminal" page.
    expect(row.querySelector('[data-sign-in-page]')).toBeNull()
    open.mockClear()
    fireEvent.click(within(row).getByRole('button', { name: 'Copy and open' }))
    expect(open).toHaveBeenCalledWith('https://auth.openai.com/codex/device', '_blank', 'noopener')
  })

  it('says why Codex’s sign-in fell back to its browser’s', async () => {
    const runs: SetupRun[] = [{ key: 'agent:codex', step: 'agent', agent: 'codex', shell: 'sh-7', state: 'running', url: 'https://auth.openai.com/oauth/authorize?x=1', note: 'This Codex is too old to sign in by code.', started_at: 1 }]
    const r: SetupReport = { ...allDone, agents: [{ id: 'codex', label: 'Codex', on: true, state: 'missing', step: 'signin', detail: 'Not signed in.', command: 'codex login' }] }
    answer((_m, path) => (path === '/v1/setup' ? r : path === '/v1/setup/runs' ? { runs } : undefined))
    render(<RemoteSetup m={{ id: ID, name: 'Linux box', setup_done: ['chrome_extension', 'site_sign_ins'] }} />)
    const section = await screen.findByRole('region', { name: 'Set up this computer' })
    await waitFor(() => expect(section.querySelector('[data-sign-in-note]')).toHaveTextContent('too old'))
    expect(section.querySelector('[data-device-code]')).toBeNull()
    expect(section.querySelector('[data-sign-in-page]')).not.toBeNull()
  })

  it('opens a run’s shell as a tab here with Show output', async () => {
    const runs: SetupRun[] = [{ key: 'node', step: 'node', shell: 'sh-3', state: 'running', line: '██ 45%', started_at: 1 }]
    answer((_m, path) => (path === '/v1/setup' ? pc : path === '/v1/setup/runs' ? { runs } : undefined))
    const openRemote = vi.fn()
    render(<AppActionsContext.Provider value={{ openRemote }}><RemoteSetup m={{ id: ID, name: 'Win PC1' }} /></AppActionsContext.Provider>)
    const section = await screen.findByRole('region', { name: 'Set up this computer' })
    await waitFor(() => expect(section.querySelector('[data-remote-step="node"]')).toHaveAttribute('data-mark', 'running'))
    const row = section.querySelector('[data-remote-step="node"]') as HTMLElement
    expect(row).toHaveTextContent('██ 45%')
    fireEvent.click(within(row).getByRole('button', { name: 'Show output' }))
    expect(openRemote).toHaveBeenCalledWith(ID, 'sh-3', 'Node.js on Win PC1')
  })

  it('shows Claude Code’s warning before accepting it there', async () => {
    const posted: string[] = []
    answer((method, path) => {
      if (path === '/v1/setup') return pc
      if (path === '/v1/setup/runs') return { runs: [] }
      if (path === '/v1/claude/bypass-consent' && method === 'POST') { posted.push(path); return { accepted: true } }
      return undefined
    })
    render(<RemoteSetup m={{ id: ID, name: 'Win PC1' }} />)
    const section = await screen.findByRole('region', { name: 'Set up this computer' })
    const row = section.querySelector('[data-remote-step="bypass"]') as HTMLElement
    await waitFor(() => expect(within(row).getByRole('button', { name: 'Read and accept' })).toBeInTheDocument())
    fireEvent.click(within(row).getByRole('button', { name: 'Read and accept' }))
    expect(within(row).getByRole('note', { name: 'Bypass consent' })).toHaveTextContent('First bypass session on Win PC1')
    expect(posted).toEqual([])
    fireEvent.click(within(row).getByRole('button', { name: 'Accept' }))
    await waitFor(() => expect(posted).toEqual(['/v1/claude/bypass-consent']))
  })

  it('marks a step of its own screen done here', async () => {
    const patched: unknown[] = []
    answer((method, path, body) => {
      if (path === '/v1/setup') return pc
      if (path === '/v1/setup/runs') return { runs: [] }
      if (method === 'PATCH' && path.startsWith('/v1/machines/')) { patched.push(body); return { id: ID, name: 'Win PC1' } }
      return undefined
    })
    render(<RemoteSetup m={{ id: ID, name: 'Win PC1', setup_done: ['site_sign_ins'] }} />)
    const section = await screen.findByRole('region', { name: 'Set up this computer' })
    expect(section).toHaveTextContent("Needs Win PC1's own screen")
    const row = section.querySelector('[data-remote-step="chrome_extension"]') as HTMLElement
    await waitFor(() => expect(within(row).getByRole('button', { name: 'Done there' })).toBeInTheDocument())
    fireEvent.click(within(row).getByRole('button', { name: 'Done there' }))
    await waitFor(() => expect(patched).toEqual([{ setup_done: ['site_sign_ins', 'chrome_extension'] }]))
  })

  it('folds to one line when all is done, and says nothing for an older Caprock', async () => {
    answer((_m, path) => (path === '/v1/setup' ? allDone : path === '/v1/setup/runs' ? { runs: [] } : undefined))
    const { unmount } = render(<RemoteSetup m={{ id: ID, name: 'Win PC1', setup_done: ['chrome_extension', 'site_sign_ins'] }} />)
    const line = await screen.findByRole('button', { name: /Set up · all done/ })
    expect(screen.queryByRole('region', { name: 'Set up this computer' })).toBeNull()
    fireEvent.click(line)
    expect(screen.getByRole('region', { name: 'Set up this computer' })).toHaveTextContent('9 of 9 done')
    unmount()
    vi.restoreAllMocks()
    answer(() => undefined)
    const { container } = render(<RemoteSetup m={{ id: ID, name: 'Win PC1' }} />)
    await new Promise((r) => setTimeout(r, 20))
    expect(container).toBeEmptyDOMElement()
  })
})
