/**
 * The work report (ADR-134), from the Pipeline's head to the file: the sheet
 * shows the whole page, a repository taken out is gone from it, and Save
 * image writes that page, twice its size on screen. The figures and GitHub's
 * answers are stubbed at the page; the stand's fixture fails the test on any
 * request that leaves it.
 */
import { readFileSync } from 'node:fs'
import { expect, test } from './fixtures'

const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })
const now = Date.now()
const STATS = { connected: true, repo: 'example/web-app', fetched_at: now, read_at: now, prs: [],
  board: { cards: [], releases: [], flow: { counts: {}, days: 14, merged: 0, ttm_count: 0, release_lag_count: 0, cost_usd: 0 }, ships_by: 'merge' } }
const TITLES = ['Page the orders table', 'Retry the webhook sender with backoff', 'Fix the crash on cold start', 'Cache the price list for a minute', 'Move invoices to the new queue',
  'Show the failed payment’s reason to the person who has to fix it, in the list and in the detail', 'Upgrade the test runner', 'Drop the old login page', 'Index orders by customer', 'Translate the emails', 'Log each retry', 'Round totals once']
const prs = (n: number, from: number) => Array.from({ length: n }, (_, i) => {
  const cost = 4 + ((i * 37) % 29)
  return { number: from + i, title: TITLES[i % TITLES.length], merged_at: now - i * 40 * 3600_000, cost_usd: cost, agents: i % 3 ? { claude: cost } : { claude: cost / 2, codex: cost / 2 } }
})
const REPORT = {
  days: 30, start: '2026-11-26', end: '2026-12-25', github_connected: true,
  repos: [
    { key: 'example/web-app', name: 'web-app', github: true, agents: [{ agent: 'claude', cost_usd: 212.4, no_pr_usd: 31 }, { agent: 'codex', cost_usd: 44.1, no_pr_usd: 0 }], prs: prs(12, 210) },
    { key: 'example/billing-api', name: 'billing-api', github: true, agents: [{ agent: 'codex', cost_usd: 61.5, no_pr_usd: 9 }], prs: prs(5, 80) },
    { key: '', name: '', github: false, agents: [{ agent: 'opencode', cost_usd: 8.2, no_pr_usd: 8.2 }], prs: [] },
  ],
}

test('the work report is shown whole, loses what is unticked, and is saved as a picture', async ({ app, page }) => {
  await page.route(/\/v1\/sessions\/[^/]+\/ci\/stats(\?fresh=1)?$/, (r) => r.fulfill(json(STATS)))
  // The stand's folders are not on GitHub: here they are one repository that is.
  await page.route(/\/v1\/sessions(\?.*)?$/, async (r) => {
    const res = await r.fetch()
    const list = await res.json() as { cwd?: string; repo_root?: string }[]
    await r.fulfill({ response: res, json: list.map((x) => ({ ...x, repo_root: x.repo_root || x.cwd })) })
  })
  await page.route(/\/v1\/repos\/remotes\?/, (r) => r.fulfill(json({ repos: new URL(r.request().url()).searchParams.getAll('dir').map((dir) => ({ dir, root: dir, repo: 'example/web-app' })) })))
  await page.route(/\/v1\/work-report\?days=30$/, (r) => r.fulfill(json(REPORT)))
  await app.open()
  await page.goto(`${app.stand.pageURL}/#/pipeline`)
  await page.locator('[data-work-report]').click()
  const report = page.locator('[data-work-report-page]')
  await expect(report).toContainText('billing-api')
  await expect(report).toContainText('caprock.dev/teams')
  await page.getByLabel('billing-api').uncheck()
  await expect(report).not.toContainText('billing-api')

  // Nothing of the page is cut: every line ends inside it.
  const box = await report.evaluate((el) => {
    const r = el.getBoundingClientRect()
    const past = [...el.querySelectorAll<HTMLElement>('*')].filter((x) => x.getBoundingClientRect().right > r.right + 0.5).length
    return { w: (el as HTMLElement).offsetWidth, h: (el as HTMLElement).offsetHeight, past }
  })
  expect(box.past).toBe(0)

  const saved = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Save image' }).click()
  const file = await saved
  expect(file.suggestedFilename()).toBe('work-report-2026-12-25.png')
  const png = readFileSync((await file.path())!)
  expect([png.readUInt32BE(16), png.readUInt32BE(20)]).toEqual([box.w * 2, box.h * 2])
  if (process.env.SHOT_DIR) {
    await file.saveAs(`${process.env.SHOT_DIR}/report.png`)
    await page.screenshot({ path: `${process.env.SHOT_DIR}/sheet.png` })
  }
})

