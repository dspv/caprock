/**
 * Sessions from other apps (GET /v1/other-apps, .ai/28-other-apps.md).
 *
 * Someone who already works in Orca, Claude Code, Codex or another agent
 * tool opens Caprock and their sessions are already here: Caprock reads the
 * agents' own files. Nothing said so. This says it, and puts the recent ones
 * one click from carrying on.
 *
 * Two places, one list:
 *
 *  - **OtherAppsStrip**: the first open's card, in the bottom strips' place
 *    and look (Banner, edge form), above the first-run question, never
 *    blocking work. Shown until dismissed or a session is continued from it;
 *    only when a session or a detect-only tool was found (then it says only
 *    that its chats are not imported yet); never at phone width or on a paired
 *    device.
 *  - **OtherAppsSetting**: Settings → Sessions from other apps, the same
 *    list whenever wanted (#/settings/other-apps), with a switch per tool
 *    whose folder Caprock reads for it.
 *
 * Continue is the session page's own (ContinueSession): a session still
 * running in the other app is said to be so first, and continuing it opens
 * a copy beside it, never a second writer on the same conversation.
 */
import { useState } from 'react'
import { api, errText, isPairedDevice, type OtherAppsHistoryItem, type OtherAppsSession, type OtherAppsSource, type OtherAppsView, type Settings } from '@/lib/api'
import { navigate } from '@/lib/router'
import { useApi } from '@/lib/useApi'
import { fmtAgo } from '@/lib/format'
import { useNudgeSlot } from '@/lib/nudges'
import { markAnswered, usePromptDue, usePromptsHydrated } from '@/lib/prompts'
import { useNarrowScreen } from '@/lib/phone'
import { ContinueSession } from './ContinueSession'
import { Banner, BannerButton, BannerDismiss, Fig } from './Banner'
import { OTHER_APPS_SECTION, openSettingsSection } from './Pairing'
import { Section } from './SettingsParts'

const n = (v: number) => v.toLocaleString('en-US')

/**
 * The tools named in the headline: only those whose sessions are in the
 * count. A tool Caprock only detects (T3 Code, Conductor) is never named
 * there, so nobody reads "found" as "its chats are here".
 */
export function foundNames(v: OtherAppsView): string[] {
  return (v.sources ?? []).filter((s) => !s.off && s.imported && s.sessions > 0).map((s) => s.name)
}

/** Tools found here whose own chats Caprock does not import yet. */
export function detectOnlyNames(v: OtherAppsView): string[] {
  return (v.sources ?? []).filter((s) => s.installed && !s.off && !s.imported).map((s) => s.name)
}

/** The headline when only detect-only tools were found: it promises nothing. */
export function notImportedWords(v: OtherAppsView): string {
  const names = detectOnlyNames(v)
  return `Found ${listWords(names)}: ${names.length === 1 ? 'its' : 'their'} chats are not imported yet`
}

/** "Orca, Claude Code and Codex". */
export function listWords(names: string[]): string {
  if (names.length <= 1) return names[0] ?? ''
  return `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`
}

/** "Found Orca and Codex: " or nothing. */
function foundWords(v: OtherAppsView): string {
  const names = foundNames(v)
  return names.length ? `Found ${listWords(names)}: ` : ''
}

function areHere(count: number): string {
  return count === 1 ? ' session is already here' : ' sessions are already here'
}

/** The card's headline, in words and figures from the scan only. */
export function headline(v: OtherAppsView): string {
  if (v.sessions === 0 && detectOnlyNames(v).length > 0) return notImportedWords(v)
  return `${foundWords(v)}${n(v.sessions)}${areHere(v.sessions)}, ${n(v.recent_7d)} from the last 7 days`
}

/** One line per tool that has something to admit: not read, not imported, a file that would not open. */
export function caveats(v: OtherAppsView): string[] {
  const out: string[] = []
  for (const s of v.sources) {
    if (s.off || !s.installed) continue
    if (s.not_read) out.push(`${s.name}: ${n(s.not_read)} ${s.not_read === 1 ? 'session' : 'sessions'} not read (${s.not_read_why ?? 'not in the agents’ own files'}).`)
    if (!s.imported && s.note) out.push(s.note)
    for (const p of s.problems ?? []) out.push(`${s.name}: ${p}.`)
  }
  return out
}

function base(p?: string): string {
  if (!p) return ''
  const parts = p.split(/[\\/]/).filter(Boolean)
  return parts[parts.length - 1] ?? p
}

