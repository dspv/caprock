/**
 * The sidebar's other computers (ADR-067), under the projects.
 *
 * - **None linked:** one quiet row, **+ Connect a computer**, opening Settings →
 *   Computers with its Connect screen open (the owner's install hook,
 *   2026-10-15; the Connect screen since 2026-12-16, ADR-108 amended). No badge, no
 *   count, no modal.
 * - **Linked:** a Computers heading with **+** (the same Connect a computer) and
 *   **All N**, opening All computers
 *   (`#/m`); each computer on two lines — a status dot, its name and how many
 *   run there in an accent badge, then *macOS · 36 GB · 2 running* (its setup
 *   check and resource report, lib/machinespec.ts) or *offline · seen 3d
 *   ago*, greyed — and under it the sessions running there: a row opens the
 *   session through `/v1/m/{id}/…` (#/m/<id>/session/<sid>, screens/Machine).
 *   Under their own computer they carry no computer chip — the group says
 *   where they run (owner, 2026-11-29); the chip stays where a remote
 *   session sits outside it (tabs, Recently closed, MachineTag).
 *
 * A computer with sessions folds them under its row with the chevron at its
 * left, as a project does (owner, 2026-11-29, translated: "I want convenient
 * folding in Computers"); folded, the row keeps its count or *N needs you*.
 * Unfolded by default; the folded ids are kept in this browser
 * (`MACHINE_FOLDS_KEY`). The row itself still opens the computer's page.
 *
 * A computer's row has the sidebar's row menu (right-click, Shift+F10 or the
 * context-menu key): **Open** and **Rename**, renamed in place with `PATCH
 * /v1/machines/{id}` — the owner could not rename one from here in his first
 * two-computer test (2026-11-20).
 *
 * A session row has the same menu — **Open** and **Rename…** — and renames on
 * a double-click, as one of this machine's does; the name is set on that
 * computer itself, through the link (owner, 2026-12-21, translated: "can't I
 * rename from M1 a session I opened on M5?").
 *
 * Their sessions are the one list (lib/machines.ts useMachineSessions, GET
 * /v1/machines/sessions), read while the window is in view and again when
 * the daemon says one of them changed; a session there that needs its owner
 * sorts first with the warn dot and the reason, as one here does.
 */
import { useState, useSyncExternalStore } from 'react'
import { errText } from '@/lib/api'
import { requestAddComputer } from '@/lib/addcomputer'
import { joinApi, machineLook, machinesApi, useMachineSessions, useMachines, type Machine, type MachineSessions } from '@/lib/machines'
import { machineLine, machineState, stateStatus, useMachineSpec } from '@/lib/machinespec'
import { byHand, mergePlan, remoteSteps, saidSetupWord, setupWord, subscribeSetupWord, type RemoteStep } from '@/lib/remotesetup'
import { useApi } from '@/lib/useApi'
import { useNow } from '@/lib/useNow'
import { useRoute, type SettingsSection } from '@/lib/router'
import { needLabel, needsYou, oldestFirst } from '@/lib/needs'
import { ExternalIcon, PencilIcon, PlusIcon } from './AppIcons'
import { MenuBox, MenuItem, type MenuAt } from './RowMenu'
import { InlineRename } from './InlineRename'
import { MoveMenuItem } from './MoveSheet'
import { renamable } from '@/lib/sessionNames'
import { sessionAbout } from '@/lib/sidebar'

/** How many of a computer's running sessions the sidebar lists; the rest are a click away. */
export const MACHINE_ROWS_MAX = 6

/** The ids of the computers whose sessions are folded under their row; absent, all unfolded. */
export const MACHINE_FOLDS_KEY = 'caprock.app.machine-folds'

function loadFolds(): Set<string> {
  try {
    const v = JSON.parse(localStorage.getItem(MACHINE_FOLDS_KEY) ?? 'null') as unknown
    return new Set(Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [])
  } catch {
    return new Set()
  }
}

function saveFolds(ids: ReadonlySet<string>) {
  try { localStorage.setItem(MACHINE_FOLDS_KEY, JSON.stringify([...ids])) } catch { /* a private window: for this page only */ }
}

