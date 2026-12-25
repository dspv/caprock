import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { RemoteSetup, moreShown } from './RemoteSetup'
import { AppActionsContext, type SetupReport } from '@/lib/setup'
import { byHand, mergePlan, nextAuto, ownNeeds, remoteSteps, saidSetupWord, setupAsks, setupGroups, setupWord, stepCounts, stepStatus, type CarryState, type SetupRun } from '@/lib/remotesetup'
import type { JoinProgress, JoinStep } from '@/lib/machines'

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

  it('runs nothing by itself where only Caprock was to be put (ADR-133)', () => {
    const steps = byHand(remoteSteps(pc))
    expect(nextAuto(steps, new Set())).toBeUndefined()
    expect(steps.find((s) => s.key === 'node')).toMatchObject({ who: 'click', mark: 'todo', action: { kind: 'run' } })
    // Nothing is under way, so the sidebar does not say it is.
    expect(setupWord(steps.filter((s) => s.who !== 'you'))).toBe('')
    expect(setupWord(remoteSteps(pc).filter((s) => s.who !== 'you'))).toBe('setting up')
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

// The owner's brand-new MacBook (M5, 2026-12-17), linked from his main Mac:
// Command Line Tools there already, Homebrew not; Claude Code installed into
// ~/.local/bin, which a terminal's PATH does not carry yet.
const newMac: SetupReport = {
  os: 'darwin',
  items: [
    { key: 'git', state: 'ok', label: 'Git', detail: 'Installed.' },
    { key: 'agent', state: 'missing', label: 'Agents', detail: 'Claude Code is installed, but terminals cannot find it.' },
  ],
  agents: [{ id: 'claude', label: 'Claude Code', on: true, state: 'missing', step: 'path', action: 'path', detail: 'Installed, but terminals cannot find it.', command: "grep -qsxF 'x' ~/.zshrc || echo 'x' >> ~/.zshrc" }],
  tools: [
    { id: 'node', label: 'Node.js', state: 'missing', detail: 'Waits for Homebrew, then installs by itself.', needs: 'homebrew' },
    { id: 'gh', label: 'GitHub CLI', state: 'missing', detail: 'Waits for Homebrew, then installs by itself.', needs: 'homebrew' },
    { id: 'gh_auth', label: 'Sign in to GitHub', state: 'missing', detail: 'Waits for the GitHub CLI.', needs: 'gh' },
    { id: 'git_identity', label: 'Git name and email', state: 'missing', detail: 'Commits there need a name.' },
    { id: 'glab', label: 'GitLab CLI', state: 'missing', detail: 'Waits for Homebrew, then installs by itself.', needs: 'homebrew' },
    { id: 'glab_auth', label: 'Sign in to GitLab', state: 'missing', detail: 'Waits for the GitLab CLI.', needs: 'glab' },
    { id: 'bypass', label: 'Bypass warning', state: 'missing', detail: 'Claude Code asks once.' },
    { id: 'chrome_default', label: 'Claude in Chrome on by default', state: 'ok', detail: 'On.' },
  ],
}
const macCarry: CarryState = { auto: true, offer: { git: { name: 'Ada', email: 'ada@example.com' }, github: { host: 'github.com', user: 'octo' }, gitlab: [{ host: 'gitlab.com', user: 'ada' }] }, sent: [] }

describe('a brand-new Mac', () => {
  it('waits, calmly, for Homebrew and for each step’s own prerequisite', () => {
    const steps = remoteSteps(newMac, [], [], macCarry)
    const by = (k: string) => steps.find((s) => s.key === k)!
    expect(by('node')).toMatchObject({ waits: 'homebrew', who: 'auto', detail: 'Waits for Homebrew' })
    expect(by('gh').waits).toBe('homebrew')
    expect(by('glab').waits).toBe('homebrew')
    expect(by('gh_auth')).toMatchObject({ waits: 'gh', detail: 'Waits for the GitHub CLI' })
    expect(by('glab_auth').waits).toBe('glab')
    // Homebrew is ONE thing the person does, however many steps wait for it.
    expect(ownNeeds(steps)).toEqual(['homebrew'])
    const g = setupGroups(steps)
    expect(g.needs.map((s) => s.key)).toEqual(['bypass'])
    expect(g.auto.map((s) => s.key).indexOf('gh_auth')).toBeGreaterThan(g.auto.map((s) => s.key).indexOf('gh'))
    // None of them runs before its prerequisite; the PATH step and Git's name do.
    const order: string[] = []
    const tried = new Set<string>()
    for (let s = nextAuto(steps, tried); s; s = nextAuto(steps, tried)) { order.push(s.key); tried.add(s.key) }
    expect(order).toEqual(['agent:claude', 'git_identity'])
  })

  it('waits for Apple’s window, then for Git, with Git’s name after it', () => {
    const r: SetupReport = { ...newMac, items: [{ key: 'git', state: 'missing', label: 'Git', detail: 'Install opens Apple’s installer.', command: 'xcode-select --install', needs: 'command_line_tools' }] }
    const steps = remoteSteps(r, [], [], macCarry)
    expect(steps.find((s) => s.key === 'git')).toMatchObject({ waits: 'command_line_tools', action: undefined })
    expect(steps.find((s) => s.key === 'git_identity')?.waits).toBe('git')
    expect(ownNeeds(steps)).toEqual(['command_line_tools', 'homebrew'])
    // From an older Caprock there: the run's own words say Apple's window opened.
    const old: SetupReport = { ...r, items: [{ ...r.items[0]!, needs: undefined }] }
    const runs: SetupRun[] = [{ key: 'git', step: 'git', shell: 'sh-1', state: 'finished', line: 'xcode-select: note: install requested for command line developer tools', started_at: 1 }]
    expect(remoteSteps(old, [], runs, macCarry).find((s) => s.key === 'git')?.waits).toBe('command_line_tools')
  })

  it('runs Claude Code’s PATH step after its install, never calling a working install failed', () => {
    // The install ran and ended; the row is now at its PATH step.
    const runs: SetupRun[] = [{ key: 'agent:claude', step: 'agent', agent: 'claude', stage: 'install', shell: 'sh-2', state: 'finished', line: '✅ Installation complete!', started_at: 1, finished_at: 2 }]
    const steps = remoteSteps(newMac, [], runs, macCarry)
    const claude = steps.find((s) => s.key === 'agent:claude')!
    expect(claude.run).toBeUndefined()
    expect(claude.detail).toBe('Installed. Next its folder goes on the PATH there, so terminals find it.')
    expect(nextAuto(steps, new Set())?.key).toBe('agent:claude')
    const st = stepStatus(claude, 'MBP-M5')
    expect(st.failed).toBe(false)
    expect(st.text).not.toMatch(/Finished|✅|Installation complete/)
  })

  it('tries again by itself a sign-in that failed only for want of its CLI, once the CLI is there', () => {
    const gotGh: SetupReport = { ...newMac, tools: newMac.tools!.map((t) => (t.id === 'gh' ? { ...t, state: 'ok' as const, needs: undefined, detail: 'Installed.' } : t.id === 'gh_auth' ? { ...t, needs: undefined, command: 'gh auth login --web' } : t)) }
    const failed = { ...macCarry, sent: [{ what: 'github' as const, host: 'github.com', detail: '', at: 1, error: 'gh auth login: gh is not installed here: executable file not found in $PATH' }] }
    const steps = remoteSteps(gotGh, [], [], failed)
    const gh = steps.find((s) => s.key === 'gh_auth')!
    expect(gh.waits).toBeUndefined()
    expect(stepStatus(gh, 'MBP-M5')).toMatchObject({ failed: false, text: 'Runs again by itself on MBP-M5…' })
    expect(nextAuto(steps, new Set(['agent:claude', 'git_identity']))?.key).toBe('gh_auth')
    // A failure of its own stays behind Run again.
    const own = { ...macCarry, sent: [{ ...failed.sent[0]!, error: 'gh: HTTP 401' }] }
    expect(nextAuto(remoteSteps(gotGh, [], [], own), new Set(['agent:claude', 'git_identity']))?.key).toBeUndefined()
  })

  it('never shows a sign-in brought there as open beside its ✓ line', () => {
    const brought = { ...macCarry, sent: [{ what: 'gitlab' as const, host: 'gitlab.com', detail: 'signed in to gitlab.com as ada', at: 1 }] }
    const r: SetupReport = { ...newMac, tools: newMac.tools!.map((t) => (t.id === 'glab' ? { ...t, state: 'ok' as const, needs: undefined } : t.id === 'glab_auth' ? { ...t, needs: undefined } : t)) }
    expect(remoteSteps(r, [], [], brought).find((s) => s.key === 'glab_auth')?.mark).toBe('done')
    // Signed out there again: open, for Bring from here.
    const removed = { ...brought, sent: [{ ...brought.sent[0]!, removed: 2 }] }
    expect(remoteSteps(r, [], [], removed).find((s) => s.key === 'glab_auth')?.mark).toBe('todo')
  })

  it('feeds the key’s setup into the same rows: one list, live state first', () => {
    const live = remoteSteps({ ...newMac, tools: [...newMac.tools!, { id: 'python', label: 'Python', state: 'missing', detail: 'Waits for Homebrew, then installs by itself.', needs: 'homebrew' }] }, [], [], macCarry)
    const plan: JoinStep[] = [
      { id: 'tool:git', kind: 'tool', label: 'Git', state: 'failed', detail: 'Not installed: xcode-select: note: x' },
      { id: 'tool:gh', kind: 'tool', label: 'GitHub CLI', state: 'running' },
      { id: 'tool:python', kind: 'tool', label: 'Python', state: 'pending', waits: 'homebrew' },
      { id: 'sign_in:github', kind: 'sign_in', label: 'GitHub sign-in', state: 'pending', waits: 'gh' },
      { id: 'sign_in:gitlab:gitlab.com', kind: 'sign_in', label: 'GitLab sign-in (gitlab.com)', state: 'pending', waits: 'glab' },
      { id: 'repo:1', kind: 'repo', label: 'Clone app', state: 'pending', waits: 'git' },
      { id: 'bypass', kind: 'bypass', label: 'Bypass', state: 'skipped' },
    ]
    const steps = mergePlan(live, plan)
    const by = (k: string) => steps.find((s) => s.key === k)!
    // Done there stays done, whatever the plan last said of it.
    expect(by('git').mark).toBe('done')
    expect(by('gh').mark).toBe('running')
    // A plan's tick counts Python, which the page alone keeps behind More.
    expect(by('python').optional).toBe(false)
    expect(by('glab_auth').waits).toBe('glab')
    // A clone only the plan has: one row of its own, never run from here.
    expect(by('repo:1')).toMatchObject({ fromPlan: true, waits: 'git' })
    expect(by('repo:1').action).toBeUndefined()
    // One row per step: no key twice.
    expect(new Set(steps.map((s) => s.key)).size).toBe(steps.length)
    expect(steps.filter((s) => s.key === 'gh_auth')).toHaveLength(1)
    // A plan's failure of its own is offered again, in plain words.
    const failed = mergePlan(remoteSteps({ ...newMac, items: [{ key: 'git', state: 'missing', label: 'Git', detail: '', command: 'xcode-select --install' }] }, [], [], macCarry), plan).find((s) => s.key === 'git')!
    expect(stepStatus(failed, 'M5')).toMatchObject({ failed: true })
    expect(mergePlan(live, undefined)).toEqual(live)
  })

  it('puts the plan’s terminal and cloud ticks on the card’s two copy rows, the clouds as one', () => {
    const carry: CarryState = { ...macCarry, offer: { ...macCarry.offer!,
      terminal: { oh_my_zsh: true, plugins: [], dotfiles: ['.zshrc'], secrets: [], fonts: [], iterm2: false },
      cloud: [{ provider: 'aws', label: 'AWS', profiles: ['default'], files: [] }, { provider: 'hcloud', label: 'Hetzner Cloud', profiles: ['p'], files: [] }] } }
    const live = remoteSteps(newMac, [], [], carry)
    // Alone, the page keeps them behind More.
    expect(live.filter((s) => s.key.startsWith('copy:')).every((s) => s.optional)).toBe(true)
    const plan: JoinStep[] = [
      { id: 'copy:terminal', kind: 'copy', label: 'Terminal like this one', state: 'ok' },
      { id: 'copy:aws', kind: 'copy', label: 'AWS profiles', state: 'ok' },
      { id: 'copy:hcloud', kind: 'copy', label: 'Hetzner Cloud profiles', state: 'pending' },
    ]
    const steps = mergePlan(live, plan)
    const by = (k: string) => steps.find((s) => s.key === k)!
    expect(by('copy:terminal')).toMatchObject({ mark: 'done', optional: false })
    // One cloud still to go: the one row is not done yet.
    expect(by('copy:cloud')).toMatchObject({ mark: 'todo', optional: false })
    expect(steps.some((s) => s.key === 'copy:aws' || s.key === 'copy:hcloud')).toBe(false)
    expect(new Set(steps.map((s) => s.key)).size).toBe(steps.length)
    expect(setupGroups(steps).auto.map((s) => s.key)).toEqual(expect.arrayContaining(['copy:terminal', 'copy:cloud']))
    const all = mergePlan(live, plan.map((p) => ({ ...p, state: 'ok' as const })))
    expect(all.find((s) => s.key === 'copy:cloud')?.mark).toBe('done')
  })

  it('gives the sidebar the card’s own word: who is waited on, else setting up, else nothing', () => {
    const live = remoteSteps(newMac, [], [], macCarry)
    // Homebrew and the agent's own step are the person's: the same words as the card's header.
    expect(setupWord(live)).toBe('2 need you')
    expect(setupAsks(live)).toBe(2)
    const brewed = live.map((s) => (s.who === 'you' || s.screen ? { ...s, mark: 'done' as const } : { ...s, waits: undefined }))
    expect(setupWord(brewed)).toBe('setting up')
    const done = brewed.map((s) => ({ ...s, mark: 'done' as const }))
    expect(setupWord(done)).toBe('')
    // A clone runs from the key's setup: it clones, it does not install.
    const clone = mergePlan(live, [{ id: 'repo:1', kind: 'repo', label: 'Clone app', state: 'running' }]).find((s) => s.key === 'repo:1')!
    expect(stepStatus(clone, 'M5').text).toBe('Cloning on M5…')
  })

  it('says a run’s outcome in plain words, never its raw output', () => {
    const base = { key: 'node', label: 'Node.js', detail: '', mark: 'todo' as const, who: 'auto' as const, action: { kind: 'run' as const, step: 'node', word: 'Install' } }
    const run = (line: string, extra: Partial<SetupRun> = {}): SetupRun => ({ key: 'node', step: 'node', shell: 'sh-1', state: 'finished', line, started_at: 1, ...extra })
    expect(stepStatus({ ...base, run: run('dimas@DimaSs-MacBook-Pro ~ %') }, 'MBP', false, 99_999).text).toBe('Did not finish. Show output has what it printed.')
    expect(stepStatus({ ...base, run: run('xcode-select: note: install requested for command line developer tools') }, 'MBP', false, 99_999).text).toBe('Waits for you: click Install in the Command Line Tools window on MBP.')
    // Just ended: that computer may not have caught up; no Run again yet.
    const fresh = stepStatus({ ...base, run: run('\x1b[32m✅ Installation complete!\x1b[0m', { finished_at: 1000 }) }, 'MBP', false, 2000)
    expect(fresh).toMatchObject({ checking: true, failed: false, text: 'Checking it on MBP…' })
    expect(stepStatus({ ...base, mark: 'running', run: run('dimas@DimaSs-MacBook-Pro ~ %', { state: 'running' }) }, 'MBP').text).toBe('Installing on MBP…')
    expect(stepStatus({ ...base, waits: 'homebrew' }, 'MBP')).toMatchObject({ waiting: true, failed: false, text: 'Waits for Homebrew' })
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

  it('with a key’s setup, is one card: "Setting up <name>", one bar, the plan’s own steps in the same list', async () => {
    answer((_method, path) => {
      if (path === '/v1/setup') return newMac
      if (path === '/v1/setup/runs') return { runs: [] }
      if (path === `/v1/machines/${ID}/carry`) return macCarry
      return undefined
    })
    const plan = { done: false, waiting: true, needs: ['homebrew'], steps: [
      { id: 'tool:git', kind: 'tool', label: 'Git', state: 'ok' },
      { id: 'tool:gh', kind: 'tool', label: 'GitHub CLI', state: 'pending', waits: 'homebrew' },
      { id: 'repo:1', kind: 'repo', label: 'Clone app', state: 'pending', waits: 'git' },
    ] } as JoinProgress
    render(<RemoteSetup m={{ id: ID, name: 'MBP-M5' }} plan={plan} held={['gh']} />)
    const section = await screen.findByRole('region', { name: 'Setting up MBP-M5' })
    expect(screen.getAllByRole('region')).toHaveLength(1)
    expect(section.querySelectorAll('[role="progressbar"]')).toHaveLength(1)
    expect(section).toHaveTextContent('It runs on MBP-M5 by itself — you can switch tabs or close this.')
    expect(section.querySelector('[data-remote-setup-needs]')).toHaveTextContent('On MBP-M5: install Homebrew')
    expect(section.querySelectorAll('[data-remote-step="gh"]')).toHaveLength(1)
    expect(section.querySelector('[data-remote-step="repo:1"]')).toHaveAttribute('data-waits', 'git')
    // The sidebar reads the card's own word, from these rows.
    await waitFor(() => expect(saidSetupWord(ID)).toMatch(/need/))
    expect(section.querySelector('[data-remote-setup-count]')!.textContent).toContain(`· ${saidSetupWord(ID)}`)
  })

  it('a step for later on its own screen: the to-do icon until ticked; once ticked a check and Undo, never "Not yet"', async () => {
    answer((_method, path) => {
      if (path === '/v1/setup') return newMac
      if (path === '/v1/setup/runs') return { runs: [] }
      if (path === `/v1/machines/${ID}/carry`) return macCarry
      return undefined
    })
    render(<RemoteSetup m={{ id: ID, name: 'MBP-M5', setup_done: ['site_sign_ins'] }} />)
    const section = await screen.findByRole('region', { name: 'Set up this computer' })
    const ext = section.querySelector('[data-remote-step="chrome_extension"]') as HTMLElement
    const signins = section.querySelector('[data-remote-step="site_sign_ins"]') as HTMLElement
    expect(within(ext).getByLabelText('to do')).toBeInTheDocument()
    expect(within(ext).queryByRole('button', { name: 'Undo' })).toBeNull()
    expect(within(signins).getByLabelText('done')).toBeInTheDocument()
    expect(within(signins).getByRole('button', { name: 'Undo' })).toBeInTheDocument()
    expect(section).not.toHaveTextContent('Not yet')
  })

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
    // Its live output stays behind Show output: the row says what it does.
    expect(row).toHaveTextContent('Installing on Win PC1…')
    expect(row).not.toHaveTextContent('45%')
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
    expect(section).toHaveTextContent("Later, on Win PC1's own screen")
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
