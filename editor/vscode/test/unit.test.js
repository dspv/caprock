'use strict'
const assert = require('node:assert/strict')
const fs = require('node:fs')
const http = require('node:http')
const os = require('node:os')
const path = require('node:path')
const { test } = require('node:test')
const local = require('../lib/local')
const words = require('../lib/words')

const NOW = Date.UTC(2026, 11, 27, 12)
const at = (h) => Math.round(NOW / 1000 + h * 3600)
const ALL = ['waiting', 'limits', 'cost']

function tmp(t) {
  const d = fs.mkdtempSync(path.join(os.tmpdir(), 'caprock-vscode-'))
  t.after(() => fs.rmSync(d, { recursive: true, force: true }))
  return d
}

async function serve(t, handler) {
  const s = http.createServer(handler)
  await new Promise((r) => s.listen(0, '127.0.0.1', r))
  t.after(() => { s.closeAllConnections(); s.close() })
  return `http://127.0.0.1:${s.address().port}`
}

test('the bar says who waits, the fuller window of each agent and the day', () => {
  const data = {
    waiting: [{ session_id: 'a', project: 'shop', title: 'Fix the cart', reason: 'permission' }, { session_id: 'b', project: 'docs', reason: 'asks' }],
    claude: { five_hour: { used_percentage: 42.6, resets_at: at(1.5) }, seven_day: { used_percentage: 61, resets_at: at(50) } },
    codex: { seven_day: { used_percentage: 5, resets_at: at(100) } },
    today_usd: 18.4,
  }
  assert.equal(words.text(data, ALL, NOW), '$(comment-unresolved) 2  Claude week 61%  Codex week 5%  ~$18.40')
  assert.equal(words.text(data, ['cost'], NOW), '~$18.40')
  assert.equal(words.text(data, [], NOW), '$(pulse) Caprock')
  const tip = words.tooltip(data, NOW)
  assert.match(tip, /shop: Fix the cart \(permission\)/)
  assert.match(tip, /docs \(asks a question\)/)
  assert.match(tip, /Claude used: 5h 43%, resets in 1h 30m; week 61%, resets in 2d 2h/)
  assert.match(tip, /estimate at API list prices/)
})

test('a window whose reset has passed is not shown as today\'s', () => {
  const data = { waiting: [], claude: { five_hour: { used_percentage: 99, resets_at: at(-1) } }, today_usd: 0 }
  assert.equal(words.text(data, ALL, NOW), '$(check) 0  ~$0.00')
  assert.doesNotMatch(words.tooltip(data, NOW), /Claude/)
})

test('a session opens by its id, escaped', () => {
  assert.equal(words.sessionURL('http://127.0.0.1:1', 'a/b?c'), 'http://127.0.0.1:1/#/session/a%2Fb%3Fc')
})

test('only this computer is asked', () => {
  for (const ok of ['http://127.0.0.1:4173', 'http://localhost:1/', 'http://[::1]:5']) assert.ok(local.loopback(ok), ok)
  for (const no of ['http://example.com', 'https://127.0.0.1', 'http://127.0.0.1.example.com', 'http://127.0.0.1@example.com', 'http://192.168.1.2:22776', 'file:///x', 'x']) {
    assert.equal(local.loopback(no), null, no)
  }
  assert.equal(local.address('http://example.com', '/nowhere'), null)
})

test('the address: the running port, then the configured one, then the default', (t) => {
  const d = tmp(t)
  assert.equal(local.address('', d), 'http://127.0.0.1:22776')
  fs.writeFileSync(path.join(d, 'config.json'), '{"port": 4173}')
  assert.equal(local.address('', d), 'http://127.0.0.1:4173')
  fs.writeFileSync(path.join(d, 'runtime.json'), '{"port": 5000, "token": "x"}')
  assert.equal(local.address('', d), 'http://127.0.0.1:5000')
  fs.writeFileSync(path.join(d, 'runtime.json'), 'half a fi')
  assert.equal(local.address('', d), 'http://127.0.0.1:4173')
})

test('the data folder on each system', () => {
  assert.equal(local.dataDir({}, 'darwin', '/h'), path.join('/h', 'Library', 'Application Support', 'caprock'))
  assert.equal(local.dataDir({}, 'linux', '/h'), path.join('/h', '.config', 'caprock'))
  assert.equal(local.dataDir({ XDG_CONFIG_HOME: '/x' }, 'linux', '/h'), path.join('/x', 'caprock'))
  assert.equal(local.dataDir({ APPDATA: '/r' }, 'win32', '/h'), path.join('/r', 'caprock'))
  assert.equal(local.dataDir({ CAPROCK_DATA_DIR: '/d' }, 'win32', '/h'), path.normalize('/d'))
})

test('the program is the one that ran last, else on PATH, else none', (t) => {
  const d = tmp(t)
  const name = process.platform === 'win32' ? 'caprock.exe' : 'caprock'
  const bin = path.join(d, 'bin')
  fs.mkdirSync(bin)
  const onPath = path.join(bin, name)
  fs.writeFileSync(onPath, '', { mode: 0o755 })
  assert.equal(local.program(d, { PATH: bin }, process.platform, d), onPath)
  const ran = path.join(d, name)
  fs.writeFileSync(ran, '', { mode: 0o755 })
  fs.writeFileSync(path.join(d, 'runtime.json'), JSON.stringify({ exe: ran }))
  assert.equal(local.program(d, { PATH: bin }, process.platform, d), ran)
})

test('an answer, an old Caprock, something else on the port, nothing at all', async (t) => {
  const good = { waiting: [], today_usd: 1 }
  let seen
  const ok = await serve(t, (q, r) => { seen = q; r.end(JSON.stringify(good)) })
  assert.deepEqual(await local.ask(ok), { state: 'ok', data: good })
  assert.equal(seen.url, '/v1/status-bar')
  assert.equal(seen.headers.authorization, undefined)
  assert.deepEqual(await local.ask(await serve(t, (_, r) => { r.statusCode = 404; r.end() })), { state: 'old' })
  assert.deepEqual(await local.ask(await serve(t, (_, r) => r.end('<html>'))), { state: 'down' })
  assert.deepEqual(await local.ask(await serve(t, (_, r) => r.end('null'))), { state: 'down' })
  assert.deepEqual(await local.ask(await serve(t, (_, r) => r.end('x'.repeat(300 * 1024)))), { state: 'down' })
  assert.deepEqual(await local.ask(await serve(t, () => {}), 50), { state: 'down' })
  assert.deepEqual(await local.ask(null), { state: 'down' })
})