export function MachineRows({ onOpen, onSettingsSection, dashboardActive }: {
  onOpen: (hash: string) => void
  onSettingsSection?: (section: SettingsSection) => void
  dashboardActive: boolean
}) {
  const list = useMachines()
  const machines = list.data
  const sessions = useMachineSessions(machines)
  const route = useRoute()
  const [folds, setFolds] = useState(loadFolds)
  const toggleFold = (id: string) => {
    const next = new Set(folds)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    setFolds(next)
    saveFolds(next)
  }
  // Settings → Devices → Computers, its Connect screen open (lib/addcomputer.ts).
  const addComputer = () => {
    requestAddComputer()
    if (onSettingsSection) onSettingsSection('computers')
    else onOpen('#/settings/computers')
  }
  if (!machines) return null
  if (machines.length === 0) {
    return (
      <button
        type="button"
        data-nav-row
        data-add-machine
        onClick={addComputer}
        title="Connect a computer with a short code. Settings → Devices → Computers"
        className="mt-2 flex h-[26px] w-full items-center gap-2 rounded-[6px] pl-2.5 pr-2 text-left text-[12px] text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-fg-muted"
      >
        <PlusIcon size={13} />
        <span className="flex-1">Connect a computer</span>
      </button>
    )
  }
  const at = dashboardActive && route.name === 'machine' ? route : undefined
  const allOn = dashboardActive && route.name === 'machines'
  return (
    <div data-machine-rows className="mt-2">
      <div className="flex h-[28px] items-center gap-1.5 px-2 pt-1.5">
        <h2 className="flex-1 text-[11px] font-semibold uppercase tracking-[0.07em] text-fg-faint">Computers</h2>
        <button
          type="button"
          data-machines-add
          onClick={addComputer}
          aria-label="Connect a computer"
          title="Connect a computer with a short code"
          className="flex h-[20px] w-[20px] items-center justify-center rounded-[4px] text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-fg"
        >
          <PlusIcon size={13} />
        </button>
        <button
          type="button"
          data-machines-all
          aria-current={allOn ? 'true' : undefined}
          onClick={() => onOpen('#/m')}
          title="All computers: one card each"
          className={`rounded-[4px] px-1 text-[12px] tabular-nums hover:underline ${allOn ? 'text-accent-strong' : 'text-accent'}`}
        >
          All {machines.length}
        </button>
      </div>
      <ul className="grid grid-cols-1 gap-px">
        {machines.map((m) => (
          <MachineRow key={m.id} m={m} read={sessions.get(m.id)} onOpen={onOpen} folded={folds.has(m.id)} onFold={() => toggleFold(m.id)} activeMachine={at?.id === m.id && !at.session} activeSession={at?.id === m.id ? at.session : undefined} />
        ))}
      </ul>
    </div>
  )
}

