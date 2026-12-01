/**
 * Write a new rule on a 2nd Brain conflict (ADR-063, amended 2026-12-01,
 * third): next to Keep A, Keep B and Dismiss, the conflict offers *Write a
 * new rule*. The editor opens at once; the draft the reader wrote fills it;
 * *Save rule* sends `{action: "rule", title, summary}` and the conflict
 * goes. At most two conflicts are shown; the rest wait their turn.
 *
 * - Accept in one click: open, the draft arrives, Save rule saves it as is.
 * - Edit, then save: the draft is changed inline before saving.
 * - No draft: an empty editor with both decisions quoted.
 *
 * Each test owns its state (13-testing.md, *Tests and PRs that survive a
 * parallel, loaded pipeline*): the brain's status, memories, handoff and
 * conflicts are this page's own routes, set before it opens and gone with
 * it; nothing is written to the stand's daemon, and nothing an earlier spec
 * left there is read.
 */
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })

const DRAFT = { title: 'Validation errors return 422; every other client error 400', summary: '422 names the field that failed.', drafted: true }

/** A brain with three open conflicts, two in turn; `sent` collects the rule saves. */
async function brain(page: Page, sent: Record<string, unknown>[], draft: unknown = DRAFT) {
  const now = Date.now()
  const node = (id: number, title: string, summary = '') => ({
    id, kind: 'decision', title, summary, source: { project: 'acme-api' }, manual: false, pinned: false, created_at: now - id * 60_000, updated_at: now - id * 60_000,
  })
  const a = node(3, 'All API errors return 400', 'One status for every client error.')
  const b = node(9, 'Validation errors return 422', 'The client needs to know which field failed.')
  let conflicts = [
    { id: 7, a, b, reason: '400 for every error vs 422 for validation errors', state: 'open', found_at: now - 120_000, used_at: now - 120_000 },
    { id: 8, a: node(4, 'Retry every failed call'), b: node(10, 'Never retry a POST'), reason: 'Retry everything vs never retry a POST', state: 'open', found_at: now - 60_000, used_at: now - 60_000 },
  ]
  let open = 3
  const nodes = [a, b]
  await page.route(/\/v1\/brain(\?.*)?$/, (r) => r.fulfill(json({ nodes, edges: [], total: nodes.length })))
  const DAY = 86_400_000
  const auto = {
    chosen: true, on: true, enabled: true, claude_found: true, reader: 'claude', reader_found: true, model: 'haiku',
    daily_tokens: 300_000, spent: 40_000, running: false, stage: 'up_to_date', pending: 0, window_days: 14, read_older: false, older: 0,
    since: now - 30 * DAY, last_read: now - 60_000, new_today: 2, topics: 3, links: 4,
    build: { from: now - 14 * DAY, sessions: 40, read: 40, memories: 12, truncated: false, sources: [] }, recent: [], exclude: [],
  }
  await page.route(/\/v1\/brain\/status(\?.*)?$/, (r) => r.fulfill(json({ memories: nodes.length, manual: 0, projects: [], auto })))
  await page.route(/\/v1\/brain\/handoff(\?.*)?$/,(r) => r.fulfill(json({ project: '', decisions: [], memories: [], max: 5, budget: 700, decisions_max: 5, decisions_budget: 700 })))
  await page.route(/\/v1\/brain\/conflicts(\?.*)?$/, (r) => r.fulfill(json({ conflicts, open, shown: 2 })))
  await page.route(/\/v1\/brain\/conflicts\/\d+\/draft$/, async (r) => {
    // The reader takes a moment: the editor is open meanwhile.
    await new Promise((res) => setTimeout(res, 300))
    await r.fulfill(json({ draft }))
  })
  await page.route(/\/v1\/brain\/conflicts\/\d+$/, async (r) => {
    const body = r.request().postDataJSON() as Record<string, unknown>
    sent.push(body)
    const id = Number(r.request().url().split('/').pop())
    conflicts = conflicts.filter((c) => c.id !== id)
    open -= 1
    await r.fulfill(json({ conflict: { id, state: 'resolved', kept: 12 }, node: node(12, String(body.title)) }))
  })
}

test('Write a new rule: the draft is saved in one click and the conflict goes', async ({ app, page }) => {
  const sent: Record<string, unknown>[] = []
  await brain(page, sent)
  await page.goto(`${app.stand.pageURL}/#/brain`)
  const panel = page.locator('[data-brain-conflicts]')
  await expect(panel.locator('[data-brain-conflict]')).toHaveCount(2)
  await expect(panel.locator('[data-brain-conflicts-waiting]')).toHaveText('1 more waits its turn.')

  const row = panel.locator('[data-brain-conflict="7"]')
  await row.getByRole('button', { name: 'Write a new rule' }).click()
  const editor = row.locator('[data-brain-rule-editor]')
  await expect(editor).toBeVisible()
  await expect(editor.getByRole('textbox', { name: 'Rule' })).toHaveValue(DRAFT.title)
  await expect(editor).toHaveAttribute('data-brain-rule-state', 'drafted')
  await page.screenshot({ path: test.info().outputPath('brain-rule-drafted.png') })

  await editor.getByRole('button', { name: 'Save rule' }).click()
  await expect.poll(() => sent).toEqual([{ action: 'rule', title: DRAFT.title, summary: DRAFT.summary }])
  await expect(panel.locator('[data-brain-conflict="7"]')).toHaveCount(0)
})

test('Write a new rule: the draft is edited inline, then saved', async ({ app, page }) => {
  const sent: Record<string, unknown>[] = []
  await brain(page, sent)
  await page.goto(`${app.stand.pageURL}/#/brain`)
  const row = page.locator('[data-brain-conflict="7"]')
  await row.getByRole('button', { name: 'Write a new rule' }).click()
  const editor = row.locator('[data-brain-rule-editor]')
  const title = editor.getByRole('textbox', { name: 'Rule' })
  await expect(title).toHaveValue(DRAFT.title)
  await title.fill('Validation errors return 422; auth errors 401; the rest 400')
  await editor.getByRole('textbox', { name: 'Why' }).fill('Each status names what went wrong.')
  await editor.getByRole('button', { name: 'Save rule' }).click()
  await expect.poll(() => sent).toEqual([
    { action: 'rule', title: 'Validation errors return 422; auth errors 401; the rest 400', summary: 'Each status names what went wrong.' },
  ])
  await expect(page.locator('[data-brain-conflict="7"]')).toHaveCount(0)
})

test('without a draft the editor opens empty with both decisions quoted', async ({ app, page }) => {
  await brain(page, [], { title: '', summary: '', drafted: false, why: 'no_reader' })
  await page.goto(`${app.stand.pageURL}/#/brain`)
  const row = page.locator('[data-brain-conflict="7"]')
  await row.getByRole('button', { name: 'Write a new rule' }).click()
  const editor = row.locator('[data-brain-rule-editor]')
  await expect(editor).toHaveAttribute('data-brain-rule-state', 'empty')
  await expect(editor.locator('[data-brain-rule-quote="A"]')).toContainText('All API errors return 400 — One status for every client error.')
  await expect(editor.locator('[data-brain-rule-quote="B"]')).toContainText('Validation errors return 422')
  await expect(editor.getByRole('textbox', { name: 'Rule' })).toHaveValue('')
  await expect(editor.getByRole('button', { name: 'Save rule' })).toBeDisabled()
})
