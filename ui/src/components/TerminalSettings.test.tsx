import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { TerminalSettings } from './TerminalSettings'
import { DEFAULT_PREFS, getTerminalPrefs, setTerminalPrefs } from '@/lib/termprefs'

afterEach(() => setTerminalPrefs(DEFAULT_PREFS))

describe('Settings → Look & input → Terminal (F21)', () => {
  it('previews and saves each choice at once, and resets', () => {
    render(<TerminalSettings />)
    const preview = screen.getByTestId('terminal-preview')
    // Match app on the default palette, Dark Pastel: its panel #212221.
    expect(preview.style.background).toBe('rgb(33, 34, 33)')
    fireEvent.click(screen.getByRole('radio', { name: 'Catppuccin Mocha' }))
    expect(getTerminalPrefs().theme).toBe('catppuccin-mocha')
    expect(preview.style.background).toBe('rgb(30, 30, 46)')
    fireEvent.click(screen.getByRole('radio', { name: 'Block' }))
    expect(getTerminalPrefs().cursor).toBe('block')
    fireEvent.change(screen.getByRole('slider', { name: /Size/ }), { target: { value: '16' } })
    expect(getTerminalPrefs().fontSize).toBe(16)
    expect(preview.style.fontSize).toBe('16px')
    fireEvent.click(screen.getByRole('button', { name: 'Reset to the defaults' }))
    expect(getTerminalPrefs()).toEqual(DEFAULT_PREFS)
  })

  it('switches the highlight where you type, says its key, and offers Stronger while it is on', () => {
    render(<TerminalSettings />)
    // macOS spelling in the test environment's platform, or Ctrl+Alt+Shift+G.
    const box = screen.getByRole('checkbox', { name: /Highlight where you type \((⌥⌘G|Ctrl\+Alt\+Shift\+G)\)/ })
    expect(box).toBeChecked()
    fireEvent.click(screen.getByRole('radio', { name: 'Stronger' }))
    expect(getTerminalPrefs().highlightStrength).toBe('stronger')
    fireEvent.click(box)
    expect(getTerminalPrefs().highlightInput).toBe(false)
    expect(screen.queryByRole('radio', { name: 'Stronger' })).toBeNull()
  })

  it('always offers the bundled face', () => {
    render(<TerminalSettings />)
    expect(screen.getByRole('radio', { name: 'JetBrains Mono' })).toHaveAttribute('aria-checked', 'true')
  })
})
