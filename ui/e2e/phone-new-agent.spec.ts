/**
 * New agent from the phone home (.ai/04-ui.md § The phone home, *New
 * agent*; owner, 2026-12-16, translated: "On my phone I can't start an agent
 * session, only a chat — that's very, very bad"): one full-width button above
 * Chats opens a short sheet — project, agent, an optional first message —
 * and Start starts a real agent session (the fake claude) in that project and
 * opens it on the phone at once. Nothing is cut off or scrolls sideways at
 * 390 and 360 px.
 *
 * CAPROCK_E2E_SHOTS=<dir> also saves each step, dark and light, there.
 */
import { mkdirSync } from 'node:fs'
import path from 'node:path'
import { devices, type Page } from '@playwright/test'
import { expect, stopAgent, test } from './fixtures'

const SHOTS = process.env.CAPROCK_E2E_SHOTS

async function shot(page: Page, name: string): Promise<void> {
  const file = SHOTS ? path.join(SHOTS, `${name}.png`) : test.info().outputPath(`${name}.png`)
  if (SHOTS) mkdirSync(SHOTS, { recursive: true })
  await page.screenshot({ path: file })
}

/**
 * Nothing wider than the screen and nothing cut off at its right edge: no
 * sideways scroll on the page, and no element past the edge outside a box
 * that clips it within the screen.
 */
async function fits(page: Page, what: string): Promise<void> {
  const m = await page.evaluate(() => {
    const w = window.innerWidth
    const clippedWithin = (el: Element): boolean => {
      for (let p = el.parentElement; p && p !== document.body; p = p.parentElement) {
        if (getComputedStyle(p).overflowX !== 'visible' && p.getBoundingClientRect().right <= w + 0.5) return true
      }
      return false
    }
    const cut = [...document.querySelectorAll('body *')].filter((el) => {
      const r = el.getBoundingClientRect()
      return r.width > 0 && r.height > 0 && (r.right > w + 0.5 || r.left < -0.5) && getComputedStyle(el).visibility !== 'hidden' && !clippedWithin(el)
    }).slice(0, 8).map((el) => `${el.tagName.toLowerCase()} "${(el.getAttribute('aria-label') ?? el.textContent ?? '').trim().slice(0, 40)}"`)
    return { w, scroll: document.scrollingElement!.scrollWidth, cut }
  })
  expect(m.scroll, `${what}: ${JSON.stringify(m)}`).toBeLessThanOrEqual(m.w)
  expect(m.cut, `${what} at ${m.w}px`).toEqual([])
}

for (const colorScheme of ['dark', 'light'] as const) {
  test(`on a phone (${colorScheme}), New agent starts an agent session in the project picked and opens it`, async ({ browser, stand }) => {
    test.setTimeout(120_000)
    const ctx = await browser.newContext({ ...devices['Pixel 7'], viewport: { width: 390, height: 844 }, screen: { width: 390, height: 844 }, colorScheme })
    let started = ''
    try {
      const page = await ctx.newPage()
      page.setDefaultTimeout(10_000)
      await page.addInitScript(() => {
        localStorage.setItem('caprock.phone.installHint', '1')
        localStorage.removeItem('caprock.phone.choice')
      })
      await page.goto(`${stand.pageURL}/#/`)

      // Home: New agent, full width, above the Chats row, which keeps New chat.
      const button = page.getByRole('button', { name: 'New agent', exact: true })
      await expect(button).toBeEnabled()
      const chats = page.getByRole('region', { name: 'Chats' })
      await expect(chats.getByRole('link', { name: 'New chat', exact: true })).toBeVisible()
      const [b, c] = [await button.boundingBox(), await chats.boundingBox()]
      expect(b && c && b.y + b.height <= c.y, 'New agent sits above Chats').toBe(true)
      await fits(page, 'home')
      await shot(page, `home-new-agent-${colorScheme}`)
      await page.setViewportSize({ width: 360, height: 800 })
      await fits(page, 'home')
      await page.setViewportSize({ width: 390, height: 844 })

      // The sheet: the stand's projects, the agent, a first message.
      await button.click()
      const sheet = page.getByRole('dialog', { name: 'New agent' })
      await expect(sheet).toBeVisible()
      const beta = sheet.getByRole('button', { name: /^beta/ })
      await expect(beta).toBeVisible()
      await expect(sheet.getByRole('group', { name: 'Agent' }).getByRole('button', { name: 'Claude Code' })).toHaveAttribute('aria-pressed', 'true')
      // One computer: no Computer row.
      await expect(sheet.getByRole('group', { name: 'Computer' })).toHaveCount(0)
      await beta.click()
      await sheet.getByLabel('First message').fill('look at the README and say what this project is')
      await fits(page, 'new agent sheet')
      await shot(page, `new-agent-sheet-${colorScheme}`)
      await page.setViewportSize({ width: 360, height: 800 })
      await fits(page, 'new agent sheet')
      await sheet.getByRole('button', { name: /^More/ }).click()
      await expect(sheet.getByRole('button', { name: /^Other folder/ })).toBeVisible()
      await fits(page, 'new agent sheet, More')
      await shot(page, `new-agent-more-360-${colorScheme}`)
      await page.setViewportSize({ width: 390, height: 844 })

      // Start: the session starts and opens on the phone.
      await sheet.getByRole('button', { name: 'Start Claude Code in beta' }).click()
      await expect(page).toHaveURL(/#\/session\/[^/?]+\?tab=chat$/, { timeout: 20_000 })
      started = decodeURIComponent(new URL(page.url()).hash.replace(/^#\/session\//, '').split('?')[0] ?? '')
      expect(started).not.toBe('')
      await expect(sheet).toBeHidden()
      // The session's own phone view: its bar and the field to type into it.
      await expect(page.getByRole('textbox', { name: 'Type to the session' })).toBeVisible({ timeout: 15_000 })
      await fits(page, 'the new session')
      await shot(page, `new-agent-session-${colorScheme}`)

      // A real agent session, the stand's own (fake) claude, in beta, not a chat.
      const s = await (await fetch(`${stand.daemonURL}/v1/sessions/${encodeURIComponent(started)}`)).json() as { cwd?: string; chat?: boolean; owned?: boolean; agent?: string }
      expect(s.cwd).toMatch(/[\\/]home[\\/]dev[\\/]beta$/)
      expect(s.chat ?? false).toBe(false)
      expect(s.owned).toBe(true)
    } finally {
      await ctx.close()
      // This test's session (rule 7): left live, it was in every later spec's lists.
      if (started) await stopAgent(stand.daemonURL, started)
    }
  })
}
