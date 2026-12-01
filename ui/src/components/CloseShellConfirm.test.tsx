import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { SessionResources } from '@/lib/resources'

const h = vi.hoisted(() => ({ res: new Map<string, SessionResources>() }))

vi.mock('@/lib/resources', async (orig) => {
  const actual = await orig<typeof import('@/lib/resources')>()
  return { ...actual, useSessionResources: (id: string | undefined) => (id ? h.res.get(id) : undefined) }
})

import { CloseAgentChoice, CloseShellConfirm, KEEP_KEY, STOP_KEY } from './CloseShellConfirm'
import { keys } from '@/lib/appkeys'

const MB = 2 ** 20
const tree = (id: string, top: [string, number][]): SessionResources => ({
  session_id: id, pid: 1, cpu_pct: 0, mem_bytes: 0, procs: top.length, warm: true, hot: false,
  top: top.map(([name, mb], i) => ({ pid: 100 + i, name, cpu_pct: 0, mem_bytes: mb * MB })),
})

function setPlatform(p: string) {
  Object.defineProperty(navigator, 'platform', { value: p, configurable: true })
}

afterEach(() => { cleanup(); h.res.clear(); setPlatform('MacIntel') })

const claudeIn = [{ sessionId: 'sh1', name: 'Shell 1', program: 'claude', agent: 'Fix the login page' }]

