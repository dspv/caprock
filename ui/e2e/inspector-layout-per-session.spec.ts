/**
 * The right panel's layout per session (.ai/04-ui.md § Inspector, *A layout
 * per session*; owner, 2026-12-02, translated: "switched together with
 * switching sessions … shown at once as configured").
 *
 * The spec starts two sessions of its own (the stand's shared ones are
 * driven by other specs) and reads the inspector, never the terminal: Now
 * folded in A; B, never changed, opens on the default with nothing to
 * reset; back in A, Now is folded on the first frame after the click;
 * *Reset layout* puts A back on the default.
 */
import type { Locator, Page } from '@playwright/test'
import { expect, stopAgent, test, type App } from './fixtures'

const A = 'e2e layout A'
const B = 'e2e layout B'

/** A session of this spec's own, named, in the alpha project's folder. */
async function startOwn(app: App, name: string): Promise<string> {
  const d = app.stand.daemonURL
  const r = await fetch(`${d}/v1/agents`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ cwd: app.session('alpha').cwd }) })
  const { session_id: id } = await r.json() as { session_id: string }
  expect(r.ok && id, 'spawn').toBeTruthy()
  const n = await fetch(`${d}/v1/sessions/${id}/name`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }) })
  expect(n.ok, 'name').toBe(true)
  return id
}

test('a fold made in one session stays with it, and the other keeps the default', async ({ app, page }) => {
  const ids: string[] = []
  try {
    ids.push(await startOwn(app, A), await startOwn(app, B))
    await body(app, page)
  } finally {
    // This stand started them, so this stand stops them (rule 7) — the page
    // closed first: a tab still open on an agent that ends becomes a shell.
    await page.close()
    for (const id of ids) await stopAgent(app.stand.daemonURL, id)
  }
})

async function body(app: App, page: Page): Promise<void> {
  await app.open()
  const inspector = page.getByRole('complementary', { name: 'Inspector' })
  // The body in front: the others stay drawn, hidden (components/KeptViews).
  const nowLabel = (): Locator => inspector.getByRole('region', { name: 'Now' }).getByRole('button', { name: 'Now', exact: true })
  const reset = (): Locator => inspector.getByRole('button', { name: 'Reset to default layout' })
  const title = (): Locator => inspector.locator('[data-hero-title] h3').filter({ visible: true })
  const openRow = async (name: string) => {
    await app.row(name).first().click()
    await expect(app.tabs.getByRole('tab', { name: new RegExp(`^${name}`), selected: true })).toBeVisible()
    await expect(title()).toHaveText(name)
  }

  await openRow(A)
  await expect(nowLabel()).toHaveAttribute('aria-expanded', 'true')
  await expect(reset()).toHaveCount(0)
  await nowLabel().click()
  await expect(nowLabel()).toHaveAttribute('aria-expanded', 'false')
  await expect(reset()).toBeVisible()

  // B was never changed: the default, and nothing to reset.
  await openRow(B)
  await expect(nowLabel()).toHaveAttribute('aria-expanded', 'true')
  await expect(reset()).toHaveCount(0)

  // Back to A: folded on the first frames after the click, before any read.
  await app.tabs.getByRole('tab', { name: new RegExp(`^${A}`) }).click()
  const first = await page.evaluate(() => new Promise<{ title: string; folded: boolean }>((r) => requestAnimationFrame(() => requestAnimationFrame(() => {
    const shown = (el: Element) => !el.closest('[style*="display: none"]')
    const aside = document.querySelector('aside[aria-label="Inspector"]')!
    const h3 = [...aside.querySelectorAll('[data-hero-title] h3')].find(shown)
    const now = [...aside.querySelectorAll('[data-fold="now"]')].find(shown)
    r({ title: h3?.textContent ?? '', folded: !!now?.hasAttribute('data-folded') })
  }))))
  expect(first).toEqual({ title: A, folded: true })
  await expect(nowLabel()).toHaveAttribute('aria-expanded', 'false')

  // Reset puts A back on the default layout.
  await reset().click()
  await expect(nowLabel()).toHaveAttribute('aria-expanded', 'true')
  await expect(reset()).toHaveCount(0)
  // And B is as it was.
  await app.tabs.getByRole('tab', { name: new RegExp(`^${B}`) }).click()
  await expect(title()).toHaveText(B)
  await expect(nowLabel()).toHaveAttribute('aria-expanded', 'true')
}
