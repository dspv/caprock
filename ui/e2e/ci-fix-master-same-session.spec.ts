/**
 * Fix beside *master failed* goes to the session in front (owner,
 * 2026-12-01, translated: "master failed — I pressed the button, I don't see
 * the message, a NEW session opened. This is a total disgrace, it must be
 * fixed in the same session"). On the stand, with its own Caprock-started
 * session and a mocked red master run: Fix asks that session by name,
 * queues exactly one message to it the chat field's way, spawns nothing, and
 * its chat shows the bubble with where it came from. A session Caprock did
 * not start is never typed into (rule 7): the confirm says so before
 * Confirm, and only then does a new agent start. GitHub is not connected on
 * the stand and the queue and the spawn are stubbed at the page, so nothing
 * is typed into the fake claude and no agent starts.
 */
import type { Page } from '@playwright/test'
import { expect, test, type App } from './fixtures'

const now = Date.now()
const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })
const HEAD = 'a1f2189d4c0ffee0000000000000000000000000'
const NAMES = ['lint', 'vet', 'go (ubuntu-latest)', 'race (windows-latest)', 'e2e (headless shell)']
const job = (i: number, conclusion: string) => ({ id: i + 1, run_id: 1, name: NAMES[i]!, status: 'completed', conclusion, labels: [], steps: [] })

/** A red master after a merge, a release waiting on it, the failed job's log; the spawns and queue posts counted. */
async function redMaster(page: Page, app: App) {
  const merged = Date.now() - 600_000
  const spawned: { worktree?: string; worktree_base?: string; prompt?: string }[] = []
  const posted: { to: string; text: string }[] = []
  const alpha = app.session('alpha')
  await page.route(/\/v1\/sessions\/[^/]+\/ci\/stats$/, (r) => r.fulfill(json({ connected: true, repo: 'acme/app', fetched_at: now, read_at: now,
    prs: [{ number: 1031, url: 'https://github.com/acme/app/pull/1031', title: 'fix(cursor): no zero cost', state: 'merged', created_at: now - 3_600_000, merged_at: now - 600_000 }],
    board: { cards: [{ number: 1031, stage: 'merged', stage_at: now - 600_000, spend: { cost_usd: 0, sessions: 0, live: 0, agents: [] } }],
      releases: [{ tag: 'v0.190.0', published_at: now - 86_400_000, assets: 23, prs: [], cost_usd: 0, sessions: 0 }],
      flow: { counts: {}, days: 14, merged: 1, ttm_count: 0, release_lag_count: 0, cost_usd: 0 }, ships_by: 'release', default_branch: 'master' } })))
  await page.route(/\/v1\/sessions\/[^/]+\/prs$/, (r) => r.fulfill(json({ connected: true, fetched_at: now, prs: [] })))
  await page.route(/\/v1\/sessions\/[^/]+\/ci\/release$/, (r) => r.fulfill(json({ connected: true, repo: 'acme/app', fetched_at: now, release: { repo: 'acme/app', state: 'none', at: now } })))
  await page.route(/\/v1\/sessions\/[^/]+\/ci\/main$/, (r) => r.fulfill(json({ connected: true, repo: 'acme/app', branch: 'master', fetched_at: Date.now(),
    ci: { repo: 'acme/app', head_sha: HEAD, branch: 'master', state: 'fail', runs: [{ id: 1, name: 'ci', status: 'completed', conclusion: 'failure', html_url: 'https://github.com/acme/app/actions/runs/1', created_at: merged + 30_000,
      jobs: NAMES.map((_, i) => job(i, i === 3 ? 'failure' : 'success')) }], runner_ms: 0, by_os: [], at: Date.now() } })))
  await page.route(/\/v1\/sessions\/[^/]+\/ci\/jobs\/\d+\/log/, (r) => r.fulfill(json({ lines: ['--- FAIL: TestRace (0.02s)', '    race detected'] })))
  await page.route(/\/v1\/work$/, async (r) => {
    const res = await r.fetch()
    const w = await res.json() as { repos?: { root: string; remote?: string; unreleased?: object; tags?: object }[] }
    for (const x of w.repos ?? []) {
      x.remote = 'acme/app'
      x.tags = { last: { name: 'v0.190.0', at: now - 86_400_000 }, gaps: 0 }
      x.unreleased = { ref: 'origin/master', items: ['e0'], count: 1, kinds: { Fixed: 1 }, entries: [{ text: 'Entry 0', scope: 'ui', kind: 'Fixed', source: 'master' }] }
    }
    await r.fulfill({ response: res, json: w })
  })
  // No real agent starts (rule 7, the fake claude stays alone): the answer
  // names the session already open, so its tab stays in front.
  await page.route(/\/v1\/agents$/, (r) => {
    if (r.request().method() !== 'POST') return r.fallback()
    spawned.push(r.request().postDataJSON() as (typeof spawned)[number])
    return r.fulfill(json({ session_id: alpha.id, cwd: alpha.cwd }))
  })
  // The session's queue: the message waits for its turn, then goes in.
  let held: { id: number; session_id: string; text: string; created_at: number; updated_at: number }[] = []
  const view = () => ({ session_id: alpha.id, messages: held, waiting: held.length ? 'turn' : '' })
  await page.route(/\/v1\/agents\/[^/]+\/queue$/, (r) => {
    const to = /\/v1\/agents\/([^/]+)\/queue$/.exec(r.request().url())![1]!
    if (r.request().method() === 'GET') return r.fulfill(json(to === alpha.id ? view() : { session_id: to, messages: [], waiting: '' }))
    if (r.request().method() !== 'POST') return r.fallback()
    const text = (JSON.parse(r.request().postData() ?? '{}') as { text: string }).text
    posted.push({ to, text })
    held = [{ id: 701, session_id: to, text, created_at: Date.now(), updated_at: Date.now() }]
    return r.fulfill(json({ sent: false, queued: held[0], queue: view() }))
  })
  await page.addInitScript(() => {
    localStorage.setItem('caprock.app.cockpit-looks', JSON.stringify({ ci: 'compact', release: 'full', changes: 'compact', processes: 'compact', tasks: 'compact', now: 'compact', tools: 'compact' }))
  })
  return { alpha, spawned, posted, release: () => { held = [] } }
}

