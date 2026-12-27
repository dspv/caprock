'use strict'
// What the status bar says. Pure: the answer and the time in, words out.

const REASON = { permission: 'permission', question: 'asks a question', plan: 'plan to approve', error: 'stopped', asks: 'asks a question', prompt: 'waiting at a prompt' }
const WEEK_MS = 8 * 24 * 3600 * 1000

function money(usd) {
  return usd > 0 && usd < 0.01 ? '<$0.01' : `$${usd.toFixed(2)}`
}

function until(ms) {
  const min = Math.max(1, Math.round(ms / 60000))
  if (min < 60) return `${min}m`
  if (min < 48 * 60) return `${Math.floor(min / 60)}h ${min % 60}m`
  return `${Math.floor(min / 1440)}d ${Math.floor((min % 1440) / 60)}h`
}

/** The windows whose reset is still ahead: a passed one says nothing about now. */
function windows(limits, now) {
  const out = []
  for (const [label, w] of [['5h', limits?.five_hour], ['week', limits?.seven_day]]) {
    if (typeof w?.used_percentage !== 'number') continue
    const left = (w.resets_at || 0) * 1000 - now
    if (left <= 0 || left > WEEK_MS) continue
    out.push({ label, pct: Math.round(w.used_percentage), left })
  }
  return out
}

/** The fuller window is the one that stops the work first. */
function fullest(ws) {
  return ws.reduce((a, b) => (a && a.pct >= b.pct ? a : b), null)
}

function rows(data, now) {
  return [['Claude', windows(data.claude, now)], ['Codex', windows(data.codex, now)]].filter(([, ws]) => ws.length)
}

function text(data, show, now) {
  const parts = []
  if (show.includes('waiting')) parts.push(data.waiting.length ? `$(comment-unresolved) ${data.waiting.length}` : '$(check) 0')
  if (show.includes('limits')) {
    for (const [name, ws] of rows(data, now)) {
      const w = fullest(ws)
      parts.push(`${name} ${w.label} ${w.pct}%`)
    }
  }
  if (show.includes('cost')) parts.push(`~${money(data.today_usd)}`)
  return parts.join('  ') || '$(pulse) Caprock'
}

function name(w) {
  return w.title ? `${w.project || 'session'}: ${w.title}` : w.project || 'session'
}

function reason(w) {
  return REASON[w.reason] || 'waiting for you'
}

/** Plain lines, never Markdown: a session's title is not ours to render. */
function tooltip(data, now) {
  const lines = [data.waiting.length ? `Waiting for you: ${data.waiting.length}` : 'No agent waits for you']
  for (const w of data.waiting.slice(0, 5)) lines.push(`  ${name(w)} (${reason(w)})`)
  if (data.waiting.length > 5) lines.push(`  and ${data.waiting.length - 5} more`)
  for (const [agent, ws] of rows(data, now)) {
    lines.push(`${agent} used: ${ws.map((w) => `${w.label} ${w.pct}%, resets in ${until(w.left)}`).join('; ')}`)
  }
  lines.push(`Today: about ${money(data.today_usd)}, an estimate at API list prices`)
  return lines.join('\n')
}

function sessionURL(base, id) {
  return `${base}/#/session/${encodeURIComponent(id)}`
}

module.exports = { name, reason, sessionURL, text, tooltip }
