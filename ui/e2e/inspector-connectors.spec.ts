/**
 * The Inspector's Connectors section (issue #1345, variant A) against the
 * stand's daemon and its fake claude, whose `claude mcp list` prints the
 * fake-mcp-list.txt it finds in the session's folder (testdata/fakeclaude
 * mcp.go): one claude.ai connector that needs a sign-in, two connected
 * servers, one that failed. The section is always folded when drawn, its
 * line naming the problems; unfolded, it sorts the rows needing the user
 * first, says why one failed, and Connect on the connector opens claude.ai's
 * page — caught at the page, so nothing leaves the stand. A reload folds it
 * again. Nothing is typed into the fake claude and no shell is started.
 *
 * Each test owns its list (rule 13): every spec that opens *e2e alpha* reads
 * that folder's `claude mcp list`, which then answers the fake's default
 * list (four rows too, in another order) for a minute, and a ↻ joins a run
 * already in flight. So the daemon is asked with refresh until it answers
 * this test's own file before the page opens (ownList), and a ↻ is waited
 * out before the rows are read (checked).
 *
 * With CAPROCK_SHOTS_DIR set it also photographs the Inspector at 1440×900,
 * dark and light (the PR's own verification, not a test).
 */
import { chmodSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { expect, test, type App } from './fixtures'

/**
 * Asks the stand's daemon for the session's list, with refresh, until it
 * names exactly these servers: the answer cached and any run in flight are
 * this test's own from here on.
 */
async function ownList(app: App, sessionId: string, names: string[]): Promise<void> {
  await expect.poll(async () => {
    const r = await fetch(`${app.stand.daemonURL}/v1/sessions/${encodeURIComponent(sessionId)}/mcp?refresh=1`)
    if (!r.ok) return `HTTP ${r.status}`
    const body = await r.json() as { servers?: { name: string }[] }
    return (body.servers ?? []).map((s) => s.name).sort().join(', ')
  }, { message: 'the daemon answers this test’s own list', timeout: 30_000 }).toBe([...names].sort().join(', '))
}

/** A ↻ (or the first read) answered: no *checking…*, the button usable again. */
async function checked(section: Locator): Promise<void> {
  await expect(section.locator('[data-connectors-checking]')).toHaveCount(0)
  await expect(section.getByRole('button', { name: 'Check the connectors again' })).toBeEnabled()
}

/** The heading's chevron, the section's fold. */
const chevron = (section: Locator) => section.locator('[data-section-head] button[aria-expanded]')

const LIST = `Checking MCP server health…

notes: node notes-server.mjs - ✔ Connected
claude.ai Google Drive: https://drivemcp.example/mcp/v1 - ! Needs authentication
docs-search: https://docs-search.example/mcp (HTTP) - ✔ Connected
broken: npx broken-mcp - ✘ Failed to connect: Connection closed
`

const shotsDir = process.env.CAPROCK_SHOTS_DIR ? path.resolve(process.env.CAPROCK_SHOTS_DIR) : ''

/** The theme for a photograph, as the app sets it. */
async function theme(page: Page, which: 'dark' | 'light') {
  await page.evaluate((w) => {
    const el = document.documentElement
    el.removeAttribute('data-dark')
    el.removeAttribute('data-tone')
    el.setAttribute('data-theme', w)
    el.setAttribute(w === 'dark' ? 'data-dark' : 'data-tone', w === 'dark' ? 'pastel' : 'white')
  }, which)
}

test('Connectors starts folded with its problems in one line, lists the servers attention first, and connects a claude.ai connector on claude.ai', async ({ app, page }) => {
  const alpha = app.session('alpha')
  const file = path.join(alpha.cwd, 'fake-mcp-list.txt')
  writeFileSync(file, LIST)
  try {
    await ownList(app, alpha.id, ['claude.ai Google Drive', 'broken', 'docs-search', 'notes'])
    // A link opened for the user is caught here: the page never leaves the stand.
    await page.addInitScript(() => {
      (window as unknown as { __opened: string[] }).__opened = []
      window.open = ((u?: string | URL) => { (window as unknown as { __opened: string[] }).__opened.push(String(u)); return null }) as typeof window.open
    })
    await page.setViewportSize({ width: 1440, height: 900 })
    await app.open()
    await app.openSession('alpha').catch(async () => { await app.row(alpha.name).first().click() })
    const inspector = page.getByRole('complementary', { name: 'Inspector' })
    const section = inspector.locator('[data-section-frame="connectors"]').filter({ visible: true })
    await expect(section.locator('[data-connectors]')).toBeVisible()
    await checked(section)
    // Folded although two rows need the user: the heading's line says so.
    const folds = section.locator('[data-fold="connectors"]')
    await expect(folds).toHaveAttribute('data-folded', '')
    await expect(chevron(section)).toHaveAttribute('aria-expanded', 'false')
    await expect(section).toContainText('Connectors · 4')
    // The wording that fits the default 324px panel, never cut.
    const said = section.locator('[data-fit-summary] > :not(.invisible)')
    await expect(said.locator('[data-connectors-part="warn"]')).toHaveText(/^1 (needs )?sign-in$/)
    await expect(said.locator('[data-connectors-part="danger"]')).toHaveText('1 failed')
    await expect(section.locator('[data-connector-row]').first()).toBeHidden()
    if (shotsDir) {
      for (const which of ['dark', 'light'] as const) {
        await theme(page, which)
        await page.waitForTimeout(150)
        await section.scrollIntoViewIfNeeded()
        await page.screenshot({ path: path.join(shotsDir, `inspector-connectors-folded-${which}.png`) })
        const b = (await section.boundingBox())!
        await page.screenshot({ path: path.join(shotsDir, `connectors-folded-${which}.png`), clip: { x: b.x - 16, y: b.y - 12, width: b.width + 32, height: b.height + 24 } })
      }
    }

    // ↻ reads this folder's list again; unfolded by hand, the rows.
    await section.getByRole('button', { name: 'Check the connectors again' }).click()
    await checked(section)
    await chevron(section).click()
    await expect(folds).not.toHaveAttribute('data-folded', '')
    await expect(section.locator('[data-connector-row]').first()).toBeVisible()
    await expect.poll(() => section.locator('[data-connector-row]').evaluateAll((els) => els.map((e) => e.getAttribute('data-connector-row'))))
      .toEqual(['needs-auth', 'failed', 'connected', 'connected'])
    const drive = section.locator('[data-connector-row]').first()
    await expect(drive).toContainText('Google Drive')
    await expect(drive.locator('[data-connector-hint]')).toHaveText('claude.ai')

    // Why shows Claude Code's own words for the failure.
    await section.getByRole('button', { name: 'Why' }).click()
    await expect(section.locator('[data-connector-detail]')).toContainText('Connection closed')

    // Nothing in the section's head reaches past the panel at its narrowest.
    for (const w of [280, 324]) {
      await page.evaluate((px) => document.documentElement.style.setProperty('--app-inspector-w', `${px}px`), w)
      const over = await section.evaluate((frame) => {
        const head = frame.querySelector('[data-section-head]') as HTMLElement
        const edge = head.getBoundingClientRect().right + 0.5
        return [...head.querySelectorAll<HTMLElement>('span, button, h4')].filter((el) => !el.closest('.invisible') && el.offsetWidth > 0 && el.getBoundingClientRect().right > edge).map((el) => el.textContent)
      })
      expect(over, `inspector at ${w}px`).toEqual([])
    }
    await page.evaluate(() => document.documentElement.style.removeProperty('--app-inspector-w'))

    if (shotsDir) {
      for (const which of ['dark', 'light'] as const) {
        await theme(page, which)
        await page.waitForTimeout(150)
        await section.scrollIntoViewIfNeeded()
        await page.screenshot({ path: path.join(shotsDir, `inspector-connectors-${which}.png`) })
        const b = (await section.boundingBox())!
        await page.screenshot({ path: path.join(shotsDir, `connectors-section-${which}.png`), clip: { x: b.x - 16, y: b.y - 12, width: b.width + 32, height: b.height + 24 } })
      }
    }

    // Connect on the claude.ai connector: claude.ai's page, and the one line under the row.
    await drive.getByRole('button', { name: 'Connect' }).click()
    await expect(drive.locator('[data-connector-help]')).toHaveText('Connect it on claude.ai, then start a new session.')
    expect(await page.evaluate(() => (window as unknown as { __opened: string[] }).__opened)).toEqual(['https://claude.ai/settings/connectors'])
    if (shotsDir) {
      for (const which of ['dark', 'light'] as const) {
        await theme(page, which)
        await page.waitForTimeout(150)
        const b = (await section.boundingBox())!
        await page.screenshot({ path: path.join(shotsDir, `connectors-after-connect-${which}.png`), clip: { x: b.x - 16, y: b.y - 12, width: b.width + 32, height: b.height + 24 } })
      }
    }

    // The unfold was for the moment: a reload draws it folded again.
    await page.reload()
    await expect(page.getByRole('status', { name: /Last heard from the daemon/ })).toBeVisible()
    await expect(section.locator('[data-connectors]')).toBeVisible()
    await checked(section)
    await expect(folds).toHaveAttribute('data-folded', '')
    await expect(chevron(section)).toHaveAttribute('aria-expanded', 'false')
  } finally {
    rmSync(file, { force: true })
  }
})

/**
 * *Codex as a helper* (issue #1351): with Codex present and signed in on the
 * stand (a fake `codex` on the daemon's PATH, an auth.json in the stand's
 * HOME), the switch registers `caprock mcp codex` through the fake claude's
 * `mcp add -s local`, the section reads itself again and lists codex, and the
 * switch turns it off the same way. Without Codex the row offers Install.
 */
test('Codex as a helper turns on and off for the session’s project', async ({ app, page }) => {
  const alpha = app.session('alpha')
  const file = path.join(alpha.cwd, 'fake-mcp-list.txt')
  const calls = path.join(alpha.cwd, 'fake-mcp-calls.txt')
  const codex = path.join(app.stand.dir, 'bin', 'codex')
  const auth = path.join(app.stand.dir, 'home', '.codex')
  writeFileSync(file, 'Checking MCP server health…\n\nnotes: node notes-server.mjs - ✔ Connected\n')
  try {
    await ownList(app, alpha.id, ['notes'])
    await page.setViewportSize({ width: 1440, height: 900 })
    await app.open()
    await app.openSession('alpha').catch(async () => { await app.row(alpha.name).first().click() })
    const inspector = page.getByRole('complementary', { name: 'Inspector' })
    const section = inspector.locator('[data-section-frame="connectors"]').filter({ visible: true })
    await expect(section.locator('[data-connectors]')).toBeVisible()
    const check = section.getByRole('button', { name: 'Check the connectors again' })

    // No Codex on this computer: Install in the switch's place.
    await check.click()
    await checked(section)
    // Always folded when drawn: open it to see the row.
    await expect(section.locator('[data-fold="connectors"]')).toHaveAttribute('data-folded', '')
    await chevron(section).click()
    await expect(section.locator('[data-fold="connectors"]')).not.toHaveAttribute('data-folded', '')
    const row = section.locator('[data-codex-helper]')
    await expect(row).toHaveAttribute('data-codex-helper', 'install')
    await expect(row.getByRole('button', { name: 'Install' })).toBeVisible()

    writeFileSync(codex, '#!/bin/sh\nexit 0\n')
    chmodSync(codex, 0o755)
    mkdirSync(auth, { recursive: true })
    writeFileSync(path.join(auth, 'auth.json'), '{"tokens":{}}')
    await check.click()
    await expect(row).toHaveAttribute('data-codex-helper', 'off')
    await expect(row.locator('[data-codex-helper-hint]')).toHaveText('Claude can ask Codex (your ChatGPT) for help in this project. Takes effect in a new session.')
    await shoot(page, section, 'codex-helper-off')

    await row.getByRole('switch', { name: 'Codex as a helper: off' }).click()
    await expect(row).toHaveAttribute('data-codex-helper', 'on')
    // The switch moves at once; the registration lands when the PUT answers.
    await expect.poll(() => { try { return readFileSync(calls, 'utf8') } catch { return '' } }).toMatch(/add -s local codex -- \S+ mcp codex/)
    expect(readFileSync(file, 'utf8')).toMatch(/^codex: \S+ mcp codex - /m)
    // The section read itself again: enabled, still on.
    await expect(row.getByRole('switch', { name: 'Codex as a helper: on' })).toBeEnabled()
    // The helper is the switch: not a second row, not in the count.
    await expect(section.locator('[data-connector-row]')).toHaveCount(1)
    await expect(section).toContainText('Connectors · 1')
    await expect(section).toContainText('1 connected')
    await shoot(page, section, 'codex-helper-on')

    await row.getByRole('switch', { name: 'Codex as a helper: on' }).click()
    await expect(row).toHaveAttribute('data-codex-helper', 'off')
    await expect(section.locator('[data-connector-row]')).toHaveCount(1)
  } finally {
    for (const f of [file, calls, codex, auth]) rmSync(f, { force: true, recursive: true })
  }
})

/** With CAPROCK_SHOTS_DIR set, the section in both themes (the PR's own verification, not a test). */
async function shoot(page: Page, section: ReturnType<Page['locator']>, name: string) {
  if (!shotsDir) return
  for (const which of ['dark', 'light'] as const) {
    await theme(page, which)
    await page.waitForTimeout(150)
    await section.scrollIntoViewIfNeeded()
    const b = (await section.boundingBox())!
    await page.screenshot({ path: path.join(shotsDir, `${name}-${which}.png`), clip: { x: b.x - 16, y: b.y - 12, width: b.width + 32, height: b.height + 24 } })
  }
}
