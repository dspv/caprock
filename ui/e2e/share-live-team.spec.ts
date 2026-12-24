/**
 * Correcting a shared session and handing it over (ADR-131, phases 2 and 3),
 * end to end: a teammate opens the owner's link as themself (a team server
 * made here signs who they are), suggests, is let control, answers a
 * permission question, drives, and loses it all when the owner says so.
 *
 * The session, its hooks (the fake claude sends none), the team, the relay
 * and the watch page are this spec's own; the daemon is the stand's, and
 * leaves the team at the end.
 */
import { spawn, type ChildProcess } from 'node:child_process'
import { generateKeyPairSync, sign } from 'node:crypto'
import { closeSync, existsSync, mkdirSync, openSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:http'
import type { AddressInfo } from 'node:net'
import path from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'
import { UI_DIR, dashboard, freePort, testBinaries, waitHTTP } from './stand'

const SHOTS = process.env.CAPROCK_E2E_SHOTS ?? ''
async function shot(page: Page, name: string) {
  if (!SHOTS) return
  mkdirSync(SHOTS, { recursive: true })
  await page.screenshot({ path: path.join(SHOTS, `team-${name}.png`) })
}

/** A Caprock Teams server that knows one person (teamapi/pass.go). */
function teamServer() {
  const { publicKey, privateKey } = generateKeyPairSync('ed25519')
  const passKey = publicKey.export({ format: 'jwk' }).x as string
  const asked: unknown[] = []
  let n = 0
  const srv = createServer((req, res) => {
    let raw = ''
    req.on('data', (d: Buffer) => { raw += d.toString() })
    req.on('end', () => {
      const send = (o: unknown) => { res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify(o)) }
      if (req.url === '/team/v1/hello') { send({ product: 'caprock-teams', version: 'e2e', team: 'Example team', majors: [1], minor: 4, features: ['usage', 'passes'], pass_key: passKey }); return }
      if (req.url === '/team/v1/pass' && req.headers.authorization === 'Bearer e2e-secret') {
        const body = JSON.parse(raw) as { link: string }
        asked.push(body)
        const claims = Buffer.from(JSON.stringify({ id: `pass-${++n}`, link: body.link, member: 'm-ana', name: 'Ana Pérez', exp: Math.floor(Date.now() / 1000) + 120 })).toString('base64url')
        send({ pass: `${claims}.${sign(null, Buffer.from(`caprock-live-pass-v1\n${claims}`), privateKey).toString('base64url')}` })
        return
      }
      if (req.url === '/team/v1/report') { send({ accepted: 0 }); return }
      res.statusCode = 404
      send({ code: 'bad_request', message: 'no' })
    })
  })
  return new Promise<{ url: string; asked: unknown[]; close: () => void }>((done) => {
    srv.listen(0, '127.0.0.1', () => done({ url: `http://127.0.0.1:${(srv.address() as AddressInfo).port}`, asked, close: () => { srv.closeAllConnections(); srv.close() } }))
  })
}