function Row({ s, onContinue, hideGroup = false }: { s: OtherAppsSession; onContinue?: () => void; hideGroup?: boolean }) {
  const title = s.name || s.title
  return (
    <li className="grid gap-1 border-t border-border py-2 first:border-t-0" data-other-session={s.session_id}>
      <div className="flex min-w-0 items-baseline gap-2">
        {s.pinned && <span className="shrink-0 text-[11px] text-accent" title={`Pinned in ${s.source_name}`} aria-label={`Pinned in ${s.source_name}`}>★</span>}
        <span className="min-w-0 flex-1 truncate text-[13px] text-fg" title={title}>{title || 'Untitled session'}</span>
        <span className="shrink-0 text-[11px] text-fg-faint">{fmtAgo(s.last_activity)}</span>
      </div>
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-[11px] text-fg-muted">
        <span>{s.source_name}</span>
        {s.group && !hideGroup && <span className="truncate" title="Orca workspace">{s.group}</span>}
        {s.repo && <span className="mono truncate" title={s.repo}>{base(s.repo)}</span>}
        {s.archived && <span className="text-fg-faint">archived in {s.source_name}</span>}
        {s.running && s.resume?.ok !== false && (
          <span role="note" className="text-warn">
            Still running in {s.running_in ?? s.source_name}: continuing opens a copy beside it, and the original keeps running there.
          </span>
        )}
        {/* A refusal always carries its reason in words, never a bare
            "can't continue" with the reason on hover. */}
        {s.resume && !s.resume.ok && (
          <span role="note" className={s.running ? 'text-warn' : 'text-fg-muted'} data-other-why>
            {s.resume.reason || `Caprock cannot continue it here; continue it in ${s.source_name.endsWith(' app') ? 'the ' : ''}${s.source_name}.`}
          </span>
        )}
        {s.resume?.ok && (
          <span onClickCapture={onContinue}>
            <ContinueSession compact sessionID={s.session_id} cwd={s.cwd ?? ''} live={s.running} resume={s.resume} />
          </span>
        )}
      </div>
    </li>
  )
}

/** The sessions Orca's tabs showed that Caprock can continue. */
export function openable(v: OtherAppsView): OtherAppsSession[] {
  return (v.open ?? []).filter((s) => s.resume?.ok)
}

/**
 * Brings back what was open in Orca: each session resumed the ordinary way,
 * one still running in Orca as a copy beside it. Nothing is typed into any
 * of them, so no turn runs and nothing is spent by opening. Lands on the
 * first one opened; returns how many opened.
 */
export async function openWhatWasOpen(v: OtherAppsView): Promise<{ opened: number; failed: number }> {
  let opened = 0
  let failed = 0
  let first = ''
  for (const s of openable(v)) {
    try {
      const res = await api.spawn({ cwd: s.cwd ?? '', resume: s.session_id, fork: s.running })
      opened++
      if (!first) first = res.session_id
    } catch {
      failed++
    }
  }
  if (first) navigate({ name: 'session', id: first, tab: 'terminal' })
  return { opened, failed }
}

function OpenInOrcaButton({ view, onDone }: { view: OtherAppsView; onDone?: () => void }) {
  const [busy, setBusy] = useState(false)
  const [note, setNote] = useState('')
  const can = openable(view)
  if (can.length === 0) return null
  const running = can.filter((s) => s.running).length
  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      <BannerButton
        kind="ghost"
        disabled={busy}
        title={running ? `${running} still running in Orca open as a copy beside it` : undefined}
        onClick={async () => {
          setBusy(true)
          const r = await openWhatWasOpen(view)
          setBusy(false)
          setNote(r.failed ? `${r.opened} opened, ${r.failed} could not be` : '')
          if (r.opened) onDone?.()
        }}
      >
        {busy ? 'Opening…' : `Open what was open in Orca (${can.length})`}
      </BannerButton>
      {note && <span role="status" className="text-[11px] text-warn">{note}</span>}
    </span>
  )
}

/** What was open in Orca, workspace by workspace. */
function OpenInOrca({ view }: { view: OtherAppsView }) {
  const open = view.open ?? []
  if (open.length === 0) return null
  const groups: { id: string; name: string; items: OtherAppsSession[] }[] = []
  for (const s of open) {
    const id = s.group_id ?? ''
    let g = groups.find((x) => x.id === id)
    if (!g) groups.push((g = { id, name: s.group || 'Orca', items: [] }))
    g.items.push(s)
  }
  return (
    <div className="grid gap-2" data-other-open>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h4 className="text-[12px] font-medium text-fg">Open in Orca</h4>
        <OpenInOrcaButton view={view} />
      </div>
      {groups.map((g) => (
        <div key={g.id} className="grid gap-0.5" data-other-group={g.id}>
          <div className="text-[11px] uppercase tracking-wide text-fg-faint">{g.name}</div>
          <ul className="grid">
            {g.items.map((s) => <Row key={s.session_id} s={s} hideGroup />)}
          </ul>
        </div>
      ))}
    </div>
  )
}

