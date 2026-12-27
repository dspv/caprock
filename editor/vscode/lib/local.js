'use strict'
// Where the local Caprock answers, and one small question to it. Nothing here
// knows VS Code, so `node --test` covers it.
const fs = require('node:fs')
const http = require('node:http')
const os = require('node:os')
const path = require('node:path')

const DEFAULT_PORT = 22776
const TIMEOUT_MS = 5000
const MAX_BYTES = 256 * 1024

/** Caprock's data folder, as internal/config.DataDir finds it. */
function dataDir(env = process.env, platform = process.platform, home = os.homedir()) {
  if (env.CAPROCK_DATA_DIR) return path.normalize(env.CAPROCK_DATA_DIR)
  if (platform === 'win32') return path.join(env.APPDATA || path.join(home, 'AppData', 'Roaming'), 'caprock')
  if (platform === 'darwin') return path.join(home, 'Library', 'Application Support', 'caprock')
  return path.join(env.XDG_CONFIG_HOME || path.join(home, '.config'), 'caprock')
}

function readJSON(file) {
  try {
    return JSON.parse(fs.readFileSync(file, 'utf8')) || {}
  } catch {
    return {}
  }
}

/** This computer's own http address, or null: nothing else is ever asked. */
function loopback(address) {
  let u
  try {
    u = new URL(address)
  } catch {
    return null
  }
  if (u.protocol !== 'http:' || u.username || u.password) return null
  if (!['127.0.0.1', 'localhost', '[::1]'].includes(u.hostname)) return null
  return u.origin
}

/**
 * The address `caprock url` prints: the running daemon's port, else the one
 * config.json names. Of runtime.json only the port is used, never its token.
 */
function address(setting, dir = dataDir()) {
  if (setting && setting.trim()) return loopback(setting.trim())
  for (const name of ['runtime.json', 'config.json']) {
    const port = readJSON(path.join(dir, name)).port
    if (Number.isInteger(port) && port > 0 && port < 65536) return `http://127.0.0.1:${port}`
  }
  return `http://127.0.0.1:${DEFAULT_PORT}`
}

/**
 * Asks once. Resolves to {state: 'ok', data}, {state: 'old'} for a Caprock
 * from before the answer existed, or {state: 'down'}; never rejects.
 */
function ask(base, timeout = TIMEOUT_MS) {
  return new Promise((resolve) => {
    const down = () => resolve({ state: 'down' })
    if (!base) return down()
    // No agent: a kept connection would hold a socket between questions.
    const req = http.get(`${base}/v1/status-bar`, { agent: false }, (res) => {
      if (res.statusCode === 404) {
        res.resume()
        return resolve({ state: 'old' })
      }
      if (res.statusCode !== 200) {
        res.resume()
        return down()
      }
      const parts = []
      let size = 0
      res.on('data', (b) => {
        size += b.length
        if (size > MAX_BYTES) req.destroy()
        else parts.push(b)
      })
      res.on('error', down)
      res.on('close', down) // after 'end' this is a no-op
      res.on('end', () => {
        try {
          const data = JSON.parse(Buffer.concat(parts).toString('utf8'))
          if (Array.isArray(data?.waiting) && typeof data.today_usd === 'number') return resolve({ state: 'ok', data })
        } catch {}
        down()
      })
    })
    const timer = setTimeout(() => req.destroy(), timeout)
    req.on('close', () => clearTimeout(timer))
    req.on('error', down)
  })
}

/** The installed program: the one that ran last, else on PATH, else the usual places. */
function program(dir = dataDir(), env = process.env, platform = process.platform, home = os.homedir()) {
  const name = platform === 'win32' ? 'caprock.exe' : 'caprock'
  const dirs = (env.PATH || env.Path || '').split(path.delimiter).filter((d) => path.isAbsolute(d))
  if (platform !== 'win32') dirs.push('/opt/homebrew/bin', '/usr/local/bin', '/home/linuxbrew/.linuxbrew/bin', path.join(home, '.local', 'bin'), path.join(home, 'go', 'bin'))
  if (platform === 'darwin') dirs.push('/Applications/Caprock.app/Contents/MacOS', path.join(home, 'Applications', 'Caprock.app', 'Contents', 'MacOS'))
  if (platform === 'win32' && env.LOCALAPPDATA) dirs.push(path.join(env.LOCALAPPDATA, 'Caprock'), path.join(env.LOCALAPPDATA, 'Microsoft', 'WinGet', 'Links'))
  const ran = readJSON(path.join(dir, 'runtime.json')).exe
  const files = dirs.map((d) => path.join(d, name))
  if (typeof ran === 'string' && path.isAbsolute(ran)) files.unshift(ran)
  for (const f of files) {
    try {
      fs.accessSync(f, fs.constants.X_OK)
      if (fs.statSync(f).isFile()) return f
    } catch {}
  }
  return null
}

module.exports = { address, ask, dataDir, loopback, program }
