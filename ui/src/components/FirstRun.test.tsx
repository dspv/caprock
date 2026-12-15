import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { FirstRunWelcome } from './FirstRun'
import { hydratePrompts, promptAt, resetPrompts, resetPromptsHydrated } from '@/lib/prompts'
import { resetNudgeSlots } from '@/lib/nudges'
import { codeApi } from '@/lib/machines'

const waiting = { state: 'waiting' as const, code: 'K7Q-4MZ-81X', expires_at: Date.now() + 15 * 60_000, relay: 'wss://relay.caprock.dev', relay_status: 'online' }

describe('the first open’s welcome (ADR-108, 2026-12-15)', () => {
  beforeEach(() => {
    resetPrompts()
    resetPromptsHydrated()
    resetNudgeSlots()
  })
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
    resetPrompts()
    resetPromptsHydrated()
    resetNudgeSlots()
  })

  it('asks a new install whether this is its first Caprock; the first answer closes it for good', async () => {
    act(() => hydratePrompts({}))
    render(<FirstRunWelcome />)
    const dialog = await screen.findByRole('dialog', { name: 'Welcome to Caprock' })
    expect(dialog.textContent).toContain('Is this your first Caprock?')
    fireEvent.click(screen.getByRole('button', { name: /This is my first Caprock/ }))
    await vi.waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(promptAt('welcome-done')).toBeGreaterThan(0)
  })

  it('I use Caprock on another computer shows this computer’s code', async () => {
    vi.spyOn(codeApi, 'state').mockResolvedValue({ state: 'none' })
    const show = vi.spyOn(codeApi, 'show').mockResolvedValue(waiting)
    act(() => hydratePrompts({}))
    render(<FirstRunWelcome />)
    fireEvent.click(await screen.findByRole('button', { name: /I use Caprock on another computer/ }))
    await vi.waitFor(() => expect(document.querySelector('[data-join-code="K7Q-4MZ-81X"]')).toBeTruthy())
    expect(show).toHaveBeenCalledTimes(1)
    expect(document.querySelector('[data-first-run]')!.getAttribute('data-first-run')).toBe('link')
    expect(document.body.textContent).toContain('Computers → + Add a computer')
    // Back to the question, the code still shown on the daemon.
    fireEvent.click(screen.getByRole('button', { name: 'Back' }))
    expect(screen.getByRole('button', { name: /This is my first Caprock/ })).toBeTruthy()
  })

  it('never greets an install that answered anything before', () => {
    act(() => hydratePrompts({ 'star-done': 1 }))
    render(<FirstRunWelcome />)
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('is not asked again once answered', () => {
    act(() => hydratePrompts({}))
    act(() => hydratePrompts({ 'welcome-done': Date.now() }))
    render(<FirstRunWelcome />)
    expect(screen.queryByRole('dialog')).toBeNull()
  })
})
