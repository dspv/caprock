/**
 * Set up a linked computer from this one (issue #1088, variant A of the
 * mockup the owner picked on 2026-11-26; by itself since 2026-11-29,
 * ADR-113): the Windows PC's page lists what it still needs and runs what it
 * can there by itself, one step at a time — Node.js installs (its output
 * behind Show output), this computer's GitHub sign-in and Git name and email are
 * brought there and said in one line each, with Remove, and Claude in
 * Chrome's setting is turned on. What is left is the person's: Claude Code's
 * bypass warning, read and accepted here (Needs you), and the steps of its
 * own screen, marked done by hand. The sidebar says how many are left.
 *
 * The computer and this computer's carry routes are answered at the page:
 * nothing reaches a relay, nothing is installed or signed in, and the shared
 * stand's settings are never written.
 *
 * With CAPROCK_SHOTS_DIR set it photographs the section, light and dark.
 */
import path from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test, noPhonesThere } from './fixtures'

const shotsDir = process.env.CAPROCK_SHOTS_DIR ? path.resolve(process.env.CAPROCK_SHOTS_DIR) : ''
const WIN = 'winPC1000000000000000000000000000000000000AB'
const json = (b: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(b) })

type Tool = { id: string; label: string; state: string; detail: string; command?: string }

async function shoot(page: Page, name: string) {
  if (!shotsDir) return
  for (const theme of ['dark', 'light'] as const) {
    await page.emulateMedia({ colorScheme: theme })
    await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme)
    await page.waitForTimeout(150)
    await page.screenshot({ path: path.join(shotsDir, `remote-setup-${name}-${theme}.png`) })
  }
}

