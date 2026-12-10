/**
 * The Inspector's Connectors section (issue #1345, variant A) against the
 * stand's daemon and its fake claude, whose `claude mcp list` prints the
 * fake-mcp-list.txt it finds in the session's folder (testdata/fakeclaude
 * mcp.go): one claude.ai connector that needs a sign-in, two connected
 * servers, one that failed. The section opens by itself, sorts the rows
 * needing the user first, says why one failed, and Connect on the connector
 * opens claude.ai's page — caught at the page, so nothing leaves the stand.
 * Nothing is typed into the fake claude and no shell is started.
 *
 * With CAPROCK_SHOTS_DIR set it also photographs the Inspector at 1440×900,
 * dark and light (the PR's own verification, not a test).
 */
import { rmSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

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

test('Connectors lists the session’s servers, attention first, and connects a claude.ai connector on claude.ai', async ({ app, page }) => {
  const alpha = app.session('alpha')
  const file = path.join(alpha.cwd, 'fake-mcp-list.txt')
  writeFileSync(file, LIST)
  try {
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
    // The daemon keeps an answer a minute: ↻ asks for this folder's list now.
    await section.getByRole('button', { name: 'Check the connectors again' }).click()
    await expect(section.locator('[data-connector-row]')).toHaveCount(4)
    expect(await section.locator('[data-connector-row]').evaluateAll((els) => els.map((e) => e.getAttribute('data-connector-row'))))
      .toEqual(['needs-auth', 'failed', 'connected', 'connected'])
    await expect(section).toContainText('Connectors · 4')
    // The wording that fits the default 324px panel, never cut.
    const said = section.locator('[data-fit-summary] > :not(.invisible)')
    await expect(said.locator('[data-connectors-part="warn"]')).toHaveText(/^1 (needs )?sign-in$/)
    await expect(said.locator('[data-connectors-part="danger"]')).toHaveText('1 failed')
    // Opened by itself: something needs the user.
    await expect(section.locator('[data-fold="connectors"]')).not.toHaveAttribute('data-folded', '')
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
  } finally {
    rmSync(file, { force: true })
  }
})
