// The Worker's bounded wait for a machine's object (src/forward.ts), on a
// clock the test moves: no real time passes, so a slow machine cannot fail it.
// Run with `npm test` (node --test, types stripped; no Workers runtime).
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { forward, MACHINE_ANSWER_MS } from '../src/forward.ts'

function fakeClock() {
  let now = 0
  let next = 1
  const timers = new Map()
  return {
    now: () => now,
    setTimeout(fn, ms) {
      const id = next++
      timers.set(id, { at: now + ms, fn })
      return id
    },
    clearTimeout(id) {
      timers.delete(id)
    },
    advance(ms) {
      now += ms
      for (const [id, t] of [...timers]) {
        if (t.at <= now) {
          timers.delete(id)
          t.fn()
        }
      }
    },
    pending: () => timers.size,
  }
}

function deferred() {
  let resolve, reject
  const promise = new Promise((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

function fakeSocketResponse() {
  const calls = []
  const webSocket = {
    accept: () => calls.push('accept'),
    close: (code, reason) => calls.push(`close ${code} ${reason}`),
  }
  return { res: { status: 101, webSocket }, calls }
}

const tick = () => new Promise((r) => setImmediate(r))

test('the deadline is a few seconds, under the daemon\'s 8 s dial and the phone\'s 10 s attempt', () => {
  assert.equal(MACHINE_ANSWER_MS, 5_000)
})

test('an answer within the deadline is passed through and the timer is cleared', async () => {
  const clock = fakeClock()
  const d = deferred()
  const lines = []
  const out = forward(d.promise, { role: 'host', clock, log: (l) => lines.push(l) })
  clock.advance(10)
  const { res } = fakeSocketResponse()
  d.resolve(res)
  assert.equal(await out, res)
  assert.equal(clock.pending(), 0)
  assert.deepEqual(lines, [])
})

test('no answer by the deadline is a prompt 503, and the late answer is closed', async () => {
  const clock = fakeClock()
  const d = deferred()
  const lines = []
  const waited = []
  const out = forward(d.promise, { role: 'host', clock, log: (l) => lines.push(l), waitUntil: (p) => waited.push(p) })
  clock.advance(MACHINE_ANSWER_MS - 1)
  await tick()
  let settled = false
  void out.then(() => { settled = true })
  await tick()
  assert.equal(settled, false, 'nothing before the deadline')
  clock.advance(1)
  const res = await out
  assert.equal(res.status, 503)
  assert.equal(res.headers.get('Retry-After'), '1')
  assert.match(await res.text(), /did not answer in time/)
  assert.deepEqual(lines, [{ event: 'machine object did not answer in time', role: 'host', ms: MACHINE_ANSWER_MS }])
  assert.equal(waited.length, 1, 'the late answer is waited for')

  clock.advance(60_000)
  const late = fakeSocketResponse()
  d.resolve(late.res)
  await waited[0]
  assert.deepEqual(late.calls, ['accept', 'close 1013 answered too late'])
  assert.equal(lines[1].event, 'machine object answered after the deadline; closed')
})

test('an object that throws is a 503, logged with the reason and no host id', async () => {
  const clock = fakeClock()
  const d = deferred()
  const lines = []
  const out = forward(d.promise, { role: 'phone', clock, log: (l) => lines.push(l) })
  clock.advance(30)
  const err = Object.assign(new Error('Durable Object is overloaded for AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA'), { retryable: true, overloaded: true })
  d.reject(err)
  const res = await out
  assert.equal(res.status, 503)
  assert.equal(clock.pending(), 0)
  assert.deepEqual(lines, [{
    event: 'machine object failed',
    role: 'phone',
    ms: 30,
    error: 'Error: Durable Object is overloaded for <id>',
    retryable: true,
    overloaded: true,
  }])
})