test('A linked Windows PC sets itself up from its page; only the bypass warning needs the person', async ({ app, page }) => {
  test.setTimeout(60_000)
  const now = Date.now()
  let setupDone: string[] = ['site_sign_ins']
  const machines = () => [{ id: WIN, name: 'Win PC1', relay: 'wss://relay.invalid', added_at: now, status: 'online', kind: 'machine', role: 'controller', version: '0.198.0', last_seen: now, streams: 0, setup_done: setupDone }]
  const tools: Tool[] = [
    { id: 'node', label: 'Node.js', state: 'missing', detail: 'npm and the agents installed with it use it. Install runs winget there; Windows may ask for an administrator on that PC\'s own screen.', command: 'winget install --id OpenJS.NodeJS.LTS -e --source winget --accept-package-agreements --accept-source-agreements' },
    { id: 'gh', label: 'GitHub CLI', state: 'ok', detail: 'Installed.' },
    { id: 'gh_auth', label: 'Sign in to GitHub', state: 'missing', detail: 'By a one-time code you enter on GitHub from this computer; Git there uses the same sign-in.', command: 'gh auth login --web --hostname github.com --git-protocol https' },
    { id: 'git_identity', label: 'Git name and email', state: 'missing', detail: 'Commits there need a name and an email: brought from this computer\'s Git.' },
    { id: 'glab', label: 'GitLab CLI', state: 'missing', detail: 'Agents open merge requests with it.', command: 'winget install --id GLab.GLab -e --source winget' },
    { id: 'glab_auth', label: 'Sign in to GitLab', state: 'missing', detail: 'Install the GitLab CLI first.' },
    { id: 'ssh_key', label: 'SSH key for git', state: 'missing', detail: 'An Ed25519 key made there and added to GitHub or GitLab, for git over SSH.' },
    { id: 'bypass', label: 'Bypass warning', state: 'missing', detail: 'Claude Code asks once before its first session in Bypass; accept it here so a start from this computer is not stopped there.' },
    { id: 'chrome_default', label: 'Claude in Chrome on by default', state: 'missing', detail: 'Claude Code\'s /chrome setting "Enabled by default": sessions there connect to Chrome when they start.' },
  ]
  const tool = (id: string) => tools.find((t) => t.id === id)!
  const setup = () => ({
    os: 'windows',
    items: [
      { key: 'git', state: 'ok', label: 'Git', detail: 'Installed.' },
      { key: 'agent', state: 'ok', label: 'Agents', detail: 'Claude Code ready.' },
      { key: 'link', state: 'ok', label: 'Link to your laptop', detail: 'MacBook can start agents here.' },
      { key: 'project', state: 'ok', label: 'Projects here', detail: '2 projects.', optional: true },
    ],
    agents: [{ id: 'claude', label: 'Claude Code', on: true, state: 'ok', detail: 'Signed in. Ready.' }],
    tools,
  })
  const runs: Record<string, { state: string; [k: string]: unknown }> = {}
  const asked: string[] = []
  const sent: { what: string; host?: string; detail: string; at: number; removed?: number }[] = []

  await page.route(/\/v1\/machines(\?.*)?$/, (r) => r.request().method() === 'GET' ? r.fulfill(json({ machines: machines() })) : r.fallback())
  await page.route(/\/v1\/machines\/[^/]+$/, (r) => {
    if (r.request().method() !== 'PATCH') return r.fallback()
    setupDone = (r.request().postDataJSON() as { setup_done: string[] }).setup_done
    asked.push(`PATCH machine ${setupDone.join(',')}`)
    return r.fulfill(json(machines()[0]))
  })
  // This computer's side of bringing sign-ins: it has a Git identity and a
  // GitHub CLI signed in as octo, and no GitLab.
  await page.route(/\/v1\/machines\/[^/]+\/carry(\/remove)?$/, (r) => {
    const method = r.request().method()
    if (r.request().url().endsWith('/remove')) {
      asked.push('remove github')
      sent.find((x) => x.what === 'github')!.removed = Date.now()
      return r.fulfill(json({ sent: sent.find((x) => x.what === 'github') }))
    }
    if (method === 'GET') return r.fulfill(json({ auto: true, offer: { git: { name: 'Ada Lovelace', email: 'ada@example.com' }, github: { host: 'github.com', user: 'octo' }, gitlab: [] }, sent }))
    const { what, auto } = r.request().postDataJSON() as { what: string; auto?: boolean }
    asked.push(`carry ${what}${auto ? ' (by itself)' : ''}`)
    const s = what === 'git' ? { what, detail: 'Ada Lovelace <ada@example.com>', at: now }
      : what === 'ssh_key' ? { what, detail: '~/.ssh/id_ed25519, added to GitHub', at: now }
        : { what, host: 'github.com', detail: 'signed in to github.com as octo', at: now }
    sent.push(s)
    tool(what === 'git' ? 'git_identity' : what === 'ssh_key' ? 'ssh_key' : 'gh_auth').state = 'ok'
    return r.fulfill(json({ sent: s }))
  })
  await page.route(/\/v1\/machines\/sessions$/, (r) => r.fulfill(json({ machines: [{ id: WIN, name: 'Win PC1', status: 'online', at: now, sessions: [] }] })))
  await page.route(/\/v1\/m\/[^/]+\//, (r) => {
    const u = new URL(r.request().url())
    const p = u.pathname.replace(/^\/v1\/m\/[^/]+/, '')
    const method = r.request().method()
    if (p === '/v1/setup') return r.fulfill(json(setup()))
    if (p === '/v1/setup/runs') return r.fulfill(json({ runs: Object.values(runs) }))
    if (p === '/v1/setup/run' && method === 'POST') {
      const { step } = r.request().postDataJSON() as { step: string }
      asked.push(`run ${step}`)
      if (step === 'chrome_default') {
        tool('chrome_default').state = 'ok'
        return r.fulfill(json(setup()))
      }
      if (step === 'node') runs.node = { key: 'node', step: 'node', shell: 'sh-node', state: 'running', line: 'Downloading https://nodejs.org/dist/v24.12.0/node-v24.12.0-x64.msi  ██████████▌  42%', started_at: now }
      return r.fulfill(json(runs[step]))
    }
    if (p === '/v1/claude/bypass-consent' && method === 'POST') {
      asked.push('consent')
      tool('bypass').state = 'ok'
      return r.fulfill(json({ accepted: true }))
    }
    if (p === '/v1/status') return r.fulfill(json({ version: '0.198.0', claude_bypass_accepted: tool('bypass').state === 'ok' }))
    if (p === '/v1/resources') return r.fulfill(json({ at: now, sessions: [], machine: { cpus: 16, mem_total: 32 * 2 ** 30, mem_available: 18 * 2 ** 30 } }))
    if (p === '/v1/sessions') return r.fulfill(json([]))
    if (p === '/v1/saved-prompts') return r.fulfill(json({ items: [], max: 50 }))
    if (p === '/v1/shells') return r.fulfill(json({ shells: [{ id: 'sh-node', cwd: 'C:\\Users\\me', command: 'pwsh', started_at: now, survives_restart: true, internal: true, kind: 'shell', program: 'winget' }] }))
    // Anything else the shell's view reads, the stand's own daemon answers;
    // nothing else is written.
    if (method !== 'GET') return r.fulfill(json({ error: 'not in this test' }, 404))
    u.pathname = p
    return r.continue({ url: u.toString() })
  })
  // Its live socket and the shell's terminal: accepted, quiet.
  await noPhonesThere(page)
  await page.routeWebSocket(/\/v1\/m\//, () => {})
  await page.setViewportSize({ width: 1440, height: 900 })
  await app.open()

  // The sidebar says who is waited on, in the card's own words (the sign-in and the warning are the person's).
  const row = page.locator(`[data-machine-rows] [data-machine-row="${WIN}"]`)
  await expect(row.locator('[data-machine-row-setup]')).toHaveText(/^\d+ needs? you$/)
  await row.locator('[data-machine-row-open]').click()

  // Node.js: run there by itself as the page opens, the row says the last line.
  const section = page.getByRole('region', { name: 'Set up this computer' })
  const node = section.locator('[data-remote-step="node"]')
  await expect(node).toHaveAttribute('data-mark', 'running')
  // Its live output stays behind Show output; the row says what it does.
  await expect(node.locator('[data-remote-step-detail]')).toHaveText('Installing on Win PC1…')
  expect(asked).toEqual(['run node'])
  await shoot(page, 'running')

  // Show output: the shell there, in a tab of its own.
  await node.getByRole('button', { name: 'Show output' }).click()
  await expect(page.locator('[data-remote-tab]').filter({ hasText: 'Node.js on Win PC1' })).toBeVisible()
  await expect(page.frameLocator('[data-remote-pane="sh-node"] iframe').locator('[data-machine-shell="sh-node"]')).toBeAttached()

  // Node.js done there: the rest goes by itself, one at a time — the GitHub
  // sign-in and the Git identity brought from here, an SSH key made there and
  // added to GitHub, Chrome's setting on. The GitLab CLI waits behind More.
  runs.node!.state = 'finished'
  tool('node').state = 'ok'
  await row.locator('[data-machine-row-open]').click()
  await expect.poll(() => asked, { timeout: 20_000 }).toEqual(['run node', 'carry github (by itself)', 'carry git (by itself)', 'carry ssh_key (by itself)', 'run chrome_default'])
  const brought = section.locator('[data-remote-setup-brought]')
  await expect(brought).toContainText('GitHub: signed in to github.com as octo, from this computer')
  await expect(brought).toContainText('Git: Ada Lovelace <ada@example.com>, from this computer')
  await expect(brought).toContainText('SSH key: ~/.ssh/id_ed25519, added to GitHub')

  // What is left is the person's: the bypass warning, next, and its own screen.
  const needs = section.locator('[data-remote-setup-needs]')
  await expect(needs.locator('[data-next]')).toHaveAttribute('data-remote-step', 'bypass')
  await expect(section.locator('[data-remote-setup-count]')).toContainText('1 needs you')
  // GitLab waits behind More: this computer has none.
  await expect(section.locator('[data-remote-setup-more]')).toContainText('GitLab CLI')
  await shoot(page, 'page')

  // The bypass warning, read here and accepted there.
  const bypass = section.locator('[data-remote-step="bypass"]')
  await bypass.getByRole('button', { name: 'Read and accept' }).click()
  await expect(bypass.getByRole('note', { name: 'Bypass consent' })).toContainText('First bypass session on Win PC1')
  await shoot(page, 'bypass')
  await bypass.getByRole('button', { name: 'Accept', exact: true }).click()
  // A done step leaves the list for the one "N done" line (2026-11-29), and
  // is there, ticked, when that line is opened.
  await expect(bypass).toHaveCount(0)
  await section.locator('[data-remote-setup-done-toggle]').click()
  await expect(bypass).toHaveAttribute('data-mark', 'done')

  // The GitHub sign-in, removed there again from here.
  await section.getByRole('button', { name: 'Remove from Win PC1' }).click()
  await expect.poll(() => asked).toContain('remove github')
  await expect(brought).toContainText('GitHub: signed out there')

  // Its own screen: marked done here, the last step; the list folds to one line.
  const ext = section.locator('[data-remote-step="chrome_extension"]')
  await ext.getByRole('button', { name: 'Done there' }).click()
  await expect.poll(() => asked).toContain('PATCH machine site_sign_ins,chrome_extension')
  await expect(page.locator('[data-remote-setup="done"]')).toContainText('Set up · all done')


})

