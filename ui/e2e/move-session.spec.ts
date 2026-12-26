/**
 * Continue on another computer (ADR-137), from the sidebar row's menu: the
 * sheet says what goes and what stays before anything is asked to move, and
 * Move sends one request for that session and computer. The other computer
 * is stubbed at the page; the move itself between two daemons is
 * internal/smoke/movesession_test.go.
 */
import { expect, test } from './fixtures'

const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })

test('a session row offers the linked computer, and the sheet says what goes before it moves', async ({ app, page }) => {
  const s = app.session('alpha')
  const m5 = { id: 'm5', name: 'M5', relay: '', added_at: 1, status: 'online', role: 'controller', kind: 'machine', streams: 0 }
  await page.route(/\/v1\/machines(\?.*)?$/, (r) => r.fulfill(json({ machines: [m5] })))
  await page.route('**/v1/machines/sessions', (r) => r.fulfill(json({ machines: [{ id: 'm5', name: 'M5', sessions: [] }] })))
  await page.route('**/v1/m/m5/v1/setup', (r) => r.fulfill(json({ os: 'macos', items: [], agents: [] })))
  await page.route('**/v1/m/m5/v1/resources', (r) => r.fulfill(json({ at: 1, sessions: [], machine: { cpus: 8, mem_total: 16 * 2 ** 30, mem_available: 8 * 2 ** 30 } })))
  await page.route('**/v1/moves/check', (r) => r.fulfill(json({ from: 'M1', to: 'M5', branch: 'feat/checkout', unpushed: 2, changed: 3, new: 1, live: true, owned: true, shells: 1, repo: '/code/app' })))
  const moves: unknown[] = []
  await page.route('**/v1/moves', (r) => {
    moves.push(JSON.parse(r.request().postData() ?? '{}'))
    return r.fulfill({ status: 200, contentType: 'application/x-ndjson', body: `${JSON.stringify({ step: 'reading' })}\n${JSON.stringify({ error: 'It did not start on M5: Claude Code closed as soon as it started', state: 'error' })}\n` })
  })
  await app.open()
  await app.row(s.name).first().click({ button: 'right' })
  await page.getByRole('menuitem', { name: 'Continue on M5…' }).click()
  const sheet = page.getByRole('dialog', { name: 'Continue on another computer' })
  await expect(sheet.getByText('Branch feat/checkout, with 2 commits not pushed anywhere')).toBeVisible()
  await expect(sheet.getByText(/Files git ignores: \.env/)).toBeVisible()
  await expect(sheet.getByText('Its background work stops: 1 command.')).toBeVisible()
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-ask.png` })
  expect(moves).toEqual([])
  await sheet.getByRole('button', { name: 'Move', exact: true }).click()
  await expect(sheet.getByText(/It did not start on M5/)).toBeVisible()
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-failed.png` })
  expect(moves).toEqual([{ session: s.id, from: '', to: 'm5' }])
  await sheet.getByRole('button', { name: 'Cancel' }).click()
  await expect(sheet).toHaveCount(0)
})
