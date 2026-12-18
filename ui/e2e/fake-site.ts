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

/**
 * api.omi.me as the stand's daemon meets it (CAPROCK_OMI_URL points here;
 * ADR-128): /authorize plays the user approving on Omi's consent page and
 * redirects at once with a code, /token checks the PKCE verifier and issues
 * tokens, /v1/mcp answers the read tools Caprock calls (omiTool). The key
 * OMI_KEY works there too, as a pasted Omi MCP key does.
 */
export const OMI_KEY = 'omi_mcp_' + 'e2e0'.repeat(8)
export const OMI_MEMORIES = [
  { id: 'omi-e2e-3', content: 'Prefers tea over coffee in the afternoon', category: 'interesting', created_at: '2026-12-03T09:00:00+00:00' },
  { id: 'omi-e2e-2', content: 'Is training for a half marathon in April', category: 'interesting', created_at: '2026-12-02T09:00:00+00:00' },
  { id: 'omi-e2e-1', content: 'Works on a project called Caprock', category: 'system', created_at: '2026-12-01T09:00:00+00:00' },
  // Noise Caprock skips (internal/omi Memory.Noise): the same memory said
  // twice, a screen-activity log, and two words.
  { id: 'omi-e2e-n1', content: 'prefers tea over coffee in the afternoon!', category: 'system', created_at: '2026-11-30T09:00:00+00:00' },
  { id: 'omi-e2e-n2', content: 'Focused on Slack for 12 minutes', category: 'system', created_at: '2026-11-29T09:00:00+00:00' },
  { id: 'omi-e2e-n3', content: 'Likes sushi', category: 'system', created_at: '2026-11-28T09:00:00+00:00' },
]
/** How many of OMI_MEMORIES Caprock keeps; the rest are noise. */
export const OMI_KEPT = 3
/** Omi's conversations: two kept, one a television Caprock skips. */
export const OMI_CONVERSATIONS = [
  { id: 'omi-conv-2', title: 'Roof repair quote', overview: 'The roofer offered to start in January and wants half of the money in advance.', kind: 'conversation', at: '2026-12-03T10:00:00+00:00' },
  { id: 'omi-conv-tv', title: 'Evening news', overview: 'A news programme about the weather was playing in the background of the room.', kind: 'media', at: '2026-12-02T10:00:00+00:00' },
  { id: 'omi-conv-1', title: 'Planning the Lisbon trip', overview: 'They compared flights and hotels for a week in Lisbon in May.', kind: 'conversation', at: '2026-12-01T10:00:00+00:00' },
]
export const OMI_CONVERSATIONS_KEPT = 2
export const OMI_TASKS = [
  { id: 'omi-task-1', description: 'Call the roofer back', completed: false, created_at: '2026-12-03T10:05:00+00:00' },
  { id: 'omi-task-2', description: 'Book the Lisbon hotel', completed: true, created_at: '2026-12-01T10:05:00+00:00' },
]
const OMI_SCOPE = 'memories.read conversations.read action_items.read'

/** What Omi's MCP tools answer; null for one it does not have. */
function omiTool(name: string | undefined, args: { limit?: number; conversation_id?: string }): unknown {
  switch (name) {
    case 'get_memories': return { memories: OMI_MEMORIES.slice(0, args.limit ?? 100), next_cursor: null, has_more: false }
    case 'get_conversations': return {
      conversations: OMI_CONVERSATIONS.map((c) => ({ id: c.id, kind: c.kind, discarded: false, created_at: c.at, started_at: c.at, finished_at: c.at,
        structured: { title: c.title, overview: c.overview, category: 'personal' } })),
      next_cursor: null, has_more: false,
    }
    case 'get_deleted_conversations': return { deleted: [], next_cursor: null, has_more: false }
    case 'get_action_items': return { action_items: OMI_TASKS, next_cursor: null, has_more: false }
    case 'get_conversation_by_id': return { conversation: { id: args.conversation_id, transcript: `[0:01] Speaker 1: the words of ${args.conversation_id}` }, next_cursor: null }
    default: return null
  }
}
const omiCodes = new Map<string, string>()
const omiTokens = new Set<string>([OMI_KEY])

