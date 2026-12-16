/**
 * The first-run question (#1180, lib/offer.ts `found-via`), against the
 * sandboxed stand. The shared stand is an install past its first run (its
 * config answers the question, stand.ts), so this spec owns its state on the
 * page: the daemon's answers reach the page without that mark, and the
 * page's writes of it never reach the daemon. Send is answered by the page
 * route, never by the daemon, which would forward it to caprock.dev.
 */
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

const TITLE = 'How did you find Caprock?'
const CHOICES = ['A colleague', 'A video', 'ChatGPT or another AI', 'Search', 'A post', 'Other']

/** A fresh install as the page sees it; returns what Send posted. */
async function freshInstall(page: Page): Promise<string[]> {
  await page.route(/\/v1\/settings$/, async (route) => {
    const req = route.request()
    const res = await route.fetch({ method: 'GET', postData: undefined })
    const body = await res.json() as { prompts?: Record<string, number> }
    // The first open's welcome (components/FirstRun.tsx) answered: this
    // spec is about the question after it. The setup strip's clock started
    // long ago, as on an install that updated with the question still due:
    // on a first open it would wait for real use (SetupStrip.tsx).
    const long = Date.parse('2026-01-01T00:00:00Z')
    const prompts = { ...Object.fromEntries(Object.entries(body.prompts ?? {}).filter(([k]) => !k.startsWith('offer-found-via-') && !k.startsWith('setup-'))), 'welcome-done': long, 'setup-first-seen': long }
    if (req.method() === 'GET' || (req.postData() ?? '').includes('found-via')) {
      await route.fulfill({ response: res, json: { ...body, prompts } })
      return
    }
    await route.continue()
  })
  const posted: string[] = []
  await page.route(/\/v1\/offer$/, async (route) => {
    posted.push(route.request().postData() ?? '')
    await route.fulfill({ json: { status: 'sent' } })
  })
  return posted
}

test('asks on the first open, sends only the one answer on Send, and thanks', async ({ app, page }, info) => {
  const posted = await freshInstall(page)
  await app.open()
  const strip = page.getByRole('region', { name: 'Question from Caprock' })
  await expect(strip).toContainText(TITLE)
  await expect(strip).toContainText('One question, asked once.')
  await expect(strip).toContainText('Sends this one answer to caprock.dev. Nothing else.')
  await expect(strip.locator('.of-opt')).toHaveText(CHOICES)
  await expect(strip.locator('input, textarea')).toHaveCount(0)
  // The strip sits above the status strip, inside the window.
  const box = (await strip.boundingBox())!
  expect(box.y + box.height).toBeLessThanOrEqual(page.viewportSize()!.height)
  const send = strip.getByRole('button', { name: 'Send' })
  await expect(send).toBeDisabled()
  await strip.getByRole('button', { name: 'A colleague' }).click()
  await strip.screenshot({ path: info.outputPath('first-run-question.png') })
  expect(posted).toEqual([])
  await send.click()
  await expect(strip).toContainText('Thanks. That helps us decide.')
  expect(posted.map((b) => JSON.parse(b))).toEqual([{ offer: 'found-via', answers: { q1: 'colleague' } }])
})

test('Skip sends nothing, and the setup strip follows', async ({ app, page }) => {
  const posted = await freshInstall(page)
  // The setup strip's own facts, owned here: no phone paired (another spec
  // may have paired one with the shared stand), and real use.
  await page.route(/\/v1\/pair\/state$/, async (route) => {
    const res = await route.fetch()
    await route.fulfill({ response: res, json: { ...(await res.json() as object), devices: [] } })
  })
  await page.route(/\/v1\/history\?range=all/, async (route) => {
    const res = await route.fetch()
    const body = await res.json() as { totals: object }
    await route.fulfill({ response: res, json: { ...body, totals: { ...body.totals, days: 5, sessions: 15 } } })
  })
  await app.open()
  const strip = page.getByRole('region', { name: 'Question from Caprock' })
  await expect(strip).toContainText(TITLE)
  await expect(page.getByRole('region', { name: 'Take Caprock with you' })).toHaveCount(0)
  await strip.getByRole('button', { name: 'Search' }).click()
  await strip.getByRole('button', { name: 'Skip', exact: true }).click()
  await expect(strip).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'Take Caprock with you' })).toBeVisible()
  expect(posted).toEqual([])
})

test('is not shown at phone width', async ({ app, page }) => {
  await freshInstall(page)
  await page.setViewportSize({ width: 390, height: 844 })
  const read = page.waitForResponse((r) => /\/v1\/settings$/.test(r.url()) && r.request().method() === 'GET')
  await app.open()
  // The daemon's answers are read, the only thing the question waits for on a wide window.
  await read
  await expect(page.getByText(TITLE)).toHaveCount(0)
})
