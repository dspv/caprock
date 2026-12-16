/**
 * Caprock's own cost on the status strip and the panel behind it. The owner
 * asked (2026-10-13, translated): show the memory Caprock takes and what it is
 * spent on, so a user can tell at a glance whether a slowdown is Caprock; and
 * disk.
 */
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { CaprockFootprint, openCaprockDoctor } from './FootprintPanel'
import { FOOTPRINT_FALLBACK_MS, FOOTPRINT_POLL_MS, footprintText, type Footprint } from '@/lib/footprint'
import { live } from '@/lib/live'
import { resetResourcesForTest } from '@/lib/resources'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const warned = (): Footprint => JSON.parse(readFileSync(join(repo, 'testdata', 'footprint', 'doctor.json'), 'utf8')) as Footprint

function healthy(): Footprint {
  const f = warned()
  return {
    ...f,
    memory: { ...f.memory, hosts: { count: 6, mem_bytes: 200 * 2 ** 20, cpu_pct: 0, orphans: 0, reapable: 0 }, other_daemons_mem_bytes: 0, total_mem_bytes: 2 ** 30 },
    duplicates: { ...f.duplicates, daemons: [], other_install_holders: { count: 0, orphans: 0, exes: [] } },
    orphans: { scanned: true, at: f.at, count: 0, by_kind: {}, mem_bytes: 0, list: [] },
    verdicts: [{ level: 'ok', code: 'ok', text: 'Nothing here looks wrong.' }],
  }
}

/** The last footprint served, `at` and all: ages in the report count from it. */
let lastServed: Footprint | undefined
/** The bodies POSTed to the orphan stop. */
let stopBodies: unknown[] = []
/** Pids that ignore SIGTERM: a stop without force reports them running. */
let stubborn = new Set<number>()

function serve(f: Footprint) {
  stopBodies = []
  const fetch = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input)
    let body: unknown
    if (url.includes('/v1/footprint/orphans/stop')) {
      const req = JSON.parse(String(init?.body)) as { targets: { pid: number }[]; force?: boolean }
      stopBodies.push(req)
      const named = (f.orphans?.list ?? []).filter((o) => req.targets.some((t) => t.pid === o.pid))
      const holdsOut = (pid: number) => !req.force && stubborn.has(pid)
      body = { stopped: named.filter((o) => !holdsOut(o.pid)), running: named.filter((o) => holdsOut(o.pid)), failed: [] }
    } else if (url.includes('/v1/footprint')) {
      // The strip asks without the list; the open panel with it.
      const withList = url.includes('orphans=1')
      lastServed = { ...f, at: Date.now(), orphans: f.orphans && (withList ? f.orphans : { ...f.orphans, scanned: false, list: [] }) }
      body = lastServed
    } else if (url.includes('/v1/resources/reap')) body = { reaped: [], kept: [] }
    // Free up memory's agents: none idle here.
    else if (url.includes('/v1/system/memory')) body = { at: f.at, memory: {}, agents: [], idle_end: { count: 0, mem_bytes: 0, session_ids: [] } }
    if (!body) return new Promise<Response>(() => {})
    return Promise.resolve(new Response(JSON.stringify(body), { status: 200, headers: { 'content-type': 'application/json' } }))
  })
  vi.stubGlobal('fetch', fetch)
  return fetch
}

/** A window `max-width` queries match or not; jsdom's own is 1024 px, under the strip's narrow width. */
function windowWide(wide: boolean) {
  vi.stubGlobal('matchMedia', vi.fn((q: string) => ({ matches: !wide && q.includes('max-width'), media: q, addEventListener: vi.fn(), removeEventListener: vi.fn() })))
}

// A desktop-wide window unless a test narrows it: jsdom answers matchMedia
// from a 1024 px viewport, which the strip rightly treats as narrow.
beforeEach(() => windowWide(true))

afterEach(() => {
  stubborn = new Set()
  act(() => resetResourcesForTest())
  vi.unstubAllGlobals()
})

async function strip(f: Footprint, owner = true) {
  serve(f)
  const r = render(<CaprockFootprint owner={owner} />)
  const button = await waitFor(() => {
    const b = r.container.querySelector<HTMLButtonElement>('button[data-caprock-load]')
    if (!b) throw new Error('not yet')
    return b
  })
  return { ...r, button }
}