/** Codex threads whose transcripts are gone: read here, never continued. */
function CodexHistory({ view }: { view: OtherAppsView }) {
  const [openID, setOpenID] = useState('')
  const [items, setItems] = useState<OtherAppsHistoryItem[] | null>(null)
  const [error, setError] = useState('')
  const list = view.history ?? []
  if (list.length === 0) return null
  const read = async (id: string) => {
    if (openID === id) {
      setOpenID('')
      return
    }
    setOpenID(id)
    setItems(null)
    setError('')
    try {
      setItems((await api.codexHistory(id)).items)
    } catch (e) {
      setError(errText(e))
    }
  }
  return (
    <div className="grid gap-1" data-other-history>
      <h4 className="text-[12px] font-medium text-fg">Codex history, read only</h4>
      {/* data-keep: Settings hides muted paragraphs when explanations are
          off; that these threads cannot be continued, and their messages,
          are content, not explanation. */}
      <p className="text-[11px] leading-relaxed text-fg-faint" data-keep>
        Codex deleted these threads’ transcript files and keeps their messages only in its own database, so no agent can continue them. Caprock reads them there and changes nothing.
      </p>
      <ul className="grid">
        {list.map((h) => (
          <li key={h.id} className="grid gap-1 border-t border-border py-1.5 first:border-t-0" data-other-history-thread={h.id}>
            <div className="flex min-w-0 items-baseline gap-2 text-[12px]">
              <span className="min-w-0 flex-1 truncate text-fg" title={h.title}>{h.title || 'Untitled thread'}</span>
              <span className="shrink-0 text-[11px] text-fg-faint">{h.source_name} · {fmtAgo(h.updated_at)}</span>
              <button type="button" className="shrink-0 text-[11px] text-accent underline-offset-2 hover:underline" aria-expanded={openID === h.id} onClick={() => void read(h.id)}>
                {openID === h.id ? 'Hide' : 'Read'}
              </button>
            </div>
            {openID === h.id && (
              <div className="grid max-h-[40vh] gap-1.5 overflow-y-auto rounded border border-border p-2 text-[12px]" role="log" aria-label={`History of ${h.title || 'the thread'}`}>
                {error && <p role="alert" className="text-danger">{error}</p>}
                {!error && items === null && <p className="text-fg-faint" data-keep>Reading…</p>}
                {items?.length === 0 && <p className="text-fg-faint" data-keep>No messages kept.</p>}
                {items?.map((it, i) => (
                  <p key={i} data-keep className={`whitespace-pre-wrap ${it.role === 'user' ? 'text-fg' : 'text-fg-muted'}`}>
                    <span className="mr-1 text-[10px] uppercase tracking-wide text-fg-faint">{it.role === 'user' ? 'You' : 'Codex'}</span>
                    {it.text}
                  </p>
                ))}
              </div>
            )}
          </li>
        ))}
      </ul>
    </div>
  )
}

/** The recent sessions and what could not be brought over. */
export function OtherAppsList({ view, onContinue, heading }: { view: OtherAppsView; onContinue?: () => void; heading?: string }) {
  const notes = caveats(view)
  return (
    <div className="grid gap-2">
      {heading && view.recent.length > 0 && <h4 className="text-[12px] font-medium text-fg">{heading}</h4>}
      {view.recent.length > 0 && (
        <ul aria-label="Recent sessions from other apps" className="grid">
          {view.recent.map((s) => <Row key={s.session_id} s={s} onContinue={onContinue} />)}
        </ul>
      )}
      {notes.length > 0 && (
        <ul aria-label="Not brought over" className="grid gap-0.5 text-[11px] leading-relaxed text-fg-faint">
          {notes.map((t) => <li key={t}>{t}</li>)}
        </ul>
      )}
    </div>
  )
}

