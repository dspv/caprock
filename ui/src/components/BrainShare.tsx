/**
 * One 2nd Brain across the user's computers (ADR-118). The computer that
 * linked the others is the brain's home; the others are readers that keep a
 * copy and send back what their sessions learned, through the link.
 *
 * - `BrainShareLine`: one line under 2nd Brain's tagline — *Home: MacBook*
 *   on a reader, *Also learning from: PC1, server* on the home.
 * - `BrainShareToggle`: Settings → Devices → Computers, the switch that names what
 *   moves (rule 4), a line for each linked computer nothing moves with and
 *   why, and the home's pick when more than one computer reaches this one.
 */
import { useState } from 'react'
import { settingsLink } from '@/lib/settingsOpen'
import { machinesApi } from '@/lib/machines'
import { api, errText, isPairedDevice, type BrainSyncStatus } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { useNow } from '@/lib/useNow'
import { fmtAgo } from '@/lib/format'
import { Toggle } from './SettingsParts'

/** The line's words, or '' for nothing to say. */
export function brainShareLine(st: BrainSyncStatus | undefined, now: number): string {
  if (!st?.on) return ''
  if (st.home) {
    const h = st.home
    if (!h.last_heard) return `Home: ${h.name} · not reached yet, this computer's memories only`
    if (h.stale) return `Home: ${h.name} · offline, answering from this computer's copy (synced ${fmtAgo(h.last_heard, now)})`
    return `Home: ${h.name} · synced ${fmtAgo(h.last_heard, now)}`
  }
  const names = st.readers.filter((r) => r.state === 'sharing').map((r) => r.name)
  if (names.length === 0) return ''
  return `Also learning from: ${names.join(', ')}`
}

/** Computers that shared before the user could choose, waiting for the choice; '' for none. */
export function brainSharePaused(st: BrainSyncStatus | undefined): string {
  const names = st?.on ? st.readers.filter((r) => r.state === 'paused').map((r) => r.name) : []
  if (!names.length) return ''
  return `Sharing 2nd Brain with ${names.join(', ')} is paused: linked computers used to get it without asking. Tick the ones that are yours.`
}

/** How long a computer may go without a round before its line says so. */
const LATE_MS = 24 * 3600_000

/** One line for each linked computer that is not sharing, with what to do; one merely asleep for less than a day is no problem. */
export function brainShareProblems(st: BrainSyncStatus | undefined, now: number): string[] {
  if (!st?.on) return []
  const out: string[] = []
  for (const r of st.readers) {
    const since = r.last_ok ? ` Last synced ${fmtAgo(r.last_ok, now)}.` : ''
    if (r.state === 'other_home') {
      out.push(`${r.name} shares its brain with ${r.home_name || 'another computer'}, not with this one. Update Caprock on both, or on ${r.name} pick this computer under This computer's brain lives on.`)
    } else if (r.state === 'old') out.push(`${r.name} runs an older Caprock that cannot share its brain. Update it there.`)
    else if (r.state === 'off') out.push(`${r.name} has this switch off, so nothing moves.`)
    else if (r.state === 'error') out.push(`${r.name} did not take the last sync: ${r.error || 'no reason given'}.${since}`)
    else if (r.state === 'offline' && r.last_ok && now - r.last_ok > LATE_MS) out.push(`${r.name} is offline.${since}`)
  }
  return out
}

export function BrainShareLine() {
  const owner = !isPairedDevice()
  const st = useApi(() => api.brainSync(), [], { active: owner, intervalMs: 60_000 })
  const now = useNow(30_000)
  const line = owner ? brainShareLine(st.data, now) : ''
  const paused = owner ? brainSharePaused(st.data) : ''
  if (paused) return <p className="text-[12.5px] text-warn" data-brain-share-paused>{paused} <a className="underline" {...settingsLink('settings-computers')}>Choose</a></p>
  if (!line) return null
  return <p className="text-[12.5px] text-fg-muted" data-brain-share-line>{line}</p>
}

