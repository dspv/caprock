// Hash router — zero dependencies, good enough for five screens.
// Routes: #/ (Home; #/home and the older #/now are the same screen) · #/session/:id · #/cost · #/history · #/closed · #/week · #/tasks · #/queue · #/start · #/settings[/<card>|/all|/phone|/telegram|/computers|/servers|/voice|/brain|/other-apps] · #/settings/brain/subscribe-year|subscribe-month · #/mail · #/brain[?node=] · #/pipeline[?repo=&of=&pr=] · #/work · #/jarvis · #/chats[?archived=1] · #/chats/new · #/chats/:id · #/talks[?with=] · #/talks/:id · #/x/:id[?to=] · #/m · #/m/:machine[/session/:id]
import { useEffect, useState } from 'react'

export type Route =
  // Home: the dashboard's main screen, named 'now' in code (it was "Now" on
  // screen until 2026-10-14). `full` is #/home (or the older #/now): the whole
  // screen. #/ is the same screen on a desktop and the phone home at phone
  // width (components/PhoneHome).
  | { name: 'now'; full?: boolean }
  // `at` is a unix-ms instant to reveal in the timeline: clicking a minute in
  // the pulse should land on those events, not at the top of a long session.
  | { name: 'session'; id: string; tab?: string; at?: number }
  | { name: 'cost'; section?: string }
  | { name: 'history' }
  // Every tab closed in the app, newest first, each reopened by a click (screens/Closed.tsx).
  | { name: 'closed' }
  | { name: 'week'; start?: string }
  // view 'queue' is the Queue tab of Tasks, at #/queue.
  | { name: 'tasks'; view?: 'queue' }
  | { name: 'graph' }
  | { name: 'notes' }
  // Settings (screens/Status.tsx): the home of six cards (#/settings), one
  // card's page (#/settings/agents), or every section A–Z (#/settings/all).
  // `section` is an older deep link to one part (#/settings/phone,
  // #/settings/brain): it draws that part's card and lands on it.
  // `subscribe` (#/settings/brain/subscribe-year, -month) is caprock.dev's
  // Subscribe buttons: the 2nd Brain Cloud dialog opens on that period, and
  // nothing is sent until its own button is pressed. A version without it
  // reads only the section, so it lands on 2nd Brain.
  | { name: 'settings'; section?: SettingsSection; card?: SettingsPage; subscribe?: SubscribePeriod }
  // Caprock Mail (internal/mail), an app of its own (ADR-057): Mail alone in
  // the plain dashboard and the phone's page (App), opened outside in the app.
  | { name: 'mail' }
  // Second Brain (ADR-063); `node` opens one memory's detail.
  | { name: 'brain'; node?: number }
  // Start work from the phone (WP-15): clone, a new project, a worktree.
  | { name: 'start'; mode?: StartMode }
  // The Pipeline (.ai/04-ui.md § Pipeline): one repository's pull requests
  // on their way to a release. `repo` is the repository's folder on this
  // machine; `of` the agent session it was opened from (its This session
  // view, and its repository when `repo` is absent); `pr` a pull request
  // whose detail opens beside the list (a Work row's title links there).
  | { name: 'pipeline'; repo?: string; of?: string; pr?: number }
  // Work (.ai/04-ui.md § Work): every piece of work on the machine on its
  // way to a release.
  | { name: 'work' }
  // Jarvis (.ai/04-ui.md § Jarvis): every agent, what needs you, one command line.
  | { name: 'jarvis' }
  // Chats (ADR-071, .ai/04-ui.md § Chats): the list, its archived half, and
  // one chat — a conversation, never a terminal.
  | { name: 'chats'; archived?: boolean }
  | { name: 'chat'; id: string }
  // A new chat before it starts (#/chats/new): the model chip, an empty
  // conversation and the chat's composer; the first message starts it.
  | { name: 'newChat' }
  // Talks (ADR-110, .ai/27-talks.md): the people linked for them and every
  // Talk; `with` opens a new Talk with one person, its goal field focused.
  // One Talk is a conversation in the chat's frame (screens/Talks).
  | { name: 'talks'; with?: string }
  | { name: 'talk'; id: string }
  // A private module the admin key opens (ADR-076): its page at /x/<id>/.
  // `to` is a route inside the module's own page ("#review/42"), from an
  // item its sidebar button lists (ModuleButtons): #/x/<id>?to=%23review%2F42.
  | { name: 'module'; id: string; to?: string }
  // Another computer this one reaches (ADR-067): its sessions, or one of
  // them — the Session view and terminal through /v1/m/{id}/… (screens/Machine).
  | { name: 'machine'; id: string; session?: string; tab?: string; joined?: boolean }
  // All computers (#/m): one card per linked computer, opened from the
  // sidebar's Computers heading (screens/Machine).
  | { name: 'machines' }
  // The Files tab on the dashboard (ADR-089): a project's two panels, read-only on a device.
  | { name: 'files'; project?: string; wt?: string }

