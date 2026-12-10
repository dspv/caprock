/**
 * Files and folders dropped on a session that runs on another computer
 * (issue #1346; .ai/21-app.md § Dropping a file, docs/machines.md).
 *
 * Such a session is drawn in a frame (lib/machinepage) whose every `/v1/…`
 * request goes to that computer through this daemon's proxy. A path from
 * this machine means nothing there, so instead of typing it the bytes go to
 * that computer, into the session's own folder under `dropped/`, and the
 * paths that computer answers with are typed — quoted, as a local drop's.
 *
 * Two ways in, one protocol there (internal/api/drop.go):
 *  - the desktop app's native drop has real paths, which this daemon reads
 *    and sends in parts: `POST /v1/m/<id>/drop`, answered as NDJSON progress
 *    (sendPathsToMachine; internal/api/dropsend.go);
 *  - a browser's drop has the bytes, which this page sends in parts itself
 *    through the proxy (sendTreeToMachine).
 * Either way at most DROP_LIMIT and DROP_MAX_FILES, in parts of DROP_PART.
 */
import { ApiError } from '@/lib/api'
import { machineBase } from '@/lib/machinepage'

/** The receiving side's protocol version (drop.go dropVersion). */
export const DROP_VERSION = 1
/** One drop, every file together (drop.go dropLimit). */
export const DROP_LIMIT = 1 << 30
/** Files in one drop (drop.go dropMaxFiles). */
export const DROP_MAX_FILES = 10_000
/** File bytes in one part (dropsend.go dropSendChunk). */
export const DROP_PART = 1 << 20

/** How a drop stands, for the pill over the terminal. */
export interface DropProgress {
  sent: number
  total: number
  files: number
}

/** A refusal that names the side to update. */
const UPDATE_THERE = 'that computer cannot take dropped files yet: update Caprock there'

