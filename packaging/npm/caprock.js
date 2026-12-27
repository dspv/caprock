#!/usr/bin/env node
// Starts the Caprock program of this computer, from the @caprock/<os>-<cpu>
// package npm installed beside this one. Node does nothing else here: no
// download, no install script.
'use strict'
const { spawn } = require('node:child_process')
const path = require('node:path')

const name = `@caprock/${process.platform}-${process.arch}`
let exe
try {
  exe = path.join(path.dirname(require.resolve(`${name}/package.json`)), 'bin', process.platform === 'win32' ? 'caprock.exe' : 'caprock')
} catch {
  console.error(
    `caprock: ${name} is not installed. It comes with this package on macOS, Linux and Windows (x64 and arm64), ` +
      'unless optional dependencies are switched off (--omit=optional).\nOther ways to install: https://caprock.dev/install/',
  )
  process.exit(1)
}

const child = spawn(exe, process.argv.slice(2), { stdio: 'inherit' })
// Ctrl-C reaches the program from the terminal itself; what is sent to this
// process alone is passed on.
process.on('SIGINT', () => {})
for (const s of ['SIGTERM', 'SIGHUP']) process.on(s, () => child.kill(s))
child.on('error', (e) => {
  console.error(`caprock: ${e.message}`)
  process.exit(1)
})
child.on('exit', (code, signal) => {
  if (!signal) process.exit(code)
  process.removeAllListeners(signal)
  process.kill(process.pid, signal)
})