describe('the status figure', () => {
  // A bare second figure read as a second memory figure (owner, 2026-11-30): the disk is named.
  it('says memory then disk, the disk named, muted while nothing warns', async () => {
    const { button, container } = await strip(healthy())
    expect(button.textContent).toBe('caprock 1.0 GB disk 2.2 GB')
    expect(button.className).toContain('text-fg-muted')
    expect(button.className).not.toContain('text-warn')
    expect(button.querySelector('[data-warn-dot]')).toBeNull()
    expect(container.querySelector('[data-orphan-figure]')).toBeNull()
    expect(button.closest('[data-strip-seg]')).not.toBeNull()
  })

  it('counts the orphans in a chip of their own that opens the doctor, and says their memory there', async () => {
    const { button, container } = await strip(warned())
    const chip = container.querySelector<HTMLButtonElement>('button[data-orphan-figure]')!
    expect(chip.textContent).toBe('4 orphans')
    expect(button.contains(chip)).toBe(false)
    expect(chip.title).toContain('Orphans: 4 · 325 MB')
    expect(button.getAttribute('title')).toContain('Orphans: 4 · 325 MB')
    fireEvent.click(chip)
    expect(container.querySelector('[data-footprint-panel]')).not.toBeNull()
    fireEvent.click(chip)
    expect(container.querySelector('[data-footprint-panel]')).toBeNull()
    fireEvent.click(button)
    expect(container.querySelector('[data-orphan-summary]')!.textContent).toBe('4 processes to review · 325 MB')
    // Details: the command line, credentials hidden, and the CPU when there is a rate.
    await waitFor(() => expect(container.querySelector('[data-orphan="48120"]')).not.toBeNull())
    const claude = container.querySelector('[data-orphan="48120"]')!
    expect(claude.querySelector('[data-orphan-cmd]')!.textContent).toBe('$ claude --session-id 2f6c --api-key [hidden] -p "summarise the logs"')
    expect(claude.textContent).toContain('0.1% CPU')
  })

  it('says memory alone in a narrow window, the disk in the tooltip, and keeps the warning dot', async () => {
    windowWide(false)
    const { button } = await strip(warned())
    expect(button.textContent).toBe('caprock 1.1 GB')
    expect(button.querySelector('[data-disk-figure]')).toBeNull()
    expect(button.title).toContain('2.2 GB on disk')
    expect(button.querySelector('[data-warn-dot]')).not.toBeNull()
  })

  it('keeps the orphans chip in a narrow window, where the disk goes', async () => {
    windowWide(false)
    const { container } = await strip(warned())
    expect(container.querySelector('[data-orphan-figure]')!.textContent).toBe('4 orphans')
    // Under 820 px the whole segment hides only when there is no chip to keep.
    expect(container.querySelector('[data-strip-seg]')!.className).not.toContain('max-[819px]:hidden')
  })

  it('follows the footprint frames on the live socket, not a 10 s poll', async () => {
    const { button } = await strip(healthy())
    const fetch = globalThis.fetch as unknown as ReturnType<typeof vi.fn>
    const asks = () => fetch.mock.calls.filter((c) => String(c[0]).includes('/v1/footprint')).length
    const before = asks()
    const pushed = { ...warned(), at: Date.now() + 1 }
    act(() => { live.handle({ type: 'footprint', data: pushed }) })
    expect(button).toHaveAttribute('data-warn')
    // An older frame does not undo a newer answer.
    act(() => { live.handle({ type: 'footprint', data: { ...healthy(), at: 1 } }) })
    expect(button).toHaveAttribute('data-warn')
    expect(asks()).toBe(before)
    expect(FOOTPRINT_FALLBACK_MS).toBeGreaterThan(FOOTPRINT_POLL_MS)
  })

  it('turns the warning colour, with a dot, when a verdict warns', async () => {
    const { button } = await strip(warned())
    expect(button).toHaveAttribute('data-warn')
    expect(button.className).toContain('text-warn')
    expect(button.querySelector('[data-warn-dot]')).not.toBeNull()
    expect(button.title).toContain('11 of 26 terminal holders are orphans')
  })

  it('falls back to the meter\'s memory for a daemon without the footprint', async () => {
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve(new Response('{"error":"not found"}', { status: 404 }))))
    act(() => resetResourcesForTest({
      at: Date.now(), sessions: [],
      caprock: { daemon: { pid: 1, name: 'caprock', cpu_pct: 1, mem_bytes: 300 * 2 ** 20 }, webview: { count: 2, cpu_pct: 1, mem_bytes: 100 * 2 ** 20, procs: [] }, hosts: { count: 0, mem_bytes: 0, cpu_pct: 0, orphans: 0, reapable: 0, list: [] } },
      thresholds: { cpu_pct: 100, mem_bytes: 2 ** 31, after_s: 60, interval_s: 5 },
    }))
    const { container } = render(<CaprockFootprint owner />)
    await waitFor(() => expect(container.querySelector('[data-caprock-load]')?.textContent).toBe('caprock 400 MB'))
    expect(container.querySelector('button[data-caprock-load]')).toBeNull()
  })
})