test('Fix beside master failed asks the session in front by name, queues one message to it, spawns nothing, and its chat shows it', async ({ app, page }) => {
  test.setTimeout(90_000)
  const { alpha, spawned, posted, release } = await redMaster(page, app)
  await app.open()
  await app.row(alpha.name).first().click()
  await expect(app.tabs.getByRole('tab', { name: new RegExp(`^${alpha.name}`), selected: true })).toBeVisible()
  // The chat in front, so its bubble can be seen.
  const icon = page.locator('[data-view-switch]')
  if ((await icon.getAttribute('aria-label')) === 'Show as chat') await icon.click()
  await expect(page.locator('[data-chat-view]').filter({ visible: true })).toHaveCount(1)

  const inspector = page.getByRole('complementary', { name: 'Inspector' })
  const sec = inspector.locator('section[aria-label="Release"]')
  await expect(sec.locator('[data-checks-lead]')).toHaveText('master failed')
  const fix = sec.locator('[data-release-main-action="fix"]')
  await expect(fix).toBeEnabled()
  await expect(fix).toHaveAttribute('title', new RegExp(`^Ask ${alpha.name} to find why master’s checks failed on a1f2189`))
  await fix.click()
  // The question names the session, before Confirm.
  const ask = sec.locator('[data-release-main-confirm="fix"]')
  await expect(ask.locator('[data-release-main-confirm-text]')).toHaveText(new RegExp(`^Ask\\s${alpha.name}\\sto fix master’s CI\\?$`))
  await expect(sec.locator('[data-check-squares]')).toBeVisible()
  expect(posted).toEqual([])
  await ask.locator('[data-release-main-confirm-yes]').click()

  // Exactly one message, to THAT session; no agent spawned.
  await expect.poll(() => posted.length).toBe(1)
  expect(posted[0]!.to).toBe(alpha.id)
  expect(posted[0]!.text).toContain('race detected')
  expect(posted[0]!.text).toMatch(/new branch from origin\/master.*open a pull request against master\. Do not push to master\.$/s)
  const line = sec.locator('[data-release-main-progress="fix"]')
  await expect(line).toHaveText(`Sent to ${alpha.name} — it starts after its current turn`)
  // The toast says it too, with Show (owner, 2026-12-02).
  await expect(page.locator('[data-sent-toast-text]')).toHaveText(`Fix master: Sent to ${alpha.name} — it starts after its current turn`)
  await expect(page.locator('[data-sent-toast-show]')).toBeVisible()
  // The chat shows it at once, with where it came from.
  const bubble = page.locator('[data-chat-view] [data-queued-id="701"]').filter({ visible: true })
  await expect(bubble).toBeVisible()
  await expect(bubble.locator('[data-queued-origin]')).toHaveText('from CI · Fix master at a1f2189')
  // The turn ends and the daemon types it in.
  release()
  await expect(line).toHaveText(`Sent to ${alpha.name}`, { timeout: 15_000 })
  await expect(sec.locator('[data-release-main-action]')).toHaveCount(0)
  expect(posted).toHaveLength(1)
  expect(spawned).toEqual([])
})

