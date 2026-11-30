/**
 * Pair your phone with a linked computer too (OQ-33, .ai/26-server.md P3):
 * the server's page asks it for a phone code through the link on the click
 * only, draws the QR with Settings → Phone's own view, and lists the phone
 * once the server says it paired; Cancel withdraws the code there.
 *
 * The server is answered at the page (its `/v1/m/<id>/…` routes): nothing
 * reaches a relay, and the shared stand's settings are never written.
 *
 * With CAPROCK_SHOTS_DIR set it photographs the card with its QR, dark and
 * light.
 */
import path from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

const shotsDir = process.env.CAPROCK_SHOTS_DIR ? path.resolve(process.env.CAPROCK_SHOTS_DIR) : ''

async function shoot(page: Page, name: string) {
  if (!shotsDir) return
  const card = page.locator('[data-pair-phone-there]')
  for (const theme of ['dark', 'light'] as const) {
    await page.emulateMedia({ colorScheme: theme })
    await page.evaluate((t) => document.documentElement.setAttribute('data-theme', t), theme)
    await page.waitForTimeout(150)
    await card.screenshot({ path: path.join(shotsDir, `pair-phone-there-${name}-${theme}.png`) })
  }
}

const SRV = 'srvHZ1000000000000000000000000000000000000AB'
const json = (b: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(b) })

test('A phone code comes from the linked server on the click, and the phone lands in its list', async ({ app, page }) => {
  test.setTimeout(60_000)
  const now = Date.now()
  const machines = [{ id: SRV, name: 'Hetzner box', relay: 'wss://relay.invalid', added_at: now, status: 'online', kind: 'machine', role: 'controller', version: '0.207.0', last_seen: now, streams: 0 }]
  const asked: unknown[] = []
  let code = ''
  let phones: unknown[] = []
  const remote = () => ({ enabled: true, status: 'online', phones: phones.length, relay: 'wss://relay.invalid', app: 'https://m.caprock.dev', host_id: 'srvhost', link: `https://m.caprock.dev/#/r/srvhost${code ? `?code=${code}` : ''}` })

  // This page's empty tab strip must not become the stand's latest report:
  // the phone home's Continue mirrors it (GET /v1/tabs), and phone.spec,
  // which runs next, found no row to open a menu on (CI on PR #1168).
  await page.route(/\/v1\/tabs$/, (r) => r.request().method() === 'PUT' ? r.fulfill({ status: 204 }) : r.fallback())
  await page.route(/\/v1\/machines(\?.*)?$/, (r) => r.request().method() === 'GET' ? r.fulfill(json({ machines })) : r.fallback())
  await page.route(/\/v1\/machines\/[^/]+\/carry$/, (r) => r.fulfill(json({ auto: true, offer: { gitlab: [] }, sent: [] })))
  await page.route(/\/v1\/machines\/sessions$/, (r) => r.fulfill(json({ machines: [{ id: SRV, name: 'Hetzner box', status: 'online', at: now, sessions: [] }] })))
  await page.route(/\/v1\/machines\/secrets$/, (r) => r.fulfill(json({ secrets: [] })))
  await page.route(/\/v1\/secrets\/received$/, (r) => r.fulfill(json({ arrivals: [] })))
  await page.route(/\/v1\/m\/[^/]+\//, (r) => {
    const req = r.request()
    const p = new URL(req.url()).pathname.replace(/^\/v1\/m\/[^/]+/, '')
    if (p === '/v1/pair/phones' && req.method() === 'GET') {
      return r.fulfill(json({ devices: phones, ...(code ? { code, code_role: 'controller', expires_in_sec: 300 } : {}), remote: remote() }))
    }
    if (p === '/v1/pair/phones/code' && req.method() === 'POST') {
      asked.push(req.postDataJSON())
      code = '482913'
      return r.fulfill(json({ code, role: 'controller', expires_in_sec: 300, remote: remote() }))
    }
    if (p === '/v1/pair/phones/code' && req.method() === 'DELETE') {
      code = ''
      return r.fulfill(json({ cleared: true }))
    }
    if (p === '/v1/sessions') return r.fulfill(json([]))
    if (p === '/v1/setup/runs') return r.fulfill(json({ runs: [] }))
    if (p === '/v1/setup') {
      return r.fulfill(json({
        os: 'linux',
        items: [
          { key: 'git', state: 'ok', label: 'Git', detail: 'Installed.' },
          { key: 'agent', state: 'ok', label: 'Agents', detail: 'Claude Code ready.' },
        ],
        agents: [{ id: 'claude', label: 'Claude Code', on: true, state: 'ok', detail: 'Signed in. Ready.' }],
      }))
    }
    if (p === '/v1/resources') return r.fulfill(json({ at: now, sessions: [], machine: { cpus: 8, mem_total: 16 * 2 ** 30, mem_available: 12 * 2 ** 30 } }))
    return r.fulfill(json({ error: 'not in this test' }, 404))
  })
  await page.routeWebSocket(/\/v1\/m\//, () => {})
  await page.setViewportSize({ width: 1440, height: 900 })
  await app.open()
  await page.locator(`[data-machine-rows] [data-machine-row="${SRV}"] [data-machine-row-open]`).click()

  const card = page.getByRole('region', { name: 'Pair your phone with Hetzner box' })
  await expect(card).toBeVisible()
  await expect(card).toContainText('No phone is paired with Hetzner box yet.')
  expect(asked).toEqual([])

  await card.getByRole('button', { name: 'Connect a phone to Hetzner box' }).click()
  await expect(card.getByRole('img', { name: /pairs with code 482913/ })).toBeVisible()
  expect(asked).toEqual([{ role: 'controller' }])
  await shoot(page, 'qr')

  // The phone scans it there: the server's list has it, the code is used.
  phones = [{ id: 'ph1', name: 'iPhone', role: 'controller', paired_at: Date.now(), last_seen: Date.now(), via: 'relay' }]
  code = ''
  await expect(card.locator('[data-pair-phone="ph1"]')).toContainText('iPhone', { timeout: 10_000 })
  await expect(card.getByRole('status')).toHaveText('✓ iPhone is paired with Hetzner box.')
  await expect(card.getByRole('img', { name: /QR code/ })).toHaveCount(0)
  await shoot(page, 'paired')

  // Another code, then Cancel: withdrawn there, not only hidden here.
  await card.getByRole('button', { name: 'Connect another phone to Hetzner box' }).click()
  await expect(card.getByRole('img', { name: /pairs with code 482913/ })).toBeVisible()
  await card.getByRole('button', { name: 'Cancel' }).click()
  await expect(card.getByRole('img', { name: /QR code/ })).toHaveCount(0)
  expect(code).toBe('')
})
