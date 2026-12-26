import { act, renderHook, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { FileDiff } from './api'

const diffFile = vi.fn()
const diffFull = vi.fn()
vi.mock('./api', () => ({ api: { diffFile: (...a: unknown[]) => diffFile(...a), diffFull: (...a: unknown[]) => diffFull(...a) } }))
const { ONE_BY_ONE, noPatch, useFilePatches } = await import('./filePatches')

const file = (path: string, over: Partial<FileDiff> = {}): FileDiff => ({ path, status: 'modified', additions: 1, deletions: 0, rev: 'r1', ...over })
const show = (files: FileDiff[], open: string[]) =>
  renderHook((p: { id: string; files: FileDiff[]; open: Set<string> }) => useFilePatches(p.id, p.files, p.open), { initialProps: { id: 's', files, open: new Set(open) } })

describe('useFilePatches', () => {
  beforeEach(() => {
    diffFile.mockReset().mockImplementation((_id: string, path: string) => Promise.resolve(file(path, { patch: `+in ${path}` })))
    diffFull.mockReset()
  })

  it('reads a patch when its file is opened, and only then', async () => {
    const files = [file('a'), file('b', { status: 'renamed', from: 'old' })]
    const h = show(files, [])
    expect(diffFile).not.toHaveBeenCalled()
    h.rerender({ id: 's', files, open: new Set(['b']) })
    expect(noPatch(h.result.current[1]!)).toBe('reading…')
    await waitFor(() => expect(h.result.current[1]!.patch).toBe('+in b'))
    expect(diffFile.mock.calls).toEqual([['s', 'b', 'old']])
    // The same list again, as the poll brings it: nothing is asked.
    h.rerender({ id: 's', files: files.map((f) => ({ ...f })), open: new Set(['b']) })
    expect(h.result.current[1]!.patch).toBe('+in b')
    expect(diffFile).toHaveBeenCalledTimes(1)
  })

  it('reads it again once the file is written, the old one staying meanwhile', async () => {
    const h = show([file('a')], ['a'])
    await waitFor(() => expect(h.result.current[0]!.patch).toBe('+in a'))
    let answer: (f: FileDiff) => void = () => {}
    diffFile.mockImplementation(() => new Promise((r) => { answer = r }))
    h.rerender({ id: 's', files: [file('a', { rev: 'r2' })], open: new Set(['a']) })
    expect(h.result.current[0]!.patch).toBe('+in a')
    await act(async () => answer(file('a', { patch: '+newer' })))
    expect(h.result.current[0]!.patch).toBe('+newer')
    expect(diffFile).toHaveBeenCalledTimes(2)
  })

  it('opens many at once with one read', async () => {
    const files = Array.from({ length: ONE_BY_ONE + 1 }, (_, i) => file(`f${i}`))
    diffFull.mockResolvedValue({ files: files.map((f) => ({ ...f, patch: `+${f.path}` })) })
    const h = show(files, files.map((f) => f.path))
    await waitFor(() => expect(h.result.current[0]!.patch).toBe('+f0'))
    expect(diffFull).toHaveBeenCalledTimes(1)
    expect(diffFile).not.toHaveBeenCalled()
  })

  it('says there is no patch when the read fails, without asking over and over', async () => {
    diffFile.mockRejectedValue(new Error('gone'))
    const h = show([file('a')], ['a'])
    await waitFor(() => expect(noPatch(h.result.current[0]!)).toBe('no patch'))
    expect(diffFile).toHaveBeenCalledTimes(1)
  })

  it('leaves an answer that has its patches alone, and forgets another session', async () => {
    const h = show([file('a', { patch: '+here' })], ['a'])
    expect(h.result.current[0]!.patch).toBe('+here')
    expect(diffFile).not.toHaveBeenCalled()
    h.rerender({ id: 's', files: [file('b')], open: new Set(['b']) })
    await waitFor(() => expect(h.result.current[0]!.patch).toBe('+in b'))
    h.rerender({ id: 't', files: [file('b')], open: new Set(['b']) })
    expect(h.result.current[0]!.patch).toBeUndefined()
    await waitFor(() => expect(h.result.current[0]!.patch).toBe('+in b'))
    expect(diffFile).toHaveBeenLastCalledWith('t', 'b', undefined)
  })
})