// The owner's brand-new MacBook (M5, 2026-12-17), set up through Caprock from
// nothing: no Command Line Tools, no Homebrew. One ordered path — the
// person's two steps numbered at the top, everything else grey and waiting,
// running by itself as each need appears — and never a raw prompt, an emoji
// or "is set up" while steps are open.
test('A brand-new Mac: the person’s two steps first, the rest waits and goes on by itself', async ({ app, page }) => {
  // Each stage is seen on the checklist's own idle read (15 s), not a click.
  test.setTimeout(120_000)
  const MAC = 'mbpM5000000000000000000000000000000000000AB'
  const now = Date.now()
  let stage: 'clt' | 'brew' | 'mid' | 'done' = 'clt'
  const machines = () => [{ id: MAC, name: 'MBP-M5', relay: 'wss://relay.invalid', added_at: now, status: 'online', kind: 'machine', role: 'controller', version: '0.238.0', last_seen: now, streams: 0, setup_done: ['chrome_extension', 'site_sign_ins'] }]
  const after = (s: typeof stage, ...from: (typeof stage)[]) => from.includes(s)
  const setup = () => {
    const git = after(stage, 'clt')
      ? { key: 'git', state: 'missing', label: 'Git', detail: 'Install opens Apple’s installer.', command: 'xcode-select --install', needs: 'command_line_tools' }
      : { key: 'git', state: 'ok', label: 'Git', detail: 'Installed.' }
    const brew = after(stage, 'mid', 'done')
    const installed = (id: string) => stage === 'done' || (stage === 'mid' && id === 'node')
    const t = (id: string, label: string) => installed(id) ? { id, label, state: 'ok', detail: 'Installed.' }
      : brew ? { id, label, state: 'missing', detail: 'Install runs Homebrew there.', command: `brew install ${id}` }
        : { id, label, state: 'missing', detail: 'Waits for Homebrew, then installs by itself.', needs: 'homebrew' }
    const done = stage === 'done'
    return {
      os: 'darwin',
      items: [git, { key: 'agent', state: 'ok', label: 'Agents', detail: 'Claude Code ready.' }, { key: 'link', state: 'ok', label: 'Link to your laptop', detail: 'MacBook can start agents here.' }],
      agents: [{ id: 'claude', label: 'Claude Code', on: true, state: 'ok', detail: 'Signed in. Ready.' }],
      tools: [
        t('node', 'Node.js'),
        t('gh', 'GitHub CLI'),
        done ? { id: 'gh_auth', label: 'Sign in to GitHub', state: 'ok', detail: 'Signed in.' } : { id: 'gh_auth', label: 'Sign in to GitHub', state: 'missing', detail: 'Waits for the GitHub CLI.', needs: 'gh' },
        done || stage !== 'clt' ? { id: 'git_identity', label: 'Git name and email', state: 'ok', detail: 'Ada Lovelace <ada@example.com>' } : { id: 'git_identity', label: 'Git name and email', state: 'missing', detail: 'Commits there need a name and an email.', needs: 'git' },
        { id: 'bypass', label: 'Bypass warning', state: 'ok', detail: 'Accepted.' },
        { id: 'chrome_default', label: 'Claude in Chrome on by default', state: 'ok', detail: 'On.' },
      ],
    }
  }
  const step = (id: string, kind: string, label: string, state: string, waits?: string) => ({ id, kind, label, state, ...(waits ? { waits } : {}) })
  const join = () => {
    switch (stage) {
      case 'clt': return { steps: [step('tool:git', 'tool', 'Git', 'pending', 'command_line_tools'), step('tool:node', 'tool', 'Node.js', 'pending', 'homebrew'), step('tool:gh', 'tool', 'GitHub CLI', 'pending', 'homebrew'),
        step('sign_in:git', 'sign_in', 'Git name and email', 'pending', 'git'), step('sign_in:github', 'sign_in', 'GitHub sign-in', 'pending', 'gh'), step('sign_in:ssh_key', 'sign_in', 'SSH key for git', 'pending', 'sign_ins')],
      done: false, waiting: true, needs: ['command_line_tools', 'homebrew'] }
      case 'brew': return { steps: [step('tool:git', 'tool', 'Git', 'ok'), step('tool:node', 'tool', 'Node.js', 'pending', 'homebrew'), step('tool:gh', 'tool', 'GitHub CLI', 'pending', 'homebrew'),
        step('sign_in:git', 'sign_in', 'Git name and email', 'ok'), step('sign_in:github', 'sign_in', 'GitHub sign-in', 'pending', 'gh'), step('sign_in:ssh_key', 'sign_in', 'SSH key for git', 'pending', 'sign_ins')],
      done: false, waiting: true, needs: ['homebrew'] }
      case 'mid': return { steps: [step('tool:git', 'tool', 'Git', 'ok'), step('tool:node', 'tool', 'Node.js', 'ok'), step('tool:gh', 'tool', 'GitHub CLI', 'running'),
        step('sign_in:git', 'sign_in', 'Git name and email', 'ok'), step('sign_in:github', 'sign_in', 'GitHub sign-in', 'pending', 'gh'), step('sign_in:ssh_key', 'sign_in', 'SSH key for git', 'pending', 'sign_ins')], done: false }
      default: return { steps: ['tool:git', 'tool:node', 'tool:gh', 'sign_in:git', 'sign_in:github', 'sign_in:ssh_key'].map((id) => step(id, id.split(':')[0]!, id, 'ok')), done: true }
    }
  }
  const asked: string[] = []
  await page.route(/\/v1\/machines(\?.*)?$/, (r) => r.request().method() === 'GET' ? r.fulfill(json({ machines: machines() })) : r.fallback())
  await page.route(/\/v1\/machines\/[^/]+\/join-setup$/, (r) => r.fulfill(json(join())))
  await page.route(/\/v1\/machines\/[^/]+\/carry$/, (r) => r.request().method() === 'GET'
    ? r.fulfill(json({ auto: true, offer: { git: { name: 'Ada Lovelace', email: 'ada@example.com' }, github: { host: 'github.com', user: 'octo' }, gitlab: [] }, sent: [] }))
    : (asked.push('carry'), r.fulfill(json({ error: 'not in this test' }, 409))))
  await page.route(/\/v1\/machines\/sessions$/, (r) => r.fulfill(json({ machines: [{ id: MAC, name: 'MBP-M5', status: 'online', at: now, sessions: [] }] })))
  await page.route(/\/v1\/m\/[^/]+\//, (r) => {
    const u = new URL(r.request().url())
    const p = u.pathname.replace(/^\/v1\/m\/[^/]+/, '')
    const method = r.request().method()
    if (p === '/v1/setup') return r.fulfill(json(setup()))
    if (p === '/v1/setup/runs') return r.fulfill(json({ runs: [] }))
    // Once the plan is over the checklist may run what it still reads as
    // left (its next read sees it done); while the plan lives, nothing.
    if (method === 'POST' && p === '/v1/setup/run') {
      if (stage !== 'done') asked.push(`${method} ${p} ${JSON.stringify(r.request().postDataJSON())} at ${stage}`)
      return r.fulfill(json({ key: 'gh', step: 'gh', shell: 'sh-gh', state: 'finished', started_at: now }))
    }
    if (method === 'POST') { asked.push(`${method} ${p}`); return r.fulfill(json({ error: 'not in this test' }, 409)) }
    if (p === '/v1/status') return r.fulfill(json({ version: '0.238.0', claude_bypass_accepted: true }))
    if (p === '/v1/resources') return r.fulfill(json({ at: now, sessions: [], machine: { cpus: 10, mem_total: 32 * 2 ** 30, mem_available: 24 * 2 ** 30 } }))
    if (p === '/v1/sessions') return r.fulfill(json([]))
    if (method !== 'GET') return r.fulfill(json({ error: 'not in this test' }, 404))
    u.pathname = p
    return r.continue({ url: u.toString() })
  })
  await noPhonesThere(page)
  await page.routeWebSocket(/\/v1\/m\//, () => {})
  await page.setViewportSize({ width: 1280, height: 1000 })
  await app.open()
  await page.locator(`[data-machine-rows] [data-machine-row="${MAC}"] [data-machine-row-open]`).click()

  // ONE card (owner, 2026-12-17): the key's setup and the live checklist feed
  // the same rows, so they never differ.
  const section = page.getByRole('region', { name: 'Setting up MBP-M5' })
  const needs = section.locator('[data-remote-setup-needs]')
  const noRaw = async () => {
    const text = (await page.locator(`[data-machine="${MAC}"]`).textContent()) ?? ''
    expect(text).not.toMatch(/@[\w-]+ ~ %|xcode-select: note|is not installed here|Install Homebrew there first|Finished, but not done yet/)
    expect(/\p{Extended_Pictographic}/u.test(text)).toBe(false)
  }
  // The sidebar says the card's own word, from the same rows.
  const sidebar = page.locator(`[data-machine-rows] [data-machine-row="${MAC}"] [data-machine-row-setup]`)
  const oneCard = async () => {
    await expect(page.getByRole('region', { name: 'Set up this computer' })).toHaveCount(0)
    await expect(page.locator('[data-join-setup]')).toHaveCount(0)
    await expect(section.locator('[role="progressbar"]')).toHaveCount(1)
  }

  // 1. Command Line Tools: Apple's window waits for a click there; Homebrew next.
  await expect(needs.locator('[data-need-there]')).toHaveCount(2)
  await expect(needs.locator('[data-need-there="command_line_tools"]')).toContainText('1.On MBP-M5: click Install in the Command Line Tools window')
  await expect(needs.locator('[data-need-there="homebrew"]')).toContainText('2.On MBP-M5: install Homebrew')
  await expect(section.locator('[data-remote-step="node"]')).toHaveAttribute('data-waits', 'homebrew')
  await expect(section.locator('[data-remote-step="git_identity"]')).toContainText('Waits for Git')
  await expect(section.locator('[data-remote-step="gh_auth"]')).toContainText('Waits for the GitHub CLI')
  await expect(section.locator('[data-remote-step="gh_auth"]')).toHaveCount(1)
  await expect(section.getByRole('button', { name: 'Run again' })).toHaveCount(0)
  await expect(section).toContainText('It runs on MBP-M5 by itself — you can switch tabs or close this.')
  await oneCard()
  await noRaw()
  await shoot(page, 'mac-clt-needed')

  // 2. The Command Line Tools are in: Homebrew is the one thing left.
  stage = 'brew'
  await expect(needs.locator('[data-need-there]')).toHaveCount(1, { timeout: 25_000 })
  await expect(needs.locator('[data-need-there="homebrew"]')).toContainText('1.On MBP-M5: install Homebrew, paste this in Terminal there')
  await expect(needs.locator('[data-need-command]')).toHaveText('/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"')
  await expect(section.locator('[data-remote-step="gh_auth"]')).toContainText('Waits for the GitHub CLI')
  await oneCard()
  await noRaw()
  await expect(sidebar).toHaveText('1 needs you')
  await expect(section.locator('[data-remote-setup-count]')).toContainText('· 1 needs you')
  await shoot(page, 'mac-brew-missing')

  // 3. Homebrew is there: the plan installs, one at a time, in the same rows.
  stage = 'mid'
  await expect(section.locator('[data-remote-step="gh"]')).toHaveAttribute('data-mark', 'running', { timeout: 25_000 })
  // Nothing left for the person: the checklist's next read drops Homebrew.
  await expect(needs).toHaveCount(0, { timeout: 25_000 })
  await expect(section.locator('[data-remote-step="node"]')).toHaveCount(0)
  await oneCard()
  await noRaw()
  await expect(sidebar).toHaveText('setting up')
  await shoot(page, 'mac-mid-progress')

  // 4. Done: only now "is set up".
  stage = 'done'
  await expect(page.locator('[data-remote-setup="done"]')).toContainText('MBP-M5 is set up', { timeout: 25_000 })
  await expect(page.locator('[data-join-setup]')).toHaveCount(0)
  await expect(sidebar).toHaveCount(0)
  await noRaw()
  await page.locator('button[data-remote-setup="done"]').click()
  await expect(page.getByRole('region', { name: 'MBP-M5 is set up' })).toBeVisible()
  await shoot(page, 'mac-done')
  // The page ran nothing beside the plan: its steps were left to it.
  expect(asked).toEqual([])
})