// An agent in the cloud opened it, so its cost leaves that part out (ADR-136).
test('a pull request opened from the cloud says so beside its cost, in the list and in the report', async ({ app, page }) => {
  const spend = (cost_usd: number, sessions = 1) => ({ cost_usd, sessions, live: 0, agents: sessions ? ['claude'] : [], by_branch: cost_usd, by_slice: 0 })
  const row = (number: number, title: string, cloud_agent?: string) => ({ number, title, url: `https://github.com/example/web-app/pull/${number}`, state: 'merged', created_at: now - 9 * 3600_000, merged_at: now - 3600_000, author: 'ada', head: `feat/${number}`, cloud_agent })
  await page.route(/\/v1\/sessions\/[^/]+\/ci\/stats(\?fresh=1)?$/, (r) => r.fulfill(json({ ...STATS,
    prs: [row(31, TITLES[0]!, 'cursor'), row(32, TITLES[5]!, 'claude'), row(33, TITLES[2]!)],
    board: { ...STATS.board, cards: [31, 32, 33].map((number) => ({ number, stage: 'merged', stage_at: now - 3600_000, cloud_agent: ({ 31: 'cursor', 32: 'claude' } as Record<number, string>)[number], spend: number === 32 ? spend(0, 0) : spend(1240.5) })) } })))
  await page.route(/\/v1\/sessions(\?.*)?$/, async (r) => {
    const res = await r.fetch()
    const list = await res.json() as { cwd?: string; repo_root?: string }[]
    await r.fulfill({ response: res, json: list.map((x) => ({ ...x, repo_root: x.repo_root || x.cwd })) })
  })
  await page.route(/\/v1\/repos\/remotes\?/, (r) => r.fulfill(json({ repos: new URL(r.request().url()).searchParams.getAll('dir').map((dir) => ({ dir, root: dir, repo: 'example/web-app' })) })))
  await page.route(/\/v1\/work-report\?days=30$/, (r) => r.fulfill(json({ ...REPORT, repos: REPORT.repos.map((x, i) => (i ? x : { ...x, prs: x.prs.map((p, n) => (n < 2 ? { ...p, cost_usd: 1240, cloud_agent: 'cursor' } : p)) })) })))
  await app.open()
  await page.goto(`${app.stand.pageURL}/#/pipeline`)
  const cost = (n: number) => page.locator(`[data-prs-row="${n}"] [data-prs-cost]`)
  await expect(cost(31)).toContainText('+ cloud')
  await expect(cost(32)).toHaveText('cloud')
  await expect(cost(33)).not.toContainText('cloud')
  // The release plan above the list says the same.
  const plan = (n: number) => page.locator(`[data-release-row="${n}"] [data-release-cost]`)
  await expect(plan(31)).toHaveText('$1,240.50 + cloud')
  await expect(plan(32)).toHaveText('cloud')
  await expect(plan(33)).toHaveText('$1,240.50')
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}/cloud1.png` })
  await page.locator('[data-work-report]').click()
  const report = page.locator('[data-work-report-page]')
  await expect(report).toContainText('2 merged pull requests were opened by an agent in the cloud (Cursor)')
  // The widened cost column holds it on one line, inside the page.
  const cut = await report.evaluate((el) => [...el.querySelectorAll<HTMLElement>('[role="cell"]')].filter((c) => c.textContent!.includes('+ cloud') && (c.scrollWidth > c.clientWidth || c.offsetHeight > 30)).length)
  expect(cut).toBe(0)
  if (process.env.SHOT) await report.screenshot({ path: `${process.env.SHOT}/cloud2.png` })
})
