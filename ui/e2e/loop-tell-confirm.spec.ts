/**
 * A loop alert's "Tell the agent" asks once and sends on Confirm — no box of
 * text (owner, 2026-12-01, translated: "do it the way Fix CI is done: tell
 * the agent and just confirm the send, that's all"). Against the sandboxed
 * stand: a session the stand starts is mid-turn (its hooks posted here as
 * the shim would — the fake claude sends none) and repeats one Bash command
 * until the detector raises a loop. On the session's page the card's Tell
 * the agent shows *Tell the agent? Confirm · Cancel*; Cancel sends nothing,
 * Confirm puts the [Caprock] heads-up into that session's queue once, and
 * the card says it waits for the turn to end. The question fits a 280px card.
 */
import { readFileSync } from 'node:fs'
import path from 'node:path'
import { expect, test } from './fixtures'

test('a loop alert tells the agent after one confirm, with no text box', async ({ page, stand }) => {
  const cwd = stand.sessions[0]!.cwd
  const post = (p: string, body: unknown, headers: Record<string, string> = {}) => fetch(`${stand.daemonURL}${p}`, {
    method: 'POST', headers: { 'Content-Type': 'application/json', ...headers }, body: JSON.stringify(body),
  })
  const { token } = JSON.parse(readFileSync(path.join(stand.dir, 'data', 'runtime.json'), 'utf8')) as { token: string }
  const pidOf = async (id: string) => {
    const row = await (await fetch(`${stand.daemonURL}/v1/sessions/${id}`)).json() as { session?: { pid?: number }; pid?: number }
    return row.session?.pid ?? row.pid ?? 0
  }
  const hook = async (pid: number, body: Record<string, unknown>) => {
    const res = await post('/v1/hook', { cwd, transcript_path: '', ...body }, { Authorization: `Bearer ${token}`, 'X-Caprock-Ppid': String(pid) })
    expect(res.status, `hook ${String(body.hook_event_name)}`).toBeLessThan(300)
  }
  const queued = async (id: string) => {
    const v = await (await fetch(`${stand.daemonURL}/v1/agents/${id}/queue`)).json() as { messages: { text: string }[] }
    return v.messages.map((m) => m.text)
  }
  let id = ''
  try {
    const r = await post('/v1/agents', { cwd })
    expect(r.ok).toBe(true)
    id = (await r.json() as { session_id: string }).session_id
    const pid = await pidOf(id)
    expect(pid, 'the spawned session has a pid').toBeGreaterThan(1)

    // Mid-turn, so what is sent is held in the queue where it can be read.
    await hook(pid, { hook_event_name: 'SessionStart', session_id: id, source: 'startup' })
    await hook(pid, { hook_event_name: 'UserPromptSubmit', session_id: id, prompt: 'Make the tests pass', prompt_id: 'p1' })
    for (let i = 0; i < 6; i++) {
      await hook(pid, { hook_event_name: 'PreToolUse', session_id: id, tool_name: 'Bash', tool_input: { command: 'go test ./...', description: `attempt ${i}` }, tool_use_id: `toolu_loop_${i}` })
    }
    await expect.poll(async () => {
      const list = await (await fetch(`${stand.daemonURL}/v1/sessions?active=true`)).json() as { session_id: string; loop?: unknown }[]
      return Boolean(list.find((s) => s.session_id === id)?.loop)
    }, { timeout: 15_000 }).toBe(true)

    await page.goto(`${stand.pageURL}/#/session/${encodeURIComponent(id)}`)
    const card = page.locator('section[aria-label="Loop alert"]').first()
    await expect(card).toBeVisible()
    const tell = card.getByRole('button', { name: 'Tell the agent' })
    await expect(tell).toBeVisible()

    // Cancel sends nothing; Esc backs out the same way.
    await tell.click()
    await expect(card.locator('textarea')).toHaveCount(0)
    await expect(card.getByText('Tell the agent?')).toBeVisible()
    await expect(card.getByRole('button', { name: 'Confirm' })).toBeFocused()
    await card.getByRole('button', { name: 'Cancel' }).click()
    await expect(card.getByRole('button', { name: 'Confirm' })).toHaveCount(0)
    await tell.click()
    await page.keyboard.press('Escape')
    await expect(card.getByRole('button', { name: 'Confirm' })).toHaveCount(0)
    await expect(tell).toBeFocused()
    expect(await queued(id)).toEqual([])

    // The question fits a 280px card on one line or two, never sideways.
    await tell.click()
    await card.evaluate((el) => { (el as HTMLElement).style.width = '280px' })
    const fits = await card.evaluate((el) => {
      const box = el.getBoundingClientRect()
      const row = el.querySelector('[data-loop-tell-confirm]')!
      return el.scrollWidth <= el.clientWidth && Array.from(row.children).every((c) => c.getBoundingClientRect().right <= box.right + 0.5)
    })
    expect(fits, 'the question stays inside a 280px card').toBe(true)

    // Keyboard: Enter on the focused Confirm sends, once.
    await expect(card.getByRole('button', { name: 'Confirm' })).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(card.getByRole('status')).toHaveText('Will send when it finishes this turn')
    await expect(card.getByRole('button', { name: 'Confirm' })).toHaveCount(0)
    const sent = await queued(id)
    expect(sent).toHaveLength(1)
    expect(sent[0]).toMatch(/^\[Caprock\] Heads-up: .*go test \.\/\.\.\..*\(Sent by Caprock's loop alert — not by the user\.\)$/)
  } finally {
    // This stand started it, so this stand stops it (rule 7).
    if (id) await post(`/v1/agents/${id}/signal`, { action: 'kill' })
  }
})
