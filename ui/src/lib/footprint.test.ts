/**
 * *Copy report* prints what `caprock doctor` prints: both are pinned to one
 * fixture, testdata/footprint/doctor.{json,txt}, which cmd/caprock's
 * TestDoctorTextMatchesFixture writes and checks from the Go side.
 */
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import { cleanupList, doctorHeadline, doctorRows, fmtBytes, folderName, footprintText, goBytes, isTestCopy, orphanFigure, plainName, safeToStop, startedFrom, stopAdvice, topReaderFact, warnings, withTimeout, type Footprint, type Orphan } from './footprint'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const fixture = (name: string) => readFileSync(join(repo, 'testdata', 'footprint', name), 'utf8')

let tz: string | undefined
beforeAll(() => { tz = process.env.TZ; process.env.TZ = 'UTC' }) // the fixture's times are UTC, as the Go test reads them
afterAll(() => { if (tz === undefined) delete process.env.TZ; else process.env.TZ = tz })

describe('the doctor report', () => {
  it('is the text caprock doctor prints, line for line', () => {
    const f = JSON.parse(fixture('doctor.json')) as Footprint
    expect(footprintText(f)).toBe(fixture('doctor.txt').replace(/\r\n/g, '\n'))
  })

  it('says a daemon that is not running, and leaves out what only a daemon knows', () => {
    const f = JSON.parse(fixture('doctor.json')) as Footprint
    const off: Footprint = { ...f, daemon_running: false, disk_io: undefined, actions: [] }
    const text = footprintText(off)
    expect(text).toContain('daemon          not running')
    expect(text).toContain('(CPU needs two samples; with no daemon it is not measured)')
    expect(text).not.toContain("The daemon's disk I/O")
    expect(text).not.toContain('Done on its own')
  })
})

describe('sizes', () => {
  it('prints sizes as daemon.Bytes does in the report, and down to kilobytes on screen', () => {
    expect(goBytes(2_315_255_808)).toBe('2.2 GB')
    expect(goBytes(12 * 2 ** 30)).toBe('12.0 GB')
    expect(goBytes(419_840)).toBe('410 KB')
    expect(goBytes(512)).toBe('512 B')
    expect(fmtBytes(12 * 2 ** 30)).toBe('12 GB')
    expect(fmtBytes(5000)).toBe('5 KB')
  })
})

