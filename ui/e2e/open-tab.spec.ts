/**
 * A session started with `open_tab` (POST /v1/agents, `caprock new --open`;
 * .ai/03-contracts.md § Open tabs) becomes an open tab in the app at once, in
 * the background: last in the strip, the tab in front left in front, and
 * reported with PUT /v1/tabs, so GET /v1/tabs — the phone's Continue — lists
 * it. With no window open, the next window to start opens it the same way.
 */
import { expect, stopAgent, test } from './fixtures'

type Tabs = { sessions: string[] }

test('a session started with open_tab opens as a tab in the background and is listed for the phone', async ({ app, page, stand }) => {
  const started: string[] = []
  try {
    await app.open()
    const alpha = await app.openSession('alpha')
    const hash = await page.evaluate(() => location.hash)

    const r = await fetch(`${stand.daemonURL}/v1/agents`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ cwd: app.session('beta').cwd, name: 'e2e opened', open_tab: true }),
    })
    expect(r.ok).toBe(true)
    const out = await r.json() as { session_id: string; open_tab?: boolean }
    started.push(out.session_id)
    expect(out.open_tab).toBe(true)

    const tab = app.tabs.getByRole('tab', { name: /^e2e opened/ })
    await expect(tab).toBeVisible()
    await expect(tab).toHaveAttribute('aria-selected', 'false')
    // Nothing in front moved: the same tab selected, the same route.
    await expect(app.tabs.getByRole('tab', { name: new RegExp(`^${alpha.name}`), selected: true })).toBeVisible()
    expect(await page.evaluate(() => location.hash)).toBe(hash)
    // Last in the strip.
    const names = await app.tabs.getByRole('tab').allTextContents()
    expect(names[names.length - 1]).toMatch(/^e2e opened/)

    await expect.poll(async () => ((await (await fetch(`${stand.daemonURL}/v1/tabs`)).json()) as Tabs).sessions,
      { message: 'GET /v1/tabs lists the new tab' }).toContain(out.session_id)
    // Claimed: no other window opens it again.
    expect(((await (await fetch(`${stand.daemonURL}/v1/tabs/pending`)).json()) as { pending: unknown[] }).pending).toEqual([])
  } finally {
    // Closed first, so no tab turns its ended agent into a shell (fixtures.ts).
    await page.close()
    for (const id of started) await stopAgent(stand.daemonURL, id)
  }
})

test('with no window open, the next window to start opens it in the background', async ({ app, page, stand }) => {
  const started: string[] = []
  try {
    const r = await fetch(`${stand.daemonURL}/v1/agents`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ cwd: app.session('alpha').cwd, name: 'e2e waiting', open_tab: true }),
    })
    const out = await r.json() as { session_id: string }
    started.push(out.session_id)
    await expect.poll(async () => ((await (await fetch(`${stand.daemonURL}/v1/tabs/pending`)).json()) as { pending: { session_id: string }[] }).pending.map((p) => p.session_id))
      .toContain(out.session_id)

    await app.open()
    const tab = app.tabs.getByRole('tab', { name: /^e2e waiting/ })
    await expect(tab).toBeVisible()
    await expect(tab).toHaveAttribute('aria-selected', 'false')
    expect(await page.evaluate(() => location.hash)).toBe('#/app')
    await expect.poll(async () => ((await (await fetch(`${stand.daemonURL}/v1/tabs`)).json()) as Tabs).sessions).toContain(out.session_id)
  } finally {
    await page.close()
    for (const id of started) await stopAgent(stand.daemonURL, id)
  }
})