async function sha256url(s: string): Promise<string> {
  const d = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(s))
  return Buffer.from(d).toString('base64url')
}

async function fakeOmi(method: string, url: URL, headers: http.IncomingHttpHeaders, body: string, self: string):
  Promise<{ status: number; body?: unknown; location?: string } | null> {
  if (method === 'GET' && url.pathname === '/authorize') {
    const q = url.searchParams
    if (q.get('client_id') !== 'https://caprock.dev/oauth/omi-client.json' || q.get('code_challenge_method') !== 'S256' ||
      q.get('scope') !== OMI_SCOPE || q.get('resource') !== 'https://api.omi.me/v1/mcp') return { status: 400, body: { error: 'invalid_request' } }
    const redirect = new URL(q.get('redirect_uri') ?? '')
    if (redirect.protocol !== 'http:' || redirect.hostname !== '127.0.0.1' || redirect.pathname !== '/v1/omi/oauth/callback') return { status: 400, body: { error: 'invalid_redirect_uri' } }
    const code = 'omi_code_' + Math.random().toString(36).slice(2)
    omiCodes.set(code, q.get('code_challenge') ?? '')
    redirect.searchParams.set('code', code)
    redirect.searchParams.set('state', q.get('state') ?? '')
    redirect.searchParams.set('iss', self)
    return { status: 302, location: redirect.toString() }
  }
  if (method === 'POST' && url.pathname === '/token') {
    const f = new URLSearchParams(body)
    const challenge = omiCodes.get(f.get('code') ?? '')
    omiCodes.delete(f.get('code') ?? '')
    if (f.get('grant_type') !== 'authorization_code' || !challenge || (await sha256url(f.get('code_verifier') ?? '')) !== challenge) {
      return { status: 400, body: { error: 'invalid_grant' } }
    }
    const access = 'omi_oat_' + Math.random().toString(36).slice(2)
    omiTokens.add(access)
    return { status: 200, body: { access_token: access, refresh_token: 'omi_ort_' + Math.random().toString(36).slice(2), token_type: 'Bearer', expires_in: 3600, scope: OMI_SCOPE } }
  }
  if (method === 'POST' && url.pathname === '/v1/mcp') {
    const bearer = String(headers.authorization ?? '').replace(/^Bearer /, '')
    if (!omiTokens.has(bearer)) return { status: 401 }
    const rpc = JSON.parse(body || '{}') as { id?: number; params?: { name?: string; arguments?: { limit?: number; conversation_id?: string } } }
    const page = omiTool(rpc.params?.name, rpc.params?.arguments ?? {})
    if (!page) return { status: 200, body: { jsonrpc: '2.0', id: rpc.id, error: { code: -32601, message: 'unknown tool' } } }
    return { status: 200, body: { jsonrpc: '2.0', id: rpc.id, result: { structuredContent: page, content: [{ type: 'text', text: JSON.stringify(page) }] } } }
  }
  return null
}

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
        const omi = await fakeOmi(req.method ?? 'GET', url, req.headers, Buffer.concat(chunks).toString('utf8'), `http://${req.headers.host}`)
        if (omi) {
          if (omi.location) {
            res.writeHead(302, { Location: omi.location, 'Cache-Control': 'no-store' })
            return res.end()
          }
          return send(omi.status, omi.body)
        }
        return send(402, { error: 'subscription_required' })
      })()
    })
  })
  const port = await freePort()
  await new Promise<void>((resolve) => server.listen(port, '127.0.0.1', resolve))
  return { url: `http://127.0.0.1:${port}`, close: () => new Promise((resolve) => server.close(() => resolve())) }
}
