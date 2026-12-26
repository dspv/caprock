/**
 * The permission card with the inspector open (owner's screenshot,
 * 2026-12-26): it was drawn in the agent's block at the top of the panel, so
 * a panel scrolled down to Spend showed a session waiting and no card. It
 * stays in view however far the panel is scrolled. The prompt is stubbed at
 * the page; nothing is typed into the session.
 */
import { expect, test } from './fixtures'

test('the permission card stays in view in a scrolled inspector', async ({ app, page }) => {
  const long = Array.from({ length: 60 }, (_, i) => `echo "line ${i} of a long command that is asked about"`).join('\n')
  await page.route('**/v1/agents/*/permission', (r) => r.request().method() === 'GET'
    ? r.fulfill({ json: { permission: { id: 'p1', tool: 'Bash', detail: long, since: new Date().toISOString() } } })
    : r.continue())
  await page.setViewportSize({ width: 1440, height: 620 })
  await app.open()
  await app.openSession('alpha').catch(async () => {
    await app.row(app.session('alpha').name).first().click()
  })
  const panel = page.getByRole('complementary', { name: 'Inspector' })
  const card = panel.getByRole('alertdialog', { name: 'Permission prompt' })
  await expect(card).toHaveCount(1)
  await expect(card).toBeInViewport()
  const top = await panel.evaluate((el) => { el.scrollTop = el.scrollHeight; return el.scrollTop })
  expect(top, 'the panel scrolls').toBeGreaterThan(200)
  await expect(card.getByRole('button', { name: 'Yes' })).toBeInViewport({ ratio: 1 })
  await expect(card.getByRole('button', { name: 'No', exact: true })).toBeInViewport({ ratio: 1 })
  // On top of the sections it stands over, not under them.
  const hit = await card.getByRole('button', { name: 'Yes' }).evaluate((b) => {
    const r = b.getBoundingClientRect()
    return b.contains(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2))
  })
  expect(hit).toBe(true)
  // The whole command unfolded, the sections still have room under the card.
  await card.getByRole('button', { name: 'Show the whole command' }).click()
  await expect(card.getByRole('button', { name: 'Yes' })).toBeInViewport({ ratio: 1 })
  if (process.env.CAPROCK_SHOTS_DIR) await page.screenshot({ path: `${process.env.CAPROCK_SHOTS_DIR}/permission-card.png` })
})
