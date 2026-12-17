/**
 * A new computer joins with one key (ADR-108, issue #1095), both ends.
 *
 * - Where the user works: Settings → Devices → Computers → Connect a computer → Advanced:
 *   a key instead → Add with a key shows the
 *   key once, `caprock join <key>`, where to paste it in the app there and
 *   the install commands; when the new computer has joined, its page opens
 *   saying so, with its remaining steps and Send secrets waiting for clicks,
 *   and nothing was run or sent.
 * - On the new computer: Join with a key in the checklist's link item.
 *
 * The join routes and the joined computer are answered at the page: nothing
 * reaches a relay, and the shared stand's daemon makes no key.
 *
 * With CAPROCK_SHOTS_DIR set it photographs the key and the joined page.
 */
import path from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test, noPhonesThere } from './fixtures'

const shotsDir = process.env.CAPROCK_SHOTS_DIR ? path.resolve(process.env.CAPROCK_SHOTS_DIR) : ''
const WIN = 'winPC1000000000000000000000000000000000000AB'
const KEY = 'cj1-AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyAhIiMkJSYnKCkqKywtLi8wMTIzNDU2Nzg5Ojs8PT4_QEFCQ0RFRkdISUpLTE1OT1BR'
const json = (b: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(b) })

/**
 * Settings → Devices → Computers → Connect a computer → *Advanced*: where a key is
 * made since codes (ADR-108 amended 2026-12-15 and 2026-12-16). The Connect
 * screen's own code is answered at the page: the stand's daemon shows none.
 */