// Owner, 2026-11-20 (translated): the red button's text was hard to see, the
// keys were missing, and it did not say what a stop would end.
describe('the question before closing a busy shell', () => {
  it('names the agent session running there and lists what runs, with memory', () => {
    setPlatform('MacIntel')
    h.res.set('sh1', tree('sh1', [['claude', 260], ['caprock', 11], ['zsh', 3]]))
    render(<CloseShellConfirm busy={claudeIn} onStop={() => {}} onKeep={() => {}} onCancel={() => {}} />)
    expect(screen.getByText('“Fix the login page” is running in Shell 1. Close and stop it?')).toBeInTheDocument()
    const procs = [...document.querySelectorAll('[data-running-proc]')].map((e) => e.textContent)
    expect(procs).toEqual(['claude — “Fix the login page” 260 MB', ' · caprock 11 MB', ' · zsh 3 MB'])
    expect(document.querySelector('[data-running-here]')).toHaveTextContent(/^Running here: /)
  })

  it('lists the program the shell runs first, even when the shell itself is heavier', () => {
    setPlatform('Linux x86_64')
    h.res.set('sh1', tree('sh1', [['bash', 4], ['claude', 2]]))
    render(<CloseShellConfirm busy={claudeIn} onStop={() => {}} onKeep={() => {}} onCancel={() => {}} />)
    const procs = [...document.querySelectorAll('[data-running-proc]')].map((e) => e.textContent)
    expect(procs).toEqual(['claude — “Fix the login page” 2 MB', ' · bash 4 MB'])
  })

  it('says nothing about processes before the meter has a sample', () => {
    render(<CloseShellConfirm busy={[{ sessionId: 'sh1', name: 'Shell 1', program: 'npm' }]} onStop={() => {}} onKeep={() => {}} onCancel={() => {}} />)
    expect(screen.getByText('Shell 1 is running npm. Close and stop it?')).toBeInTheDocument()
    expect(document.querySelectorAll('[data-running-proc]')).toHaveLength(0)
  })

  it('keeps running by default: filled, in focus, Enter; Stop is ⌘Enter and Cancel Esc', () => {
    setPlatform('MacIntel')
    const onStop = vi.fn(), onKeep = vi.fn(), onCancel = vi.fn()
    render(<CloseShellConfirm busy={claudeIn} onStop={onStop} onKeep={onKeep} onCancel={onCancel} />)
    const keep = screen.getByRole('button', { name: /Keep running, close tab/ })
    const stop = screen.getByRole('button', { name: /Stop and close/ })
    expect(keep).toHaveFocus()
    expect(keep).toHaveAttribute('aria-keyshortcuts', 'Enter')
    expect(keep.querySelector('[data-key-chip]')).toHaveTextContent('↩')
    expect(stop).toHaveAttribute('aria-keyshortcuts', 'Meta+Enter')
    expect(stop.querySelector('[data-key-chip]')).toHaveTextContent('⌘↩')
    expect(screen.getByRole('button', { name: /Cancel/ }).querySelector('[data-key-chip]')).toHaveTextContent('Esc')
    fireEvent.keyDown(keep, { key: 'Enter', metaKey: true })
    expect(onStop).toHaveBeenCalledTimes(1)
    expect(onKeep).not.toHaveBeenCalled()
    fireEvent.keyDown(window, { key: 'Escape' })
    expect(onCancel).toHaveBeenCalled()
  })

  it('spells and takes Stop’s key as Windows and Linux do: Ctrl+Enter', () => {
    for (const p of ['Win32', 'Linux x86_64']) {
      setPlatform(p)
      const onStop = vi.fn()
      render(<CloseShellConfirm busy={claudeIn} onStop={onStop} onKeep={() => {}} onCancel={() => {}} />)
      const stop = screen.getByRole('button', { name: /Stop and close/ })
      expect(keys(STOP_KEY, false)).toBe('Ctrl+Enter')
      expect(keys(KEEP_KEY, false)).toBe('Enter')
      expect(stop.querySelector('[data-key-chip]')).toHaveTextContent('Ctrl+Enter')
      expect(stop).toHaveAttribute('aria-keyshortcuts', 'Control+Enter')
      expect(screen.getByRole('button', { name: /Keep running/ }).querySelector('[data-key-chip]')).toHaveTextContent('Enter')
      // ⌘ is not the chord there.
      fireEvent.keyDown(window, { key: 'Enter', metaKey: true })
      expect(onStop).not.toHaveBeenCalled()
      fireEvent.keyDown(window, { key: 'Enter', ctrlKey: true })
      expect(onStop).toHaveBeenCalledTimes(1)
      cleanup()
    }
  })

  it('draws Stop as the app’s danger button, its label in the on-danger ink, never white', () => {
    render(<CloseShellConfirm busy={claudeIn} onStop={() => {}} onKeep={() => {}} onCancel={() => {}} />)
    const stop = screen.getByRole('button', { name: /Stop and close/ })
    expect(stop.className).toContain('bg-danger')
    expect(stop.className).toContain('text-on-danger')
    expect(stop.className).not.toContain('text-white')
    expect(stop.className).not.toMatch(/(^|\s)opacity-/)
    expect(stop.querySelector('[data-key-chip]')!.className).toContain('text-on-danger')
  })

  it('lists each shell by name when a project closes several', () => {
    h.res.set('sh1', tree('sh1', [['claude', 260]]))
    h.res.set('sh2', tree('sh2', [['npm', 80], ['node', 120]]))
    render(<CloseShellConfirm project="alpha" busy={[...claudeIn, { sessionId: 'sh2', name: 'Shell 2', program: 'npm' }]} onStop={() => {}} onKeep={() => {}} onCancel={() => {}} />)
    expect(screen.getByText('alpha: Shell 1 is running claude (“Fix the login page”), Shell 2 is running npm. Stop them and close?')).toBeInTheDocument()
    const rows = [...document.querySelectorAll('[data-running-here] li')].map((e) => e.textContent)
    expect(rows).toEqual(['Shell 1: claude — “Fix the login page” 260 MB', 'Shell 2: npm 80 MB · node 120 MB'])
  })
})

