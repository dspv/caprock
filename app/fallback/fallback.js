// The fallback page: what the app shows while no compatible daemon answers.
// It renders the supervisor's state (src-tauri/src/supervisor.rs) and calls
// the few commands the capabilities grant this origin.
'use strict'

const invoke = (cmd, args) => window.__TAURI_INTERNALS__.invoke(cmd, args || {})
const $ = (id) => document.getElementById(id)

if (navigator.platform.startsWith('Mac')) document.documentElement.classList.add('mac')

let last = ''
// The page opens in the boot look (index.html's classes), so the C starts
// drawing on the first paint rather than after the first status answer.
let wasBooting = true

// The three bars under the name: looking for a daemon, starting one, and the
// dashboard about to take the window.
const BOOT_STEP = { searching: 1, starting: 2, connected: 3 }

function render(s) {
  const key = JSON.stringify(s)
  if (key === last) return
  last = key
  for (const el of document.querySelectorAll('section[data-state]')) {
    el.hidden = !el.dataset.state.split(' ').includes(s.state)
  }
  const booting = s.state in BOOT_STEP
  const root = document.documentElement
  // The C draws itself only when the boot block first appears, not on every
  // step change; a later return (the daemon restarted) just beats the dot.
  if (booting && !wasBooting && !root.classList.contains('drawn')) root.classList.add('fresh', 'drawn')
  else if (!booting) root.classList.remove('fresh')
  root.classList.toggle('booting', booting)
  root.classList.toggle('welcome', s.state === 'first_run')
  wasBooting = booting
  if (booting) {
    const n = BOOT_STEP[s.state]
    document.querySelectorAll('.bars span').forEach((el, i) => el.classList.toggle('on', i < n))
  }
  if (s.state === 'searching') $('step').textContent = 'Looking for the Caprock daemon'
  if (s.state === 'connected') $('step').textContent = 'Opening the dashboard'
  if (s.state === 'starting') $('step').textContent = s.step
  if (s.state === 'failed') $('error').textContent = s.error
  if (s.state === 'too_old') {
    const level = s.api_level ? `API level ${s.api_level}` : 'no API level'
    $('old-detail').textContent = `It runs ${s.version || 'an unknown version'} (${level}); the app needs level ${s.min_api_level} or later.`
    for (const el of document.querySelectorAll('[data-ours]')) el.hidden = (el.dataset.ours === 'yes') !== s.ours
    $('command').textContent = s.command || 'Download the latest release from github.com/dspv/caprock/releases'
    $('copy').hidden = !s.command
  }
}

async function poll() {
  try {
    render(await invoke('daemon_status'))
  } catch (err) {
    render({ state: 'failed', error: String(err) })
  }
}

function busy(button) {
  button.disabled = true
  setTimeout(() => { button.disabled = false }, 3000)
}

// The welcome's two answers both start Caprock; the update switch and which
// answer it was wait in the shell for the dashboard (commands.rs app_welcome).
for (const id of ['start', 'link']) {
  $(id).addEventListener('click', () => {
    busy($('start'))
    busy($('link'))
    invoke('start_daemon', {
      background: $('background').checked,
      welcome: { updates: $('updates').checked, link: id === 'link' },
    }).then(poll)
  })
}
// Starting again uses the choice made on the first run.
for (const id of ['restart', 'retry']) {
  $(id).addEventListener('click', (e) => {
    busy(e.currentTarget)
    invoke('start_daemon').then(poll)
  })
}
$('update').addEventListener('click', (e) => {
  busy(e.currentTarget)
  invoke('update_daemon').then(poll)
})
$('copy').addEventListener('click', async () => {
  try {
    await navigator.clipboard.writeText($('command').textContent)
    $('copy').textContent = 'Copied'
  } catch {
    getSelection().selectAllChildren($('command'))
  }
  setTimeout(() => { $('copy').textContent = 'Copy' }, 1500)
})

poll()
setInterval(poll, 500)
