import { act, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { THEME_MODES, useThemeMode } from './theme'

afterEach(() => {
  localStorage.clear()
  for (const a of ['data-theme', 'data-tone', 'data-dark', 'data-glow']) document.documentElement.removeAttribute(a)
})

describe('the theme toggle', () => {
  it('walks them all, dark ones first, and back to Dark Pastel', () => {
    localStorage.setItem('caprock-theme', 'dark')
    const { result } = renderHook(() => useThemeMode())
    const seen = [result.current.mode]
    for (let i = 0; i < THEME_MODES.length; i++) {
      act(() => result.current.cycle())
      seen.push(result.current.mode)
    }
    expect(seen).toEqual(['dark-pastel', 'dark-warm', 'dark-cold', 'dark-side', 'light', 'light-cold', 'book', 'light-side', 'dark-pastel'])
    expect(result.current.next).toBe('dark-warm')
  })

  it('puts each palette’s attributes on <html> as it goes', () => {
    localStorage.setItem('caprock-theme', 'dark')
    const { result } = renderHook(() => useThemeMode())
    const el = document.documentElement
    expect(el.getAttribute('data-dark')).toBe('pastel')
    act(() => result.current.cycle())
    expect(el.getAttribute('data-dark')).toBe('graphite')
    act(() => result.current.cycle())
    expect(el.getAttribute('data-dark')).toBe('slate')
    act(() => result.current.cycle())
    expect(el.getAttribute('data-dark')).toBe('side')
    expect(el.hasAttribute('data-glow')).toBe(true)
    act(() => result.current.cycle())
    expect(el.getAttribute('data-theme')).toBe('light')
    expect(el.getAttribute('data-tone')).toBe('white')
    act(() => result.current.cycle())
    expect(el.getAttribute('data-tone')).toBe('cold')
    act(() => result.current.cycle())
    expect(el.getAttribute('data-tone')).toBe('paper')
  })
})
