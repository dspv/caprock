/**
 * Add a computer by a short code (ADR-108 amended 2026-12-15), both ends and
 * the first open's welcome.
 *
 * - Where the user works: the sidebar's *Add a computer* opens Settings →
 *   Computers at Add a computer; the code is typed, the plan's ticks are
 *   folded and on by default, and after Add the panel follows the key the
 *   code carried to the joined computer and its steps.
 * - On the new computer: Link this computer to another shows the code in big
 *   type, then that it is linked and what the other computer sets up here.
 * - A new install's first open asks whether this is the first Caprock.
 *
 * The code routes are answered at the page: nothing reaches a relay, and the
 * shared stand's daemon shows no code and makes no key. The welcome's answer
 * never reaches the stand's daemon either.
 */
import type { Page } from '@playwright/test'
import { expect, test, noPhonesThere } from './fixtures'

const WIN = 'winPC1000000000000000000000000000000000000AB'
const CODE = 'K7Q-4MZ-81X'
const json = (b: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(b) })

async function noMachinesYet(page: Page, machines: () => unknown[]) {
  await page.route(/\/v1\/machines(\?.*)?$/, (r) => r.request().method() === 'GET' ? r.fulfill(json({ machines: machines() })) : r.fallback())
  await page.route(/\/v1\/machines\/sessions$/, (r) => r.fulfill(json({ machines: [] })))
  await page.route(/\/v1\/secrets\/received$/, (r) => r.fulfill(json({ arrivals: [] })))
}