// Owner, 2026-12-01 (translated): "noticeable keyboard shortcuts" on the
// question before closing a working agent's tab.
describe('the question before closing a working agent’s tab, by key', () => {
  const PLATFORMS = [
    { platform: 'MacIntel', keep: '↩', stop: '⌘⌫', stopAria: 'Meta+Backspace', press: { metaKey: true }, other: { ctrlKey: true } },
    { platform: 'Win32', keep: 'Enter', stop: 'Ctrl+Backspace', stopAria: 'Control+Backspace', press: { ctrlKey: true }, other: { metaKey: true } },
    { platform: 'Linux x86_64', keep: 'Enter', stop: 'Ctrl+Backspace', stopAria: 'Control+Backspace', press: { ctrlKey: true }, other: { metaKey: true } },
  ]
  const setup = () => {
    const onKeep = vi.fn(), onEnd = vi.fn(), onCancel = vi.fn()
    render(<CloseAgentChoice title="Fix it" many={false} onKeep={onKeep} onEnd={onEnd} onCancel={onCancel} />)
    const sheet = screen.getByRole('dialog', { name: "Close an agent's tab" })
    const keep = screen.getByRole('button', { name: 'Keep it running' })
    const stop = screen.getByRole('button', { name: 'Stop it' })
    return { onKeep, onEnd, onCancel, sheet, keep, stop }
  }

  for (const p of PLATFORMS) {
    it(`shows each key as ${p.platform} spells it, on its button and beside the ×`, () => {
      setPlatform(p.platform)
      const { sheet, keep, stop } = setup()
      expect(keep.querySelector('[data-key-chip]')).toHaveTextContent(new RegExp(`^${p.keep}$`))
      expect(stop.querySelector('[data-key-chip]')).toHaveTextContent(new RegExp(`^${p.stop.replace('+', '\\+')}$`))
      expect(keep).toHaveAttribute('aria-keyshortcuts', 'Enter')
      expect(stop).toHaveAttribute('aria-keyshortcuts', p.stopAria)
      // Esc beside the ×, in the corner.
      expect(sheet.querySelector('[data-sheet-close-key] [data-key-chip]')).toHaveTextContent(/^Esc$/)
      expect(sheet.querySelector('[data-sheet-close-key] [data-dialog-close]')).not.toBeNull()
      // The chips are not part of the buttons' names; the sub-captions stay.
      expect(keep).toHaveAccessibleDescription('It works on in the background.')
      expect(stop).toHaveAccessibleDescription('Continue later from History.')
      // Keep is the filled one, its chip drawn as the primary button's.
      expect(keep.querySelector('[data-key-chip]')!.className).toContain('text-accent')
      expect(keep).toHaveFocus()
    })

    it(`on ${p.platform}: Enter keeps, ${p.stop} stops, Esc cancels, each exactly once`, () => {
      setPlatform(p.platform)
      let s = setup()
      fireEvent.keyDown(s.keep, { key: 'Enter' })
      expect(s.onKeep).toHaveBeenCalledTimes(1)
      expect(s.onEnd).not.toHaveBeenCalled()
      expect(s.onCancel).not.toHaveBeenCalled()
      cleanup()

      s = setup()
      // The other OS's chord, and Backspace alone, do nothing.
      fireEvent.keyDown(s.keep, { key: 'Backspace', ...p.other })
      fireEvent.keyDown(s.keep, { key: 'Backspace' })
      fireEvent.keyDown(s.keep, { key: 'Backspace', ...p.press, shiftKey: true })
      expect(s.onEnd).not.toHaveBeenCalled()
      const ev = fireEvent.keyDown(s.keep, { key: 'Backspace', ...p.press })
      expect(ev).toBe(false) // taken: nothing behind the sheet sees it
      expect(s.onEnd).toHaveBeenCalledTimes(1)
      expect(s.onKeep).not.toHaveBeenCalled()
      cleanup()

      s = setup()
      fireEvent.keyDown(s.keep, { key: 'Escape' })
      expect(s.onCancel).toHaveBeenCalledTimes(1)
      expect(s.onKeep).not.toHaveBeenCalled()
      expect(s.onEnd).not.toHaveBeenCalled()
    })
  }

  it('ignores a held key’s repeats', () => {
    setPlatform('MacIntel')
    const s = setup()
    fireEvent.keyDown(s.keep, { key: 'Backspace', metaKey: true, repeat: true })
    fireEvent.keyDown(s.keep, { key: 'Enter', repeat: true })
    expect(s.onEnd).not.toHaveBeenCalled()
    expect(s.onKeep).not.toHaveBeenCalled()
  })

  it('leaves Enter on Stop to Stop, as a focused button takes it', () => {
    setPlatform('MacIntel')
    const s = setup()
    s.stop.focus()
    const ev = fireEvent.keyDown(s.stop, { key: 'Enter' })
    expect(ev).toBe(true) // not taken: the browser presses the focused button
    expect(s.onKeep).not.toHaveBeenCalled()
  })

  it('acts only while it holds the focus: a field behind it never gets the key, and the focus comes back', () => {
    setPlatform('Win32')
    const field = document.createElement('input')
    document.body.appendChild(field)
    try {
      const s = setup()
      field.focus()
      expect(field).toHaveFocus()
      const back = fireEvent.keyDown(field, { key: 'Backspace', ctrlKey: true })
      expect(back).toBe(false)
      expect(s.onEnd).not.toHaveBeenCalled()
      expect(s.keep).toHaveFocus()
      // Now it does hold the focus: the next press acts.
      fireEvent.keyDown(s.keep, { key: 'Backspace', ctrlKey: true })
      expect(s.onEnd).toHaveBeenCalledTimes(1)
    } finally {
      field.remove()
    }
  })
})
