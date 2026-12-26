// The patches of a diff's opened files. The list is asked for every few
// seconds and carries none (GET /v1/sessions/{id}/diff?patch=0): on a branch
// with a few hundred changed files they are megabytes, and only the opened
// files draw them.
import { useEffect, useMemo, useReducer, useRef } from 'react'
import { api, type FileDiff } from './api'

/** Opened at once, this many files are read one by one; more take the whole diff. */
export const ONE_BY_ONE = 6

/** Which writing of a file a patch is of. */
const revOf = (f: FileDiff) => [f.rev ?? '', f.status, f.from ?? '', f.additions, f.deletions].join(' ')

interface Held { rev: string; patch: string }

/** What an opened file without a patch says. */
export const noPatch = (f: FileDiff): string => (f.binary ? 'binary file' : f.patch === undefined ? 'reading…' : 'no patch')

/**
 * The files with the opened ones' patches filled in. A patch is read when its
 * file is opened and again when the file is written, the old one staying on
 * screen meanwhile; a file opened and not read yet has `patch` undefined, one
 * with nothing to show ''. An answer that carries its patches is left as it is.
 */
export function useFilePatches(id: string, files: FileDiff[] | undefined, open: Set<string>): FileDiff[] {
  const held = useRef(new Map<string, Held>())
  const asked = useRef(new Map<string, string>())
  const session = useRef(id)
  const [version, redraw] = useReducer((n: number) => n + 1, 0)
  if (session.current !== id) {
    session.current = id
    held.current = new Map()
    asked.current = new Map()
  }

  useEffect(() => {
    if (!files) return
    const want = files.filter((f) => open.has(f.path) && f.patch === undefined && !f.binary
      && held.current.get(f.path)?.rev !== revOf(f) && asked.current.get(f.path) !== revOf(f))
    if (want.length === 0) return
    for (const f of want) asked.current.set(f.path, revOf(f))
    const mine = held.current
    const settle = (list: FileDiff[], read: (f: FileDiff) => string | undefined, failed: boolean) => {
      if (held.current !== mine) return
      for (const f of list) {
        asked.current.delete(f.path)
        // A failed read keeps the patch on screen; with none, says there is none
        // until the file is written again.
        const patch = read(f) ?? (failed ? mine.get(f.path)?.patch : undefined) ?? ''
        mine.set(f.path, { rev: revOf(f), patch })
      }
      redraw()
    }
    if (want.length > ONE_BY_ONE) {
      api.diffFull(id).then((d) => {
        const by = new Map(d.files.map((f) => [f.path, f.patch]))
        settle(want, (f) => by.get(f.path), false)
      }, () => settle(want, () => undefined, true))
      return
    }
    for (const f of want) {
      api.diffFile(id, f.path, f.from).then((g) => settle([f], () => g.patch, false), () => settle([f], () => undefined, true))
    }
  }, [id, files, open, version])

  return useMemo(() => (files ?? []).map((f) => {
    if (f.patch !== undefined || !open.has(f.path)) return f
    const h = held.current.get(f.path)
    return h ? { ...f, patch: h.patch } : f
    // version: a patch arrived
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }), [files, open, version, id])
}