test('Add a computer: the sidebar opens it, the code is typed, and the panel follows the join', async ({ app, page }) => {
  test.setTimeout(60_000)
  const now = Date.now()
  const pc = { id: WIN, name: 'Win PC1', relay: 'wss://relay.invalid', added_at: now, status: 'online', kind: 'machine', role: 'controller', version: '0.233.0', last_seen: now, streams: 0 }
  let joined = false
  let typed: unknown
  const steps = [
    { id: 'tool:git', kind: 'tool', label: 'Git', state: 'ok', detail: 'Installed.' },
    { id: 'tool:node', kind: 'tool', label: 'Node.js', state: 'running' },
  ]
  await noMachinesYet(page, () => [])
  await page.route(/\/v1\/machines\/add-by-code$/, (r) => {
    typed = r.request().postDataJSON()
    return r.fulfill(json({ state: 'waiting', expires_at: now + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online', setup: true, name: 'Win PC1' }))
  })
  await page.route(/\/v1\/machines\/join-key$/, (r) => r.fulfill(json(joined
    ? { state: 'joined', machine: pc, joiner: 'Win PC1', setup: true }
    : { state: 'joining', expires_at: now + 15 * 60_000, joiner: 'Win PC1', relay_status: 'online', setup: true })))
  await page.route(/\/v1\/machines\/[^/]+\/join-setup$/, (r) => r.fulfill(json({ steps, done: false })))
  await noPhonesThere(page)
  await page.setViewportSize({ width: 1440, height: 900 })
  await app.open()
  await page.goto(`${new URL(page.url()).origin}/?app=1#/`)

  // The sidebar's row, with none linked, opens the panel.
  await page.getByRole('button', { name: 'Add a computer' }).first().click()
  const panel = page.locator('[data-computers-panel="add"]')
  await expect(panel).toBeVisible()
  await expect(panel.getByRole('heading', { name: 'Add a computer' })).toBeVisible()
  const field = panel.getByLabel('Type the code the new computer shows.')
  await field.fill('k7q 4mz 81x')
  await expect(field).toHaveValue(CODE)
  // The plan, folded, as this computer is set up; the bypass warning unticked.
  await panel.locator('[data-add-plan] summary').click()
  const plan = panel.locator('[data-add-plan] [data-join-plan]')
  await expect(plan.getByRole('checkbox', { name: 'Python' })).toBeChecked()
  await expect(plan.getByRole('checkbox', { name: /Sign in to GitHub and Git as me/ })).toBeChecked()
  await expect(plan.getByRole('checkbox', { name: /I accept Claude Code/ })).not.toBeChecked()
  await panel.getByRole('button', { name: 'Add', exact: true }).click()

  const progress = page.locator('[data-add-computer-progress]')
  await expect(progress).toContainText('The code matched: Win PC1 has a key from this computer.')
  expect(typed).toEqual({ tools: ['git', 'node', 'gh', 'python'], sign_ins: true, code: CODE })
  await expect(progress).toContainText('Linking with Win PC1…', { timeout: 10_000 })

  joined = true
  await expect(page.locator('[data-add-computer-progress="joined"]')).toContainText('Linked with Win PC1.', { timeout: 10_000 })
  await expect(page.locator('[data-join-step="tool:node"]')).toHaveAttribute('data-state', 'running')
  await expect(page.locator('[data-add-open]')).toHaveText('Open Win PC1')
})

test('Link this computer to another: the code in big type, then linked with what is set up here', async ({ app, page }) => {
  test.setTimeout(60_000)
  const now = Date.now()
  let linked = false
  await noMachinesYet(page, () => [])
  await page.route(/\/v1\/machines\/join-code$/, (r) => {
    const m = r.request().method()
    if (m === 'DELETE') return r.fulfill(json({ withdrawn: true }))
    if (m === 'POST' || !linked) return r.fulfill(json({ state: 'waiting', code: CODE, expires_at: now + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online' }))
    return r.fulfill(json({ state: 'joined', from: 'MacBook', joined: { controller_name: 'MacBook', status: 'online' } }))
  })
  await page.route(/\/v1\/join\/progress$/, (r) => r.fulfill(json({ steps: [{ id: 'tool:git', kind: 'tool', label: 'Git', state: 'ok' }], done: false, from: 'MacBook' })))
  await page.setViewportSize({ width: 1440, height: 900 })
  await app.open()
  await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/computers`)

  await page.getByRole('button', { name: 'Link this computer to another' }).click()
  const panel = page.locator('[data-computers-panel="code"]')
  await expect(panel.locator(`[data-join-code="${CODE}"]`)).toBeVisible()
  await expect(panel.locator('[data-join-code]')).toContainText('K7Q·4MZ·81X')
  await expect(panel).toContainText('Type this code on your other computer: Computers → + Add a computer.')
  await expect(panel.locator('[data-code-line]')).toHaveText('Waiting for your other computer…')

  linked = true
  await expect(panel.getByRole('status')).toHaveText('✓ Linked to MacBook.', { timeout: 10_000 })
  await expect(panel.locator('[data-join-step="tool:git"]')).toHaveAttribute('data-state', 'ok')
})

test('a new install’s first open asks whether this is its first Caprock', async ({ app, page }) => {
  // A fresh install as the page sees it: the daemon kept no answer. The
  // answer is kept on the page only, never written to the stand's daemon.
  await page.route(/\/v1\/settings$/, async (route) => {
    const req = route.request()
    const res = await route.fetch({ method: 'GET', postData: undefined })
    const body = await res.json() as Record<string, unknown>
    if (req.method() === 'GET' || (req.postData() ?? '').includes('welcome')) {
      await route.fulfill({ response: res, json: { ...body, prompts: {} } })
      return
    }
    await route.continue()
  })
  await page.route(/\/v1\/machines\/join-code$/, (r) => r.request().method() === 'DELETE'
    ? r.fulfill(json({ withdrawn: true }))
    : r.fulfill(json({ state: 'waiting', code: CODE, expires_at: Date.now() + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online' })))
  await page.setViewportSize({ width: 1440, height: 900 })
  await app.open()
  const dialog = page.getByRole('dialog', { name: 'Welcome to Caprock' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('Is this your first Caprock?')
  await dialog.getByRole('button', { name: /I use Caprock on another computer/ }).click()
  await expect(dialog.locator(`[data-join-code="${CODE}"]`)).toBeVisible()
  await dialog.getByRole('button', { name: 'Back' }).click()
  await dialog.getByRole('button', { name: /This is my first Caprock/ }).click()
  await expect(dialog).toBeHidden()
})
