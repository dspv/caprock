/**
 * A Codex sign-in picks its own plan (2026-12-16): until then a Codex
 * subscription could only fall back to the Claude main plan.
 *
 * Settings → Agents → Plan lists Codex's sign-ins under *Codex*, each with ChatGPT's
 * plans and the OpenAI API to choose from. Where the sign-in's auth.json id
 * token names its ChatGPT plan (`chatgpt_plan_type`), the daemon lists
 * `suggested_plan` and the row offers *Codex reports: ChatGPT Plus — use it?*;
 * nothing is set until the user picks or presses Use.
 *
 * The spec owns its state: it adds its own Codex sign-in on the stand's
 * daemon, writes a fake auth.json into that sign-in's own folder (a made-up
 * token, never a real ~/.codex, never a real `codex`), and removes the sign-in
 * at the end, so the stand's own sign-ins and main plan are as it found them.
 */
import { writeFileSync } from 'node:fs'
import path from 'node:path'
import { expect, test } from './fixtures'

interface Sub { id: string; dir: string; plan?: { kind: string; label?: string; usd_per_month?: number }; suggested_plan?: string }

const b64 = (s: string) => Buffer.from(s).toString('base64url')

test('a Codex sign-in picks a ChatGPT plan, and its reported plan is offered', async ({ app, page, stand }) => {
  const d = stand.daemonURL
  const add = await fetch(`${d}/v1/subscriptions`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ agent: 'codex', label: 'e2e codex plan' }),
  })
  expect(add.ok, 'add a Codex sign-in').toBe(true)
  const sub = await add.json() as Sub
  try {
    const claims = { email: 'codex@example.com', 'https://api.openai.com/auth': { chatgpt_plan_type: 'plus' } }
    writeFileSync(path.join(sub.dir, 'auth.json'), JSON.stringify({ tokens: { id_token: `${b64('{}')}.${b64(JSON.stringify(claims))}.sig` } }))
    const listed = async (): Promise<Sub | undefined> => {
      const r = await fetch(`${d}/v1/subscriptions`)
      const body = await r.json() as { agents: { agent: string; subscriptions: Sub[] }[] }
      return body.agents.find((a) => a.agent === 'codex')?.subscriptions.find((s) => s.id === sub.id)
    }
    await expect.poll(async () => (await listed())?.suggested_plan).toBe('ChatGPT Plus')
    expect((await listed())?.plan, 'nothing set before a pick').toBeUndefined()

    await app.open()
    await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/agents`)
    // The card's page opens on its tiles: Plan's unfolds its section.
    await page.locator('[data-settings-tile="settings-plan"]').click()
    const row = page.locator(`[data-codex-plans] [data-account="codex:${sub.id}"]`)
    await expect(row).toBeVisible({ timeout: 20_000 })
    await expect(row).toContainText('codex@example.com')
    // The Claude main plan never stands for it.
    const chip = row.getByRole('button', { name: 'Plan for e2e codex plan' })
    await expect(chip).toHaveText('not set')
    const note = row.locator(`[data-plan-suggestion="codex:${sub.id}"]`)
    await expect(note).toHaveText(/Codex reports: ChatGPT Plus — use it\?/)

    // Pick one by hand: ChatGPT's plans, not Claude's.
    await chip.click()
    await expect(row.getByRole('button', { name: /^Ultra/ })).toHaveCount(0)
    await row.getByRole('button', { name: /^ChatGPT Business/ }).click()
    await expect(chip).toHaveText('ChatGPT Business · $25.00/mo')
    await expect.poll(async () => (await listed())?.plan).toEqual({ kind: 'flat', label: 'ChatGPT Business', usd_per_month: 25 })

    // The reported plan is still offered, and Use sets it.
    await note.getByRole('button', { name: 'Use' }).click()
    await expect(note).toHaveCount(0)
    await expect(chip).toHaveText('ChatGPT Plus · $20.00/mo')
    await expect.poll(async () => (await listed())?.plan).toEqual({ kind: 'flat', label: 'ChatGPT Plus', usd_per_month: 20 })
  } finally {
    await page.close()
    const del = await fetch(`${d}/v1/subscriptions/${sub.id}`, { method: 'DELETE', headers: { 'Content-Type': 'application/json' } })
    expect(del.status, `remove the sign-in: ${await del.text()}`).toBe(204)
  }
})
