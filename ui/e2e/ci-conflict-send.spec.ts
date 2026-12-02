/**
 * Resolve conflict is never silent (owner, 2026-12-01, translated: it
 * "really doesn't send anything"; the message had gone into the busy
 * session's queue and went in at its next turn, and nothing said so; and "I
 * don't see this message in the chat, but I do see Fix CI's"). On the stand:
 * a session PR in conflict, its row's Resolve conflict confirmed once,
 * queues exactly one message to the session in front; the row says *Sent
 * to <session> — it starts after its current turn* until the queue lets it
 * go, then *Sent to <session>*; the session's sidebar row carries the queued
 * mark meanwhile; the session's chat shows the queued bubble with where it
 * came from. GitHub is not connected on the stand and the queue is
 * stubbed at the page, so nothing is typed into the fake claude.
 */
import { expect, test } from './fixtures'

const now = Date.now()
const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })

test('a confirmed Resolve conflict queues one message, says where it went and its state, and the chat shows it with its origin', async ({ app, page }) => {
  test.setTimeout(90_000)
  const s = app.session('alpha')
  const live = {
    number: 1201, url: 'https://github.com/a/b/pull/1201', title: 'feat(teams): reporter', state: 'open', draft: false, review: '', reviews: [],
    branch: 'feat/teams-reporter', base: 'master', mergeable: false, mergeable_state: 'dirty', head_sha: 'abc', created_at: now - 3_600_000,
    checks: { state: 'pass', passed: 1, failed: 0, pending: 0, items: [{ name: 'lint', state: 'pass' }] },
  }
  const stats = {
    connected: true, repo: 'a/b', fetched_at: now, read_at: now,
    prs: [{ number: 1201, url: live.url, title: live.title, state: 'open', created_at: live.created_at }],
    board: {
      cards: [{ number: 1201, stage: 'fix', ci: 'pass', why: 'conflict', stage_at: now - 600_000, spend: { cost_usd: 0, sessions: 0, live: 0, agents: [] } }],
      releases: [], flow: { counts: {}, days: 14, merged: 0, ttm_count: 0, release_lag_count: 0, cost_usd: 0 }, ships_by: 'release',
    },
  }
  const posted: string[] = []
  let held: { id: number; session_id: string; text: string; created_at: number; updated_at: number }[] = []
  const view = () => ({ session_id: s.id, messages: held, waiting: held.length ? 'turn' : '' })
  await page.route(`**/v1/sessions/${s.id}/prs`, (r) => r.fulfill(json({ connected: true, prs: [{ session_id: s.id, number: 1201, url: live.url, title: live.title, last_at: now, live }] })))
  await page.route(`**/v1/sessions/${s.id}/ci/stats`, (r) => r.fulfill(json(stats)))
  await page.route(`**/v1/sessions/${s.id}/ci?pr=1201`, (r) => r.fulfill(json({ connected: true, pr: { number: 1201, live }, ci: null })))
  await page.route(`**/v1/agents/${s.id}/queue`, (r) => {
    if (r.request().method() === 'GET') return r.fulfill(json(view()))
    if (r.request().method() !== 'POST') return r.fallback()
    const text = (JSON.parse(r.request().postData() ?? '{}') as { text: string }).text
    posted.push(text)
    held = [{ id: 501, session_id: s.id, text, created_at: Date.now(), updated_at: Date.now() }]
    return r.fulfill(json({ sent: false, queued: held[0], queue: view() }))
  })
  await page.addInitScript(() => {
    localStorage.setItem('caprock.app.cockpit-looks', JSON.stringify({ ci: 'full', release: 'compact', changes: 'compact', processes: 'compact', tasks: 'compact', now: 'compact' }))
    localStorage.setItem('caprock.cockpit.ciView', 'dots')
  })
  await app.open()
  await app.row(s.name).first().click()
  await expect(app.tabs.getByRole('tab', { name: new RegExp(`^${s.name}`), selected: true })).toBeVisible()
  // The chat in front, so its bubble can be seen.
  const icon = page.locator('[data-view-switch]')
  if ((await icon.getAttribute('aria-label')) === 'Show as chat') await icon.click()
  await expect(page.locator('[data-chat-view]').filter({ visible: true })).toHaveCount(1)

  const inspector = page.getByRole('complementary', { name: 'Inspector' })
  const row = inspector.locator('[data-cockpit-ci-pr="1201"]')
  const action = row.locator('[data-cockpit-ci-action="conflict"]')
  await expect(action).toHaveText('Resolve conflict')
  await action.click()
  await expect(row.locator('[data-cockpit-ci-confirm-text]')).toHaveText(new RegExp(`^Ask\\s${s.name}\\sto resolve #1201\\?$`))
  expect(posted).toEqual([])
  await row.locator('[data-cockpit-ci-confirm-yes]').click()

  // Exactly one message, to the session in front, and the row says where and how.
  await expect.poll(() => posted.length).toBe(1)
  expect(posted[0]).toContain('has merge conflicts with master')
  const progress = row.locator('[data-cockpit-ci-progress]')
  await expect(progress).toHaveText(new RegExp(`^Sent to ${s.name} — it starts after its current turn$`))
  await expect(progress).toHaveAttribute('data-pending', '')
  // The session's sidebar row and its tab carry the queued mark while it waits.
  await expect(page.locator(`[data-session-id="${s.id}"] [data-queued-mark="1"]`).first()).toBeVisible()
  // The chat shows it, with where it came from.
  const bubble = page.locator('[data-chat-view] [data-queued-id="501"]').filter({ visible: true })
  await expect(bubble).toBeVisible()
  await expect(bubble.locator('[data-queued-origin]')).toHaveText('from CI · Resolve conflict on #1201')

  // The turn ends and the daemon types it in: the row says it was sent.
  held = []
  await expect(progress).toHaveText(/^Sent to .+$/, { timeout: 15_000 })
  await expect(progress).not.toHaveAttribute('data-pending', '')
  await expect(page.locator(`[data-session-id="${s.id}"] [data-queued-mark]`)).toHaveCount(0)
  expect(posted).toHaveLength(1)
})
