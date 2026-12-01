/**
 * A Claude Code session driving `codex exec` workers (ADR-120; owner,
 * 2026-12-01, translated: "I want to see a Claude session driving many Codex
 * workers, in the same place as the subagents"), end to end on a stand of
 * its own: a subagent of the stand's alpha session starts its workers with a
 * background Bash command (the hooks posted as the shim would), five Codex
 * exec runs are written where Codex writes them, under alpha's directory,
 * and the daemon reads them, links them to alpha's subagent — no codex
 * process to follow here, so by the running Bash command — and batches them.
 * Now's tree shows one *Codex × 5 · 4 in parallel* row under the subagent:
 * squares, Lanes, a run's detail and *Open Codex session ›*. The runs are not
 * sessions of their own in the list.
 *
 * With CAPROCK_SHOTS_DIR set it also photographs Now with the squares and
 * with the lanes there (the PR's own verification, not a test).
 */
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { codexExecRollout, startStand, type StandState } from './stand'
import { expect, test as base } from './fixtures'

const shotsDir = process.env.CAPROCK_SHOTS_DIR ? path.resolve(process.env.CAPROCK_SHOTS_DIR) : ''

let own: StandState | undefined
let stopOwn: (() => Promise<void>) | undefined

const test = base.extend<{ stand: StandState }>({
  stand: async ({}, use) => {
    if (!own) throw new Error('the Codex stand did not start')
    await use(own)
  },
})

interface Batch { id: string; agent_id?: string; count: number; parallel: number; done: number; running: number; retried: number; runs: { session_id: string; state: string }[] }

