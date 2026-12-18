/**
 * Settings → Apps & alerts → Omi (ADR-128): one button connects Omi and the first memories
 * arrive with nothing else to do. *Connect Omi* opens Omi's consent page in
 * the browser; approved, Omi sends the browser back to the daemon on
 * loopback, the section says Connected and the read that starts at once
 * files Omi's memories into 2nd Brain. *Disconnect and remove them* takes
 * them out again. The way round — *Paste a key instead* — connects the same.
 *
 * api.omi.me is e2e/fake-site.ts (CAPROCK_OMI_URL): its /authorize plays the
 * user approving and redirects at once. The page never opens the link itself
 * (window.open is caught); the test opens it in a second tab, as the browser
 * would. Each test leaves Omi disconnected with no Omi memory behind.
 */
import { expect, test } from './fixtures'
import { OMI_CONVERSATIONS_KEPT, OMI_KEPT, OMI_KEY, OMI_MEMORIES } from './fake-site'

async function resetOmi(daemonURL: string): Promise<void> {
  const r = await fetch(`${daemonURL}/v1/omi?memories=1`, { method: 'DELETE', headers: { 'Content-Type': 'application/json' } })
  expect(r.ok).toBe(true)
}

test('Connect Omi signs in through Omi, reads the memories and disconnects', async ({ app, page, stand }) => {
  test.setTimeout(90_000)
  await resetOmi(stand.daemonURL)
  try {
    await page.addInitScript(() => {
      const w = window as unknown as { __opened: string[] }
      w.__opened = []
      window.open = (u?: string | URL) => { w.__opened.push(String(u ?? '')); return null }
    })
    await app.open()
    await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/apps`)
    // The card's page opens on its tiles: Omi's unfolds its section.
    await page.locator('[data-settings-tile="settings-omi"]').click()

    const section = page.locator('[data-settings-section="Omi"]')
    await section.scrollIntoViewIfNeeded()
    await expect(section.locator('[data-omi-status]')).toHaveText('Off')
    // Rule 4: where it calls and what it sends, before anything is connected.
    await expect(section.locator('[data-omi-sends]')).toContainText('api.omi.me')
    await expect(section.locator('[data-omi-sends]')).toContainText('never writes to Omi')

    await section.getByRole('button', { name: 'Connect Omi' }).click()
    await expect(section.locator('[data-omi-waiting]')).toBeVisible()
    const opened = await page.evaluate(() => (window as unknown as { __opened: string[] }).__opened)
    expect(opened).toHaveLength(1)
    const auth = new URL(opened[0]!)
    expect(auth.pathname).toBe('/authorize')
    expect(auth.searchParams.get('client_id')).toBe('https://caprock.dev/oauth/omi-client.json')
    expect(auth.searchParams.get('scope')).toBe('memories.read conversations.read action_items.read')
    expect(new URL(auth.searchParams.get('redirect_uri')!).hostname).toBe('127.0.0.1')

    // The user approves on Omi's page; Omi sends the browser back.
    const consent = await page.context().newPage()
    await consent.goto(auth.toString())
    await expect(consent.getByRole('heading', { name: 'Omi is connected' })).toBeVisible()
    await consent.close()

    await expect(section.locator('[data-omi-status]')).toHaveText('Connected', { timeout: 20_000 })
    await expect(section.locator('[data-omi-count]')).toHaveText(`${OMI_KEPT} memories`, { timeout: 20_000 })
    await expect(section).toContainText('last read')
    // The noise was read and skipped, and said so.
    const sorted = `${OMI_MEMORIES.length} read · ${OMI_MEMORIES.length - OMI_KEPT} skipped as noise`
    await expect(section.locator('[data-omi-sorted]')).toHaveText(sorted)
    await expect(section).toContainText('Kept apart in the project Omi')

    // The memories are 2nd Brain's now, marked as Omi's, in the project Omi.
    const graph = await (await fetch(`${stand.daemonURL}/v1/brain?q=${encodeURIComponent('half marathon')}`)).json() as { nodes: { title: string; imported_from?: string; source: { project?: string } }[] }
    expect(graph.nodes.some((n) => n.title === OMI_MEMORIES[1]!.content && n.imported_from === 'omi' && n.source.project === 'Omi')).toBe(true)

    // So are the conversations, marked apart; the television is not there.
    await expect(section.locator('[data-omi-more]')).toContainText(`${OMI_CONVERSATIONS_KEPT} conversations (1 more skipped as noise)`, { timeout: 20_000 })
    await expect(section.locator('[data-omi-more]')).toContainText('1 open to-do')

    // Reading again changes nothing: the same counts.
    await section.getByRole('button', { name: 'Read now' }).click()
    await expect(section.locator('[data-omi-count]')).toHaveText(`${OMI_KEPT} memories`)
    await expect(section.locator('[data-omi-sorted]')).toHaveText(sorted)

    await section.getByRole('button', { name: 'Disconnect' }).click()
    await section.getByRole('button', { name: 'Disconnect and remove them' }).click()
    await expect(section.locator('[data-omi-status]')).toHaveText('Off')
    await expect(section.getByRole('button', { name: 'Connect Omi' })).toBeVisible()
    const after = await (await fetch(`${stand.daemonURL}/v1/omi`)).json() as { connected: boolean; memories: number }
    expect(after).toMatchObject({ connected: false, memories: 0 })
  } finally {
    await resetOmi(stand.daemonURL)
  }
})

test('Paste a key instead connects with an Omi MCP key', async ({ app, page, stand }) => {
  test.setTimeout(60_000)
  await resetOmi(stand.daemonURL)
  try {
    await app.open()
    await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/apps`)
    await page.locator('[data-settings-tile="settings-omi"]').click()
    const section = page.locator('[data-settings-section="Omi"]')
    await section.scrollIntoViewIfNeeded()
    await section.getByRole('button', { name: /Paste a key instead/ }).click()
    const field = section.getByLabel('Omi MCP key')
    await field.fill('not-a-key')
    await section.getByRole('button', { name: 'Connect', exact: true }).click()
    await expect(section.getByRole('alert')).toContainText('not an Omi MCP key')

    await field.fill(OMI_KEY)
    await section.getByRole('button', { name: 'Connect', exact: true }).click()
    await expect(section.locator('[data-omi-status]')).toHaveText('Connected', { timeout: 20_000 })
    await expect(section.locator('[data-secret-saved]')).toContainText('omi_mcp_e2…e2e0')
    await expect(section.locator('[data-omi-count]')).toHaveText(`${OMI_KEPT} memories`, { timeout: 20_000 })

    // Disconnect, keeping the memories: they stay, the key goes.
    await section.getByRole('button', { name: 'Disconnect' }).click()
    await section.getByRole('button', { name: 'Disconnect, keep them' }).click()
    await expect(section.locator('[data-omi-status]')).toHaveText('Off')
    const after = await (await fetch(`${stand.daemonURL}/v1/omi`)).json() as { connected: boolean; memories: number }
    expect(after).toMatchObject({ connected: false, memories: OMI_KEPT })
  } finally {
    await resetOmi(stand.daemonURL)
  }
})