async function openKeyFold(page: Page, offer: unknown = { cloud: [], sign_in_there: [], gitlab: [] }) {
  // What this computer has to bring (ADR-129) is answered here too: the
  // stand's daemon would find iTerm2 in the host's /Applications.
  await page.route(/\/v1\/carry\/offer$/, (r) => r.fulfill(json({ offer })))
  await page.route(/\/v1\/machines\/join-code$/, (r) => r.request().method() === 'DELETE'
    ? r.fulfill(json({ withdrawn: true }))
    : r.fulfill(json({ state: 'waiting', code: 'K7Q-4MZ-81X', expires_at: Date.now() + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online' })))
  await page.locator('[data-connect-open]').click()
  const fold = page.locator('[data-connect-advanced]')
  await fold.locator('summary').first().click()
  return fold
}

async function shoot(page: Page, name: string) {
  if (!shotsDir) return
  for (const theme of ['dark', 'light'] as const) {
    await page.emulateMedia({ colorScheme: theme })
    await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme)
    await page.waitForTimeout(150)
    await page.screenshot({ path: path.join(shotsDir, `join-key-${name}-${theme}.png`) })
  }
}

test('Add with a key: the key once, then the joined computer opens with its steps offered', async ({ app, page }) => {
  test.setTimeout(60_000)
  const now = Date.now()
  const pc = { id: WIN, name: 'Win PC1', relay: 'wss://relay.invalid', added_at: now, status: 'online', kind: 'machine', role: 'controller', version: '0.200.0', last_seen: now, streams: 0 }
  let machines: unknown[] = []
  let joined = false
  const ran: string[] = []

  await page.route(/\/v1\/machines\/join-key$/, (r) => {
    const m = r.request().method()
    if (m === 'POST') return r.fulfill(json({ state: 'waiting', expires_at: now + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online', key: KEY }))
    if (m === 'DELETE') return r.fulfill(json({ withdrawn: true }))
    return r.fulfill(json(joined
      ? { state: 'joined', machine: pc, joiner: 'Win PC1' }
      : { state: 'waiting', expires_at: now + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online' }))
  })
  await page.route(/\/v1\/machines(\?.*)?$/, (r) => r.request().method() === 'GET' ? r.fulfill(json({ machines })) : r.fallback())
  await page.route(/\/v1\/machines\/sessions$/, (r) => r.fulfill(json({ machines: machines.length ? [{ id: WIN, name: 'Win PC1', status: 'online', at: now, sessions: [] }] : [] })))
  // This computer has nothing to bring (ADR-113).
  await page.route(/\/v1\/machines\/[^/]+\/carry$/, (r) => r.fulfill(json({ auto: true, offer: { gitlab: [] }, sent: [] })))
  await page.route(/\/v1\/machines\/secrets$/, (r) => r.fulfill(json({ secrets: [{ name: 'deepseek', label: 'DeepSeek key', set: true }] })))
  await page.route(/\/v1\/secrets\/received$/, (r) => r.fulfill(json({ arrivals: [] })))
  await page.route(/\/v1\/m\/[^/]+\//, (r) => {
    const p = new URL(r.request().url()).pathname.replace(/^\/v1\/m\/[^/]+/, '')
    if (r.request().method() !== 'GET') ran.push(p)
    if (p === '/v1/sessions') return r.fulfill(json([]))
    if (p === '/v1/setup/runs') return r.fulfill(json({ runs: [] }))
    if (p === '/v1/setup') {
      return r.fulfill(json({
        os: 'windows',
        items: [
          { key: 'git', state: 'missing', label: 'Git', detail: 'Claude Code on Windows needs Git.', command: 'winget install --id Git.Git -e --source winget' },
          { key: 'agent', state: 'missing', label: 'Agents', detail: 'Claude Code is not installed.' },
        ],
        agents: [{ id: 'claude', label: 'Claude Code', on: true, state: 'missing', detail: 'Not installed.', command: 'irm https://claude.ai/install.ps1 | iex' }],
      }))
    }
    if (p === '/v1/resources') return r.fulfill(json({ at: now, sessions: [], machine: { cpus: 16, mem_total: 32 * 2 ** 30, mem_available: 18 * 2 ** 30 } }))
    // A step the page runs there by itself: started, and still running.
    if (p === '/v1/setup/run') return r.fulfill(json({ key: 'git', step: 'git', shell: 'sh-1', state: 'running', started_at: now }))
    return r.fulfill(json({ error: 'not in this test' }, 404))
  })
  await noPhonesThere(page)
  await page.routeWebSocket(/\/v1\/m\//, () => {})
  await page.setViewportSize({ width: 1440, height: 900 })
  await app.open()
  await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/computers`)
  const fold = await openKeyFold(page)

  await fold.getByRole('button', { name: 'Add with a key' }).click()
  const panel = page.locator('[data-join-key="waiting"]')
  await expect(panel).toBeVisible()
  await expect(panel.getByRole('button', { name: `$ caprock join ${KEY}` })).toBeVisible()
  await expect(panel.locator('[data-join-key-value]')).toHaveText(KEY)
  await expect(panel.locator('[data-join-install]')).toContainText('irm https://caprock.dev/win.ps1 | iex')
  await expect(panel).toContainText('Join with a key')
  await expect(panel.locator('[data-join-key-line]')).toHaveText('Waiting for the new computer…')
  await expect(panel.locator('[data-join-key-safe]')).toContainText('relay.caprock.dev')
  await shoot(page, 'shown')

  // The new computer joins: this page opens its page, says so, offers.
  machines = [pc]
  joined = true
  await expect(page).toHaveURL(new RegExp(`#/m/${WIN}\\?joined=1$`), { timeout: 10_000 })
  const note = page.locator('[data-machine-joined]')
  await expect(note).toContainText('Win PC1 joined with the key.')
  await expect(note).toContainText('Caprock sets it up below')
  await expect(page.getByRole('region', { name: 'Set up this computer' })).toBeVisible()
  const secrets = page.getByRole('region', { name: 'Send secrets' })
  await expect(secrets).toBeVisible()
  await expect(secrets.getByRole('checkbox', { name: /DeepSeek key/ })).not.toBeChecked()
  await shoot(page, 'joined')
  // Set up by itself, one step at a time (ADR-113): Git's install, then
  // Claude Code's (the runs list here never shows them), ran there; nothing
  // was sent.
  await expect.poll(() => ran).toEqual(['/v1/setup/run', '/v1/setup/run'])
  await note.getByRole('link', { name: 'Dismiss' }).click()
  await expect(note).toBeHidden()
})

// Variant A of #1095 (2026-12-10): what the new computer needs is ticked
// before the key is made and travels with it; once it has joined, this
// computer's daemon sets it up and the page shows each step live, while its
// own checklist waits rather than run the same steps beside it.
test('Add with a key, set up as ticked: the plan goes with the key and the joined page shows each step', async ({ app, page }) => {
  test.setTimeout(60_000)
  const now = Date.now()
  const pc = { id: WIN, name: 'Win PC1', relay: 'wss://relay.invalid', added_at: now, status: 'online', kind: 'machine', role: 'controller', version: '0.224.0', last_seen: now, streams: 0 }
  let machines: unknown[] = []
  let joined = false
  let made: unknown
  const ran: string[] = []
  const steps = [
    { id: 'tool:git', kind: 'tool', label: 'Git', state: 'ok', detail: 'Installed.' },
    { id: 'tool:node', kind: 'tool', label: 'Node.js', state: 'running' },
    { id: 'bypass', kind: 'bypass', label: "Claude Code's bypass warning", state: 'pending' },
    { id: 'repo:1', kind: 'repo', label: 'Clone app', state: 'pending' },
  ]
  let done = false

  await page.route(/\/v1\/machines\/join-key$/, (r) => {
    const m = r.request().method()
    if (m === 'POST') {
      made = r.request().postDataJSON()
      return r.fulfill(json({ state: 'waiting', expires_at: now + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online', setup: true, key: KEY }))
    }
    if (m === 'DELETE') return r.fulfill(json({ withdrawn: true }))
    return r.fulfill(json(joined
      ? { state: 'joined', machine: pc, joiner: 'Win PC1', setup: true }
      : { state: 'waiting', expires_at: now + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online', setup: true }))
  })
  await page.route(/\/v1\/machines\/[^/]+\/join-setup$/, (r) => r.fulfill(json(done
    ? { steps: steps.map((s) => ({ ...s, state: 'ok', detail: 'Done.' })), done: true }
    : { steps, done: false })))
  await page.route(/\/v1\/machines(\?.*)?$/, (r) => r.request().method() === 'GET' ? r.fulfill(json({ machines })) : r.fallback())
  await page.route(/\/v1\/machines\/sessions$/, (r) => r.fulfill(json({ machines: machines.length ? [{ id: WIN, name: 'Win PC1', status: 'online', at: now, sessions: [] }] : [] })))
  await page.route(/\/v1\/machines\/[^/]+\/carry$/, (r) => r.fulfill(json({ auto: true, offer: { gitlab: [] }, sent: [] })))
  await page.route(/\/v1\/machines\/secrets$/, (r) => r.fulfill(json({ secrets: [] })))
  await page.route(/\/v1\/secrets\/received$/, (r) => r.fulfill(json({ arrivals: [] })))
  await page.route(/\/v1\/m\/[^/]+\//, (r) => {
    const p = new URL(r.request().url()).pathname.replace(/^\/v1\/m\/[^/]+/, '')
    if (r.request().method() !== 'GET') ran.push(p)
    if (p === '/v1/sessions') return r.fulfill(json([]))
    if (p === '/v1/setup/runs') return r.fulfill(json({ runs: [] }))
    if (p === '/v1/setup') {
      return r.fulfill(json({
        os: 'windows',
        items: [{ key: 'git', state: 'missing', label: 'Git', detail: 'Claude Code on Windows needs Git.', command: 'winget install --id Git.Git -e --source winget --scope user' }],
        agents: [],
      }))
    }
    if (p === '/v1/resources') return r.fulfill(json({ at: now, sessions: [], machine: { cpus: 8, mem_total: 16 * 2 ** 30, mem_available: 8 * 2 ** 30 } }))
    // Once the key's setup is over, the checklist sets up what is left.
    if (p === '/v1/setup/run') return r.fulfill(json({ key: 'git', step: 'git', shell: 'sh-1', state: 'running', started_at: now }))
    return r.fulfill(json({ error: 'not in this test' }, 404))
  })
  await noPhonesThere(page)
  await page.routeWebSocket(/\/v1\/m\//, () => {})
  await page.setViewportSize({ width: 1440, height: 900 })
  await app.open()
  await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/computers`)
  const fold = await openKeyFold(page)

  // The ticks: every tool and the sign-ins by default; the bypass warning
  // only on the user's own "I accept"; a repository typed.
  const plan = fold.locator('[data-join-plan]')
  await expect(plan.getByRole('checkbox', { name: /I accept Claude Code/ })).not.toBeChecked()
  await plan.getByRole('checkbox', { name: 'Python' }).uncheck()
  await plan.getByRole('checkbox', { name: /I accept Claude Code/ }).check()
  await plan.locator('[data-join-repos]').fill('https://github.com/o/app')
  await fold.getByRole('button', { name: 'Add with a key' }).click()
  const panel = page.locator('[data-join-key="waiting"]')
  await expect(panel).toBeVisible()
  expect(made).toEqual({ tools: ['git', 'node', 'gh'], sign_ins: true, accept_bypass: true, repos: ['https://github.com/o/app'] })
  await expect(panel.locator('[data-join-windows]')).toContainText(`irm https://caprock.dev/win.ps1 | iex; & "$env:LOCALAPPDATA\\Caprock\\caprock.exe" join ${KEY}`)
  await expect(panel.locator('[data-join-key-safe]')).toContainText('sets it up as you ticked')
  await shoot(page, 'planned')

  machines = [pc]
  joined = true
  await expect(page).toHaveURL(new RegExp(`#/m/${WIN}\\?joined=1$`), { timeout: 10_000 })
  const setup = page.getByRole('region', { name: 'Setting up Win PC1' })
  await expect(setup).toBeVisible()
  // One card: the key's setup and the page's checklist feed the same rows.
  await expect(page.getByRole('region', { name: 'Set up this computer' })).toHaveCount(0)
  await expect(setup.locator('[data-remote-setup-count]')).toContainText('1 of 4 done')
  await expect(setup.locator('[data-remote-step="tool:node"]')).toHaveAttribute('data-mark', 'running')
  // Git, done there, sits in the done fold: never also an open row.
  await expect(setup.locator('[data-remote-step="git"]')).toHaveCount(0)
  await expect(setup).toContainText('It runs on Win PC1 by itself — you can switch tabs or close this.')
  await shoot(page, 'setting-up')
  // The checklist waits while the daemon drives: nothing run from the page.
  expect(ran).toEqual([])

  done = true
  await expect(page.locator('[data-remote-setup="done"]')).toContainText('Win PC1 is set up · 4 of 4 done', { timeout: 10_000 })
})

test('Set it up like this computer: the terminal and cloud CLI profiles are two ticks, on when this computer has them', async ({ app, page }) => {
  test.setTimeout(60_000)
  let made: unknown
  await page.route(/\/v1\/machines\/join-key$/, (r) => {
    if (r.request().method() === 'POST') made = r.request().postDataJSON()
    if (r.request().method() === 'DELETE') return r.fulfill(json({ withdrawn: true }))
    return r.fulfill(json({ state: 'waiting', expires_at: Date.now() + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online', setup: true, key: KEY }))
  })
  await page.setViewportSize({ width: 1440, height: 900 })
  await app.open()
  await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/computers`)
  const fold = await openKeyFold(page, {
    gitlab: [],
    terminal: {
      oh_my_zsh: true, plugins: [{ kind: 'plugin', name: 'zsh-autosuggestions', source: 'git' }], dotfiles: ['~/.zshrc'],
      secrets: [{ id: '.zshrc:aaaaaaaaaaaa', file: '.zshrc', line: 3, name: 'GITHUB_TOKEN', masked: 'export GITHUB_TOKEN=••••' }],
      fonts: [], iterm2: true,
    },
    cloud: [{ provider: 'aws', label: 'AWS', profiles: ['default'], files: ['config'] }],
    sign_in_there: [],
  })
  const plan = fold.locator('[data-join-plan]')
  await expect(plan.locator('[data-join-terminal]')).toBeChecked()
  await expect(plan.locator('[data-join-cloud]')).toBeChecked()
  await expect(plan.locator('[data-join-terminal-row]')).toContainText('zsh, Oh My Zsh plugins, iTerm2 settings')
  // The key-shaped line stays here, said in one quiet line; shown masked.
  const lines = plan.locator('[data-secret-lines]')
  await expect(lines).toContainText('1 line that looks like a key stays here')
  await lines.getByRole('button', { name: 'show' }).click()
  await expect(lines.locator('[data-secret-line]')).toHaveText(/export GITHUB_TOKEN=••••/)
  await fold.getByRole('button', { name: 'Add with a key' }).click()
  await expect(page.locator('[data-join-key="waiting"]')).toBeVisible()
  expect(made).toMatchObject({ terminal: true, cloud: ['aws'] })
  expect(made).not.toHaveProperty('include_lines')
})

test('Join with a key on the new computer says what it did and what is next', async ({ app, page }) => {
  test.setTimeout(60_000)
  const asked: unknown[] = []
  await page.route(/\/v1\/join$/, (r) => {
    asked.push(r.request().postDataJSON())
    return r.fulfill(json({ controller: 'x', controller_name: 'MacBook', status: 'online', name: 'Win PC1', turned_on_remote: true, relay: 'wss://relay.caprock.dev' }))
  })
  await page.setViewportSize({ width: 1440, height: 900 })
  await app.open()
  await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/computers`)
  // Under Computers → Advanced, in this computer's own checklist.
  await page.locator('[data-computers-advanced] > summary').click()
  const field = page.locator('[data-computers-advanced]').getByLabel(/Join with a key/)
  await expect(field).toBeVisible()
  await field.fill(`caprock join ${KEY}`)
  await page.getByRole('button', { name: 'Join', exact: true }).click()
  const done = page.locator('[data-joined]')
  await expect(done).toContainText('MacBook can now start and watch agents on this computer')
  await expect(done).toContainText('Access from anywhere is on now, through relay.caprock.dev')
  expect(asked).toEqual([{ key: `caprock join ${KEY}` }])
})