test('a teammate suggests, controls and drives a shared session, until the owner takes it back', async ({ page, browser, stand }) => {
  test.setTimeout(180_000)
  const exe = process.platform === 'win32' ? '.exe' : ''
  const dir = path.join(stand.dir, 'share-live-team')
  const bin = path.join(dir, 'bin')
  const out = path.join(dir, 'ui-remote')
  const cwd = path.join(dir, 'shop')
  for (const d of [bin, cwd]) mkdirSync(d, { recursive: true })
  testBinaries(bin, ['looprelay'])
  dashboard(out, 'remote')

  const data = path.join(stand.dir, 'data')
  const { token } = JSON.parse(readFileSync(path.join(data, 'runtime.json'), 'utf8')) as { token: string }
  const auth = { Authorization: `Bearer ${token}` }
  const daemon = (method: string, p: string, body?: unknown, headers: Record<string, string> = {}) => fetch(`${stand.daemonURL}${p}`, {
    method, headers: { 'Content-Type': 'application/json', ...headers }, body: body === undefined ? undefined : JSON.stringify(body),
  })
  const was = await (await daemon('GET', '/v1/pair/state')).json() as { remote?: { relay?: string; app?: string } }
  const procs: ChildProcess[] = []
  const errors: string[] = []
  const guests: Page[] = []
  const team = await teamServer()
  const teamFiles = [path.join(data, 'team.json'), path.join(data, 'team-machine-secret')]
  let id = ''
  try {
    // The relay and the page.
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
    expect((await daemon('POST', '/v1/pair/remote', { on: false, relay, app: `http://127.0.0.1:${port}` })).ok).toBe(true)

    // The team, as `caprock team join` leaves it. Reporting off: nothing of
    // the other specs' sessions is asked for here.
    writeFileSync(teamFiles[0]!, JSON.stringify({ server: team.url, team: 'Example team', machine_id: 'e2e-machine', joined_at: Date.now(), report: false, receive: false, cursor: 0 }), { mode: 0o600 })
    writeFileSync(teamFiles[1]!, 'e2e-secret', { mode: 0o600 })
    expect((await daemon('POST', '/v1/team/reload', undefined, auth)).ok).toBe(true)

    // A session Caprock started, at its prompt.
    const r = await daemon('POST', '/v1/agents', { cwd })
    expect(r.ok).toBe(true)
    id = ((await r.json()) as { session_id: string }).session_id
    await daemon('PUT', `/v1/sessions/${id}/name`, { name: 'Fix the checkout' })
    const row = await (await daemon('GET', `/v1/sessions/${id}`)).json() as { session?: { pid?: number }; pid?: number }
    const hook = async (o: Record<string, unknown>) => {
      const res = await daemon('POST', '/v1/hook', { cwd, transcript_path: '', session_id: id, ...o }, { ...auth, 'X-Caprock-Ppid': String(row.session?.pid ?? row.pid ?? 0) })
      expect(res.status).toBeLessThan(300)
    }
    await hook({ hook_event_name: 'SessionStart', source: 'startup' })

    // The owner shares it.
    await page.goto(`${stand.pageURL}/#/session/${id}`)
    await page.getByRole('button', { name: 'Share live view…' }).click()
    const sheet = page.getByRole('dialog', { name: 'Share live view' })
    await sheet.getByRole('button', { name: 'Make the link' }).click()
    const link = await sheet.getByLabel('The link', { exact: true }).inputValue()

    // The teammate's own Caprock (here the same daemon) confirms who they are.
    const res = await daemon('POST', '/v1/team/live-pass', { link })
    const { url } = await res.json() as { url: string }
    expect(url).toContain('&p=')
    // The server learned a code made from the link: not the link, its id or its key.
    expect(team.asked).toEqual([{ link: expect.stringMatching(/^[\w-]{43}$/) as unknown }])
    for (const part of new URLSearchParams(link.split('?')[1]).values()) expect(JSON.stringify(team.asked)).not.toContain(part)

    const ctx = await browser.newContext({ viewport: { width: 1000, height: 800 } })
    const ana = await ctx.newPage()
    ana.on('pageerror', (e) => errors.push(e.message))
    guests.push(ana)
    await ana.goto(url)
    await expect(ana.getByText('Ana Pérez')).toBeVisible()
    await ana.getByRole('button', { name: 'Watch', exact: true }).click()
    await expect(ana.getByText('Read-only')).toBeVisible()
    expect(ana.url()).not.toContain('p=')
    await expect(ana.getByRole('textbox')).toHaveCount(0)
    await expect(sheet.getByText('your team', { exact: true })).toBeVisible()

    // Suggest: nothing reaches the session until the owner sends it.
    const right = sheet.getByRole('combobox', { name: 'What Ana Pérez can do' })
    await right.selectOption('suggest')
    await ana.getByRole('textbox', { name: 'Suggest a message' }).fill('Try the old button name')
    await ana.getByRole('button', { name: 'Suggest', exact: true }).click()
    await expect(ana.getByText('1 suggestion waits for the owner.')).toBeVisible()
    await expect(page.locator('[data-live-share-pill]')).toContainText('1 suggestion')
    await shot(page, 'suggestion')
    const typed = async () => JSON.stringify(await (await daemon('GET', `/v1/agents/${id}/queue`)).json())
    expect(await typed()).not.toContain('old button')
    await sheet.getByRole('button', { name: 'Send to the session' }).click()
    await expect.poll(typed).toContain('[Ana Pérez, by live link] Try the old button name')

    // Control: only after the owner is told what it means.
    await right.selectOption('control')
    await sheet.getByRole('button', { name: 'Let them control it' }).click()
    await expect(ana.getByText('You can control')).toBeVisible()
    await ana.getByRole('textbox', { name: 'Message to the agent' }).fill('/clear')
    await ana.getByRole('button', { name: 'Send', exact: true }).click()
    await expect.poll(typed).toContain('[Ana Pérez, by live link] /clear')

    // A permission question, answered from the watch page.
    await daemon('POST', `/v1/agents/${id}/input`, { data: 'ask1\r' })
    await hook({ hook_event_name: 'PermissionRequest', tool_name: 'Bash', tool_input: { command: 'make test' } })
    await expect(ana.getByText('The agent asks to use Bash')).toBeVisible({ timeout: 20_000 })
    await shot(ana, 'control')
    await ana.getByRole('button', { name: 'Yes, once' }).click()
    await expect(ana.getByRole('button', { name: 'Yes, once' })).toHaveCount(0, { timeout: 20_000 })
    await expect(ana.getByRole('alert')).toHaveCount(0)

    // Drive, and take it back.
    await sheet.getByRole('button', { name: 'Let Ana Pérez drive' }).click()
    await expect(ana.getByText('You drive: only you and the owner can type.')).toBeVisible()
    await shot(ana, 'driving')
    await sheet.getByRole('button', { name: 'Take back' }).click()
    await expect(ana.getByText('You can control')).toBeVisible()

    // Back to watching: the field goes.
    await right.selectOption('')
    await expect(ana.getByText('Read-only')).toBeVisible()
    await expect(ana.getByRole('textbox')).toHaveCount(0)

    await sheet.getByRole('button', { name: 'Who did what' }).click()
    const log = sheet.getByRole('region', { name: 'Who did what' })
    for (const line of ['Ana Pérez joined, confirmed by your team', 'Ana Pérez suggested: Try the old button name', 'You sent Ana Pérez’s suggestion: Try the old button name',
      'Ana Pérez wrote: /clear', 'Ana Pérez said Yes to Bash make test', 'You let Ana Pérez drive', 'You took the driver’s place back', 'You let Ana Pérez only watch']) {
      await expect(log.getByText(line, { exact: true })).toBeVisible()
    }
    await expect(log.getByText('did not take')).toHaveCount(0)
    await shot(page, 'log')
    expect(errors).toEqual([])
  } finally {
    for (const p of guests) await p.context().close()
    const left = await (await daemon('GET', '/v1/live-shares')).json() as { shares: { id: string }[] }
    for (const s of left.shares) await daemon('DELETE', `/v1/live-shares/${s.id}`)
    if (id) {
      await daemon('POST', `/v1/agents/${id}/signal`, { action: 'kill' })
      await daemon('POST', '/v1/hook', { session_id: id, cwd, transcript_path: '', hook_event_name: 'SessionEnd', reason: 'exit' }, auth)
    }
    for (const f of teamFiles) rmSync(f, { force: true })
    await daemon('POST', '/v1/team/reload', undefined, auth)
    if (was.remote?.relay) await daemon('POST', '/v1/pair/remote', { on: false, relay: was.remote.relay, app: was.remote.app })
    for (const p of procs) p.kill('SIGTERM')
    team.close()
  }
})
