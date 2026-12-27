'use strict'
// Runs the packed extension's files in a clean VS Code against a stand-in
// Caprock. `node test/editor/run.js [version]`, "stable" by default.
const http = require('node:http')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { runTests } = require('@vscode/test-electron')

async function main() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'cvsc-'))
  const soon = Math.round(Date.now() / 1000) + 5400
  const answer = {
    waiting: [{ session_id: 's-1', project: 'shop', title: 'Fix the cart', reason: 'permission' }],
    claude: { five_hour: { used_percentage: 43, resets_at: soon } },
    today_usd: 18.4,
    version: 'test',
  }
  const server = http.createServer((_, res) => res.end(JSON.stringify(answer)))
  await new Promise((r) => server.listen(0, '127.0.0.1', r))
  fs.writeFileSync(path.join(dir, 'runtime.json'), JSON.stringify({ port: server.address().port }))
  try {
    await runTests({
      version: process.argv[2] || 'stable',
      extensionDevelopmentPath: path.resolve(__dirname, '..', '..'),
      extensionTestsPath: path.join(__dirname, 'suite.js'),
      extensionTestsEnv: { CAPROCK_DATA_DIR: dir },
      launchArgs: ['--disable-extensions', `--user-data-dir=${path.join(dir, 'u')}`, `--extensions-dir=${path.join(dir, 'e')}`],
    })
  } finally {
    server.closeAllConnections()
    server.close()
    fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 })
  }
}

main().catch((e) => {
  console.error(e)
  process.exit(1)
})
