'use strict'
const assert = require('node:assert/strict')
const vscode = require('vscode')

exports.run = async () => {
  const ext = vscode.extensions.getExtension('caprock.caprock')
  assert.ok(ext, 'installed')
  assert.equal(ext.extensionKind, vscode.ExtensionKind.UI)
  const api = await ext.activate()
  await api.refresh()
  // The first question may still be on its way: refresh() does not join it.
  while (api.status().state !== 'ok') await new Promise((r) => setTimeout(r, 50))
  const s = api.status()
  assert.equal(s.text, '$(comment-unresolved) 1  Claude 5h 43%  ~$18.40')
  assert.match(s.tooltip, /shop: Fix the cart \(permission\)/)

  const all = await vscode.commands.getCommands(true)
  assert.ok(all.includes('caprock.open') && all.includes('caprock.dashboard'))

  const cfg = vscode.workspace.getConfiguration('caprock')
  await cfg.update('address', 'http://example.com', vscode.ConfigurationTarget.Global)
  while (api.status().state === 'ok') await api.refresh()
  assert.match(api.status().tooltip, /not an address on this computer/)
  console.log('editor suite ok, VS Code', vscode.version)
}
