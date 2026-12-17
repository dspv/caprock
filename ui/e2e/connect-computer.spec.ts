/**
 * Connect a computer (ADR-108 amended 2026-12-16): one screen, the same on
 * both computers — this computer's code in big type, and a field for the
 * other's — and pairing works whichever side types the code.
 *
 * - The sidebar's + opens Settings → Devices → Computers on the Connect screen; the
 *   code is shown with no click.
 * - This computer types the other's code and hosts (direction "host"): the
 *   screen follows the key it handed over to the linked computer.
 * - This computer types the other's code and joins (direction "join"): the
 *   screen follows its own join to *Connected to <name>* and what that one
 *   sets up here.
 * - The other computer types this one's code and this one hosts ("hosted"):
 *   the screen follows the key here.
 * - A new install's first open asks whether this is the first Caprock, and
 *   *I use Caprock on another computer* opens the same screen, its code
 *   shown to join.
 *
 * The code routes are answered at the page: nothing reaches a relay, and the
 * shared stand's daemon shows no code and makes no key. (Two real daemons
 * pairing both ways through a relay are internal/smoke's
 * TestTwoDaemonsLinkWithACode and TestTwoDaemonsLinkWithACodeTypedTheOtherWay.)
 */
import type { Page, Route } from '@playwright/test'
import { expect, test, noPhonesThere } from './fixtures'

const WIN = 'winPC1000000000000000000000000000000000000AB'
const MINE = 'K7Q-4MZ-81X'
const THEIRS = 'A1B-2C3-D4E'
const json = (b: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(b) })

async function noMachinesYet(page: Page, machines: () => unknown[]) {
  await page.route(/\/v1\/machines(\?.*)?$/, (r) => r.request().method() === 'GET' ? r.fulfill(json({ machines: machines() })) : r.fallback())
  await page.route(/\/v1\/machines\/sessions$/, (r) => r.fulfill(json({ machines: [] })))
  await page.route(/\/v1\/secrets\/received$/, (r) => r.fulfill(json({ arrivals: [] })))
  // Nothing of a terminal or cloud CLI to bring (ADR-129): the stand's
  // daemon would find iTerm2 in the host's /Applications.
  await page.route(/\/v1\/carry\/offer$/, (r) => r.fulfill(json({ offer: { cloud: [], sign_in_there: [], gitlab: [] } })))
}

/**
 * This computer's code, as GET/POST /v1/machines/join-code answers it: none
 * until the screen shows one; `later` takes over once set.
 */
