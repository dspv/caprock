/**
 * The cockpit's model chip (ADR-135): its menu opens inside the window at
 * every panel width, a pick is sent for this session, and the chip names what
 * the daemon answered. The daemon's half, Claude Code's own /model menu, is
 * internal/agents/modelswitch_test.go; here its answer is stubbed.
 *
 * The same menu stands in the chat's field and in the composer under a
 * terminal (owner, 2026-12-28), opening upwards.
 */
import { expect, test } from './fixtures'

test('the model chip switches a running session’s model and effort', async ({ app, page }) => {
  const asked: unknown[] = []
  await page.route(/\/v1\/agents\/[^/]+\/model$/, async (r) => {
    const body = r.request().postDataJSON() as { model?: string; effort?: string }
    asked.push(body)
    await r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ session_id: 'x', model: body.model === 'sonnet' ? 'Sonnet 5.6' : 'Opus 5.6', effort: body.effort ?? 'medium' }) })
  })
  // The stand's sessions have no reply yet, so no model: name one.
  await page.route(/\/v1\/sessions(\?.*)?$/, async (r) => {
    const res = await r.fetch()
    const body = await res.json() as { sessions?: Record<string, unknown>[] } | Record<string, unknown>[]
    for (const s of Array.isArray(body) ? body : body.sessions ?? []) Object.assign(s, { model: 'claude-opus-5-6', model_display: 'Opus 5.6', effort: 'high' })
    await r.fulfill({ response: res, json: body })
  })
  await app.open()
  await app.openSession('alpha')
  const chip = page.locator('button[data-hero-model]')
  await expect(chip).toContainText('Opus 5.6')

  const menu = page.getByRole('menu', { name: 'Model and effort' })
  for (const w of [280, 400]) {
    await page.evaluate((px) => document.documentElement.style.setProperty('--app-inspector-w', `${px}px`), w)
    await chip.click()
    const box = (await menu.boundingBox())!
    const view = page.viewportSize()!
    expect(box.x, `at ${w}px`).toBeGreaterThanOrEqual(0)
    expect(box.x + box.width, `at ${w}px`).toBeLessThanOrEqual(view.width)
    expect(await menu.evaluate((el) => el.scrollWidth - el.clientWidth), `at ${w}px`).toBe(0)
    await page.keyboard.press('Escape')
    await expect(menu).toBeHidden()
  }

  await chip.click()
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}/1.png` })
  await menu.getByRole('menuitemradio', { name: /^Sonnet/ }).click()
  await expect(menu).toBeHidden()
  await expect(chip).toContainText('Sonnet 5.6 · medium')
  await chip.click()
  await menu.getByRole('menuitemradio', { name: 'max effort' }).click()
  await expect(menu).toBeHidden()
  expect(asked).toEqual([{ model: 'sonnet' }, { effort: 'max' }])

  // The panel's actions fit one row: no Dashboard link (owner, 2026-12-26).
  const actions = page.locator('[data-inspector-actions]')
  await expect(actions.getByRole('link')).toHaveCount(0)
  await expect(actions.getByRole('button', { name: 'Close the tab' })).toBeVisible()
  if (process.env.SHOT) { await actions.scrollIntoViewIfNeeded(); await page.screenshot({ path: `${process.env.SHOT}/2.png` }) }
})

for (const where of ['chat', 'composer'] as const) {
  test(`the ${where}'s field has the model menu, and keeps what is typed`, async ({ app, page }) => {
    const asked: unknown[] = []
    await page.route(/\/v1\/agents\/[^/]+\/model$/, async (r) => {
      asked.push(r.request().postDataJSON())
      await r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ session_id: 'x', model: 'Opus 5.6', effort: 'low' }) })
    })
    await page.route(/\/v1\/sessions(\?.*)?$/, async (r) => {
      const res = await r.fetch()
      const body = await res.json() as { sessions?: Record<string, unknown>[] } | Record<string, unknown>[]
      for (const s of Array.isArray(body) ? body : body.sessions ?? []) Object.assign(s, { model: 'claude-opus-5-6', model_display: 'Opus 5.6', effort: 'high' })
      await r.fulfill({ response: res, json: body })
    })
    if (where === 'composer') await page.addInitScript(() => { localStorage.setItem('caprock.app.composer', '1') })
    else await page.addInitScript((id) => { localStorage.setItem('caprock.app.session-view', JSON.stringify({ [id]: 'chat' })) }, app.session('alpha').id)
    await app.open()
    if (where === 'chat') await app.row('e2e alpha').first().click()
    else await app.openSession('alpha')
    const field = where === 'chat' ? page.getByPlaceholder('Message…') : page.locator('[data-composer]').getByRole('textbox', { name: /^Message / })
    await field.fill('Fix the login bug')
    const chip = page.locator('button[data-field-model]')
    await expect(chip).toContainText('Opus 5.6 · high')
    await chip.click()
    const menu = page.getByRole('menu', { name: 'Model and effort' })
    const [m, c, view] = [(await menu.boundingBox())!, (await chip.boundingBox())!, page.viewportSize()!]
    expect(m.y).toBeGreaterThanOrEqual(0)
    expect(m.y + m.height).toBeLessThanOrEqual(c.y)
    expect(m.x + m.width).toBeLessThanOrEqual(view.width)
    if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}/${where}.png` })
    await menu.getByRole('menuitemradio', { name: 'low effort' }).click()
    await expect(menu).toBeHidden()
    await expect(chip).toContainText('Opus 5.6 · low')
    expect(asked).toEqual([{ effort: 'low' }])
    await expect(field).toHaveValue('Fix the login bug')
  })
}

test('a Codex session has the menu too, with the models Codex lists', async ({ app, page }) => {
  const asked: unknown[] = []
  await page.route(/\/v1\/agents\/[^/]+\/model$/, async (r) => {
    asked.push(r.request().postDataJSON())
    await r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ session_id: 'x', model: 'GPT-6.1-Sol', effort: 'high' }) })
  })
  await page.route(/\/v1\/agents\/catalog$/, async (r) => {
    const models = ['GPT-6.3-Astra', 'GPT-6.2-Sol', 'GPT-6.2-Astra', 'GPT-6.1 Terra', 'GPT-6.1-Sol', 'GPT-6-Astra', 'GPT-6-Sol', 'GPT-6-Luna', 'GPT-5.6-Sol', 'GPT-5.6-Terra']
      .map((label) => ({ id: label.toLowerCase().replace(' ', '-'), label }))
    await r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ agents: [{ id: 'codex', label: 'Codex', installed: true, ready: true, observed: true, prompt: true, models }] }) })
  })
  await page.route(/\/v1\/sessions(\?.*)?$/, async (r) => {
    const res = await r.fetch()
    const body = await res.json() as { sessions?: Record<string, unknown>[] } | Record<string, unknown>[]
    for (const s of Array.isArray(body) ? body : body.sessions ?? []) Object.assign(s, { agent: 'codex', model: 'gpt-6-astra', model_display: 'GPT-6 Astra', effort: 'low' })
    await r.fulfill({ response: res, json: body })
  })
  await page.addInitScript((id) => { localStorage.setItem('caprock.app.session-view', JSON.stringify({ [id]: 'chat' })) }, app.session('alpha').id)
  await app.open()
  await app.row('e2e alpha').first().click()
  const chip = page.locator('button[data-field-model]')
  await expect(chip).toContainText('GPT-6 Astra · low')
  await chip.click()
  const menu = page.getByRole('menu', { name: 'Model and effort' })
  await expect(menu.locator('[data-model-row]')).toHaveCount(10)
  await expect(menu.getByRole('menuitemradio', { name: /^GPT-6-Astra/ })).toHaveAttribute('aria-checked', 'true')
  const [m, c] = [(await menu.boundingBox())!, (await chip.boundingBox())!]
  expect(m.y).toBeGreaterThanOrEqual(0)
  expect(m.y + m.height).toBeLessThanOrEqual(c.y)
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}/codex.png` })
  await menu.getByRole('menuitemradio', { name: 'high effort', exact: true }).click()
  await expect(menu).toBeHidden()
  await expect(chip).toContainText('GPT-6.1-Sol · high')
  expect(asked).toEqual([{ effort: 'high' }])
})