describe('the panel', () => {
  it('keeps what memory and disk are spent on behind the breakdown', async () => {
    const { button, container } = await strip(warned())
    fireEvent.click(button)
    expect(container.querySelector('[data-memory]')).toBeNull()
    const toggle = container.querySelector<HTMLButtonElement>('[data-breakdown]')!
    expect(toggle.getAttribute('aria-expanded')).toBe('false')
    expect(toggle.textContent).toContain('Resource breakdown')
    fireEvent.click(toggle)
    expect(toggle.getAttribute('aria-expanded')).toBe('true')
    const row = (k: string) => container.querySelector(`[data-row="${k}"]`)?.textContent ?? ''
    expect(row('daemon')).toContain('340 MB')
    expect(row('window')).toContain('3 web view')
    expect(row('window')).toContain('465 MB')
    expect(row('hosts')).toContain('26')
    expect(row('hosts')).toContain('260 MB')
    expect(row('orphans')).toContain('11')
    expect(row('others')).toContain('33 MB')
    expect(row('db')).toContain('2.0 GB')
    expect(row('pastes')).toContain('120 MB')
    expect(row('bin')).toContain('51 MB')
    expect(row('read')).toContain('1.6 GB')
    expect(row('write')).toContain('22 MB')
    expect(container.querySelector('[data-actions]')!.textContent).toContain('stopped 3 orphaned terminal holders')
  })

  it('says one verdict line and a row per problem, the pids and paths under Details', async () => {
    const { button, container } = await strip(warned())
    fireEvent.click(button)
    expect(container.querySelector('[data-verdict-summary]')!.textContent).toBe('Needs attention')
    await waitFor(() => expect(container.querySelector('[data-doctor-row="claude"]')).not.toBeNull())
    expect([...container.querySelectorAll('[data-doctor-row]')].map((e) => e.getAttribute('data-doctor-row'))).toEqual(['copies', 'terminals', 'claude', 'codex', 'helpers', 'reads'])
    const copies = container.querySelector('[data-doctor-row="copies"]')!
    expect(copies.textContent).toContain('Test copies of Caprock (1)')
    expect(copies.textContent).toContain('Started by agent work, not your app.')
    // Pids and paths are there, one click down.
    const details = copies.querySelector('details')!
    expect(details.open).toBe(false)
    expect(details.textContent).toContain('pid 9214')
    expect(details.textContent).toContain('started by: a temporary folder')
    // Variant A (2026-11-29): the figure on the title line, Details a bullet list folded away.
    const reads = container.querySelector('[data-doctor-row="reads"]')!
    const value = reads.querySelector('[data-row-value]')!
    expect(value.textContent).toBe('1.6 GB / hour')
    expect(value.parentElement!.textContent).toBe('Disk reads1.6 GB / hour')
    expect(value.className).toContain('text-warn')
    const facts = reads.querySelector('details')!
    expect(facts.open).toBe(false)
    expect([...facts.querySelectorAll('[data-row-facts] li')].map((e) => e.textContent)).toEqual(['1.6 GB in the last hour (usual: under 500 MB an hour)'])
    expect(facts.textContent).not.toContain('re-reading its own history')
  })

  it('says the history size as a plain line and never warns of it, at any size (owner, 2026-11-22)', async () => {
    for (const gb of [0.5, 2.1, 40]) {
      const f = healthy()
      const big: Footprint = { ...f, disk: { ...f.disk, database_bytes: gb * 2 ** 30 } }
      const { button, container, unmount } = await strip(big)
      expect(button.hasAttribute('data-warn')).toBe(false)
      expect(container.querySelector('[data-warn-dot]')).toBeNull()
      fireEvent.click(button)
      const line = await waitFor(() => container.querySelector<HTMLElement>('[data-history-size]')!)
      expect(line.textContent).toBe(`History · ${gb === 0.5 ? '512 MB' : gb === 2.1 ? '2.1 GB' : '40 GB'}`)
      // Muted, no colour, no advice, no button.
      expect(line.className).toContain('text-fg-muted')
      expect(line.className).not.toMatch(/text-warn|text-err/)
      expect(container.querySelector('[data-verdict-summary]')!.textContent).toContain('All good')
      expect(container.querySelector('[data-doctor-row="database"]')).toBeNull()
      expect(container.querySelector('[data-doctor-row="disk"]')).toBeNull()
      expect(container.textContent).not.toMatch(/retention|History is large/i)
      unmount()
    }
  })

  it('ignores the large-history warning an older daemon still sends', async () => {
    const f = healthy()
    const old: Footprint = { ...f, verdicts: [{ level: 'warn', code: 'database_large', text: 'The history database is 2.1 GB (over 2.0 GB).' }] }
    const { button, container } = await strip(old)
    expect(button.hasAttribute('data-warn')).toBe(false)
    fireEvent.click(button)
    await waitFor(() => expect(container.querySelector('[data-history-size]')).not.toBeNull())
    expect(container.querySelector('[data-verdict-summary]')!.textContent).toContain('All good')
    expect(container.querySelector('[data-doctor-rows]')?.textContent ?? '').not.toContain('history database')
  })

  it('warns of a nearly full disk, names the history and opens Settings → Updates & privacy → Storage', async () => {
    const f = healthy()
    const low: Footprint = {
      ...f,
      disk: { ...f.disk, database_bytes: 2.1 * 2 ** 30, volume_free_bytes: 3 * 2 ** 30, volume_total_bytes: 460 * 2 ** 30 },
      verdicts: [{ level: 'warn', code: 'disk_low', text: "The disk that holds Caprock's data has 3.0 GB free of 460.0 GB (under 5.0 GB)." }],
    }
    const settings = document.createElement('div')
    settings.innerHTML = '<section id="settings-storage"></section>'
    document.body.appendChild(settings)
    try {
      const { button, container } = await strip(low)
      expect(button.hasAttribute('data-warn')).toBe(true)
      fireEvent.click(button)
      const row = await waitFor(() => container.querySelector('[data-doctor-row="disk"]')!)
      expect(row.hasAttribute('data-warn')).toBe(true)
      expect(row.textContent).toContain('Disk is nearly full')
      expect(row.querySelector('[data-row-reason]')!.textContent).toBe("3.0 GB free of 460 GB on the disk that holds Caprock's data.")
      expect(row.querySelector('[data-row-help]')!.textContent).toBe("Caprock's largest item there is its history, 2.1 GB, kept on purpose.")
      expect(row.querySelector('[data-row-value]')!.textContent).toBe('3.0 GB free')
      expect([...row.querySelectorAll('[data-row-facts] li')].map((e) => e.textContent)).toEqual(['The history holds every session, for spend, search and 2nd Brain', 'Caprock warns under 5.0 GB free'])
      expect(row.textContent).not.toMatch(/delete|retention/i)
      const open = row.querySelector<HTMLButtonElement>('[data-row-action="storage"]')!
      expect(open.textContent).toBe('Storage settings')
      location.hash = ''
      fireEvent.click(open)
      expect(container.querySelector('[data-footprint-panel]')).toBeNull()
      expect(location.hash).toBe('#/settings/updates')
    } finally {
      settings.remove()
      location.hash = ''
    }
  })

  it('is 10% wider than before and still fits a narrow window with the usual gutter', async () => {
    const { button, container } = await strip(warned())
    fireEvent.click(button)
    const panel = container.querySelector('[data-footprint-panel]')!
    expect(panel.className).toContain('w-[462px]')
    expect(panel.className).toContain('max-w-[calc(100vw-24px)]')
  })

  it('says All good with the memory when nothing warns', async () => {
    const { button, container } = await strip(healthy())
    fireEvent.click(button)
    expect(container.querySelector('[data-verdict-summary]')!.textContent).toContain('All good')
    expect(container.querySelector('[data-free-up]')).toBeNull()
  })

  it('keeps its tooltip out of the way while the panel is open', async () => {
    const { button } = await strip(warned())
    expect(button.getAttribute('title')).toMatch(/Caprock on this computer/)
    fireEvent.click(button)
    expect(screen.getByRole('dialog')).toBeTruthy()
    expect(button.hasAttribute('title')).toBe(false)
  })

  it('closes on Escape', async () => {
    const { button } = await strip(warned())
    fireEvent.click(button)
    fireEvent.keyDown(document, { code: 'Escape', key: 'Escape' })
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('opens from the palette\'s Caprock doctor', async () => {
    await strip(warned())
    // The listener is added in an effect once the footprint is in; on a busy
    // CI runner that can land a tick after the button does.
    await waitFor(() => {
      act(() => openCaprockDoctor())
      expect(screen.getByRole('dialog', { name: 'Caprock on this computer' })).toBeTruthy()
    })
  })

  it('copies the report caprock doctor prints', async () => {
    const writeText = vi.fn(() => Promise.resolve())
    vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } })
    const f = warned()
    const { button, container } = await strip(f)
    fireEvent.click(button)
    await act(async () => { fireEvent.click(container.querySelector('[data-copy-report]')!) })
    await waitFor(() => expect(container.querySelector('[data-orphan]')).not.toBeNull())
    await act(async () => { fireEvent.click(container.querySelector('[data-copy-report]')!) })
    const text = (writeText.mock.calls.at(-1) as unknown as [string])[0]
    expect(text).toBe(footprintText(lastServed!)) // ages count from the report's `at`
    expect(text).toContain('Orphans: 4 · 325 MB (processes that look abandoned)')
    expect(text).toContain('Memory and CPU')
    expect(screen.getByRole('status').textContent).toBe('Report copied.')
  })

  it('asks again at once on Check now', async () => {
    const { button, container } = await strip(warned())
    const fetch = globalThis.fetch as unknown as ReturnType<typeof vi.fn>
    fireEvent.click(button)
    const before = fetch.mock.calls.filter((c) => String(c[0]).includes('/v1/footprint')).length
    fireEvent.click(container.querySelector('[data-check-now]')!)
    expect(container.querySelector('[data-checked]')!.textContent).toBe('Checking…')
    // The strip's question and the open panel's, with the orphan list.
    await waitFor(() => expect(fetch.mock.calls.filter((c) => String(c[0]).includes('/v1/footprint')).length).toBe(before + 2))
    // Check now takes a new scan; the panel's 10-second asks take the daemon's last (up to 30 s old).
    const panelAsks = fetch.mock.calls.map((c) => String(c[0])).filter((u) => u.includes('orphans=1'))
    expect(panelAsks[0]).not.toContain('fresh=1')
    expect(panelAsks.at(-1)).toContain('orphans=1&fresh=1')
    await waitFor(() => expect(container.querySelector('[data-checked]')!.textContent).toBe('Checked just now'))
  })
})

