/**
 * Two sessions on two subscriptions in one repository see and message each
 * other through Caprock (ADR-123; owner, 2026-12-03, translated: "when they
 * work on different subscriptions, even in the same folder, they don't see
 * each other"). Against the sandboxed stand: A is a fake claude this stand
 * starts on the own sign-in; B is a session the user started on the Zen
 * subscription, known only by its hooks (posted as the shim would, with a
 * transcript under the data directory's profiles/zen). The hook answers are
 * read as Claude Code reads them; then A's tab has a *1 here* pill on the
 * inspector's name row whose list names B, warns that B edits A's file,
 * and A's chat shows the message it got and the one it sent.
 *
 * With CAPROCK_E2E_SHOTS set it saves neighbours-inspector.png and
 * neighbours-chat.png there, in the dark theme.
 */
import { execFileSync } from 'node:child_process'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { expect, stopAgent, test } from './fixtures'

type Reply = { hookSpecificOutput?: { hookEventName?: string; additionalContext?: string } }

test('sessions on two subscriptions in one repository see each other, and a message reaches the other', async ({ app, page, stand }) => {
  const tag = Math.random().toString(36).slice(2, 8)
  const home = path.join(stand.dir, 'home')
  const repo = path.join(home, 'dev', `nb-${tag}`)
  mkdirSync(path.join(repo, 'api'), { recursive: true })
  writeFileSync(path.join(repo, 'README.md'), '# neighbours\n')
  execFileSync('git', ['init', '-q'], { cwd: repo, env: { PATH: process.env.PATH, HOME: home } })
  const post = (p: string, body: unknown, headers: Record<string, string> = {}) => fetch(`${stand.daemonURL}${p}`, {
    method: 'POST', headers: { 'Content-Type': 'application/json', ...headers }, body: JSON.stringify(body),
  })
  const pr = await post('/v1/projects', { path: repo })
  expect(pr.ok, 'add the project').toBe(true)
  const project = ((await pr.json()) as { project: { id: string } }).project.id
  const { token } = JSON.parse(readFileSync(path.join(stand.dir, 'data', 'runtime.json'), 'utf8')) as { token: string }
  const named = async (id: string, name: string) => {
    const r = await fetch(`${stand.daemonURL}/v1/sessions/${id}/name`, { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }) })
    expect(r.ok, `name ${name}`).toBe(true)
  }

  const r = await post('/v1/agents', { cwd: repo })
  expect(r.ok, 'spawn A').toBe(true)
  const { session_id: a } = await r.json() as { session_id: string }
  const b = `nb-zen-${tag}`
  const zenTranscript = path.join(stand.dir, 'data', 'profiles', 'zen', 'projects', `nb-${tag}`, `${b}.jsonl`)
  let bEnded = false
  try {
    await named(a, 'e2e nb checkout')
    const row = await (await fetch(`${stand.daemonURL}/v1/sessions/${a}`)).json() as { session?: { pid?: number }; pid?: number }
    const pid = String(row.session?.pid ?? row.pid)
    const hook = async (who: 'a' | 'b', body: Record<string, unknown>): Promise<string> => {
      const res = await post('/v1/hook', who === 'a'
        ? { cwd: repo, session_id: a, transcript_path: '', ...body }
        : { cwd: repo, session_id: b, transcript_path: zenTranscript, ...body },
      who === 'a' ? { Authorization: `Bearer ${token}`, 'X-Caprock-Ppid': pid } : { Authorization: `Bearer ${token}` })
      expect(res.status, `hook ${who} ${String(body.hook_event_name)}`).toBeLessThan(300)
      if (res.status !== 200) return ''
      const reply = await res.json() as Reply
      expect(reply.hookSpecificOutput?.hookEventName).toBe(body.hook_event_name)
      return reply.hookSpecificOutput?.additionalContext ?? ''
    }

    // A has a turn open: a message for it waits for its hooks.
    await hook('a', { hook_event_name: 'UserPromptSubmit', prompt: 'rework the checkout totals', prompt_id: `pa-${tag}` })
    // B opens on Zen in the same folder and is told about A at once.
    const told = await hook('b', { hook_event_name: 'SessionStart', source: 'startup' })
    expect(told).toContain('"e2e nb checkout"')
    expect(told).toContain('on own sign-in')
    expect(told).toContain('rework the checkout totals')
    await named(b, 'e2e nb login')
    const s = await (await fetch(`${stand.daemonURL}/v1/sessions/${b}`)).json() as { session?: { subscription?: string }; subscription?: string }
    expect((s.session ?? s).subscription, 'B runs on Zen').toBe('zen')

    // B tells A; A gets it after its next tool call, once.
    const tell = await post('/v1/neighbours/tell', { from: b, to: 'e2e nb checkout', text: 'I take ui/login.ts; leave it to me' })
    expect(tell.ok).toBe(true)
    const sent = (await tell.json() as { sent: { status: string; to: string }[] }).sent
    expect(sent).toEqual([expect.objectContaining({ to: a, status: 'waiting' })])
    const got = await hook('a', { hook_event_name: 'PostToolUse', tool_name: 'Bash', tool_use_id: `ta-${tag}`, tool_input: { command: 'ls' }, tool_response: {} })
    expect(got).toContain('From "e2e nb login"')
    expect(got).toContain('I take ui/login.ts; leave it to me')
    expect(got).toContain('on zen')
    expect(await hook('a', { hook_event_name: 'PostToolUse', tool_name: 'Bash', tool_use_id: `tb-${tag}`, tool_input: { command: 'ls' }, tool_response: {} })).toBe('')

    // A answers; B, a session Caprock did not start, gets it at its next step.
    const back = await post('/v1/neighbours/tell', { from: a, to: b, text: 'OK, I stay in api/checkout.go' })
    expect((await back.json() as { sent: { status: string }[] }).sent[0]!.status).toBe('waiting')

    // B edits api/checkout.go; A about to edit it is warned, naming B.
    const file = path.join(repo, 'api', 'checkout.go')
    await hook('b', { hook_event_name: 'PreToolUse', tool_name: 'Edit', tool_use_id: `tc-${tag}`, tool_input: { file_path: file, old_string: 'a', new_string: 'b' } })
    const warn = await hook('a', { hook_event_name: 'PreToolUse', tool_name: 'Edit', tool_use_id: `td-${tag}`, tool_input: { file_path: file, old_string: 'a', new_string: 'b' } })
    expect(warn).toContain('"e2e nb login"')
    expect(warn).toContain('api/checkout.go')

    // The inspector on A's tab: a "1 here" pill on the name row, after the
    // folder (owner, 2026-12-08, variant A+), and no line of its own under it.
    if (process.env.CAPROCK_E2E_SHOTS) await page.emulateMedia({ colorScheme: 'dark' })
    await app.open()
    await app.row('e2e nb checkout').first().click()
    await expect(app.tabs.getByRole('tab', { name: /^e2e nb checkout/, selected: true })).toBeVisible()
    const inspector = page.getByRole('complementary', { name: 'Inspector' })
    const head = inspector.locator('[data-hero-head]')
    const pill = head.locator('> [data-neighbours]')
    await expect(pill).toHaveText(/^\s*⚠?\s*1 here\s*$/)
    await expect(inspector.locator('.cockpit-hero > [data-neighbours]')).toHaveCount(0)
    // The pill takes no line of its own: the name row is as tall without it.
    const tall = await head.evaluate((h) => {
      const p = h.querySelector<HTMLElement>(':scope > [data-neighbours]')!
      const withIt = h.getBoundingClientRect().height
      p.style.display = 'none'
      const without = h.getBoundingClientRect().height
      p.style.display = ''
      return { withIt, without, whole: p.scrollWidth <= p.clientWidth + 0.5 }
    })
    expect(tall.withIt).toBe(tall.without)
    expect(tall.whole, 'the pill never wraps').toBe(true)

    // Its list: B with its state, and, as B edited api/checkout.go that A
    // edits too, the warning in place of what it does; a row goes to B.
    await pill.click()
    const menu = page.getByRole('menu', { name: 'Sessions in this folder' })
    await expect(menu).toBeVisible()
    const rowB = menu.locator(`[data-neighbour="${b}"]`)
    await expect(rowB.locator('[data-neighbour-name]')).toHaveText('e2e nb login')
    await expect(rowB.locator('[data-neighbour-state]')).toHaveText(/^(working|waiting|looping\?|(idle|done)( \d+[mhd])?)$/)
    await expect(rowB).toHaveAttribute('title', /Claude Code on zen/)
    await expect(rowB.locator('[data-neighbour-sub="warn"]')).toHaveText('⚠ also edits api/checkout.go')
    await expect(rowB).toBeFocused()
    if (process.env.CAPROCK_E2E_SHOTS) await inspector.screenshot({ path: path.join(process.env.CAPROCK_E2E_SHOTS, 'neighbours-inspector.png') })
    await page.keyboard.press('Escape')
    await expect(menu).toHaveCount(0)
    await expect(pill).toBeFocused()

    // A's chat: the message it got, and the one it sent, still waiting.
    await page.locator('[data-view-switch]').click()
    const chat = page.locator('[data-chat-view]')
    await expect(chat).toBeVisible()
    const received = chat.locator('[data-neighbour-msg="received"]')
    await expect(received).toContainText('From e2e nb login: I take ui/login.ts; leave it to me')
    const out = chat.locator('[data-neighbour-msg="sent"]')
    await expect(out).toContainText('To e2e nb login: OK, I stay in api/checkout.go')
    await expect(out.locator('[data-neighbour-waiting]')).toBeVisible()
    if (process.env.CAPROCK_E2E_SHOTS) await page.screenshot({ path: path.join(process.env.CAPROCK_E2E_SHOTS, 'neighbours-chat.png') })

    // B's next prompt carries A's answer; A's row stops waiting.
    expect(await hook('b', { hook_event_name: 'UserPromptSubmit', prompt: 'fix the login form', prompt_id: `pb-${tag}` })).toContain('OK, I stay in api/checkout.go')
    await expect(out.locator('[data-neighbour-waiting]')).toHaveCount(0, { timeout: 20_000 })
    await hook('b', { hook_event_name: 'SessionEnd', reason: 'exit' })
    bEnded = true
  } finally {
    if (!bEnded) await post('/v1/hook', { cwd: repo, session_id: b, transcript_path: zenTranscript, hook_event_name: 'SessionEnd', reason: 'exit' }, { Authorization: `Bearer ${token}` }).catch(() => {})
    await page.close()
    await stopAgent(stand.daemonURL, a)
    await fetch(`${stand.daemonURL}/v1/projects/${project}`, { method: 'DELETE' }).catch(() => {})
  }
})
