/**
 * Send Caprock to a colleague, as the browser draws it (.ai/04-ui.md §
 * Settings → Updates & privacy → About this install, § The share sheet). jsdom cannot say
 * whether Settings' "explanations off" stylesheet hides the message, so this
 * looks: the message and the hint are on screen, Copy puts exactly the
 * message with the full `?ref=invite` link on the clipboard, Share… shows
 * only where the page has a share menu and hands it the same words, and the
 * share sheet ends with the same offer. The fixture fails the test on any
 * request that leaves the stand, so nothing is sent.
 */
import type { Page } from '@playwright/test'
import { expect, test, type App } from './fixtures'

const MESSAGE = "I use Caprock to see what my coding agents do and what they cost, on my own machine. It's free: https://caprock.dev/?ref=invite"

async function openAbout(app: App, page: Page) {
  await app.open()
  await app.sidebar.getByRole('button', { name: /^Settings/ }).click()
  // The home, then Updates & privacy, where About this install is.
  await page.locator('[data-settings-card="updates"]').click()
  // The card's page opens on its tiles: About this install's unfolds its section.
  await page.locator('[data-settings-tile="settings-about-this-install"]').click()
  const row = page.locator('[data-invite-setting]')
  await row.scrollIntoViewIfNeeded()
  return row
}

test('Settings copies the message with the full link, and has no Share… without a share menu', async ({ app, page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.addInitScript(() => { Object.defineProperty(Navigator.prototype, 'share', { configurable: true, value: undefined }) })
  const row = await openAbout(app, page)
  await expect(row.getByText('Send Caprock to a colleague')).toBeVisible()
  await expect(row.getByText(MESSAGE.replace('https://', ''))).toBeVisible()
  await expect(row.getByText('Copies to your clipboard. Caprock sends nothing.')).toBeVisible()
  await expect(row.getByRole('button', { name: 'Share…' })).toHaveCount(0)
  await row.getByRole('button', { name: 'Copy link and message' }).click()
  await expect(row.getByRole('button', { name: 'Copied' })).toBeVisible()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(MESSAGE)
})

test('where there is a share menu, Settings and the share sheet hand it the same words', async ({ app, page }) => {
  await page.addInitScript(() => {
    const w = window as unknown as { __shared: unknown[] }
    w.__shared = []
    Object.defineProperty(Navigator.prototype, 'canShare', { configurable: true, value: () => true })
    Object.defineProperty(Navigator.prototype, 'share', { configurable: true, value: async (d: unknown) => { w.__shared.push(d) } })
  })
  const row = await openAbout(app, page)
  await row.getByRole('button', { name: 'Share…' }).click()
  await expect.poll(() => page.evaluate(() => (window as unknown as { __shared: unknown[] }).__shared)).toEqual([{ text: MESSAGE }])

  await page.goto(`${app.stand.pageURL}/#/`)
  await page.getByRole('button', { name: 'Share', exact: true }).first().click()
  const sheet = page.locator('[data-share-invite]')
  await expect(sheet.getByText('Know someone who runs agents?')).toBeVisible()
  await sheet.getByRole('button', { name: 'Send Caprock to a colleague' }).click()
  await expect.poll(() => page.evaluate(() => (window as unknown as { __shared: unknown[] }).__shared)).toEqual([{ text: MESSAGE }])
})