describe('Free up memory and Stop', () => {
  const open = async (owner = true) => {
    const r = await strip(warned(), owner)
    fireEvent.click(r.button)
    await waitFor(() => expect(r.container.querySelector('[data-doctor-row="claude"]')).not.toBeNull())
    return r
  }

  const freeUp = (c: HTMLElement) => waitFor(() => {
    const b = c.querySelector<HTMLButtonElement>('[data-free-up]')
    if (!b) throw new Error('not yet')
    return b
  })

  it('offers one Free up memory with what it frees, and stops nothing before the list is confirmed', async () => {
    const { container } = await open()
    const clean = await freeUp(container)
    // Only what is safe: the terminal something still runs in stays on its row.
    expect(clean.textContent).toBe('Free up memory · ~316 MB')
    fireEvent.click(clean)
    expect(stopBodies).toEqual([])
    const confirm = container.querySelector('[data-free-up-confirm]')!
    expect(confirm.querySelector('[data-free-up-what]')!.textContent).toContain('stops with it')
    const picks = [...confirm.querySelectorAll<HTMLInputElement>('[data-free-up-group="leftovers"] [data-free-up-pick]')]
    expect(picks.map((p) => [p.getAttribute('data-free-up-pick'), p.checked])).toEqual([['o:48120', true], ['o:48160', true], ['o:48133', true]])
    expect(container.querySelector('[data-free-up-yes]')!.textContent).toBe('Free up 3 · ~316 MB')
    await act(async () => { fireEvent.click(container.querySelector('[data-free-up-yes]')!) })
    await waitFor(() => expect(stopBodies).toHaveLength(1))
    const started = warned().orphans!.list![1]!.started_at
    expect(stopBodies[0]).toEqual({ targets: [{ pid: 48120, started_at: started }, { pid: 48160, started_at: warned().orphans!.list![2]!.started_at }, { pid: 48133, started_at: started }], skip_held: true })
    await waitFor(() => expect(container.querySelector('[data-free-up-note]')!.textContent).toBe('Freed about 316 MB: stopped 3 leftovers.'))
  })

  it('stops only what is left ticked, the total following the ticks', async () => {
    const { container } = await open()
    fireEvent.click(await freeUp(container))
    fireEvent.click(container.querySelector('[data-free-up-pick="o:48133"]')!)
    fireEvent.click(container.querySelector('[data-free-up-pick="o:48160"]')!)
    expect(container.querySelector('[data-free-up-yes]')!.textContent).toMatch(/^Free up 1 · ~/)
    expect(container.querySelector('[data-free-up-group="leftovers"]')!.textContent).toContain('1 of 3')
    await act(async () => { fireEvent.click(container.querySelector('[data-free-up-yes]')!) })
    await waitFor(() => expect(stopBodies).toHaveLength(1))
    expect((stopBodies[0] as { targets: { pid: number }[] }).targets.map((t) => t.pid)).toEqual([48120])
  })

  it('never offers a test copy whose agent is still running, and says why on its row', async () => {
    const f = warned()
    f.orphans!.list = [
      { pid: 51000, started_at: f.at - 3_600_000, kind: 'caprock_daemon', label: 'caprock up', exe: '/Users/u/dev/caprock/.claude/worktrees/agent-1/caprock', data_dir: '/private/tmp/claude-501/x/scratchpad/prev', mem_bytes: 313 * 2 ** 20, why: 'Another Caprock daemon, for another data directory.', hold: 'its agent is still running' },
      ...f.orphans!.list!,
    ]
    const r = await strip(f)
    fireEvent.click(r.button)
    const btn = await freeUp(r.container)
    expect(btn.textContent).toBe('Free up memory · ~316 MB')
    fireEvent.click(btn)
    expect(r.container.querySelector('[data-free-up-pick="o:51000"]')).toBeNull()
    expect(r.container.querySelector('[data-free-up-held]')!.textContent).toBe('1 test copy of Caprock kept: its agent is still running.')
    fireEvent.click(r.container.querySelector('[data-free-up-no]')!)
    // The row's Stop still lists it, unticked, with the reason.
    fireEvent.click(r.container.querySelector('[data-doctor-row="copies"] [data-row-stop]')!)
    const pick = r.container.querySelector<HTMLInputElement>('[data-stop-pick="51000"]')!
    expect(pick.checked).toBe(false)
    expect(r.container.querySelector('[data-doctor-row="copies"] [data-stop-confirm]')!.textContent).toContain('Kept: its agent is still running.')
  })

  it('sends SIGKILL only on a second click, for what outlived SIGTERM', async () => {
    stubborn = new Set([48120])
    const { container } = await open()
    fireEvent.click(container.querySelector('[data-leftover-stop="48120"]')!)
    await act(async () => { fireEvent.click(container.querySelector('[data-stop-confirm-yes]')!) })
    await waitFor(() => expect(container.querySelector('[data-force-stop-box]')).not.toBeNull())
    expect(stopBodies).toHaveLength(1)
    expect((stopBodies[0] as { force?: boolean }).force).toBeUndefined()
    const box = container.querySelector('[data-force-stop-box]')!
    expect(box.querySelector('[data-still-running="48120"]')!.textContent).toContain('Finished Claude session')
    expect(box.querySelector('[data-force-stop]')!.textContent).toBe('Force stop 1')
    await act(async () => { fireEvent.click(box.querySelector('[data-force-stop]')!) })
    await waitFor(() => expect(stopBodies).toHaveLength(2))
    expect(stopBodies[1]).toEqual({ targets: [{ pid: 48120, started_at: warned().orphans!.list![1]!.started_at }], force: true })
    await waitFor(() => expect(container.querySelector('[data-force-stop-box]')).toBeNull())
  })

  it('leaves what outlived SIGTERM running when asked', async () => {
    stubborn = new Set([48120])
    const { container } = await open()
    fireEvent.click(container.querySelector('[data-leftover-stop="48120"]')!)
    await act(async () => { fireEvent.click(container.querySelector('[data-stop-confirm-yes]')!) })
    await waitFor(() => expect(container.querySelector('[data-force-stop-box]')).not.toBeNull())
    fireEvent.click(screen.getByText('Leave running'))
    expect(container.querySelector('[data-force-stop-box]')).toBeNull()
    expect(stopBodies).toHaveLength(1)
  })

  it('stops one row from its own Stop, after the confirmation', async () => {
    const { container } = await open()
    fireEvent.click(container.querySelector('[data-leftover-stop="48120"]')!)
    const confirm = container.querySelector('[data-doctor-row="claude"] [data-stop-confirm]')!
    expect(confirm.textContent).toContain('Finished Claude session')
    await act(async () => { fireEvent.click(confirm.querySelector('[data-stop-confirm-yes]')!) })
    await waitFor(() => expect(stopBodies).toHaveLength(1))
    expect((stopBodies[0] as { targets: { pid: number }[] }).targets.map((t) => t.pid)).toEqual([48120])
  })

  it('cancels without stopping anything, with the button or Escape', async () => {
    const { container } = await open()
    fireEvent.click(await freeUp(container))
    fireEvent.click(container.querySelector('[data-free-up-no]')!)
    expect(container.querySelector('[data-free-up-confirm]')).toBeNull()
    fireEvent.click(container.querySelector('[data-free-up]')!)
    fireEvent.keyDown(container.querySelector('[data-free-up-yes]')!, { code: 'Escape', key: 'Escape' })
    expect(container.querySelector('[data-free-up-confirm]')).toBeNull()
    expect(screen.getByRole('dialog')).toBeTruthy() // Escape closed the confirmation, not the panel
    expect(stopBodies).toEqual([])
  })

  it('is not offered on a paired device', async () => {
    const { container } = await open(false)
    expect(container.querySelector('[data-free-up-box]')).toBeNull()
    expect(container.querySelector('[data-row-stop]')).toBeNull()
    // Listed all the same, without a Stop, and said why.
    expect(container.querySelector('[data-leftover="48120"]')).not.toBeNull()
    expect(container.querySelector('[data-leftover-stop]')).toBeNull()
    expect(container.querySelector('[data-orphan-state="remote"]')!.textContent).toContain('only on the computer itself')
  })

  it('is not offered when there is nothing to stop', async () => {
    const f = healthy()
    f.orphans = { scanned: true, at: f.at, count: 0, by_kind: {}, list: [] }
    const r = await strip(f)
    fireEvent.click(r.button)
    await waitFor(() => expect(r.container.querySelector('[data-free-up-none]')).not.toBeNull())
    expect(r.container.querySelector('[data-free-up]')).toBeNull()
    expect(r.container.querySelector('[data-row-stop]')).toBeNull()
  })

  it('shows the last count while the list is being taken', async () => {
    const r = await strip(warned())
    const fetch = globalThis.fetch as unknown as ReturnType<typeof vi.fn>
    // Hold the panel's own question so the strip's counts are what it shows.
    fetch.mockImplementation((input: RequestInfo | URL) => {
      const url = String(input)
      if (url.includes('orphans=1')) return new Promise<Response>(() => {})
      const f = warned()
      return Promise.resolve(new Response(JSON.stringify({ ...f, at: Date.now(), orphans: { ...f.orphans, scanned: false, list: [] } }), { status: 200, headers: { 'content-type': 'application/json' } }))
    })
    fireEvent.click(r.button)
    expect(r.container.querySelector('[data-doctor-row="helpers"]')!.textContent).toContain('Leftover processes (3)')
    expect(r.container.textContent).toContain('Looking for what can be stopped')
    expect(r.container.querySelector('[data-free-up]')).toBeNull()
  })
})