/** The first open's card. */
export function OtherAppsStrip({ busy = false }: { busy?: boolean }) {
  const hydrated = usePromptsHydrated()
  const narrow = useNarrowScreen()
  const due = usePromptDue('other-apps-done', Date.now())
  const ask = hydrated && due && !narrow && !busy && !isPairedDevice()
  const v = useApi(() => (ask ? api.otherApps() : Promise.resolve(null)), [ask], { live: false })
  const found = !!v.data && (v.data.sessions > 0 || detectOnlyNames(v.data).length > 0)
  const mine = useNudgeSlot('other-apps', ask && found)
  if (!mine || !v.data) return null
  const view = v.data
  const done = () => markAnswered('other-apps-done', Date.now())
  if (view.sessions === 0) {
    // Only tools whose chats are not imported: say so, promise nothing.
    return (
      <Banner
        id="other-apps"
        edge
        art="window"
        role="region"
        label="Sessions from other apps"
        title={notImportedWords(view)}
        line="Caprock does not read their own chat lists. Nothing was copied or moved."
        actions={<>
          <BannerButton kind="ghost" onClick={() => { done(); openSettingsSection('other-apps') }}>Details</BannerButton>
          <BannerDismiss onClick={done}>Got it</BannerDismiss>
          <BannerDismiss icon onClick={done} aria-label="Close, got it" title="Got it" />
        </>}
      />
    )
  }
  return (
    <Banner
      id="other-apps"
      edge
      art="window"
      role="region"
      label="Sessions from other apps"
      title={<>{foundWords(view)}<Fig>{n(view.sessions)}</Fig>{areHere(view.sessions)}</>}
      line="Caprock reads your agents’ own files, so nothing was copied or moved. Pick one up where you left it:"
      foot={<span>{n(view.recent_7d)} from the last 7 days. Read only: Caprock writes nothing into another app’s folder.</span>}
      actions={<>
        <OpenInOrcaButton view={view} onDone={done} />
        <BannerButton kind="ghost" onClick={() => { done(); openSettingsSection('other-apps') }}>All of it</BannerButton>
        <BannerDismiss onClick={done}>Got it</BannerDismiss>
        <BannerDismiss icon onClick={done} aria-label="Close, got it" title="Got it" />
      </>}
    >
      <div className="max-h-[40vh] overflow-y-auto px-4 pb-3">
        <OtherAppsList view={view} onContinue={done} />
      </div>
    </Banner>
  )
}

/** Settings → Sessions from other apps. */
export function OtherAppsSetting() {
  const v = useApi(() => api.otherApps(), [], { live: false })
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const view = v.data
  const shown = view?.sources.filter((s) => s.installed || s.sessions > 0 || s.off) ?? []
  const save = async (s: OtherAppsSource, read: boolean) => {
    if (!view) return
    const off = view.sources.filter((x) => x.switchable && (x.id === s.id ? !read : x.off)).map((x) => x.id)
    setSaving(true)
    setError('')
    try {
      await api.saveSettings({ other_apps_off: off } as Settings)
      v.refresh?.()
    } catch (e) {
      setError(errText(e))
    } finally {
      setSaving(false)
    }
  }
  return (
    <Section id={OTHER_APPS_SECTION} title="Sessions from other apps">
      <p className="text-[12px] leading-relaxed text-fg-muted">
        Sessions you ran in other agent tools — Orca, the Claude and Codex apps, T3 Code, Claude Code, Codex, OpenCode, Cursor — are in Caprock already, because it reads the agents’ own files. The names those apps gave them become their names here while they have none of their own; their pins, archive and Orca’s workspaces show below. Caprock only reads: it writes nothing into another app’s folder, and never reads a token or setting there. Turn a tool off to stop reading its folder.
      </p>
      {v.error && !view && <p role="alert" className="text-[12px] text-danger">{v.error.message}</p>}
      {view && (
        <>
          <p className="text-[13px] text-fg">{headline(view)}.</p>
          {shown.length > 0 && (
            <ul aria-label="Agent tools" className="grid gap-1">
              {shown.map((s) => (
                <li key={s.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[12px]" data-other-source={s.id}>
                  <span className="min-w-[8rem] text-fg">{s.name}</span>
                  <span className="text-fg-muted">
                    {s.off ? 'not read' : !s.imported ? 'chats not imported yet' : `${n(s.sessions)} ${s.sessions === 1 ? 'session' : 'sessions'}, ${n(s.recent_7d)} this week`}
                    {!s.off && s.counted_since ? ' (last 30 days checked)' : ''}
                  </span>
                  {s.switchable && (
                    <label className="ml-auto flex cursor-pointer items-center gap-1.5 text-fg-muted">
                      <input type="checkbox" disabled={saving} checked={!s.off} onChange={(e) => void save(s, e.target.checked)} className="accent-[var(--color-accent)]" />
                      Read {s.name}’s folder
                    </label>
                  )}
                </li>
              ))}
            </ul>
          )}
          <OpenInOrca view={view} />
          <OtherAppsList view={view} heading="Recent sessions" />
          <CodexHistory view={view} />
        </>
      )}
      {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}
    </Section>
  )
}
