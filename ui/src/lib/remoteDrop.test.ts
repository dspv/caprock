import { afterEach, describe, expect, it, vi } from 'vitest'
import { DROP_LIMIT, dropProgressText, sendPathsToMachine, sendTreeToMachine, treeOf, treeRefusal, type DropTree } from './remoteDrop'

afterEach(() => { vi.unstubAllGlobals() })

/** A response whose body arrives in the pieces given, as a stream does. */
function streamed(pieces: string[]): Response {
  const enc = new TextEncoder()
  const left = [...pieces]
  // jsdom has no ReadableStream: a reader that hands the pieces over in turn.
  const reader = {
    read: async () => {
      const p = left.shift()
      return p === undefined ? { done: true, value: undefined } : { done: false, value: enc.encode(p) }
    },
  }
  return { ok: true, status: 200, statusText: 'OK', body: { getReader: () => reader } } as unknown as Response
}

const json = (v: unknown, status = 200) => new Response(JSON.stringify(v), { status, headers: { 'Content-Type': 'application/json' } })

describe('sendPathsToMachine (the app native drop)', () => {
  it('asks this daemon to send the paths, reports progress across split lines, and answers the paths there', async () => {
    const fetchMock = vi.fn(async () => streamed([
      '{"total":300,"files":2,"skipped":0}\n{"se',
      'nt":100}\n{"sent":300}\n',
      '{"paths":["/home/me/app/dropped/a.txt","/home/me/app/dropped/assets"]}\n',
    ]))
    vi.stubGlobal('fetch', fetchMock)
    const seen: string[] = []
    const paths = await sendPathsToMachine('abcdefghijklmnop', 's1', ['/Users/me/a.txt', '/Users/me/assets'], (p) => seen.push(dropProgressText(p)))
    expect(paths).toEqual(['/home/me/app/dropped/a.txt', '/home/me/app/dropped/assets'])
    expect(seen).toEqual([
      "Sending 2 files to the session's folder · 0%",
      "Sending 2 files to the session's folder · 33%",
      "Sending 2 files to the session's folder · 100%",
    ])
    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    // Left alone by the machine page's proxy: this daemon's own route.
    expect(url).toBe('/v1/m/abcdefghijklmnop/drop')
    expect(JSON.parse(init.body as string)).toEqual({ session: 's1', paths: ['/Users/me/a.txt', '/Users/me/assets'] })
  })

  it('rejects with the reason the last line gives, update included', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => streamed([
      '{"total":1,"files":1,"skipped":0}\n',
      '{"error":"Win PC runs Caprock 0.224.1, which cannot take dropped files yet: update Caprock on Win PC","status":"update"}\n',
    ])))
    await expect(sendPathsToMachine('abcdefghijklmnop', 's1', ['/a'])).rejects.toThrow('update Caprock on Win PC')
  })

  it('a refusal before anything is sent is the error it names', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json({ error: 'more than 1.0 GB; a drop takes at most 1.0 GB' }, 413)))
    await expect(sendPathsToMachine('abcdefghijklmnop', 's1', ['/a'])).rejects.toMatchObject({ status: 413 })
  })

  it('a stream that ends without paths is a failure, never a hang', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => streamed(['{"total":1,"files":1,"skipped":0}\n'])))
    await expect(sendPathsToMachine('abcdefghijklmnop', 's1', ['/a'])).rejects.toThrow('stopped before it finished')
  })
})

const fileOf = (name: string, bytes: number) => new File([new Uint8Array(bytes)], name)

