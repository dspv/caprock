'use strict'
// Caprock in the status bar: who waits for you, how much of the plan limits is
// used, what today cost. It asks the Caprock on this computer and nobody else,
// keeps only the last answer, and reads no transcript.
const { spawn } = require('node:child_process')
const vscode = require('vscode')
const local = require('./lib/local')
const words = require('./lib/words')

const FOCUSED_MS = 10_000
const AWAY_MS = 60_000
const INSTALL_URL = 'https://caprock.dev/install/?ref=vscode'
const UPDATE_URL = 'https://github.com/dspv/caprock/blob/master/docs/install.md'

function activate(context) {
  const item = vscode.window.createStatusBarItem('caprock.status', vscode.StatusBarAlignment.Right, 90)
  item.name = 'Caprock'
  item.command = 'caprock.open'

  let last = { state: 'down' }
  let base = null
  let timer
  let asking = false
  let ended = false

  const settings = () => vscode.workspace.getConfiguration('caprock')

  function draw() {
    if (last.state === 'ok') {
      const now = Date.now()
      item.text = words.text(last.data, settings().get('show', []), now)
      item.tooltip = words.tooltip(last.data, now)
      item.accessibilityInformation = { label: `Caprock. ${item.tooltip}` }
      return
    }
    item.accessibilityInformation = undefined
    item.text = '$(circle-slash) Caprock'
    if (last.state === 'old') item.tooltip = 'This Caprock is too old for the status bar. Click to see how to update it.'
    else if (!base) item.tooltip = 'caprock.address is not an address on this computer. Click to change it.'
    else item.tooltip = local.program() ? 'Caprock is not running. Click to start it.' : 'Caprock is not installed on this computer. Click to see how to install it.'
  }

  async function refresh() {
    clearTimeout(timer)
    if (asking || ended) return
    asking = true
    base = local.address(settings().get('address', ''))
    const answer = await local.ask(base)
    asking = false
    if (ended) return
    last = answer
    draw()
    clearTimeout(timer)
    timer = setTimeout(refresh, vscode.window.state.focused ? FOCUSED_MS : AWAY_MS)
  }

  const openURL = (url) => vscode.env.openExternal(vscode.Uri.parse(url, true))

  function start(exe) {
    item.text = '$(sync~spin) Caprock'
    item.tooltip = 'Starting Caprock'
    // --no-hooks: starting it from here changes none of the agents' settings.
    const child = spawn(exe, ['up', '--no-open', '--no-hooks'], { stdio: 'ignore', windowsHide: true })
    let done = false
    const finish = (failed) => {
      if (done) return
      done = true
      if (failed) vscode.window.showErrorMessage('Caprock did not start. Run `caprock up` in a terminal to see why.')
      refresh()
    }
    child.on('error', () => finish(true))
    child.on('exit', (code) => finish(code !== 0))
  }

  async function open() {
    await refresh()
    if (last.state === 'old') return openURL(UPDATE_URL)
    if (!base) return vscode.commands.executeCommand('workbench.action.openSettings', 'caprock.address')
    if (last.state === 'down') {
      const exe = local.program()
      return exe ? start(exe) : openURL(INSTALL_URL)
    }
    const { waiting } = last.data
    if (waiting.length === 0) return openURL(base)
    if (waiting.length === 1) return openURL(words.sessionURL(base, waiting[0].session_id))
    const picked = await vscode.window.showQuickPick(
      waiting.map((w) => ({ label: words.name(w), description: words.reason(w), id: w.session_id })),
      { placeHolder: 'Waiting for you' },
    )
    if (picked) openURL(words.sessionURL(base, picked.id))
  }

  context.subscriptions.push(
    item,
    vscode.commands.registerCommand('caprock.open', open),
    vscode.commands.registerCommand('caprock.dashboard', async () => {
      await refresh()
      return last.state === 'ok' ? openURL(base) : open()
    }),
    vscode.window.onDidChangeWindowState((s) => s.focused && refresh()),
    vscode.workspace.onDidChangeConfiguration((e) => e.affectsConfiguration('caprock') && refresh()),
    { dispose: () => { ended = true; clearTimeout(timer) } },
  )
  draw()
  item.show()
  refresh()
  // For test/editor only: what the item says, which VS Code has no way to read.
  return { status: () => ({ state: last.state, text: item.text, tooltip: item.tooltip }), refresh }
}

module.exports = { activate }