describe('the doctor in plain words', () => {
  const f = () => JSON.parse(fixture('doctor.json')) as Footprint

  it('says one line: all good with the memory, else that Caprock uses more than it should', () => {
    expect(doctorHeadline(f())).toEqual({ ok: false, text: 'Needs attention' })
    expect(doctorHeadline({ ...f(), verdicts: [{ level: 'ok', code: 'ok', text: 'Nothing here looks wrong.' }] })).toEqual({ ok: true, text: 'All good' })
    expect(doctorHeadline({ ...f(), verdicts: [{ level: 'warn', code: 'daemon_not_running', text: 'x' }] }).text).toBe('Caprock is not running')
  })

  it('groups the problems into rows a person reads, problems first', () => {
    const rows = doctorRows(f())
    expect(rows.map((r) => [r.key, r.title, r.count, r.warn])).toEqual([
      ['copies', 'Test copies of Caprock', 1, true],
      ['terminals', 'Unused Caprock terminals', 1, true],
      ['claude', 'Leftover Claude sessions', 1, true],
      ['codex', 'Leftover Codex sessions', 1, true],
      ['helpers', 'Leftover helpers', 1, true],
      ['reads', 'Disk reads', undefined, true],
    ])
    const reads = rows.find((r) => r.key === 'reads')!
    expect(reads.reason).toBe('Caprock re-reads its own history for the open window. Safe for the disk, costs a little battery.')
    expect(reads.help).toBe('Nothing to do: it almost stops when the window is minimized.')
    expect(reads.action).toBeUndefined()
    expect(reads.value).toBe('1.6 GB / hour')
    // Details: facts not said above, never the daemon's sentence again.
    expect(reads.facts).toEqual(['1.6 GB in the last hour (usual: under 500 MB an hour)', 'A fix that reads less is on the way'])
    expect(rows[0]!.facts).toEqual(['Caprock never stops another copy on its own'])
    expect(rows.find((r) => r.key === 'terminals')!.facts).toEqual(['11 of 26 terminal holders unused', 'All terminal holders together: 260 MB'])
    expect(rows.find((r) => r.key === 'helpers')!.facts).toEqual(['Caprock never stops these on its own', 'From a terminal: caprock doctor --stop <pid>'])
    for (const r of rows) for (const x of r.facts ?? []) expect(r.reason).not.toContain(x)
  })

  it('names what read the most under Disk reads, from by_source (variant A, 2026-11-29)', () => {
    const base = f()
    const io = { ...base.disk_io!, last_hour: { read_bytes: 3.8 * 2 ** 30, write_bytes: 0, seconds: 17 * 60 }, by_source: [
      { source: 'cursor database', read_bytes: 410 * 2 ** 20, ops: 12 },
      { source: 'sql store.scanEventParts', read_bytes: 300 * 2 ** 20, ops: 900 },
    ] }
    const reads = doctorRows({ ...base, disk_io: io }).find((r) => r.key === 'reads')!
    expect(reads.value).toBe('3.8 GB / 17 min')
    expect(reads.facts).toEqual(['3.8 GB in 17 min (usual: under 500 MB an hour)', 'Most of it: Cursor database, 410 MB', 'A fix that reads less is on the way'])
    expect(topReaderFact([{ source: 'sql store.LastPermissionMode', read_bytes: 7.4 * 2 ** 30, ops: 1 }])).toBe("Most of it: Caprock's history (store.LastPermissionMode), 7.4 GB")
    expect(topReaderFact([{ source: 'transcripts claude: scan', read_bytes: 2 ** 20, ops: 1 }])).toBe('Most of it: Claude transcripts (scan), 1 MB')
    expect(topReaderFact([{ source: 'paging (no read running)', read_bytes: 2 ** 30, ops: 0 }])).toMatch(/^Most of it \(1(\.0)? GB\): the system paging Caprock back into memory/)
    expect(topReaderFact([{ source: 'unattributed', read_bytes: 2 ** 20, ops: 0 }])).toBe('Most of it (1 MB): read while nothing Caprock counts was running')
    // Nothing counted, or the top row the sum of the rest: no bullet.
    expect(topReaderFact([{ source: 'other sources', read_bytes: 2 ** 30, ops: 1 }])).toBeUndefined()
    expect(topReaderFact([{ source: 'cursor database', read_bytes: 0, ops: 1 }])).toBeUndefined()
    expect(topReaderFact(undefined)).toBeUndefined()
  })

  it('says what the disk reads mean, and what can be done (owner, 2026-11-20)', () => {
    const base = f()
    const calm = doctorRows({ ...base, verdicts: (base.verdicts ?? []).filter((v) => v.code !== 'disk_reads_high') }).find((r) => r.key === 'reads')!
    expect([calm.reason, calm.help, calm.warn, calm.facts]).toEqual(['Normal for Caprock.', undefined, false, undefined])
    // The CLI's Verdict line, which the report prints, says the same.
    expect(footprintText(base)).toContain('Caprock re-reading its own history for the open window. Harmless to the disk; it costs a little battery and CPU. Nothing to do: it nearly stops while the window is minimized')
  })

  it('never makes a row of the history, at any size (owner, 2026-11-22)', () => {
    const base = f()
    for (const db of [0, 2.1 * 2 ** 30, 300 * 2 ** 30]) {
      const big = { ...base, disk: { ...base.disk, database_bytes: db } }
      expect(doctorRows(big).map((r) => r.key)).not.toContain('database')
      expect(doctorRows(big).map((r) => r.key)).not.toContain('disk')
    }
    // An older daemon's database_large is not a warning here.
    const old = { ...base, verdicts: [{ level: 'warn' as const, code: 'database_large', text: 'The history database is 2.1 GB (over 2.0 GB).' }] }
    expect(warnings(old)).toEqual([])
    expect(doctorHeadline(old)).toEqual({ ok: true, text: 'All good' })
    expect(doctorRows(old).map((r) => r.key)).not.toContain('database_large')
  })

  it('a nearly full disk names the history, kept on purpose, and points to Storage', () => {
    const base = f()
    const low = {
      ...base,
      disk: { ...base.disk, volume_free_bytes: 3 * 2 ** 30, volume_total_bytes: 460 * 2 ** 30 },
      verdicts: [{ level: 'warn' as const, code: 'disk_low', text: "The disk that holds Caprock's data has 3.0 GB free …" }],
    }
    const row = doctorRows(low).find((r) => r.key === 'disk')!
    expect([row.title, row.value, row.warn]).toEqual(['Disk is nearly full', '3.0 GB free', true])
    expect(row.reason).toBe("3.0 GB free of 460 GB on the disk that holds Caprock's data.")
    expect(row.help).toBe("Caprock's largest item there is its history, 2.0 GB, kept on purpose.")
    expect(row.facts).toEqual(['The history holds every session, for spend, search and 2nd Brain', 'Caprock warns under 5.0 GB free'])
    expect(row.action).toEqual({ key: 'storage', label: 'Storage settings' })
    expect(`${row.reason} ${row.help}`).not.toMatch(/delete|retention/i)
    // Pastes bigger than the history: not "largest".
    const pastes = { ...low, disk: { ...low.disk, pastes_bytes: 10 * 2 ** 30 } }
    expect(doctorRows(pastes).find((r) => r.key === 'disk')!.help).toBe("Caprock's history there is 2.0 GB, kept on purpose.")
    // The report says the volume on the Disk heading.
    expect(footprintText(base)).toContain('Disk (2.2 GB in the data directory; 120.0 GB free of 460.4 GB on its disk)')
  })

  it('names agent work: worktrees, scratchpads, temporary folders', () => {
    expect(startedFrom('/Users/me/dev/caprock/.claude/worktrees/phone-end/bin/caprock')).toBe('worktree phone-end')
    expect(startedFrom(undefined, '/private/tmp/claude-501/x/scratchpad/caprock-triage/data')).toBe('agent scratchpad caprock-triage')
    expect(startedFrom('/private/var/folders/7h/xt/T/caprock-rich.0uYO/bin/caprock')).toBe('a temporary folder')
    expect(startedFrom('/Users/me/.claude/jobs/0f3a9c1e-77b2-4f/tmp/caprock')).toBe('agent job 0f3a9c1e')
    expect(isTestCopy({ exe: '/Users/me/.claude/jobs/0f3a9c1e-77b2-4f/tmp/caprock' })).toBe(true)
    expect(startedFrom('/opt/homebrew/bin/caprock')).toBeUndefined()
    expect(isTestCopy({ exe: '/opt/homebrew/bin/caprock', data_dir: '/Users/me/.caprock' })).toBe(false)
  })

  it('ticks only what is safe to stop', () => {
    const o = (x: Partial<Orphan>): Orphan => ({ pid: 1, started_at: 1, kind: 'claude', label: 'x', mem_bytes: 1, why: '', ...x })
    expect(safeToStop(o({ kind: 'caprock_daemon', data_dir: '/tmp/stand' }))).toBe(true)
    expect(safeToStop(o({ kind: 'caprock_daemon', data_dir: '/Users/me/.caprock-work', exe: '/opt/homebrew/bin/caprock' }))).toBe(false)
    expect(safeToStop(o({ kind: 'caprock_holder', auto: true }))).toBe(true)
    expect(safeToStop(o({ kind: 'caprock_holder' }))).toBe(false)
    expect(safeToStop(o({ kind: 'caprock_other', exe: '/Applications/Caprock Mail.app/Contents/MacOS/caprock-mail' }))).toBe(false)
    expect(safeToStop(o({ kind: 'claude_child' }))).toBe(true)
    expect(safeToStop(o({ kind: 'codex' }))).toBe(true)
    // An old install's terminal holds a session this Caprock still lists: never ticked.
    expect(safeToStop(o({ kind: 'caprock_old_holder', auto: true }))).toBe(false)
    // The fixture's holder runs claude: listed for Clean up, not ticked.
    const all = cleanupList(doctorRows(f()))
    expect(all.map((x) => x.pid)).toEqual([34399, 48120, 48160, 48133])
    expect(all.filter(safeToStop).map((x) => x.pid)).toEqual([48120, 48160, 48133])
  })

  it('says an old install\'s terminals as a row of their own, never a warning', () => {
    const base = f()
    const old: Orphan = { pid: 34400, started_at: 1, kind: 'caprock_old_holder', label: 'caprock pty-host', exe: '/opt/homebrew/bin/caprock', mem_bytes: 2 ** 20, why: 'x' }
    const rows = doctorRows({ ...base, orphans: { ...base.orphans!, list: [...base.orphans!.list!, old] } })
    const row = rows.find((r) => r.key === 'old-terminals')!
    expect([row.title, row.count, row.warn, row.stoppable.map((x) => x.pid)]).toEqual(['Older install sessions', 1, false, [34400]])
    expect(plainName(old)).toBe('Terminal from an older Caprock install')
  })

  it('puts the orphans in one figure', () => {
    expect(orphanFigure(f().orphans)).toBe('Orphans: 4 · 325 MB')
    expect(orphanFigure(f().orphans, true)).toBe('4 orphans')
    expect(orphanFigure({ ...f().orphans!, count: 1, mem_bytes: undefined }, true)).toBe('1 orphan')
    expect(orphanFigure({ ...f().orphans!, count: 0 })).toBeUndefined()
    expect(orphanFigure(undefined)).toBeUndefined()
  })
})