// 2026-12-12, Caprock 0.227.1: the panel said "Leftover processes (3) — Looking
// at them now…" for hours with no list and no Stop, while `caprock doctor`
// listed the one left. Its own answer was thrown away whenever it was over 30 s
// older than the strip's pushed figures, which a slow scan on a loaded machine
// always was; and a failed or endless request was never said.
describe('the leftover list', () => {
  /** The panel's answers, served at `at`; the strip's at now, counts only. */
  function serveList(panel: (url: string) => Promise<Response>) {
    const f = warned()
    const fetch = serve(f)
    fetch.mockImplementation((input: RequestInfo | URL) => {
      const url = String(input)
      if (url.includes('orphans=1')) return panel(url)
      if (url.includes('/v1/system/memory')) return Promise.resolve(new Response(JSON.stringify({ at: f.at, memory: {}, agents: [], idle_end: { count: 0, mem_bytes: 0, session_ids: [] } }), { status: 200 }))
      if (url.includes('/v1/footprint')) return Promise.resolve(new Response(JSON.stringify({ ...f, at: Date.now(), orphans: { ...f.orphans, scanned: false, list: [] } }), { status: 200 }))
      return new Promise<Response>(() => {})
    })
    return fetch
  }
  const ok = (body: unknown) => Promise.resolve(new Response(JSON.stringify(body), { status: 200, headers: { 'content-type': 'application/json' } }))

  it('lists each leftover with what it is, its command, age, memory, folder, session and why it is safe', async () => {
    const f = warned()
    // Its age is read against the clock, so it starts three days and an hour
    // before now: the fixture's fixed start date made this "62d old" two months on.
    f.orphans!.list![1] = { ...f.orphans!.list![1]!, started_at: Date.now() - 73 * 3_600_000, cwd: '/Users/u/dev/caprock', session_id: '2f6c0000-aaaa-bbbb-cccc-000000000001' }
    const r = await strip(f)
    fireEvent.click(r.button)
    const item = await waitFor(() => {
      const el = r.container.querySelector('[data-doctor-row="claude"] [data-leftover="48120"]')
      if (!el) throw new Error('not yet')
      return el
    })
    expect(item.textContent).toContain('Finished Claude session')
    expect(item.textContent).toContain('3d old')
    expect(item.querySelector('[data-leftover-cmd]')!.textContent).toBe('$ claude --session-id 2f6c --api-key [hidden] -p "summarise the logs"')
    expect(item.querySelector('[data-leftover-from]')!.textContent).toBe('in caprock · session 2f6c0000')
    expect(item.querySelector('[data-leftover-advice]')!.textContent).toContain('the session stays in Caprock')
    expect(r.container.querySelector('[data-doctor-row="helpers"] [data-leftover-advice]')!.textContent).toContain('MCP server')
    // One process per row here: its own Stop, no Stop all.
    expect(r.container.querySelector('[data-doctor-row="claude"] [data-row-stop]')).toBeNull()
  })

  it('names the session as the sidebar does when it is still listed', async () => {
    const f = warned()
    f.orphans!.list![1] = { ...f.orphans!.list![1]!, session_id: 's-ended' }
    serve(f)
    const sessions = [{ session_id: 's-ended', name: 'Fix the login page' }] as unknown as Parameters<typeof CaprockFootprint>[0]['sessions']
    const r = render(<CaprockFootprint owner sessions={sessions} />)
    const button = await waitFor(() => {
      const b = r.container.querySelector<HTMLButtonElement>('button[data-caprock-load]')
      if (!b) throw new Error('not yet')
      return b
    })
    fireEvent.click(button)
    await waitFor(() => expect(r.container.querySelector('[data-leftover="48120"] [data-leftover-from]')!.textContent).toBe('session Fix the login page'))
  })

  it('stops one process from its own Stop only after the in-page confirmation, ticked', async () => {
    const f = warned()
    // A process started from Claude Code: "check it" kind, still ticked when picked on its own.
    f.orphans!.list!.push({ pid: 48200, started_at: f.at - 7_200_000, kind: 'claude_child', label: 'node server.js', cmd: 'node server.js', mem_bytes: 50 * 2 ** 20, why: 'Started from a Claude Code session.' })
    f.orphans!.list!.push({ pid: 48201, started_at: f.at - 7_200_000, kind: 'mcp_server', label: 'node mcp.js', cmd: 'node mcp.js', mem_bytes: 10 * 2 ** 20, why: 'An MCP server.' })
    f.orphans!.count = 6
    const r = await strip(f)
    fireEvent.click(r.button)
    const stop = await waitFor(() => {
      const b = r.container.querySelector<HTMLButtonElement>('[data-leftover-stop="48200"]')
      if (!b) throw new Error('not yet')
      return b
    })
    // Two or more in a row: Stop all as well.
    expect(r.container.querySelector('[data-doctor-row="helpers"] [data-row-stop]')!.textContent).toBe('Stop all 3…')
    fireEvent.click(stop)
    expect(stopBodies).toEqual([])
    const confirm = r.container.querySelector('[data-doctor-row="helpers"] [data-stop-confirm]')!
    const picks = [...confirm.querySelectorAll<HTMLInputElement>('[data-stop-pick]')]
    expect(picks.map((p) => [p.getAttribute('data-stop-pick'), p.checked])).toEqual([['48200', true]])
    await act(async () => { fireEvent.click(confirm.querySelector('[data-stop-confirm-yes]')!) })
    await waitFor(() => expect(stopBodies).toHaveLength(1))
    expect(stopBodies[0]).toEqual({ targets: [{ pid: 48200, started_at: f.at - 7_200_000 }] })
  })

  it('shows its own list however much newer the strip\'s figures are', async () => {
    serveList(() => ok({ ...warned(), at: Date.now() - 10 * 60_000 }))
    const r = render(<CaprockFootprint owner />)
    const button = await waitFor(() => {
      const b = r.container.querySelector<HTMLButtonElement>('button[data-caprock-load]')
      if (!b) throw new Error('not yet')
      return b
    })
    fireEvent.click(button)
    await waitFor(() => expect(r.container.querySelector('[data-leftover="48120"]')).not.toBeNull())
    expect(r.container.textContent).not.toContain('Looking for what can be stopped')
    expect(r.container.querySelector('[data-orphan-state]')).toBeNull()
  })

  it('says why when the list cannot be taken, and lists it on Try again', async () => {
    let fail = true
    serveList(() => fail
      ? Promise.resolve(new Response(JSON.stringify({ error: 'scan failed' }), { status: 500, statusText: 'Internal Server Error' }))
      : ok({ ...warned(), at: Date.now() }))
    const r = render(<CaprockFootprint owner />)
    const button = await waitFor(() => {
      const b = r.container.querySelector<HTMLButtonElement>('button[data-caprock-load]')
      if (!b) throw new Error('not yet')
      return b
    })
    fireEvent.click(button)
    const failed = await waitFor(() => {
      const el = r.container.querySelector('[data-orphan-state="failed"]')
      if (!el) throw new Error('not yet')
      return el
    })
    expect(failed.textContent).toContain('Could not list them: scan failed.')
    expect(failed.textContent).toContain('caprock doctor')
    fail = false
    fireEvent.click(failed.querySelector('[data-orphan-retry]')!)
    await waitFor(() => expect(r.container.querySelector('[data-leftover="48120"]')).not.toBeNull())
    expect(r.container.querySelector('[data-orphan-state]')).toBeNull()
  })

  it('takes the count and the list from one check, says when nothing is left, and has the strip ask again', async () => {
    const fetch = serveList(() => ok({ ...healthy(), at: Date.now() }))
    const r = render(<CaprockFootprint owner />)
    const button = await waitFor(() => {
      const b = r.container.querySelector<HTMLButtonElement>('button[data-caprock-load]')
      if (!b) throw new Error('not yet')
      return b
    })
    const stripAsks = () => fetch.mock.calls.filter((c) => String(c[0]).endsWith('/v1/footprint')).length
    await waitFor(() => expect(r.container.querySelector('[data-orphan-figure]')!.textContent).toBe('4 orphans'))
    const before = stripAsks()
    fireEvent.click(button)
    await waitFor(() => expect(r.container.querySelector('[data-orphan-state="none"]')).not.toBeNull())
    expect(r.container.querySelector('[data-orphan-state="none"]')!.textContent).toBe('Nothing left running to stop: the processes counted earlier have exited.')
    // The strip's stale 3 is not drawn as a row: the panel's check found none.
    expect(r.container.querySelector('[data-doctor-row="helpers"]')).toBeNull()
    expect(r.container.querySelector('[data-orphan-summary]')).toBeNull()
    // Its count differed, so the strip asked the daemon again.
    await waitFor(() => expect(stripAsks()).toBeGreaterThan(before))
  })
})
