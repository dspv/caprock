/**
 * *Share live view* end to end (ADR-131): the owner shares a session from the
 * session page, two people open the link in browsers that know nothing of
 * Caprock, watch what is said arrive, and lose it the moment one is removed
 * and the sharing is stopped.
 *
 * The relay is loopback's (testdata/looprelay), the watch page this
 * checkout's remote build, the daemon the shared stand's. The session shared
 * is this spec's own, written as a transcript of a session started elsewhere,
 * so it leaves nothing running.
 */
import { spawn, type ChildProcess } from 'node:child_process'
import { appendFileSync, closeSync, existsSync, mkdirSync, openSync, readFileSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { devices, type Page } from '@playwright/test'
import { expect, test } from './fixtures'
import { UI_DIR, dashboard, freePort, testBinaries, waitHTTP } from './stand'

const SID = '7d1f3a52-90c4-4a6e-8b1d-5e2f6c7a9b31'
const SECRET = 'sk-ant-api03-FAKE0123456789xyzXYZ_abcdEFGH'
const SHOTS = process.env.CAPROCK_E2E_SHOTS ?? ''

async function shot(page: Page, name: string) {
  if (!SHOTS) return
  mkdirSync(SHOTS, { recursive: true })
  await page.screenshot({ path: path.join(SHOTS, `share-${name}.png`) })
}

test('a session shared by a link is watched live by two people, until it is not', async ({ page, browser, stand }) => {
  test.setTimeout(180_000)
  const exe = process.platform === 'win32' ? '.exe' : ''
  const dir = path.join(stand.dir, 'share-live')
  const bin = path.join(dir, 'bin')
  const out = path.join(dir, 'ui-remote')
  mkdirSync(bin, { recursive: true })
  testBinaries(bin, ['looprelay'])
  dashboard(out, 'remote')

  // The session: a transcript the daemon tails.
  const cwd = path.join(dir, 'shop')
  const projects = path.join(stand.dir, 'home', '.claude', 'projects', 'e2e-share-live')
  mkdirSync(cwd, { recursive: true })
  mkdirSync(projects, { recursive: true })
  const file = path.join(projects, `${SID}.jsonl`)
  let n = 0
  const line = (o: { type: string; message: unknown }) => {
    n++
    return JSON.stringify({ sessionId: SID, cwd, uuid: `share-${n}`, parentUuid: n > 1 ? `share-${n - 1}` : null, version: '2.1.0', timestamp: new Date().toISOString(), ...o }) + '\n'
  }
  const says = (text: string) => line({ type: 'assistant', message: { id: `msg_share_${n}`, role: 'assistant', model: 'claude-opus-5', content: [{ type: 'text', text }], usage: { input_tokens: 10, output_tokens: 10 } } })
  writeFileSync(file, line({ type: 'user', message: { role: 'user', content: `Fix the checkout test. The key is ${SECRET}` } }) + says('The test waits for a **button** that was renamed.'))

  // Hooks say where the transcript is, as Claude Code's own do; at the end they
  // say the session is over, so no later spec finds it live.
  const { token } = JSON.parse(readFileSync(path.join(stand.dir, 'data', 'runtime.json'), 'utf8')) as { token: string }
  const hook = (o: Record<string, string>) => fetch(`${stand.daemonURL}/v1/hook`, {
    method: 'POST', headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
    body: JSON.stringify({ session_id: SID, cwd, transcript_path: file, ...o }),
  })
  await hook({ hook_event_name: 'SessionStart', source: 'startup' })

  const daemon = (method: string, p: string, body?: unknown) => fetch(`${stand.daemonURL}${p}`, {
    method, headers: { 'Content-Type': 'application/json' }, body: body === undefined ? undefined : JSON.stringify(body),
  })
  const was = await (await daemon('GET', '/v1/pair/state')).json() as { remote?: { relay?: string; app?: string } }
  const procs: ChildProcess[] = []
  const errors: string[] = []
  const guests: Page[] = []
  const guest = async (name: string, link: string) => {
    const ctx = await browser.newContext(name === 'Ana' ? { viewport: { width: 1100, height: 800 } } : { ...devices['Pixel 7'], viewport: { width: 390, height: 844 }, screen: { width: 390, height: 844 } })
    const p = await ctx.newPage()
    p.on('pageerror', (e) => errors.push(`${name}: ${e.message}`))
    // The link's secret and the session go through the encrypted channel: no request carries either.
    p.on('request', (r) => { if (/[?&]s=|\/v1\//.test(r.url())) errors.push(`${name} asked ${r.url()}`) })
    guests.push(p)
    await p.goto(link)
    await expect(p.getByRole('heading', { name: 'Watch a session live' })).toBeVisible()
    await shot(p, `name-${name}`)
    await p.getByLabel('Your name').fill(name)
    await p.getByRole('button', { name: 'Watch', exact: true }).click()
    await expect(p.getByText('that was renamed')).toBeVisible({ timeout: 30_000 })
    return p
  }

  try {
    const addrFile = path.join(dir, 'relay.addr')
    const rlog = openSync(path.join(dir, 'relay.log'), 'a')
    procs.push(spawn(path.join(bin, `looprelay${exe}`), ['-addr', '127.0.0.1:0', '-out', addrFile], { stdio: ['pipe', rlog, rlog] }))
    closeSync(rlog)
    await expect.poll(() => existsSync(addrFile) && readFileSync(addrFile, 'utf8') !== '').toBe(true)
    const relay = `ws://${readFileSync(addrFile, 'utf8').trim()}`
    const port = await freePort()
    const plog = openSync(path.join(dir, 'preview.log'), 'a')
    const preview = spawn(path.join(UI_DIR, 'node_modules', '.bin', 'vite'), ['preview', '--outDir', out, '--host', '127.0.0.1', '--port', String(port), '--strictPort', '--bypass-lock'],
      { cwd: UI_DIR, env: { ...process.env, CAPROCK_DAEMON_URL: stand.daemonURL }, stdio: ['ignore', plog, plog] })
    closeSync(plog)
    procs.push(preview)
    await waitHTTP(`http://127.0.0.1:${port}/favicon.svg`, 20_000, () => preview.exitCode === null)
    // This relay and page; access from anywhere stays off: a link needs neither.
    const set = await daemon('POST', '/v1/pair/remote', { on: false, relay, app: `http://127.0.0.1:${port}` })
    expect(set.ok, `relay: ${set.status}`).toBe(true)
    await expect.poll(async () => ((await (await daemon('GET', `/v1/sessions/${SID}/events?newest=1&limit=50`)).json()) as { kind: string }[]).some((e) => e.kind === 'turn.assistant'), { timeout: 60_000, message: 'the transcript was read' }).toBe(true)

    // The owner shares it.
    await page.goto(`${stand.pageURL}/#/session/${SID}`)
    await page.getByRole('button', { name: 'Share live view…' }).click()
    const sheet = page.getByRole('dialog', { name: 'Share live view' })
    await shot(page, 'create')
    await sheet.getByRole('button', { name: 'Make the link' }).click()
    const link = await sheet.getByLabel('The link', { exact: true }).inputValue()
    expect(link).toContain('/#/watch?')

    // Two people, two browsers, nothing installed.
    const ana = await guest('Ana', link)
    const zoe = await guest('Zoë', link)
    await expect(ana.getByText('button', { exact: true })).toBeVisible()
    expect(await ana.locator('body').innerText()).not.toContain(SECRET)
    await expect(sheet.getByText('watching now')).toHaveCount(2)
    await shot(page, 'viewers')

    // What is said next arrives by itself.
    appendFileSync(file, says('Renamed it in the test. All 14 checks pass now.'))
    for (const p of [ana, zoe]) await expect(p.getByText('All 14 checks pass now.')).toBeVisible({ timeout: 60_000 })
    await shot(ana, 'watch-desktop')
    await shot(zoe, 'watch-phone')
    const wide = await zoe.evaluate(() => document.scrollingElement!.scrollWidth)
    expect(wide, 'no sideways scroll on a phone').toBeLessThanOrEqual(390)

    // A reload goes on watching without asking the name again.
    await ana.reload()
    await expect(ana.getByText('All 14 checks pass now.')).toBeVisible({ timeout: 60_000 })

    // Zoë is removed: her page empties, Ana's goes on, and the old link lets nobody in.
    await sheet.getByRole('button', { name: 'Remove Zoë' }).click()
    await expect(zoe.getByRole('heading', { name: 'You can’t watch this any more' })).toBeVisible()
    expect(await zoe.locator('body').innerText()).not.toContain('checks pass')
    await expect(sheet.getByLabel('The link', { exact: true })).not.toHaveValue(link)
    await zoe.reload()
    await zoe.getByLabel('Your name').fill('Somebody else')
    await zoe.getByRole('button', { name: 'Watch', exact: true }).click()
    await expect(zoe.getByRole('alert')).toContainText('takes nobody new')
    await expect(ana.getByText('All 14 checks pass now.')).toBeVisible()

    // Stop: everybody loses it at once, and the pill goes.
    await sheet.getByRole('button', { name: 'Stop sharing' }).click()
    await expect(ana.getByRole('heading', { name: 'Sharing has stopped' })).toBeVisible()
    expect(await ana.locator('body').innerText()).not.toContain('checks pass')
    await expect(page.locator('[data-live-share-pill]')).toHaveCount(0)
    await shot(ana, 'stopped')
    expect(errors).toEqual([])
  } finally {
    for (const p of guests) await p.context().close()
    const left = await (await daemon('GET', '/v1/live-shares')).json() as { shares: { id: string }[] }
    for (const s of left.shares) await daemon('DELETE', `/v1/live-shares/${s.id}`)
    if (was.remote?.relay) await daemon('POST', '/v1/pair/remote', { on: false, relay: was.remote.relay, app: was.remote.app })
    for (const p of procs) p.kill('SIGTERM')
    await hook({ hook_event_name: 'SessionEnd', reason: 'exit' })
  }
})