function MachineRow({ m, read, onOpen, folded, onFold, activeMachine, activeSession }: { m: Machine; read?: MachineSessions; onOpen: (hash: string) => void; folded: boolean; onFold: () => void; activeMachine: boolean; activeSession?: string }) {
  const now = useNow(60_000)
  // One word for how it stands, the same as its page and its card say
  // (machineState): online or offline is the channel's, never a failed read's.
  const st = machineState(m, read)
  const look = machineLook({ ...m, status: stateStatus(m, read, st) })
  const state = st.offline || look.tone === 'ok' || look.tone === 'muted' ? '' : look.label
  // Online green, offline greyed, a state that needs something in its tone.
  const dot = st.offline ? 'bg-fg-faint opacity-60' : look.tone === 'bad' ? 'bg-danger' : look.tone === 'warn' ? 'bg-warn' : st.online ? 'bg-ok' : 'bg-fg-faint'
  const spec = useMachineSpec(m.id, !st.down, 120_000)
  const live = (read?.sessions ?? []).filter((s) => s.status !== 'ended')
  // Needing you first, oldest first, as this machine's own rows (lib/needs).
  const waiting = oldestFirst(live.filter((s) => needsYou(s)))
  const running = [...waiting, ...live.filter((s) => !needsYou(s))]
  const line = machineLine({ offline: st.offline, state, lastSeen: m.last_seen, spec: spec.data, running: running.length, now })
  // Its setup in one word from the same rows as its page's card (#1088;
  // owner, 2026-12-17): the word the open card says, else the same rows
  // built here — that computer's read and its key's setup, merged.
  const plan = useApi(() => joinApi.setup(m.id), [m.id], { live: false, intervalMs: 30_000, active: st.online })
  const cardWord = useSyncExternalStore(subscribeSetupWord, () => saidSetupWord(m.id))
  const setupSays = !st.online ? '' : cardWord ?? (spec.data?.setup ? setupWord((m.by_hand ? byHand : (x: RemoteStep[]) => x)(mergePlan(remoteSteps(spec.data.setup, m.setup_done), plan.data?.steps))) : '')
  const [menu, setMenu] = useState<MenuAt | null>(null)
  const [renaming, setRenaming] = useState(false)
  // A session row's menu and the one renamed in place: renamed on that
  // computer itself (lib/sessionNames.ts renameSession).
  const [rowMenu, setRowMenu] = useState<{ id: string; at: MenuAt } | null>(null)
  const menuSession = rowMenu ? running.find((s) => s.session_id === rowMenu.id) : undefined
  const [renamingSession, setRenamingSession] = useState<string | null>(null)
  const [name, setName] = useState(m.name)
  const [err, setErr] = useState('')
  const rename = async () => {
    const n = name.trim()
    setRenaming(false)
    if (!n || n === m.name) { setName(m.name); return }
    try { await machinesApi.rename(m.id, n); setErr('') } catch (e) { setErr(errText(e)); setName(m.name) }
  }
  const foldable = running.length > 0
  const open = foldable && !folded
  return (
    <li data-machine-row={m.id} className="relative">
      {/* The chevron folds its sessions under the row, as a project's does; the row still opens its page. */}
      {foldable && !renaming && (
        <button
          type="button"
          data-machine-fold
          aria-label={`${folded ? 'Unfold' : 'Fold'} ${m.name}`}
          title={folded ? `Unfold: list the sessions on ${m.name}` : `Fold: one line, what runs on ${m.name} keeps running`}
          aria-expanded={open}
          aria-controls={open ? `machine-sessions-${m.id}` : undefined}
          onClick={onFold}
          className="absolute left-0 top-[2px] z-[1] flex h-[24px] w-[20px] items-center justify-center rounded-[5px] text-fg-muted hover:bg-[var(--app-row-hover)] hover:text-fg"
        >
          <svg width="11" height="11" viewBox="0 0 10 10" aria-hidden className={`transition-transform duration-100 motion-reduce:transition-none ${open ? 'rotate-90' : ''}`}>
            <path d="M3.5 2 7 5 3.5 8" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
        </button>
      )}
      {renaming ? (
        <div className="flex h-[32px] items-center gap-2 pl-[22px] pr-2">
          <span aria-hidden className={`inline-block h-[7px] w-[7px] shrink-0 rounded-full ${dot}`} />
          <input
            autoFocus
            aria-label="Computer name"
            data-machine-rename
            value={name}
            maxLength={40}
            onChange={(e) => setName(e.target.value)}
            onBlur={() => void rename()}
            onKeyDown={(e) => {
              if (e.key === 'Enter') { e.preventDefault(); void rename() }
              if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); setName(m.name); setRenaming(false) }
            }}
            className="min-w-0 flex-1 rounded-sm border border-accent bg-bg px-1.5 py-0.5 text-[13px] text-fg focus:outline-none"
          />
        </div>
      ) : (
      <button
        type="button"
        data-nav-row
        data-machine-row-open
        aria-current={activeMachine ? 'true' : undefined}
        aria-haspopup="menu"
        onContextMenu={(e) => { e.preventDefault(); setMenu({ x: e.clientX, y: e.clientY }) }}
        onKeyDown={(e) => {
          if (e.key === 'ContextMenu' || (e.shiftKey && e.key === 'F10')) {
            e.preventDefault()
            const r = e.currentTarget.getBoundingClientRect()
            setMenu({ x: r.left + 12, y: r.bottom })
          }
        }}
        onClick={() => onOpen(`#/m/${m.id}`)}
        title={look.detail ? `${m.name}: ${look.label}. ${look.detail}` : `${m.name}: its sessions`}
        className={`app-row grid w-full min-w-0 grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-2 rounded-[7px] py-1 pl-[22px] pr-2 text-left ${activeMachine ? 'app-row-selected' : ''}`}
      >
        <span aria-hidden className={`inline-block h-[7px] w-[7px] shrink-0 rounded-full ${dot}`} />
        <span className={`min-w-0 truncate text-[13px] ${st.offline ? 'text-fg-faint' : 'text-fg'}`}>{m.name}</span>
        {waiting.length > 0 ? <span className="shrink-0 text-[11px] text-warn" data-machine-row-waiting>{waiting.length} need{waiting.length === 1 ? 's' : ''} you</span>
          : running.length > 0 && !st.down ? <span className="num shrink-0 rounded-[9px] bg-accent px-1.5 text-[11px] font-medium leading-[17px] text-panel" data-machine-row-count>{running.length}</span>
            : setupSays ? <span className={`shrink-0 text-[11px] ${setupSays === 'setting up' ? 'text-fg-muted' : 'text-warn'}`} data-machine-row-setup>{setupSays}</span>
              : <span />}
        <span className={`tabular-nums col-start-2 col-end-4 min-w-0 truncate text-[11.5px] ${state ? 'text-fg-muted' : 'text-fg-faint'}`} data-machine-row-line {...(state || st.offline ? { 'data-machine-row-state': '' } : {})}>{line}</span>
      </button>
      )}
      {err && <div role="alert" className="pl-[37px] pr-2 text-[11px] text-danger">{err}</div>}
      {menu && (
        <MenuBox at={menu} label={`${m.name} menu`} onClose={() => setMenu(null)}>
          <MenuItem icon={<ExternalIcon size={13} />} label="Open" onClick={() => { setMenu(null); onOpen(`#/m/${m.id}`) }} />
          <MenuItem icon={<PencilIcon size={13} />} label="Rename" onClick={() => { setMenu(null); setName(m.name); setRenaming(true) }} />
        </MenuBox>
      )}
      {open && (
        <ul id={`machine-sessions-${m.id}`} className="grid grid-cols-1 gap-px" aria-label={`Sessions on ${m.name}`}>
          {running.slice(0, MACHINE_ROWS_MAX).map((s) => {
            const title = s.name || s.title || s.project || 'session'
            const active = activeSession === s.session_id
            const waits = needsYou(s)
            const why = waits ? needLabel(s.activity?.need) || 'needs you' : ''
            if (renamingSession === s.session_id) {
              return (
                <li key={s.session_id} className="flex h-[30px] items-center pl-[37px] pr-2">
                  <InlineRename sessionId={s.session_id} machine={m.id} initial={s.name?.trim() || sessionAbout(s)} current={s.name ?? ''} onDone={() => setRenamingSession(null)} className=" w-full" />
                </li>
              )
            }
            const menuAt = (at: MenuAt) => { if (renamable(s)) setRowMenu({ id: s.session_id, at }) }
            return (
              <li key={s.session_id}>
                <button
                  type="button"
                  data-nav-row
                  data-machine-session-row={s.session_id}
                  data-needs-you={waits ? '' : undefined}
                  aria-current={active ? 'true' : undefined}
                  onClick={() => onOpen(`#/m/${m.id}/session/${encodeURIComponent(s.session_id)}`)}
                  onDoubleClick={() => { if (renamable(s)) setRenamingSession(s.session_id) }}
                  onContextMenu={(e) => { e.preventDefault(); menuAt({ x: e.clientX, y: e.clientY }) }}
                  onKeyDown={(e) => {
                    if (e.key === 'ContextMenu' || (e.shiftKey && e.key === 'F10')) {
                      e.preventDefault()
                      const r = e.currentTarget.getBoundingClientRect()
                      menuAt({ x: r.left + 12, y: r.bottom })
                    }
                  }}
                  title={`${title} — on ${m.name}, in ${s.cwd}${why ? ` · needs you: ${why}` : ''}`}
                  className={`app-row flex h-[30px] w-full min-w-0 items-center gap-2 rounded-[7px] pl-[37px] pr-2 text-left text-[12.5px] ${active ? 'app-row-selected' : ''}`}
                >
                  <span aria-hidden className={`inline-block h-[6px] w-[6px] shrink-0 rounded-full ${waits ? 'bg-warn app-ring' : s.status === 'active' ? 'bg-ok' : 'bg-fg-faint'}`} />
                  {/* No computer chip: the group above says where it runs. */}
                  <span className="min-w-0 flex-1 truncate text-fg">{title}</span>
                </button>
              </li>
            )
          })}
          {rowMenu && (
            <MenuBox at={rowMenu.at} label="Session menu" onClose={() => setRowMenu(null)}>
              <MenuItem icon={<ExternalIcon size={13} />} label="Open" onClick={() => { const id = rowMenu.id; setRowMenu(null); onOpen(`#/m/${m.id}/session/${encodeURIComponent(id)}`) }} />
              <MenuItem icon={<PencilIcon size={13} />} label="Rename…" onClick={() => { const id = rowMenu.id; setRowMenu(null); setRenamingSession(id) }} />
              {menuSession && <MoveMenuItem session={menuSession} from={m.id} title={menuSession.name?.trim() || sessionAbout(menuSession)} onPick={() => setRowMenu(null)} />}
            </MenuBox>
          )}
          {running.length > MACHINE_ROWS_MAX && (
            <li>
              <button type="button" data-nav-row onClick={() => onOpen(`#/m/${m.id}`)} className="flex h-[24px] w-full items-center rounded-[6px] pl-[37px] pr-2 text-left text-[11.5px] text-fg-faint hover:bg-[var(--app-row-hover)] hover:text-fg-muted">
                {running.length - MACHINE_ROWS_MAX} more on {m.name}
              </button>
            </li>
          )}
        </ul>
      )}
    </li>
  )
}
