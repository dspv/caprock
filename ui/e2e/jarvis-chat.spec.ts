/**
 * Jarvis as one conversation (.ai/04-ui.md § Jarvis, ADR-128), against the
 * sandboxed stand: a session the stand starts gets the PermissionRequest hook
 * Claude Code sends when it shows a permission dialog. The daemon's own sync
 * posts one needs-you message — the project, the command as code, Allow, Deny
 * and Not now inside the bubble, the session as its source — and when the
 * dialog is answered in the terminal (its PostToolUse arrives) the same
 * message turns resolved where it stands: "Answered in the terminal.", no
 * buttons, no second message. The fake claude sends no hooks of its own, so
 * both are posted here as the shim would.
 */
import { readFileSync } from 'node:fs'
import path from 'node:path'
import { expect, stopAgent, test } from './fixtures'

test('a permission dialog appears as one message with its buttons, and resolves in place', async ({ app, page, stand }) => {
  const cwd = stand.sessions[1]!.cwd
  const post = (p: string, body: unknown, headers: Record<string, string> = {}) => fetch(`${stand.daemonURL}${p}`, {
    method: 'POST', headers: { 'Content-Type': 'application/json', ...headers }, body: JSON.stringify(body),
  })
  const r = await post('/v1/agents', { cwd })
  const { session_id: id } = await r.json() as { session_id: string }
  expect(r.ok).toBe(true)
  try {
    const name = 'e2e jarvis ask'
    await fetch(`${stand.daemonURL}/v1/sessions/${id}/name`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }) })
    const row = await (await fetch(`${stand.daemonURL}/v1/sessions/${id}`)).json() as { session?: { pid?: number }; pid?: number }
    const pid = row.session?.pid ?? row.pid
    const { token } = JSON.parse(readFileSync(path.join(stand.dir, 'data', 'runtime.json'), 'utf8')) as { token: string }
    const hook = (body: Record<string, unknown>) => post('/v1/hook', { cwd, transcript_path: '', session_id: id, ...body },
      { Authorization: `Bearer ${token}`, 'X-Caprock-Ppid': String(pid) })
    const command = 'git push origin e2e/jarvis'
    expect((await hook({ hook_event_name: 'UserPromptSubmit', prompt: 'push the branch', prompt_id: 'p-jarvis' })).status).toBeLessThan(300)
    expect((await hook({ hook_event_name: 'PermissionRequest', tool_name: 'Bash', tool_input: { command, description: 'Push the branch' } })).status).toBeLessThan(300)

    await app.open()
    await page.evaluate(() => { location.hash = '#/jarvis' })
    const msg = page.locator(`[data-jarvis-msg="need"][data-need="permission"]`).filter({ hasText: command })
    await expect(msg).toHaveCount(1, { timeout: 20_000 })
    await expect(msg).toHaveAttribute('data-status', 'open')
    await expect(msg.locator('pre')).toHaveText(command)
    await expect(msg.locator('[data-jarvis-action]')).toHaveText(['Allow', 'Deny', 'Not now'])
    await expect(msg.locator('[data-jarvis-sources]')).toContainText(name)
    if (process.env.CAPROCK_E2E_SHOTS) await page.screenshot({ path: path.join(process.env.CAPROCK_E2E_SHOTS, 'jarvis-need.png') })

    // Answered in the terminal: the call goes on.
    expect((await hook({ hook_event_name: 'PostToolUse', tool_name: 'Bash', tool_input: { command }, tool_response: { stdout: 'ok' } })).status).toBeLessThan(300)
    await expect(msg).toHaveAttribute('data-status', 'resolved', { timeout: 30_000 })
    await expect(msg.locator('[data-jarvis-note]')).toHaveText('Answered in the terminal.')
    await expect(msg.locator('[data-jarvis-action]')).toHaveCount(0)
    await expect(page.locator(`[data-jarvis-msg="need"]`).filter({ hasText: command })).toHaveCount(1)
  } finally {
    await page.close()
    await stopAgent(stand.daemonURL, id)
  }
})
