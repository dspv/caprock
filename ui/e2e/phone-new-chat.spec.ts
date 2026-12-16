/**
 * New chat from the phone home (.ai/04-ui.md § The phone home, § Chats):
 * New chat opens its own screen, a messenger's new conversation — the model
 * chip in the bar, an empty conversation, the chat's composer at the bottom —
 * and the first message starts the chat and opens it (owner, 2026-12-10).
 * The home lists the running chats only, with Earlier to the full list.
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

/** Nothing wider than the screen: no sideways scroll on the page. */
async function noSideways(page: Page): Promise<void> {
  const w = await page.evaluate(() => ({ scroll: document.scrollingElement!.scrollWidth, inner: window.innerWidth }))
  expect(w.scroll, JSON.stringify(w)).toBeLessThanOrEqual(w.inner)
}

for (const colorScheme of ['dark', 'light'] as const) {
  test(`on a phone (${colorScheme}), New chat opens an empty chat with the model chip, and the first message starts it`, async ({ browser, stand }) => {
    test.setTimeout(120_000)
    // A running chat, so Chats lists one, and Earlier is below it.
    const r = await fetch(`${stand.daemonURL}/v1/agents`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ chat: true, prompt: 'an earlier question' }) })
    const running = await r.json() as { session_id: string }
    expect(r.ok, JSON.stringify(running)).toBe(true)
    const ctx = await browser.newContext({ ...devices['Pixel 7'], viewport: { width: 390, height: 844 }, screen: { width: 390, height: 844 }, colorScheme })
    let started = ''
    try {
      const page = await ctx.newPage()
      page.setDefaultTimeout(10_000)
      await page.addInitScript(() => { localStorage.setItem('caprock.phone.installHint', '1') })
      await page.goto(`${stand.pageURL}/#/`)

      // Home: Chats unfolded lists the running chat and Earlier; no field here.
      const chats = page.getByRole('region', { name: 'Chats' })
      await chats.getByRole('button', { name: /^Chats/ }).click()
      await expect(chats.locator(`a[href="#/chats/${running.session_id}"]`)).toBeVisible({ timeout: 15_000 })
      await expect(chats.locator('[data-earlier-chats]')).toHaveAttribute('href', '#/chats')
      await expect(page.getByRole('button', { name: 'New agent', exact: true })).toBeVisible()
      await expect(page.locator('textarea')).toHaveCount(0)
      await noSideways(page)
      // "Chats · n" is read whole beside the two buttons, not cut to "Ch…".
      const label = chats.getByRole('button', { name: /^Chats/ }).locator('span.truncate')
      expect(await label.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
      await shot(page, `home-chats-${colorScheme}`)
      await page.setViewportSize({ width: 360, height: 800 })
      await noSideways(page)
      await shot(page, `home-chats-360-${colorScheme}`)
      await page.setViewportSize({ width: 390, height: 844 })

      // New chat: its own screen.
      await chats.getByRole('link', { name: 'New chat', exact: true }).click()
      await expect(page).toHaveURL(/#\/chats\/new$/)
      await expect(page.getByRole('button', { name: /^Model: / })).toBeVisible()
      await expect(page.getByText('What can I help with?')).toBeVisible()
      await expect(page.getByRole('link', { name: 'Home', exact: true })).toHaveAttribute('href', '#/')
      const field = page.getByLabel('Type to the session')
      await expect(field).toBeVisible()
      // The site's header is not drawn: the screen is the whole phone.
      await expect(page.locator('[data-shell-header]')).toBeHidden()
      await noSideways(page)
      await shot(page, `new-chat-${colorScheme}`)

      // +: Photos, Files and Save to Inbox; no raw keys before a session.
      await page.getByTestId('composer-plus').click()
      const menu = page.getByRole('menu', { name: 'More' })
      await expect(menu.getByRole('menuitem', { name: /Photos/ })).toBeVisible()
      await expect(menu.getByRole('menuitem', { name: /Save to Inbox/ })).toBeVisible()
      await expect(menu.getByRole('menuitem', { name: /^Keys/ })).toHaveCount(0)
      await noSideways(page)
      await shot(page, `new-chat-plus-${colorScheme}`)
      await page.keyboard.press('Escape')
      await expect(menu).toBeHidden()

      // Type, send: the chat starts and opens.
      await field.fill('hello from the new chat screen')
      await page.getByRole('button', { name: 'Send' }).click()
      await expect(page).toHaveURL(/#\/chats\/(?!new$)[^/?]+$/, { timeout: 20_000 })
      started = decodeURIComponent(new URL(page.url()).hash.split('/').pop() ?? '')
      await expect(page.locator('[data-chat-view]')).toBeVisible()
      const s = await (await fetch(`${stand.daemonURL}/v1/sessions/${encodeURIComponent(started)}`)).json() as { chat?: boolean }
      expect(s.chat).toBe(true)
    } finally {
      await ctx.close()
      // Both chats are this test's (rule 7): left live, they were in every later spec's lists.
      await stopAgent(stand.daemonURL, running.session_id)
      if (started) await stopAgent(stand.daemonURL, started)
    }
  })
}
