/**
 * The Worker's wait for a machine's Durable Object, bounded.
 *
 * On 2026-12-11, from 14:51 to 14:53 UTC, one machine's object stopped
 * answering: the machine's upgrade requests reached the Worker and hung 60 to
 * 100 s, until the daemon gave up, and the object's request rate for that
 * machine fell from about 800 to about 165 a minute before it recovered by
 * itself (Cloudflare's analytics for the Worker). Nothing said why, and the
 * daemon and the phone each waited out their own timeouts on a socket that
 * was never going to open.
 *
 * A healthy object answers an upgrade in milliseconds: it accepts one socket
 * and, for a machine, sends one challenge. So the Worker waits
 * MACHINE_ANSWER_MS and then answers 503 itself, which the daemon reads as a
 * failed dial (it retries after 1 s, doubling to 10 s) and the phone as a
 * relay it could not open (it retries on its own backoff) — never as a
 * removed phone or a wrong machine.
 *
 * Only erasable TypeScript here: `node --test` runs this file as it is
 * (test/forward.test.ts), with no Workers runtime.
 */

/**
 * Five seconds: two orders of magnitude above a healthy answer, enough for an
 * object that has to start cold, and under the clients' own limits — the
 * daemon gives a dial 8 s (internal/remote/host.go, dialTimeout) and the
 * phone an attempt 10 s (ui/src/remote/transport.ts, ATTEMPT_MS) — so they
 * hear a reason before they give up on their own.
 */
export const MACHINE_ANSWER_MS = 5_000

/** Which side asked: the machine (/v1/host/) or a phone (/v1/c/). */
export type Role = 'host' | 'phone'

/** The timers forward uses; a test passes its own. */
export interface Clock {
  now(): number
  setTimeout(fn: () => void, ms: number): unknown
  clearTimeout(t: unknown): void
}

export const realClock: Clock = {
  now: () => Date.now(),
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (t) => clearTimeout(t as ReturnType<typeof setTimeout>),
}

/**
 * One log line. Reason and timing only: never a host id, an address or a
 * byte of what the relay carries (which is Noise ciphertext anyway).
 */
export type LogLine = { event: string; role: Role; ms: number; error?: string; retryable?: boolean; overloaded?: boolean }

export interface ForwardOptions {
  role: Role
  deadlineMs?: number
  clock?: Clock
  log?: (line: LogLine) => void
  /** ctx.waitUntil: keeps the Worker alive to close a late answer. */
  waitUntil?: (p: Promise<unknown>) => void
}

function unavailable(reason: string): Response {
  // Retry-After is a hint; neither client reads it today, and both retry a
  // failed dial on their own schedule.
  return new Response(reason + '\n', { status: 503, headers: { 'Retry-After': '1', 'Cache-Control': 'no-store' } })
}

/**
 * The socket an answer carries, closed: an answer that came after the client
 * was told 503 has no one to forward to, and left open it would hold a socket
 * in the object (for a machine, an unproved host; for a phone, a channel the
 * machine was told about).
 */
export function discard(res: Response): void {
  const ws = (res as Response & { webSocket?: WebSocket | null }).webSocket
  if (ws) {
    try {
      ws.accept()
      ws.close(1013, 'answered too late')
    } catch { /* already closed */ }
    return
  }
  res.body?.cancel().catch(() => { /* nothing to read */ })
}

/** An error's name and message, with anything shaped like a host id taken out. */
function describe(err: unknown): Pick<LogLine, 'error' | 'retryable' | 'overloaded'> {
  const e = err as { name?: unknown; message?: unknown; retryable?: unknown; overloaded?: unknown } | null
  const text = `${String(e?.name ?? 'Error')}: ${String(e?.message ?? err)}`.replace(/[A-Za-z0-9_-]{43}/g, '<id>').slice(0, 300)
  const out: Pick<LogLine, 'error' | 'retryable' | 'overloaded'> = { error: text }
  if (typeof e?.retryable === 'boolean') out.retryable = e.retryable
  if (typeof e?.overloaded === 'boolean') out.overloaded = e.overloaded
  return out
}

/**
 * The object's answer to pending, if it comes within the deadline; otherwise
 * a 503 at the deadline, and the late answer, if any, closed when it comes.
 * An object that throws (reset, overloaded, its connection lost) is a 503
 * too, logged with the error's name and message instead of an uncaught
 * exception that says nothing.
 */
export function forward(pending: Promise<Response>, o: ForwardOptions): Promise<Response> {
  const clock = o.clock ?? realClock
  const log = o.log ?? ((line: LogLine) => console.warn(line))
  const deadline = o.deadlineMs ?? MACHINE_ANSWER_MS
  const start = clock.now()
  return new Promise<Response>((resolve) => {
    let done = false
    const timer = clock.setTimeout(() => {
      if (done) return
      done = true
      log({ event: 'machine object did not answer in time', role: o.role, ms: clock.now() - start })
      const late = pending.then(
        (res) => {
          log({ event: 'machine object answered after the deadline; closed', role: o.role, ms: clock.now() - start })
          discard(res)
        },
        () => { /* nothing came; nothing to close */ },
      )
      o.waitUntil?.(late)
      resolve(unavailable('the machine\'s relay room did not answer in time; try again'))
    }, deadline)
    pending.then(
      (res) => {
        if (done) return
        done = true
        clock.clearTimeout(timer)
        resolve(res)
      },
      (err: unknown) => {
        if (done) return
        done = true
        clock.clearTimeout(timer)
        log({ event: 'machine object failed', role: o.role, ms: clock.now() - start, ...describe(err) })
        resolve(unavailable('the machine\'s relay room failed; try again'))
      },
    )
  })
}