function codeRoute(later: () => unknown) {
  const now = Date.now()
  const shown = { state: 'waiting', code: MINE, expires_at: now + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online' }
  let posted = false
  return (r: Route) => {
    const m = r.request().method()
    if (m === 'DELETE') { posted = false; return r.fulfill(json({ withdrawn: true })) }
    if (m === 'GET') return r.fulfill(json(later() ?? (posted ? shown : { state: 'none' })))
    posted = true
    return r.fulfill(json(shown))
  }
}

async function openConnect(page: Page) {
  await noPhonesThere(page)
  await page.setViewportSize({ width: 1440, height: 900 })
}

test('Connect a computer: the sidebar opens it, the code shows by itself, and typing the other\'s code this one hosts', async ({ app, page }) => {
  test.setTimeout(60_000)
  const now = Date.now()
  const pc = { id: WIN, name: 'Win PC1', relay: 'wss://relay.invalid', added_at: now, status: 'online', kind: 'machine', role: 'controller', version: '0.233.0', last_seen: now, streams: 0 }
  let joined = false
  let typed: unknown
  let shownWith: unknown
  await noMachinesYet(page, () => [])
  const mine = codeRoute(() => undefined)
  await page.route(/\/v1\/machines\/join-code$/, (r) => {
    if (r.request().method() === 'POST') shownWith = r.request().postDataJSON()
    return mine(r)
  })
  await page.route(/\/v1\/machines\/add-by-code$/, (r) => {
    typed = r.request().postDataJSON()
    return r.fulfill(json({ state: 'waiting', expires_at: now + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online', setup: true, name: 'Win PC1', direction: 'host' }))
  })
  await page.route(/\/v1\/machines\/join-key$/, (r) => r.fulfill(json(joined
    ? { state: 'joined', machine: pc, joiner: 'Win PC1', setup: true }
    : { state: 'joining', expires_at: now + 15 * 60_000, joiner: 'Win PC1', relay_status: 'online', setup: true })))
  await page.route(/\/v1\/machines\/[^/]+\/join-setup$/, (r) => r.fulfill(json({ steps: [{ id: 'tool:git', kind: 'tool', label: 'Git', state: 'ok' }, { id: 'tool:node', kind: 'tool', label: 'Node.js', state: 'running' }], done: false })))
  await openConnect(page)
  await app.open()
  await page.goto(`${new URL(page.url()).origin}/?app=1#/`)

  // The sidebar's row, with none linked, opens the one screen.
  await page.locator('[data-add-machine]').click()
  const screen = page.locator('[data-connect-computer]')
  await expect(screen.getByRole('heading', { name: 'Connect a computer' })).toBeVisible()
  // No click: this computer's code is there, with the plan its key carries if it hosts.
  await expect(screen.locator(`[data-join-code="${MINE}"]`)).toContainText('K7Q·4MZ·81X')
  expect(shownWith).toEqual({ tools: ['git', 'node', 'gh', 'python'], sign_ins: true })
  await expect(screen.locator('[data-code-line]')).toHaveText('Waiting for the code to be typed on the other computer…')
  await expect(screen.locator('[data-code-how]')).toContainText('Type this code on your other computer')
  await expect(screen.locator('[data-connect-advanced]')).not.toHaveAttribute('open', '')
  // One Advanced on screen: the section's own is not drawn under the card.
  await expect(page.getByText('Advanced', { exact: true })).toHaveCount(1)
  await expect(page.locator('[data-computers-advanced]')).toHaveCount(0)

  // One code, typed once: the field for the other's is folded until asked for.
  await expect(screen.getByLabel('Type the other computer\'s code')).toHaveCount(0)
  await screen.getByRole('button', { name: 'The other computer is showing a code?' }).click()
  const field = screen.getByLabel('Type the other computer\'s code')
  await expect(field).toBeFocused()
  await field.fill('a1b 2c3 d4e')
  await expect(field).toHaveValue(THEIRS)
  await screen.getByRole('button', { name: 'Connect', exact: true }).click()
  expect(typed).toEqual({ tools: ['git', 'node', 'gh', 'python'], sign_ins: true, code: THEIRS })
  await expect(page.locator('[data-connect-result]')).toHaveText('Connecting Win PC1…')

  joined = true
  await expect(page.locator('[data-add-computer-progress="joined"]')).toBeVisible({ timeout: 10_000 })
  await expect(page.locator('[data-connect-result]')).toHaveText('✓ Connected to Win PC1')
  await expect(page.locator('[data-join-step="tool:node"]')).toHaveAttribute('data-state', 'running')
  await expect(page.locator('[data-add-open]')).toHaveText('Open Win PC1')

  // Named right away: the name in the heading is the field.
  let renamedTo: unknown
  await page.route(new RegExp(`/v1/machines/${WIN}$`), (r) => {
    if (r.request().method() !== 'PATCH') return r.fallback()
    renamedTo = r.request().postDataJSON()
    return r.fulfill(json({ ...pc, name: 'Studio PC' }))
  })
  await page.locator('[data-connect-name]').click()
  const name = page.getByLabel('Computer name')
  await expect(name).toBeFocused()
  await name.fill('Studio PC')
  await name.press('Enter')
  await expect(page.locator('[data-connect-result]')).toHaveText('✓ Connected to Studio PC')
  expect(renamedTo).toEqual({ name: 'Studio PC' })
  await expect(page.locator('[data-add-open]')).toHaveText('Open Studio PC')
})

test('Connect a computer: typing the other\'s code, this one joins it and says what is set up here', async ({ app, page }) => {
  test.setTimeout(60_000)
  let linked: unknown
  await noMachinesYet(page, () => [])
  await page.route(/\/v1\/machines\/join-code$/, codeRoute(() => linked))
  await page.route(/\/v1\/machines\/add-by-code$/, (r) => r.fulfill(json({ state: 'none', name: 'MacBook', direction: 'join' })))
  await page.route(/\/v1\/join\/progress$/, (r) => r.fulfill(json({ steps: [{ id: 'tool:git', kind: 'tool', label: 'Git', state: 'ok' }], done: false, from: 'MacBook' })))
  await openConnect(page)
  await app.open()
  await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/computers`)

  await page.locator('[data-connect-open]').click()
  const screen = page.locator('[data-connect-computer]')
  await expect(screen.locator(`[data-join-code="${MINE}"]`)).toBeVisible()
  await screen.getByRole('button', { name: 'The other computer is showing a code?' }).click()
  await screen.getByLabel('Type the other computer\'s code').fill(THEIRS)
  await screen.getByLabel('Type the other computer\'s code').press('Enter')
  linked = { state: 'joining', from: 'MacBook' }
  await expect(page.locator('[data-connect-result]')).toHaveText('Connecting to MacBook…')

  linked = { state: 'joined', from: 'MacBook', joined: { controller_name: 'MacBook', status: 'online' } }
  await expect(page.locator('[data-connect-result]')).toHaveText('✓ Connected to MacBook', { timeout: 10_000 })
  await expect(page.locator('[data-join-step="tool:git"]')).toHaveAttribute('data-state', 'ok')
})

test('Connect a computer: the other typed this one\'s code, and this one hosts', async ({ app, page }) => {
  test.setTimeout(60_000)
  const now = Date.now()
  const mini = { id: WIN, name: 'Mac mini', relay: 'wss://relay.invalid', added_at: now, status: 'online', kind: 'machine', role: 'controller', version: '0.236.0', last_seen: now, streams: 0 }
  let hosted: unknown
  let joined = false
  await noMachinesYet(page, () => (joined ? [mini] : []))
  await page.route(/\/v1\/machines\/join-code$/, codeRoute(() => hosted))
  await page.route(/\/v1\/machines\/join-key$/, (r) => r.fulfill(json(joined
    ? { state: 'joined', machine: mini, joiner: 'Mac mini' }
    : { state: 'joining', expires_at: now + 15 * 60_000, joiner: 'Mac mini', relay_status: 'online' })))
  await page.route(/\/v1\/machines\/[^/]+\/join-setup$/, (r) => r.fulfill(json({ steps: [] })))
  await page.route(/\/v1\/m\/[^/]+\//, (r) => r.fulfill(json({ error: 'not in this test' }, 404)))
  await openConnect(page)
  await app.open()
  await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/computers`)

  await page.locator('[data-connect-open]').click()
  const screen = page.locator('[data-connect-computer]')
  await expect(screen.locator(`[data-join-code="${MINE}"]`)).toBeVisible()
  hosted = { state: 'hosted', from: 'Mac mini' }
  await expect(page.locator('[data-connect-result]')).toHaveText('Connecting Mac mini…', { timeout: 10_000 })
  joined = true
  await expect(page.locator('[data-connect-result]')).toHaveText('✓ Connected to Mac mini', { timeout: 10_000 })
  await page.locator('[data-connect-done]').click()
  await expect(page.locator(`[data-computer="${WIN}"] [data-computer-state]`)).toHaveText('online', { timeout: 10_000 })
})

test('a new install’s first open asks whether this is its first Caprock, and the other answer opens Connect', async ({ app, page }) => {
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
  let shownWith: unknown
  const mine = codeRoute(() => undefined)
  await page.route(/\/v1\/machines\/join-code$/, (r) => {
    if (r.request().method() === 'POST') shownWith = r.request().postDataJSON()
    return mine(r)
  })
  await page.setViewportSize({ width: 1440, height: 900 })
  await app.open()
  const dialog = page.getByRole('dialog', { name: 'Welcome to Caprock' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('Is this your first Caprock?')
  await dialog.getByRole('button', { name: /I use Caprock on another computer/ }).click()
  await expect(dialog.locator(`[data-join-code="${MINE}"]`)).toBeVisible()
  await expect(dialog.locator('[data-code-how]')).toContainText('Type this code on your other computer')
  await expect(dialog.getByLabel('Type the other computer\'s code')).toHaveCount(0)
  await dialog.getByRole('button', { name: 'The other computer is showing a code?' }).click()
  await expect(dialog.getByLabel('Type the other computer\'s code')).toBeVisible()
  expect(shownWith).toMatchObject({ join: true })
  await dialog.getByRole('button', { name: 'Back' }).click()
  await dialog.getByRole('button', { name: /This is my first Caprock/ }).click()
  await expect(dialog).toBeHidden()
})

/** True when the whole of `sel` lies inside the window and inside the Connect panel's sides. */
async function seenWhole(page: Page, sel: string): Promise<boolean> {
  return page.evaluate((s) => {
    const el = document.querySelector(s)
    const panel = document.querySelector('[data-connect-computer]')
    if (!el || !panel) return false
    const r = el.getBoundingClientRect()
    const p = panel.getBoundingClientRect()
    return r.top >= 0 && r.bottom <= window.innerHeight && r.left >= Math.max(0, p.left) - 0.5 && r.right <= Math.min(window.innerWidth, p.right) + 0.5
  }, sel)
}

for (const [width, height] of [[720, 480], [1100, 700]] as const) {
  test(`Connect a computer at ${width}×${height}: the code and what to do with it are in view, nothing cut`, async ({ app, page }) => {
    await noMachinesYet(page, () => [])
    await page.route(/\/v1\/machines\/join-code$/, codeRoute(() => undefined))
    await noPhonesThere(page)
    // 720×480 is the app window's smallest (app/src-tauri/src/shell.rs).
    await page.setViewportSize({ width, height })
    await app.open()
    await page.locator('[data-add-machine]').click()
    const screen = page.locator('[data-connect-computer]')
    await expect(screen.locator(`[data-join-code="${MINE}"]`)).toBeVisible()
    for (const sel of ['[data-join-code]', '[data-code-how]', '[data-code-line]', '[data-connect-theirs-open]']) {
      await expect.poll(() => seenWhole(page, sel), { message: `${sel} in view at ${width}×${height}` }).toBe(true)
    }
    await screen.getByRole('button', { name: 'The other computer is showing a code?' }).click()
    for (const sel of ['#connect-code', '[data-add-go]']) {
      await expect.poll(() => seenWhole(page, sel), { message: `${sel} in view at ${width}×${height}` }).toBe(true)
    }
  })
}
