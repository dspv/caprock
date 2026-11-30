/**
 * caprock.dev's 2nd Brain Cloud routes as the stand's daemon meets them
 * (CAPROCK_BRAIN_BACKUP_URL points here): the subscription status with its
 * payment links, and the backup and sync routes refusing anything unpaid.
 * Stripe is played by the test: `POST /__e2e/pay {hash}` is a payment
 * arriving for that subscription hash. Nothing here reaches the network.
 */
import http from 'node:http'
import { freePort } from './stand'

export const SITE_LINKS = { month: 'https://buy.stripe.com/e2e-month', year: 'https://buy.stripe.com/e2e-year' }

/** 30 Nov 2027, the renewal the fake site reports. */
export const SITE_RENEWS = 1827532800

export async function startFakeSite(): Promise<{ url: string; close: () => Promise<void> }> {
  const paid = new Map<string, 'month' | 'year'>()
  const hashOf = async (tok: string) => {
    const d = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(tok))
    return [...new Uint8Array(d)].map((x) => x.toString(16).padStart(2, '0')).join('').slice(0, 32)
  }
  const server = http.createServer((req, res) => {
    const send = (status: number, body?: unknown) => {
      res.writeHead(status, { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' })
      res.end(body === undefined ? '' : JSON.stringify(body))
    }
    const chunks: Buffer[] = []
    req.on('data', (c: Buffer) => chunks.push(c))
    req.on('end', () => {
      void (async () => {
        const url = new URL(req.url ?? '/', 'http://site')
        if (req.method === 'POST' && url.pathname === '/__e2e/pay') {
          const b = JSON.parse(Buffer.concat(chunks).toString('utf8') || '{}') as { hash?: string; period?: 'month' | 'year' }
          if (b.hash) paid.set(b.hash, b.period ?? 'year')
          return send(200, { ok: true })
        }
        if (url.pathname === '/api/brain-cloud/status') {
          const tok = String(req.headers['x-caprock-brain-cloud'] ?? '')
          const period = tok ? paid.get(await hashOf(tok)) : undefined
          return send(200, {
            links: SITE_LINKS, manage_url: '', price: { month: 4, year: 36 },
            subscription: period ? { active: true, status: 'active', period, current_period_end: SITE_RENEWS, cancel_at_period_end: false, ended_at: 0, restore_until: 0 } : null,
          })
        }
        return send(402, { error: 'subscription_required' })
      })()
    })
  })
  const port = await freePort()
  await new Promise<void>((resolve) => server.listen(port, '127.0.0.1', resolve))
  return { url: `http://127.0.0.1:${port}`, close: () => new Promise((resolve) => server.close(() => resolve())) }
}