describe('the leftover list (2026-12-12: it said "Looking…" for hours)', () => {
  const o = (kind: string): Orphan => ({ pid: 1, started_at: 1, kind, label: kind, mem_bytes: 0, why: 'the daemon says' })

  it('says, per kind, why stopping is safe or worth a look', () => {
    expect(stopAdvice(o('caprock_other'))).toContain('parent has exited')
    expect(stopAdvice(o('caprock_other'))).toContain('Safe to stop')
    expect(stopAdvice(o('claude'))).toContain('the session stays in Caprock')
    expect(stopAdvice(o('codex'))).toContain('A Codex process')
    expect(stopAdvice(o('mcp_server'))).toContain('Safe to stop')
    expect(stopAdvice(o('claude_child'))).toContain('stop it only if you do not need it')
    expect(stopAdvice(o('something_new'))).toBe('the daemon says')
  })

  it('names a folder as a person does', () => {
    expect(folderName('/Users/u/dev/caprock')).toBe('caprock')
    expect(folderName('/Users/u/dev/caprock/')).toBe('caprock')
    expect(folderName('C:\\Users\\u\\dev\\app')).toBe('app')
    expect(folderName(undefined)).toBeUndefined()
  })

  it('no longer says "Looking at them now" in the row itself: the panel says what the check is doing', () => {
    const fp = JSON.parse(fixture('doctor.json')) as Footprint
    fp.orphans = { ...fp.orphans!, scanned: false, list: [] }
    const row = doctorRows(fp).find((r) => r.title === 'Leftover processes')!
    expect(row.count).toBe(3)
    expect(row.reason).toBe('Left running by finished sessions.')
  })

  it('gives up on a request with no answer, aborting it, so the next poll can ask', async () => {
    vi.useFakeTimers()
    try {
      let aborted = false
      const p = withTimeout((signal) => new Promise<never>(() => { signal.addEventListener('abort', () => { aborted = true }) }), 60_000)
      const failed = expect(p).rejects.toThrow('no answer in 60 s')
      await vi.advanceTimersByTimeAsync(60_000)
      await failed
      expect(aborted).toBe(true)
    } finally {
      vi.useRealTimers()
    }
  })

  it('passes an answer and an error through untouched', async () => {
    await expect(withTimeout(() => Promise.resolve(7), 1_000)).resolves.toBe(7)
    await expect(withTimeout(() => Promise.reject(new Error('500 Internal Server Error')), 1_000)).rejects.toThrow('500 Internal Server Error')
  })
})