export type StartMode = 'clone' | 'new' | 'worktree'

/** The parts of Settings a link can open on: the phone, Telegram beside it, the other computers, and Voice input (the voice model, Windows and Linux). */
export type SettingsSection = 'phone' | 'telegram' | 'computers' | 'servers' | 'voice' | 'brain' | 'other-apps'

const SETTINGS_SECTIONS: readonly SettingsSection[] = ['phone', 'telegram', 'computers', 'servers', 'voice', 'brain', 'other-apps']

/** How 2nd Brain Cloud is paid for, as a link to its dialog names it. */
export type SubscribePeriod = 'year' | 'month'

/** Settings' six cards (lib/settingsRegistry.ts), each a page at #/settings/<card>. */
export type SettingsCard = 'agents' | 'devices' | 'apps' | 'second-brain' | 'look' | 'updates'

export const SETTINGS_CARDS: readonly SettingsCard[] = ['agents', 'devices', 'apps', 'second-brain', 'look', 'updates']

/** A Settings page below the home: a card, or every section A–Z. */
export type SettingsPage = SettingsCard | 'all'

/** A route inside a module's own page: '#' and then up to 511 characters, no spaces (as PUT /v1/x/<id>/attention takes it). */
export function isModuleHref(h: string): boolean {
  return h.length >= 2 && h.length <= 512 && h.startsWith('#') && !/[\s\u0000-\u001f\u007f]/.test(h)
}

