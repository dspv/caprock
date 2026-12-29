import { useState } from 'react'
import { errText } from '@/lib/api'
import { machinesApi, type Machine, type MineLink } from '@/lib/machines'

/** What went wrong, one line for each reason however many pairs it stopped. */
export function mineProblems(links: MineLink[]): string[] {
  return [...new Set(links.filter((l) => l.state === 'failed').map((l) => l.error || `${l.from_name} could not reach ${l.to_name}`))]
}

/**
 * My computers (ADR-067, amended 2026-12-29): the user ticks which linked
 * computers are their own, once, here; each then reaches every other. A work
 * server or somebody else's computer stays unticked and learns of none.
 */
export function MyComputers({ computers, onChanged }: { computers: Machine[]; onChanged: () => void }) {
  const [picked, setPicked] = useState<Record<string, boolean>>({})
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [links, setLinks] = useState<MineLink[] | null>(null)
  if (computers.length === 0) return null
  const chosen = computers.filter((m) => m.mine || picked[m.id])
  const link = async () => {
    setBusy(true)
    setError('')
    setLinks(null)
    try {
      setLinks(await machinesApi.linkMine(chosen.map((m) => m.id)))
      setPicked({})
      onChanged()
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(false)
    }
  }
  const problems = links ? mineProblems(links) : []
  return (
    <div className="grid min-w-0 gap-2 rounded-lg border border-border px-3.5 py-3" data-my-computers>
      <b className="text-[13px] font-semibold text-fg">My computers</b>
      <span className="text-[12.5px] text-fg-muted">
        Tick the ones that are yours. Each will see and run agents on every other, this one included. Leave out work servers and other people&apos;s computers.
      </span>
      <div className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1.5 text-[13px]">
        {computers.map((m) => (
          <label key={m.id} className="flex items-center gap-1.5">
            <input
              type="checkbox"
              checked={Boolean(m.mine || picked[m.id])}
              disabled={busy || m.mine}
              title={m.mine ? 'To take it out, Disconnect it under More' : undefined}
              onChange={(e) => setPicked((p) => ({ ...p, [m.id]: e.target.checked }))}
            />
            {m.name}
          </label>
        ))}
        <button
          type="button"
          onClick={() => void link()}
          disabled={busy || chosen.length === 0}
          className="rounded-md border border-border px-2.5 py-1 text-[12.5px] hover:border-accent hover:text-accent disabled:opacity-50"
        >
          {busy ? 'Linking…' : 'Link them with each other'}
        </button>
      </div>
      {links && problems.length === 0 && <span role="status" className="text-[12.5px] text-ok">Done: each of them reaches every other.</span>}
      {problems.map((p) => <span key={p} role="alert" className="text-[12.5px] text-warn">{p}. Press the button again once that is fixed.</span>)}
      {error && <span role="alert" className="text-[12.5px] text-danger">{error}</span>}
    </div>
  )
}
