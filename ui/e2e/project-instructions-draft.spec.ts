/**
 * Project instructions drafted by 2nd Brain's reader (ADR-122), on the
 * project's page at 1280: Draft says Drafting… while the
 * reader works, then opens the review — the draft, what it adds, why — and
 * nothing is saved until Save; a suggestion waiting shows as *Update
 * suggested · Review*. The draft endpoint is stubbed: no agent is run.
 */
import type { Page, Route } from '@playwright/test'
import { expect, test } from './fixtures'

const DRAFT = {
  text: '- Use make test, never go test alone.\n- Commit with Conventional Commits and a scope.\n- Never edit CHANGELOG.md; add a fragment in changes/unreleased/.',
  reasons: ['Added make test — decision #41', 'Added the changelog fragment rule — decision #57'],
  drafted: true,
  base: '',
  reader: 'claude',
  model: 'haiku',
  usage: true,
  tokens_in: 5120,
  tokens_out: 180,
  cost_reported: true,
  cost_usd: 0.0062,
  decisions: 12,
  memories: 6,
  files: ['CLAUDE.md'],
}

/** Stubs the draft routes: POST answers when release() is called; GET answers pending. */
async function stubDrafts(page: Page, pending: unknown) {
  let release: () => void = () => {}
  const answered = new Promise<void>((r) => { release = r })
  const posted: string[] = []
  if (pending) {
    // The project's view says a draft waits, as the daemon's does.
    await page.route(/\/v1\/projects$/, async (route) => {
      if (route.request().method() !== 'GET') return route.fallback()
      const res = await route.fetch()
      const body = await res.json() as { projects: Record<string, unknown>[] }
      await route.fulfill({ json: { projects: body.projects.map((p) => ({ ...p, instructions_draft: 'ready' })) } })
    })
  }
  await page.route(/\/v1\/projects\/[^/]+\/instructions\/draft$/, async (route: Route) => {
    const m = route.request().method()
    if (m === 'POST') {
      posted.push(route.request().url())
      await answered
      await route.fulfill({ json: { draft: DRAFT } })
    } else if (m === 'GET') {
      await route.fulfill({ json: { draft: pending, running: false } })
    } else {
      await route.fulfill({ status: 204, body: '' })
    }
  })
  return { release: () => release(), posted }
}

async function openProject(page: Page, open: () => Promise<void>) {
  await page.addInitScript(() => { try { localStorage.setItem('caprock.app.sidebar-grouped', 'on') } catch { /* no storage */ } })
  await open()
  // On its name: the row's hover buttons sit at its right.
  await page.getByRole('complementary', { name: 'Projects' }).locator('[data-project-row][data-project-name="alpha"]').click({ position: { x: 40, y: 16 } })
  return page.getByRole('region', { name: 'Instructions for agents here' })
}

// The desktop page only: at phone width the app is the sidebar, and the
// project's page is not drawn beside it.
test('Draft, Drafting…, then a review saved only on Save', async ({ app, page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  const stub = await stubDrafts(page, null)
  let patched = 0
  await page.route(/\/v1\/projects\/[^/]+$/, async (route) => {
    if (route.request().method() === 'PATCH') patched++
    await route.fallback()
  })
  const card = await openProject(page, () => app.open())
  await expect(card).toBeVisible()
  await card.getByRole('button', { name: 'Draft project instructions with 2nd Brain' }).click()
  await expect(card.getByText('Drafting…')).toBeVisible()
  await expect(card.getByRole('button', { name: 'Cancel' })).toBeVisible()
  expect(stub.posted).toHaveLength(1)
  stub.release()
  const box = card.getByRole('textbox', { name: 'Drafted project instructions' })
  await expect(box).toHaveValue(DRAFT.text)
  await expect(card.locator('[data-instructions-diffsum]')).toHaveText('3 added')
  await expect(card.getByRole('list', { name: 'Why' })).toContainText('decision #41')
  await expect(card.locator('[data-instructions-usage]')).toHaveText('Claude Code · 5,300 tokens · $0.0062')
  expect(patched).toBe(0)
  // Nothing cut sideways.
  const overflow = await card.evaluate((el) => el.scrollWidth - el.clientWidth)
  expect(overflow).toBeLessThanOrEqual(0)
  await card.getByRole('button', { name: 'Discard' }).click()
  await expect(box).toHaveCount(0)
  expect(patched).toBe(0)
})

test('a suggestion waiting shows as Update suggested · Review', async ({ app, page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await stubDrafts(page, { ...DRAFT, auto: true })
  const card = await openProject(page, () => app.open())
  await expect(card.getByText('Update suggested')).toBeVisible()
  await card.getByRole('button', { name: 'Review' }).click()
  await expect(card.getByText('Suggested update')).toBeVisible()
  await expect(card.getByRole('textbox', { name: 'Drafted project instructions' })).toHaveValue(DRAFT.text)
})
