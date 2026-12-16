/**
 * The plan Claude Code names for a sign-in, offered to confirm (2026-12-01).
 *
 * A Team sign-in's .claude.json carries `organizationType: "claude_team"` and
 * `seatTier: "team_tier_1"` in `oauthAccount`, which Claude Code maps to the
 * Premium seat. The daemon reads those two fields (internal/subs) and lists
 * `suggested_plan: "Team Premium"`; Settings → Agents → Plan shows *Claude Code
 * reports: Team Premium — use it?* on that account's row, and nothing is set
 * until Use, which saves the picker's Team Premium preset ($125) as that
 * account's own plan.
 *
 * The spec owns its state: it adds its own sign-in on the stand's daemon,
 * writes the fake profile's .claude.json (no credential, never a real
 * `claude`), and removes the sign-in at the end, so the stand's own sign-in
 * and main plan are as it found them.
 */
import { writeFileSync } from 'node:fs'
import path from 'node:path'
import { expect, test } from './fixtures'

interface Sub { id: string; dir: string; plan?: { kind: string; label?: string; usd_per_month?: number }; suggested_plan?: string }

test('a Team sign-in’s seat is suggested, and Use sets it', async ({ app, page, stand }) => {
  const d = stand.daemonURL
  const add = await fetch(`${d}/v1/subscriptions`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ agent: 'claude', label: 'e2e team seat' }),
  })
  expect(add.ok, 'add a sign-in').toBe(true)
  const sub = await add.json() as Sub
  try {
    writeFileSync(path.join(sub.dir, '.claude.json'), JSON.stringify({
      projects: {},
      oauthAccount: { emailAddress: 'seat@example.com', organizationType: 'claude_team', seatTier: 'team_tier_1' },
    }))
    const listed = async (): Promise<Sub | undefined> => {
      const r = await fetch(`${d}/v1/subscriptions`)
      const body = await r.json() as { agents: { agent: string; subscriptions: Sub[] }[] }
      return body.agents.find((a) => a.agent === 'claude')?.subscriptions.find((s) => s.id === sub.id)
    }
    await expect.poll(async () => (await listed())?.suggested_plan).toBe('Team Premium')
    expect((await listed())?.plan, 'nothing set before Use').toBeUndefined()

    await app.open()
    await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/agents`)
    // The card's page opens on its tiles: Plan's unfolds its section.
    await page.locator('[data-settings-tile="settings-plan"]').click()
    const row = page.locator(`[data-account="${sub.id}"]`)
    await expect(row).toBeVisible({ timeout: 20_000 })
    await expect(row).toContainText('seat@example.com')
    const note = row.locator(`[data-plan-suggestion="${sub.id}"]`)
    await expect(note).toHaveText(/Claude Code reports: Team Premium — use it\?/)
    await note.getByRole('button', { name: 'Use' }).click()

    await expect(note).toHaveCount(0)
    await expect(row.getByRole('button', { name: 'Plan for e2e team seat' })).toHaveText('Team Premium · $125.00/mo')
    await expect.poll(async () => (await listed())?.plan).toEqual({ kind: 'flat', label: 'Team Premium', usd_per_month: 125 })
  } finally {
    await page.close()
    const del = await fetch(`${d}/v1/subscriptions/${sub.id}`, { method: 'DELETE', headers: { 'Content-Type': 'application/json' } })
    expect(del.status, `remove the sign-in: ${await del.text()}`).toBe(204)
  }
})