async function postJSON<T>(path: string, body: unknown, method = 'POST'): Promise<T> {
  const res = await fetch(path, {
    method,
    headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (!res.ok) {
    let b: unknown
    try { b = await res.json() } catch { /* not JSON */ }
    throw new ApiError(res.status, `${res.status} ${res.statusText}`, b)
  }
  return (res.status === 204 ? (undefined as T) : ((await res.json()) as T))
}

/**
 * The native drop: `paths` on this machine, sent by this daemon to `session`
 * on computer `machine`. Resolves to the paths there, one per dropped item;
 * rejects with what went wrong in words (the computer's name and, when one
 * side is too old, which one to update).
 */
export async function sendPathsToMachine(machine: string, session: string, paths: string[], onProgress?: (p: DropProgress) => void): Promise<string[]> {
  const res = await fetch(`${machineBase(machine)}/drop`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/x-ndjson' },
    body: JSON.stringify({ session, paths }),
  })
  if (!res.ok) {
    let b: unknown
    try { b = await res.json() } catch { /* not JSON */ }
    throw new ApiError(res.status, `${res.status} ${res.statusText}`, b)
  }
  const p: DropProgress = { sent: 0, total: 0, files: 0 }
  const out: { paths?: string[] } = {}
  const take = (line: string) => {
    if (!line.trim()) return
    const m = JSON.parse(line) as { total?: number; files?: number; sent?: number; paths?: string[]; error?: string }
    if (typeof m.error === 'string') throw new Error(m.error)
    if (Array.isArray(m.paths)) { out.paths = m.paths; return }
    if (typeof m.total === 'number') { p.total = m.total; p.files = m.files ?? 0 }
    if (typeof m.sent === 'number') p.sent = m.sent
    onProgress?.({ ...p })
  }
  const reader = res.body?.getReader()
  if (!reader) {
    for (const line of (await res.text()).split('\n')) take(line)
  } else {
    const dec = new TextDecoder()
    let buf = ''
    for (;;) {
      const { done, value } = await reader.read()
      if (value) buf += dec.decode(value, { stream: true })
      let nl: number
      while ((nl = buf.indexOf('\n')) >= 0) {
        take(buf.slice(0, nl))
        buf = buf.slice(nl + 1)
      }
      if (done) break
    }
    take(buf)
  }
  if (!out.paths) throw new Error('the drop stopped before it finished')
  return out.paths
}

/** A browser drop, as the receiving side takes it: items, files under them, folders. */
export interface DropTree {
  tops: { name: string; dir?: boolean }[]
  files: { top: number; path: string; file: File }[]
  dirs: { top: number; path: string }[]
}

/** Base64 of bytes, built in slices: one call over a megabyte blows the argument limit. */
export function base64Bytes(buf: Uint8Array): string {
  let bin = ''
  for (let i = 0; i < buf.length; i += 8192) bin += String.fromCharCode(...buf.subarray(i, i + 8192))
  return btoa(bin)
}

/** Why a tree cannot be sent, before anything is: over a limit or empty. */
export function treeRefusal(tree: DropTree): string {
  if (tree.tops.length === 0) return 'nothing to send'
  if (tree.files.length > DROP_MAX_FILES) return `more than ${DROP_MAX_FILES.toLocaleString('en-US')} files: a drop takes at most that many`
  const total = tree.files.reduce((n, f) => n + f.file.size, 0)
  if (total > DROP_LIMIT) return `${(total / (1 << 30)).toFixed(1)} GB: a drop takes at most 1 GB`
  return ''
}

/**
 * A browser drop: the bytes, sent from this page to `session` on the
 * computer this page's proxy reaches (the frame's `/v1/drop` is that
 * computer's). Cancelled there if any part fails.
 */
export async function sendTreeToMachine(session: string, tree: DropTree, onProgress?: (p: DropProgress) => void): Promise<string[]> {
  const why = treeRefusal(tree)
  if (why) throw new Error(why)
  const total = tree.files.reduce((n, f) => n + f.file.size, 0)
  let begun: { v: number; id: string; chunk?: number }
  try {
    begun = await postJSON('/v1/drop', {
      v: DROP_VERSION,
      session,
      tops: tree.tops,
      files: tree.files.map((f) => ({ top: f.top, ...(f.path ? { path: f.path } : {}), size: f.file.size })),
      dirs: tree.dirs,
    })
  } catch (e) {
    // An older Caprock there: its router says 404 or 405, its gate 403.
    if (e instanceof ApiError && [403, 404, 405, 501].includes(e.status) && !(e.body as { v?: number } | undefined)?.v) throw new Error(UPDATE_THERE)
    throw e
  }
  if (begun.v !== DROP_VERSION || !begun.id) throw new Error(UPDATE_THERE)
  const part = Math.min(DROP_PART, begun.chunk && begun.chunk > 0 ? begun.chunk : DROP_PART)
  let sent = 0
  try {
    for (const [i, f] of tree.files.entries()) {
      for (let off = 0; off < f.file.size; off += part) {
        const bytes = new Uint8Array(await f.file.slice(off, off + part).arrayBuffer())
        await postJSON(`/v1/drop/${begun.id}/chunk`, { file: i, off, data: base64Bytes(bytes) })
        sent += bytes.length
        onProgress?.({ sent, total, files: tree.files.length })
      }
    }
    const done = await postJSON<{ paths: string[] }>(`/v1/drop/${begun.id}/done`, {})
    return done.paths
  } catch (e) {
    void postJSON(`/v1/drop/${begun.id}`, undefined, 'DELETE').catch(() => {})
    throw e
  }
}

// What a browser's drop hands over for a folder: entries, read by callback.
interface FsEntry { isFile: boolean; isDirectory: boolean; name: string }
interface FsFileEntry extends FsEntry { file: (ok: (f: File) => void, fail: (e: unknown) => void) => void }
interface FsDirEntry extends FsEntry { createReader: () => { readEntries: (ok: (es: FsEntry[]) => void, fail: (e: unknown) => void) => void } }

/**
 * The entries of a browser drop, taken while the drop event is still being
 * handled — after it, the browser hands over nothing. Null where the browser
 * gives no entries (a paste, an old engine): the files then go as files.
 */
export function dropEntries(dt: DataTransfer | null): FsEntry[] | null {
  const items = dt?.items
  if (!items || items.length === 0) return null
  const out: FsEntry[] = []
  for (const it of Array.from(items)) {
    const e = (it as DataTransferItem & { webkitGetAsEntry?: () => FsEntry | null }).webkitGetAsEntry?.()
    if (e) out.push(e)
  }
  return out.length > 0 ? out : null
}

/** A tree from a browser drop's entries, folders walked; or from plain files. */
export async function treeOf(entries: FsEntry[] | null, files: File[]): Promise<DropTree> {
  const tree: DropTree = { tops: [], files: [], dirs: [] }
  if (!entries) {
    for (const f of files) tree.files.push({ top: tree.tops.push({ name: f.name }) - 1, path: '', file: f })
    return tree
  }
  const fileOf = (e: FsEntry) => new Promise<File>((ok, fail) => (e as FsFileEntry).file(ok, fail))
  const list = async (e: FsEntry): Promise<FsEntry[]> => {
    const reader = (e as FsDirEntry).createReader()
    const all: FsEntry[] = []
    // readEntries hands over a batch at a time, then an empty one.
    for (;;) {
      const batch = await new Promise<FsEntry[]>((ok, fail) => reader.readEntries(ok, fail))
      if (batch.length === 0) return all
      all.push(...batch)
    }
  }
  const walk = async (top: number, dir: FsEntry, prefix: string) => {
    for (const e of await list(dir)) {
      const path = prefix ? `${prefix}/${e.name}` : e.name
      if (e.isDirectory) {
        tree.dirs.push({ top, path })
        await walk(top, e, path)
      } else if (e.isFile) {
        tree.files.push({ top, path, file: await fileOf(e) })
      }
      if (tree.files.length > DROP_MAX_FILES) return
    }
  }
  for (const e of entries) {
    if (e.isDirectory) {
      const top = tree.tops.push({ name: e.name, dir: true }) - 1
      await walk(top, e, '')
    } else if (e.isFile) {
      tree.files.push({ top: tree.tops.push({ name: e.name }) - 1, path: '', file: await fileOf(e) })
    }
  }
  return tree
}

/** "Sending 3 files to the session's folder · 42%" — the pill's words. */
export function dropProgressText(p: DropProgress): string {
  const what = p.files === 1 ? '1 file' : `${p.files.toLocaleString('en-US')} files`
  const pct = p.total > 0 ? Math.floor((p.sent / p.total) * 100) : 0
  return `Sending ${what} to the session's folder · ${pct}%`
}

/**
 * The pill over the terminal while a drop is sent: drawn where "Copied"
 * shows (lib/xtermInput flashCopied), in its look, and kept until the drop
 * ends. Returns a setter for its words and a remover.
 */
export function dropPill(el: HTMLElement | undefined): { set: (text: string) => void; done: () => void } {
  const host = el?.parentElement
  if (!host) return { set: () => {}, done: () => {} }
  host.querySelector('[data-drop-progress]')?.remove()
  const pill = document.createElement('div')
  pill.setAttribute('data-drop-progress', '')
  pill.setAttribute('role', 'status')
  pill.textContent = 'Sending to the session\'s folder…'
  pill.style.cssText = 'position:absolute;top:10px;right:14px;z-index:20;padding:5px 10px;border-radius:8px;font:600 12.5px var(--font-sans,system-ui);color:#1b1b1a;background:var(--color-accent,#feb157);box-shadow:0 6px 18px -8px rgba(0,0,0,.6);pointer-events:none'
  if (getComputedStyle(host).position === 'static') host.style.position = 'relative'
  host.appendChild(pill)
  return { set: (text) => { pill.textContent = text }, done: () => pill.remove() }
}