export function BrainShareToggle() {
  const cfg = useApi(() => api.settings(), [], { live: false })
  const st = useApi(() => api.brainSync(), [], { live: false })
  const now = useNow(30_000)
  const [picked, setPicked] = useState<boolean | null>(null)
  const [error, setError] = useState('')
  if (!cfg.data) return null
  const on = picked ?? cfg.data.brain_share !== false
  const set = async (v: boolean) => {
    setError('')
    setPicked(v)
    try {
      await api.saveSettings({ brain_share: v } as Parameters<typeof api.saveSettings>[0])
      cfg.refresh()
      st.refresh()
    } catch (e) {
      setPicked(null)
      setError(errText(e))
    }
  }
  const homes = st.data?.homes ?? []
  const linked = [...(st.data?.readers ?? [])].sort((a, b) => a.name.localeCompare(b.name))
  const choose = async (machine: string, v: boolean) => {
    setError('')
    try {
      await machinesApi.setBrainShare(machine, v)
      st.refresh()
      if (v) void api.brainSyncNow().then(() => st.refresh(), () => {}) // its line says how it went
    } catch (e) {
      setError(errText(e))
    }
  }
  const paused = on ? brainSharePaused(st.data) : ''
  const problems = on ? brainShareProblems(st.data, now) : []
  const pickHome = async (device: string) => {
    setError('')
    try {
      await api.setBrainHome(device)
      st.refresh()
    } catch (e) {
      setError(errText(e))
    }
  }
  return (
    <div className="grid gap-1" data-brain-share-toggle>
      <Toggle
        keep
        checked={on}
        onChange={(v) => void set(v)}
        label="One 2nd Brain across my computers"
        hint={<>The computer that linked the others keeps the brain; each computer you tick below gets a copy of its memories (title, summary, keywords, project, the names they mention and their links) and sends back the memories its own sessions produce. Computers that hold this brain also exchange with each other, so they stay level while that one is off. All of it goes through your end-to-end encrypted link and nowhere else. Never moved: notes from Obsidian, and memories from folders excluded from 2nd Brain or labelled Personal. A computer you link gets nothing until you tick it; unticked later, it keeps the copy it has. Off on either computer, nothing moves between them.</>}
      />
      {on && linked.length > 0 && (
        <fieldset className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1 text-[13px] text-fg" data-brain-share-with>
          <legend className="float-left mr-3 text-[12.5px] text-fg-muted">Share it with</legend>
          {linked.map((r) => (
            <label key={r.machine} className="flex items-center gap-1.5">
              <input type="checkbox" checked={r.state !== 'not_shared' && r.state !== 'paused'} onChange={(e) => void choose(r.machine, e.target.checked)} />
              {r.name}
            </label>
          ))}
        </fieldset>
      )}
      {on && homes.length > 1 && (
        <label className="flex min-w-0 flex-wrap items-center gap-2 text-[12.5px] text-fg-muted" data-brain-home-pick>
          This computer&apos;s brain lives on
          <select
            className="h-[28px] rounded-[6px] border border-border bg-panel px-1.5 text-fg"
            value={st.data?.home?.picked ? st.data.home.device : ''}
            onChange={(e) => void pickHome(e.target.value)}
          >
            <option value="">{homes[0]!.name} (the first linked)</option>
            {homes.slice(1).map((h) => <option key={h.device} value={h.device}>{h.name}</option>)}
          </select>
        </label>
      )}
      {paused && <p className="text-[12.5px] text-warn" data-brain-share-paused>{paused}</p>}
      {problems.map((p) => <p key={p} className="text-[12.5px] text-warn" data-brain-share-problem>{p}</p>)}
      {error && <span role="alert" className="text-[12.5px] text-danger">{error}</span>}
    </div>
  )
}

/** Asked before a computer is disconnected: the memories it got do not leave with the link. */
export function BrainCopyStays({ machine }: { machine: string }) {
  const st = useApi(() => api.brainSync(), [], { live: false })
  if (!st.data?.readers.some((r) => r.machine === machine && r.has_copy)) return null
  return <span className="basis-full text-warn" data-brain-copy-stays>It keeps the copy of your 2nd Brain it already has.</span>
}
