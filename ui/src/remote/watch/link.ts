/**
 * A live link (ADR-131): `#/watch?r=<relay>&h=<id>&k=<key>&s=<secret>`. All of
 * it is after the #, which a browser never sends to the page's server. The
 * id and key are the link's own, not the computer's, so nothing here is kept
 * with this browser's paired machines (remote/boot.ts). No imports, so the
 * entry chunk can ask isWatchHash before anything loads.
 */

export interface WatchLink {
  relay: string
  id: string
  key: string
  secret: string
  /** The team server's word for who opens it (Settings → Teams → Open a live link); '' in a link as shared. */
  pass: string
}

export function isWatchHash(hash: string): boolean {
  return /^#\/?watch(\?|$)/.test(hash)
}

/** wss:// anywhere; ws:// only to this device itself, for development. */
function relayAllowed(raw: string): boolean {
  try {
    const u = new URL(raw)
    return u.protocol === 'wss:' || (u.protocol === 'ws:' && ['localhost', '127.0.0.1', '[::1]'].includes(u.hostname))
  } catch {
    return false
  }
}

const KEY = /^[A-Za-z0-9_-]{43}$/

/** The link's parts, or null when it is not whole: a chat cut it short. */
export function parseWatchLink(hash: string): WatchLink | null {
  if (!isWatchHash(hash)) return null
  const q = new URLSearchParams(hash.split('?')[1] ?? '')
  const l = { relay: q.get('r') ?? '', id: q.get('h') ?? '', key: q.get('k') ?? '', secret: q.get('s') ?? '', pass: q.get('p') ?? '' }
  if (!KEY.test(l.id) || !KEY.test(l.key) || !KEY.test(l.secret) || !relayAllowed(l.relay)) return null
  return l
}

/** The name a pass carries, to show before joining. The owner's computer checks the pass; this does not. */
export function passName(pass: string): string {
  try {
    const raw = atob((pass.split('.')[0] ?? '').replace(/-/g, '+').replace(/_/g, '/'))
    const c = JSON.parse(new TextDecoder().decode(Uint8Array.from(raw, (ch) => ch.charCodeAt(0)))) as { name?: unknown }
    return typeof c.name === 'string' ? c.name.slice(0, 40) : ''
  } catch {
    return ''
  }
}
