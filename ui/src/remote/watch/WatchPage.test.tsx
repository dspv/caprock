/** The page a live link opens (ADR-132): words only, whatever the session said. */
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import WatchPage, { Watch, linkTrouble, waitingLine } from './WatchPage'
import type { Watcher, WatchView } from './watcher'

const base: WatchView = { phase: 'watching', name: 'Ana', joining: false, messages: [], more: false, loadingMore: false, link: 'open', problem: '', you: {}, sending: false }
function fake(v: Partial<WatchView>) {
  const view = { ...base, ...v }
  const w = { subscribe: () => () => {}, get: () => view, join: vi.fn().mockResolvedValue(undefined), earlier: vi.fn().mockResolvedValue(undefined), retry: vi.fn(), say: vi.fn().mockResolvedValue(true), answer: vi.fn(), passTo: vi.fn() }
  return w as typeof w & Watcher
}
const at = '2026-12-24T10:00:00Z'
afterEach(cleanup)

describe('the watch page', () => {
  it('a link cut short says so', () => {
    render(<WatchPage />)
    expect(screen.getByRole('heading', { name: 'This link is not whole' })).toBeTruthy()
  })

  it('asks for a name and joins with it', () => {
    const w = fake({ phase: 'name', name: '' })
    render(<Watch w={w} />)
    const go = screen.getByRole('button', { name: 'Watch' })
    expect(go).toHaveProperty('disabled', true)
    fireEvent.change(screen.getByLabelText('Your name'), { target: { value: ' Ana ' } })
    fireEvent.click(go)
    expect(w.join).toHaveBeenCalledWith('Ana')
  })

  it('shows the conversation, who it waits for, and nothing to type into', () => {
    render(<Watch w={fake({
      state: { title: 'Fix the build', health: 'waiting-on-you', waiting: { reason: 'permission', tool: 'Bash', detail: 'make deploy' }, cost_usd: 1.5 },
      messages: [{ id: 1, kind: 'user', text: 'fix it', at }, { id: 2, kind: 'tool', text: 'running `make`', at }, { id: 3, kind: 'assistant', text: 'It was a **flag**.', at }],
    })} />)
    expect(screen.getByRole('heading', { name: 'Fix the build' })).toBeTruthy()
    expect(screen.getByText('Waiting for the owner to allow Bash')).toBeTruthy()
    expect(screen.getByText('make deploy')).toBeTruthy()
    expect(screen.getByText('flag').tagName).toBe('STRONG')
    expect(screen.getByText(/\$1\.50/)).toBeTruthy()
    expect(screen.queryByRole('textbox')).toBeNull()
  })

  it('lets somebody with a right do what the right allows, and no more', () => {
    const waiting = { reason: 'permission', tool: 'Bash', detail: 'make', prompt: 'p1', whole: true }
    const state = { title: 'T', health: 'waiting-on-you', waiting }
    // Suggest: a field, no answer.
    let w = fake({ state, you: { member: true, right: 'suggest', waiting: ['x'] } })
    const { unmount } = render(<Watch w={w} />)
    expect(screen.queryByRole('button', { name: 'Yes, once' })).toBeNull()
    fireEvent.change(screen.getByRole('textbox', { name: 'Suggest a message' }), { target: { value: ' try it ' } })
    fireEvent.click(screen.getByRole('button', { name: 'Suggest' }))
    expect(w.say).toHaveBeenCalledWith('try it')
    expect(screen.getByText('1 suggestion waits for the owner.')).toBeTruthy()
    unmount()
    // Control: answers the question that is shown.
    w = fake({ state, you: { member: true, right: 'control', may_type: true } })
    const two = render(<Watch w={w} />)
    fireEvent.click(screen.getByRole('button', { name: 'Yes, once' }))
    expect(w.answer).toHaveBeenCalledWith('p1', true)
    two.unmount()
    // Part of it hidden: only No. Somebody else drives: nothing.
    const three = render(<Watch w={fake({ state: { ...state, waiting: { ...waiting, whole: false } }, you: { right: 'control', may_type: true } })} />)
    expect(screen.queryByRole('button', { name: 'Yes, once' })).toBeNull()
    expect(screen.getByRole('button', { name: 'No' })).toBeTruthy()
    three.unmount()
    render(<Watch w={fake({ state, you: { right: 'control', driver: 'Bo' } })} />)
    expect(screen.queryByRole('textbox')).toBeNull()
    expect(screen.queryByRole('button', { name: 'No' })).toBeNull()
    expect(screen.getByText(/Bo drives now/)).toBeTruthy()
  })

  it('the driver hands the place to one of the others, or back', () => {
    const w = fake({ you: { right: 'control', may_type: true, driving: true, pass: [{ id: 'v2', name: 'Bo' }] } })
    render(<Watch w={w} />)
    fireEvent.click(screen.getByRole('button', { name: 'Hand over' }))
    expect(w.passTo).toHaveBeenLastCalledWith('')
    fireEvent.change(screen.getByRole('combobox', { name: 'Hand over to' }), { target: { value: 'v2' } })
    fireEvent.click(screen.getByRole('button', { name: 'Hand over' }))
    expect(w.passTo).toHaveBeenLastCalledWith('v2')
  })

  it('markup and script links in the session stay text', () => {
    const evil = '<img src=x onerror=alert(1)> [click](javascript:alert(1)) ![p](https://evil.example/p.png)'
    const { container } = render(<Watch w={fake({ messages: [{ id: 1, kind: 'assistant', text: evil, at }, { id: 2, kind: 'user', text: evil, at }, { id: 3, kind: 'tool', text: evil, at }] })} />)
    expect(container.querySelector('img, script, iframe')).toBeNull()
    for (const a of container.querySelectorAll('a')) expect(a.getAttribute('href')).toMatch(/^https?:/)
  })

  it.each([['stopped', 'Sharing has stopped'], ['expired', 'This link has expired'], ['removed', 'You can’t watch this any more']] as const)('%s', (why, title) => {
    render(<Watch w={fake({ phase: 'ended', why })} />)
    expect(screen.getByRole('heading', { name: title })).toBeTruthy()
  })
})

it('says what is wrong with the connection, and nothing while it is made', () => {
  expect(linkTrouble({ link: 'connecting', problem: '' })).toBe('')
  expect(linkTrouble({ link: 'open', problem: 'lost' })).toBe('')
  expect(linkTrouble({ link: 'offline', problem: 'machine-offline' })).toMatch(/ended, or the computer/)
  expect(linkTrouble({ link: 'offline', problem: 'no-internet' })).toMatch(/offline/)
  expect(waitingLine({ title: '', health: 'done' })).toBe('')
})