test('an Omi conversation opens with what was said, and a to-do waits for the click', async ({ app, page, stand }) => {
  test.setTimeout(60_000)
  await resetOmi(stand.daemonURL)
  try {
    const key = await fetch(`${stand.daemonURL}/v1/omi/key`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ key: OMI_KEY, more: true }) })
    expect(key.ok).toBe(true)
    await expect.poll(async () => ((await (await fetch(`${stand.daemonURL}/v1/omi`)).json()) as { more: { conversations: number; tasks_open: number } }).more, { timeout: 20_000 })
      .toMatchObject({ conversations: OMI_CONVERSATIONS_KEPT, tasks_open: 1 })
    await app.open()
    await page.goto(`${new URL(page.url()).origin}/?app=1#/brain`)

    await page.getByLabel('Search memories').fill('Lisbon')
    await page.locator('[data-brain-row]', { hasText: 'Planning the Lisbon trip' }).click()
    const said = page.locator('[data-omi-conversation]')
    await said.getByRole('button', { name: 'Show what was said' }).click()
    await expect(said.locator('[data-omi-transcript]')).toContainText('the words of omi-conv-1')

    // The to-do: read only, and nothing goes to GitHub before a repository is chosen.
    const tasks = page.locator('[data-omi-tasks]')
    await tasks.locator('summary').first().click()
    await expect(tasks.locator('[data-omi-task]')).toHaveCount(1)
    await tasks.getByRole('button', { name: 'Make a GitHub issue' }).click()
    await expect(tasks.getByLabel('Issue title')).toHaveValue('Call the roofer back')
    await expect(tasks.getByRole('button', { name: 'Create the issue' })).toBeDisabled()
  } finally {
    await resetOmi(stand.daemonURL)
  }
})