test('a session Caprock did not start is never typed into: the confirm says so before Confirm, and a new agent starts', async ({ app, page }) => {
  test.setTimeout(90_000)
  const { alpha, spawned, posted } = await redMaster(page, app)
  // The stand's alpha as one Caprock did not start (rule 7).
  await page.route(/\/v1\/sessions(\?[^/]*)?$/, async (r) => {
    if (r.request().method() !== 'GET') return r.fallback()
    const res = await r.fetch({ headers: { ...r.request().headers(), 'if-none-match': '' } })
    const list = await res.json() as { session_id: string; owned?: boolean }[] | { sessions: { session_id: string; owned?: boolean }[] }
    for (const s of Array.isArray(list) ? list : list.sessions ?? []) if (s.session_id === alpha.id) s.owned = false
    await r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(list) })
  })
  await app.open()
  await app.row(alpha.name).first().click()
  await expect(app.tabs.getByRole('tab', { name: new RegExp(`^${alpha.name}`), selected: true })).toBeVisible()
  const inspector = page.getByRole('complementary', { name: 'Inspector' })
  const sec = inspector.locator('section[aria-label="Release"]')
  const fix = sec.locator('[data-release-main-action="fix"]')
  await expect(fix).toHaveAttribute('title', /^Start a new agent in a worktree from origin\/master/)
  await fix.click()
  const text = sec.locator('[data-release-main-confirm="fix"] [data-release-main-confirm-text]')
  await expect(text).toHaveText('This session was started outside Caprock, so Caprock can’t type into it — start a new agent instead?')
  // It wraps, never cut, inside the section.
  const m = await text.evaluate((el) => ({ cut: el.scrollWidth > el.clientWidth + 1, right: el.getBoundingClientRect().right, sec: el.closest('section')!.getBoundingClientRect().right }))
  expect(m.cut).toBe(false)
  expect(m.right).toBeLessThanOrEqual(m.sec + 0.5)
  expect(spawned).toEqual([])
  await sec.locator('[data-release-main-confirm-yes]').click()
  await expect.poll(() => spawned.length).toBe(1)
  expect(spawned[0]).toMatchObject({ worktree: 'fix-master-a1f2189', worktree_base: 'master' })
  expect(spawned[0]!.prompt).toMatch(/Do not push to master\.$/)
  await expect(sec.locator('[data-release-main-progress="fix"]')).toHaveText('fixing…')
  expect(posted).toEqual([])
})
