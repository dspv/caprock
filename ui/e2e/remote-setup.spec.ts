/**
 * Set up a linked computer from this one (issue #1088, variant A of the
 * mockup the owner picked on 2026-11-26; by itself since 2026-11-29,
 * ADR-113): the Windows PC's page lists what it still needs and runs what it
 * can there by itself, one step at a time — Node.js installs with the last
 * line it printed, this computer's GitHub sign-in and Git name and email are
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

  // The sidebar says how many are left: Node, the sign-in, the warning, Chrome, the extension.
  const row = page.locator(`[data-machine-rows] [data-machine-row="${WIN}"]`)
  await expect(row.locator('[data-machine-row-setup]')).toHaveText('5 to set up')
  await row.locator('[data-machine-row-open]').click()

  // Node.js: run there by itself as the page opens, the row says the last line.
  const section = page.getByRole('region', { name: 'Set up this computer' })
  const node = section.locator('[data-remote-step="node"]')
  await expect(node).toHaveAttribute('data-mark', 'running')
  await expect(node.locator('[data-remote-step-detail]')).toContainText('42%')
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
