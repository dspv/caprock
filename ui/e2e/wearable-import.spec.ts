import { expect, test } from './fixtures'

// A Bee fact file and a Limitless lifelog, picked as a person picks them: the
// memory is listed under its source, what was said is not kept, and Remove
// takes one source out after asking (docs/wearable-exports.md).
test('a Limitless lifelog and Bee facts import from a file, and one source is removed', async ({ app, page }) => {
  // The stand is shared: start without what another run imported, and leave nothing.
  const clear = () => page.evaluate(async () => {
    const r = await Promise.all(['limitless', 'bee'].map((source) => fetch(`/v1/brain/imports/${source}`, { method: 'DELETE' })))
    return r.map((x) => x.status)
  })
  await page.goto(`${app.stand.pageURL}/#/brain`)
  expect(await clear()).toEqual([200, 200])
  await page.getByRole('button', { name: 'Import Limitless or Bee…' }).click()
  const sheet = page.getByRole('dialog', { name: 'Import Limitless or Bee' })
  const pick = (name: string, text: string) =>
    sheet.locator('input[type=file]').setInputFiles({ name, mimeType: 'text/markdown', buffer: Buffer.from(text) })
  await pick('2025-01-15_09h30m00s_Trip.md',
    '# Planning the Lisbon trip\n\n## Flights compared\n\n### The morning one is cheaper\n\n> [1](#startMs=1736933400000&endMs=1736933405000): words said aloud\n')
  await expect(sheet.getByText('Limitless: 1 new')).toBeVisible()
  await pick('facts.md', '# Facts\n\n## Confirmed\n\n- Plays the cello [music] (2026-04-01T08:00:00.000Z, id 5)\n')
  await expect(sheet.getByText('Bee: 1 new')).toBeVisible()
  await sheet.locator('[data-import-source=bee]').getByRole('button', { name: 'Remove…' }).click()
  await sheet.getByRole('button', { name: 'Remove them' }).click()
  await expect(sheet.getByText('1 removed.')).toBeVisible()
  await expect(sheet.locator('[data-import-source=bee]')).toHaveCount(0)
  await sheet.getByRole('button', { name: 'Done' }).click()
  await expect(page.getByText('Planning the Lisbon trip').first()).toBeVisible()
  await expect(page.getByText('Plays the cello')).toHaveCount(0)
  await expect(page.getByText('words said aloud')).toHaveCount(0)
  expect(await clear()).toEqual([200, 200])
})