export function parseHash(hash: string): Route {
  const h = hash.replace(/^#\/?/, '')
  const [path, query] = h.split('?')
  const parts = (path ?? '').split('/').filter(Boolean)
  const params = new URLSearchParams(query ?? '')
  const tab = params.get('tab') ?? undefined
  const atRaw = Number(params.get('at'))
  const at = Number.isFinite(atRaw) && atRaw > 0 ? atRaw : undefined
  switch (parts[0]) {
    case undefined:
    case '':
      return { name: 'now' }
    case 'home':
    case 'now':
      return { name: 'now', full: true }
    case 'session':
      return parts[1] ? { name: 'session', id: decodeURIComponent(parts[1]), tab, at } : { name: 'now' }
    case 'cost': {
      const section = params.get('section') ?? ''
      return /^[a-z-]+$/.test(section) ? { name: 'cost', section } : { name: 'cost' }
    }
    case 'history':
      return { name: 'history' }
    case 'closed':
      return { name: 'closed' }
    case 'week': {
      const start = params.get('start') ?? ''
      return /^\d{4}-\d{2}-\d{2}$/.test(start) ? { name: 'week', start } : { name: 'week' }
    }
    case 'tasks':
      return { name: 'tasks' }
    case 'queue':
      return { name: 'tasks', view: 'queue' }
    case 'graph':
      return { name: 'graph' }
    case 'notes':
      return { name: 'notes' }
    case 'settings':
      if (parts[1] === 'brain' && (parts[2] === 'subscribe-year' || parts[2] === 'subscribe-month')) {
        return { name: 'settings', section: 'brain', subscribe: parts[2] === 'subscribe-year' ? 'year' : 'month' }
      }
      if ((SETTINGS_SECTIONS as readonly string[]).includes(parts[1] ?? '')) return { name: 'settings', section: parts[1] as SettingsSection }
      if (parts[1] === 'all' || (SETTINGS_CARDS as readonly string[]).includes(parts[1] ?? '')) return { name: 'settings', card: parts[1] as SettingsPage }
      return { name: 'settings' }
    case 'mail':
      return { name: 'mail' }
    case 'brain': {
      const node = Number(params.get('node'))
      return Number.isInteger(node) && node > 0 ? { name: 'brain', node } : { name: 'brain' }
    }
    case 'pipeline': {
      const repo = params.get('repo') || undefined
      const of = params.get('of') || undefined
      const pr = Number(params.get('pr'))
      return { name: 'pipeline', ...(repo ? { repo } : {}), ...(of ? { of } : {}), ...(Number.isInteger(pr) && pr > 0 ? { pr } : {}) }
    }
    case 'work':
      return { name: 'work' }
    case 'jarvis':
      return { name: 'jarvis' }
    case 'chats':
      if (parts[1] === 'new') return { name: 'newChat' }
      if (parts[1]) return { name: 'chat', id: decodeURIComponent(parts[1]) }
      return params.get('archived') === '1' ? { name: 'chats', archived: true } : { name: 'chats' }
    case 'talks':
      if (parts[1]) return { name: 'talk', id: decodeURIComponent(parts[1]) }
      return params.get('with') ? { name: 'talks', with: params.get('with')! } : { name: 'talks' }
    case 'x': {
      if (!parts[1] || !/^[a-z][a-z0-9-]{0,31}$/.test(parts[1])) return { name: 'now' }
      const to = params.get('to') ?? ''
      return isModuleHref(to) ? { name: 'module', id: parts[1], to } : { name: 'module', id: parts[1] }
    }
    case 'm': {
      const id = parts[1] ?? ''
      if (!id) return { name: 'machines' }
      if (!/^[A-Za-z0-9_-]{16,128}$/.test(id)) return { name: 'now' }
      if (parts[2] === 'session' && parts[3]) return { name: 'machine', id, session: decodeURIComponent(parts[3]), ...(tab ? { tab } : {}) }
      // ?joined=1: it has just joined with a key made here (ADR-108).
      return params.get('joined') === '1' ? { name: 'machine', id, joined: true } : { name: 'machine', id }
    }
    case 'files': {
      const project = params.get('project') || undefined
      const wt = params.get('wt') || undefined
      return { name: 'files', ...(project ? { project } : {}), ...(wt ? { wt } : {}) }
    }
    case 'start': {
      const mode = params.get('mode')
      return mode === 'clone' || mode === 'new' || mode === 'worktree' ? { name: 'start', mode } : { name: 'start' }
    }
    default:
      return { name: 'now' }
  }
}

export function href(r: Route): string {
  switch (r.name) {
    case 'now': return r.full ? '#/home' : '#/'
    case 'session': {
      const q = new URLSearchParams()
      if (r.tab) q.set('tab', r.tab)
      if (r.at) q.set('at', String(r.at))
      const s = q.toString()
      return `#/session/${encodeURIComponent(r.id)}${s ? `?${s}` : ''}`
    }
    case 'cost': return r.section ? `#/cost?section=${r.section}` : '#/cost'
    case 'history': return '#/history'
    case 'closed': return '#/closed'
    case 'week': return r.start ? `#/week?start=${r.start}` : '#/week'
    case 'tasks': return r.view === 'queue' ? '#/queue' : '#/tasks'
    case 'graph': return '#/graph'
    case 'notes': return '#/notes'
    case 'settings': return r.section ? `#/settings/${r.section}${r.section === 'brain' && r.subscribe ? `/subscribe-${r.subscribe}` : ''}` : r.card ? `#/settings/${r.card}` : '#/settings'
    case 'mail': return '#/mail'
    case 'brain': return r.node ? `#/brain?node=${r.node}` : '#/brain'
    case 'start': return r.mode ? `#/start?mode=${r.mode}` : '#/start'
    case 'work': return '#/work'
    case 'jarvis': return '#/jarvis'
    case 'chats': return r.archived ? '#/chats?archived=1' : '#/chats'
    case 'chat': return `#/chats/${encodeURIComponent(r.id)}`
    case 'newChat': return '#/chats/new'
    case 'talks': return r.with ? `#/talks?with=${encodeURIComponent(r.with)}` : '#/talks'
    case 'talk': return `#/talks/${encodeURIComponent(r.id)}`
    case 'module': return r.to && isModuleHref(r.to) ? `#/x/${r.id}?to=${encodeURIComponent(r.to)}` : `#/x/${r.id}`
    case 'machine': return r.session ? `#/m/${r.id}/session/${encodeURIComponent(r.session)}${r.tab ? `?tab=${encodeURIComponent(r.tab)}` : ''}` : `#/m/${r.id}${r.joined ? '?joined=1' : ''}`
    case 'machines': return '#/m'
    case 'files': {
      const q = new URLSearchParams()
      if (r.project) q.set('project', r.project)
      if (r.wt) q.set('wt', r.wt)
      const s = q.toString()
      return `#/files${s ? `?${s}` : ''}`
    }
    case 'pipeline': {
      const q = new URLSearchParams()
      if (r.repo) q.set('repo', r.repo)
      if (r.of) q.set('of', r.of)
      if (r.pr) q.set('pr', String(r.pr))
      const s = q.toString()
      return `#/pipeline${s ? `?${s}` : ''}`
    }
  }
}

export function useRoute(): Route {
  const [route, setRoute] = useState<Route>(() => parseHash(location.hash))
  useEffect(() => {
    const on = () => setRoute(parseHash(location.hash))
    window.addEventListener('hashchange', on)
    return () => window.removeEventListener('hashchange', on)
  }, [])
  return route
}

export function navigate(r: Route) {
  location.hash = href(r)
}