test.describe('Codex workers in Now’s subagent tree', () => {
  test.describe.configure({ timeout: 120_000 })
  test.beforeAll(async () => {
    const s = await startStand({ codex: true })
    own = s.state
    stopOwn = s.stop
  })
  test.afterAll(async () => { await stopOwn?.() })

  test('a subagent’s Codex runs: one row with squares and lanes, a run opened, none in the list', async ({ app, page, stand }) => {
    const alpha = stand.sessions.find((s) => s.name === 'e2e alpha')!
    const post = (p: string, body: unknown, headers: Record<string, string> = {}) => fetch(`${stand.daemonURL}${p}`, {
      method: 'POST', headers: { 'Content-Type': 'application/json', ...headers }, body: JSON.stringify(body),
    })
    const row = await (await fetch(`${stand.daemonURL}/v1/sessions/${alpha.id}`)).json() as { session?: { pid?: number }; pid?: number }
    const pid = row.session?.pid ?? row.pid
    const { token } = JSON.parse(readFileSync(path.join(stand.dir, 'data', 'runtime.json'), 'utf8')) as { token: string }
    const hook = async (body: Record<string, unknown>) => {
      const res = await post('/v1/hook', { cwd: alpha.cwd, transcript_path: '', session_id: alpha.id, agent_id: 'sub-pt', agent_type: 'general-purpose', ...body },
        { Authorization: `Bearer ${token}`, 'X-Caprock-Ppid': String(pid) })
      expect(res.status, `hook ${String(body.hook_event_name)}`).toBeLessThan(300)
    }
    const input = { command: './worker.sh 0', description: 'Start the Codex workers', run_in_background: true }
    await hook({ hook_event_name: 'PreToolUse', tool_name: 'Bash', tool_use_id: 'tu-workers', tool_input: input })
    await hook({ hook_event_name: 'PostToolUse', tool_name: 'Bash', tool_use_id: 'tu-workers', tool_input: input, tool_response: { backgroundTaskId: 'bw1' } })

    // Five runs, as the workers start them: four at once, one failed and run
    // again with the same prompt, one still at work.
    const t0 = Date.now() + 1_000
    const d = new Date(t0)
    const day = path.join(stand.dir, 'home', '.codex', 'sessions', String(d.getFullYear()), String(d.getMonth() + 1).padStart(2, '0'), String(d.getDate()).padStart(2, '0'))
    mkdirSync(day, { recursive: true })
    const work = path.join(alpha.cwd, '.work')
    mkdirSync(work, { recursive: true })
    const runs = [
      { n: 1, at: 0, end: 'done' as const, after: 3_000, prompt: 'Translate chunk 01' },
      { n: 2, at: 200, end: 'done' as const, after: 3_800, prompt: 'Translate chunk 02' },
      { n: 3, at: 400, end: 'failed' as const, after: 600, prompt: 'Translate chunk 03' },
      { n: 4, at: 1_500, end: 'done' as const, after: 3_500, prompt: 'Translate chunk 03' },
      { n: 5, at: 2_000, end: undefined, after: 0, prompt: 'Translate chunk 04' },
    ]
    const ids = runs.map((r) => `01a230c0-0000-7000-8000-00000000000${r.n}`)
    for (const [i, r] of runs.entries()) {
      writeFileSync(path.join(day, `rollout-e2e-worker-${r.n}.jsonl`), codexExecRollout({
        id: ids[i]!, cwd: work, start: t0 + r.at, prompt: r.prompt, end: r.end, endAfterMs: r.after, tokens: 50_000 + r.n * 1_000,
      }))
    }

    // The daemon reads Codex's files every five seconds and links each run.
    await expect.poll(async () => {
      const b = (await (await fetch(`${stand.daemonURL}/v1/sessions/${alpha.id}/codex-runs`)).json() as { batches: Batch[] }).batches
      return b.length === 1 ? `${b[0]!.agent_id} ${b[0]!.count} ${b[0]!.parallel} ${b[0]!.done} ${b[0]!.retried} ${b[0]!.running}` : `${b.length} batches`
    }, { timeout: 40_000, message: 'the runs are linked to alpha’s subagent, in one batch' }).toBe('sub-pt 5 4 3 1 1')
    const listed = await (await fetch(`${stand.daemonURL}/v1/sessions?limit=500`)).json() as { session_id: string }[]
    expect(listed.filter((s) => ids.includes(s.session_id)), 'a linked run lives under its parent, not in the list').toEqual([])

    await app.open()
    await app.openSession('alpha').catch(async () => { await app.row(alpha.name).first().click() })
    const inspector = page.getByRole('complementary', { name: 'Inspector' })
    const now_ = inspector.getByRole('region', { name: 'Now' })
    const shot = async (name: string) => {
      mkdirSync(shotsDir, { recursive: true })
      await now_.screenshot({ path: path.join(shotsDir, `${name}.png`) })
    }
    const under = now_.locator('[data-subagent="sub-pt"] [data-codex-of="sub-pt"]')
    const batch = under.locator('[data-codex-batch]')
    await expect(batch).toHaveCount(1, { timeout: 20_000 })
    const head = batch.locator('button[aria-expanded]').first()
    await expect(head).toContainText('Codex× 5 · 4 in parallel')
    await expect(batch.locator('[data-codex-progress]')).toContainText('3/5')
    await expect(batch.locator('[data-codex-eta]')).toHaveText(/^≈ \d\d:\d\d est\.$/)
    await expect(head).toHaveAttribute('aria-expanded', 'true')

    // Squares: one a run, in start order, coloured by state.
    const squares = batch.getByRole('group', { name: 'Codex runs' }).locator('[data-run]')
    await expect(squares).toHaveCount(5)
    await expect.poll(() => squares.evaluateAll((els) => els.map((e) => e.getAttribute('data-state')))).toEqual(['done', 'done', 'retried', 'done', 'running'])
    await expect(batch.locator('[data-codex-totals]')).toContainText('1 running · 1 retry')

    if (shotsDir) await shot('codex-squares')

    // A run opened: its times, tokens and cost.
    await squares.nth(1).click()
    const detail = batch.locator(`[data-codex-run="${ids[1]}"]`)
    await expect(detail).toContainText('Run 2 · worker 2')
    await expect(detail).toContainText('done')
    await expect(detail).toContainText('tokens')

    // Lanes: four worker tracks; the failed run and its retry share one.
    await batch.getByRole('button', { name: 'Lanes' }).click()
    const lanes = batch.getByRole('group', { name: 'Codex runs by worker' })
    await expect(lanes.locator('[data-lane]')).toHaveCount(4)
    await expect(lanes.locator('[data-lane="2"] [data-run]')).toHaveCount(2)
    await lanes.locator(`[data-run="${ids[4]}"]`).click()
    await expect(batch.locator(`[data-codex-run="${ids[4]}"]`)).toContainText('running')
    if (shotsDir) await shot('codex-lanes')

    // Folds like any entry of the tree.
    await head.click()
    await expect(head).toHaveAttribute('aria-expanded', 'false')
    await expect(batch.locator('[data-codex-inside]')).toHaveCount(0)
    await head.click()

    // Open Codex session › opens that run's own session.
    await batch.locator(`[data-codex-run="${ids[4]}"]`).getByRole('button', { name: 'Open Codex session ›' }).click()
    await expect(page).toHaveURL(new RegExp(`#/session/${ids[4]}`))
  })
})