describe('sendTreeToMachine (a browser drop)', () => {
  it('begins, sends each file in parts in order, finishes, and answers the paths there', async () => {
    const calls: { url: string; method: string; body: unknown }[] = []
    vi.stubGlobal('fetch', vi.fn(async (url: string, init: RequestInit) => {
      const body = init.body ? JSON.parse(init.body as string) : undefined
      calls.push({ url, method: init.method ?? 'GET', body })
      if (url === '/v1/drop') return json({ v: 1, id: 'd1', paths: ['/p/dropped/notes.txt'], chunk: 4 })
      if (url.endsWith('/chunk')) return json({ written: 0 })
      if (url.endsWith('/done')) return json({ paths: ['/p/dropped/notes.txt', '/p/dropped/assets'] })
      return json({}, 500)
    }))
    const tree: DropTree = {
      tops: [{ name: 'notes.txt' }, { name: 'assets', dir: true }],
      files: [{ top: 0, path: '', file: fileOf('notes.txt', 6) }, { top: 1, path: 'a/b.bin', file: fileOf('b.bin', 3) }],
      dirs: [{ top: 1, path: 'a' }],
    }
    const paths = await sendTreeToMachine('s1', tree)
    expect(paths).toEqual(['/p/dropped/notes.txt', '/p/dropped/assets'])
    expect(calls[0]?.body).toEqual({
      v: 1, session: 's1', tops: tree.tops, dirs: tree.dirs,
      files: [{ top: 0, size: 6 }, { top: 1, path: 'a/b.bin', size: 3 }],
    })
    // The part size the computer named (4), never more.
    expect(calls.slice(1, -1).map((c) => [(c.body as { file: number }).file, (c.body as { off: number }).off])).toEqual([[0, 0], [0, 4], [1, 0]])
    expect(calls.at(-1)?.url).toBe('/v1/drop/d1/done')
  })

  it('an older computer, which has no such route, is told to update', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json({ error: 'this device may not do that' }, 403)))
    const tree: DropTree = { tops: [{ name: 'a.txt' }], files: [{ top: 0, path: '', file: fileOf('a.txt', 1) }], dirs: [] }
    await expect(sendTreeToMachine('s1', tree)).rejects.toThrow('update Caprock there')
  })

  it('a part that fails cancels the drop there', async () => {
    const urls: string[] = []
    vi.stubGlobal('fetch', vi.fn(async (url: string, init: RequestInit) => {
      urls.push(`${init.method} ${url}`)
      if (url === '/v1/drop') return json({ v: 1, id: 'd1', paths: ['/p/x'], chunk: 1 << 20 })
      if (url.endsWith('/chunk')) return json({ error: 'cannot write: disk full' }, 500)
      return new Response(null, { status: 204 })
    }))
    const tree: DropTree = { tops: [{ name: 'a.txt' }], files: [{ top: 0, path: '', file: fileOf('a.txt', 1) }], dirs: [] }
    await expect(sendTreeToMachine('s1', tree)).rejects.toMatchObject({ status: 500 })
    await Promise.resolve()
    expect(urls).toContain('DELETE /v1/drop/d1')
  })

  it('refuses over the limit before anything is sent', () => {
    const big = { size: DROP_LIMIT + 1 } as File
    expect(treeRefusal({ tops: [{ name: 'x' }], files: [{ top: 0, path: '', file: big }], dirs: [] })).toContain('at most 1 GB')
    expect(treeRefusal({ tops: [], files: [], dirs: [] })).toBe('nothing to send')
  })
})

describe('treeOf', () => {
  it('walks a dropped folder with its structure, empty folders included', async () => {
    const f = (name: string) => ({ isFile: true, isDirectory: false, name, file: (ok: (f: File) => void) => ok(fileOf(name, 1)) })
    const d = (name: string, kids: unknown[]) => {
      let given = false
      return { isFile: false, isDirectory: true, name, createReader: () => ({ readEntries: (ok: (es: unknown[]) => void) => { ok(given ? [] : kids); given = true } }) }
    }
    const tree = await treeOf([f('notes.txt'), d('assets', [d('a', [f('b.bin')]), d('hollow', [])])] as never, [])
    expect(tree.tops).toEqual([{ name: 'notes.txt' }, { name: 'assets', dir: true }])
    expect(tree.files.map((x) => [x.top, x.path])).toEqual([[0, ''], [1, 'a/b.bin']])
    expect(tree.dirs).toEqual([{ top: 1, path: 'a' }, { top: 1, path: 'hollow' }])
  })

  it('takes plain files when the browser gives no entries', async () => {
    const tree = await treeOf(null, [fileOf('a.png', 2)])
    expect(tree.tops).toEqual([{ name: 'a.png' }])
    expect(tree.files[0]?.path).toBe('')
  })
})
