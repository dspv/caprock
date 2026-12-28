/**
 * The model chip (ADR-135): a running session's model and effort, changed
 * from here only for a Claude Code session Caprock started.
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, type SessionSummary } from '@/lib/api'
import { ModelChip } from './ModelChip'
import { HAIKU, OPUS, SONNET } from '@/test-models'

const h = vi.hoisted(() => ({ set: vi.fn(), catalog: vi.fn(), canControl: true }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, api: { ...actual.api, setSessionModel: h.set, agentCatalog: h.catalog } }
})
vi.mock('@/lib/useCanControl', () => ({ useCanControl: () => h.canControl }))

let n = 0
const session = (over: Partial<SessionSummary> = {}) => ({
  session_id: `s${++n}`, agent: 'claude', status: 'active', owned: true, model: OPUS.id, model_display: OPUS.name, effort: 'high', ...over,
}) as unknown as SessionSummary
const chip = () => screen.getByRole('button', { name: /^Model: / })

beforeEach(() => { h.set.mockReset(); h.canControl = true })
afterEach(cleanup)

describe('the model chip', () => {
  it('switches the model and names what Claude Code answered until the session reports again', async () => {
    h.set.mockResolvedValue({ session_id: 'x', model: SONNET.name, effort: 'medium' })
    const s = session()
    const { rerender } = render(<ModelChip s={s} className="" />)
    fireEvent.click(chip())
    expect(screen.getByRole('menuitemradio', { name: new RegExp(`^${OPUS.name}`) })).toBeDisabled()
    expect(screen.getByRole('status')).toHaveTextContent('For this session only.')
    fireEvent.click(screen.getByRole('menuitemradio', { name: new RegExp(`^${SONNET.name}`) }))
    await waitFor(() => expect(h.set).toHaveBeenCalledWith(s.session_id, { model: 'sonnet' }))
    await waitFor(() => expect(screen.queryByRole('menu')).toBeNull())
    expect(chip()).toHaveTextContent(`${SONNET.name} · medium`)
    // The same row again (nothing new reported) keeps the pick; a new report wins.
    rerender(<ModelChip s={{ ...s }} className="" />)
    expect(chip()).toHaveTextContent(`${SONNET.name} · medium`)
    rerender(<ModelChip s={{ ...s, model: HAIKU.id, model_display: HAIKU.name, effort: 'low' }} className="" />)
    expect(chip()).toHaveTextContent(`${HAIKU.name} · low`)
  })

  it('changes the effort alone', async () => {
    h.set.mockResolvedValue({ session_id: 'x', model: OPUS.name, effort: 'max' })
    const s = session()
    render(<ModelChip s={s} className="" />)
    fireEvent.click(chip())
    expect(screen.getByRole('menuitemradio', { name: 'high effort' })).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'max effort' }))
    await waitFor(() => expect(h.set).toHaveBeenCalledWith(s.session_id, { effort: 'max' }))
    await waitFor(() => expect(chip()).toHaveTextContent(`${OPUS.name} · max`))
  })

  it('says why a switch did not happen and keeps the model', async () => {
    h.set.mockRejectedValue(new ApiError(409, 'there is text in the prompt', { error: 'there is text in the prompt', code: 'draft' }))
    render(<ModelChip s={session()} className="" />)
    fireEvent.click(chip())
    fireEvent.click(screen.getByRole('menuitemradio', { name: /^Haiku/ }))
    await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('there is text in the prompt'))
    expect(chip()).toHaveTextContent(`${OPUS.name} · high`)
  })

  // 2026-12-28: a server on an older Caprock answered with words about pairing.
  it('says to update Caprock there when another computer is too old to switch', async () => {
    const refused = new ApiError(403, '403 Forbidden', { error: 'this is done on the machine Caprock runs on', detail: 'Settings, pairing' })
    const pick = async () => {
      h.set.mockRejectedValue(refused)
      render(<ModelChip s={session()} className="" />)
      fireEvent.click(chip())
      fireEvent.click(screen.getByRole('menuitemradio', { name: 'max effort' }))
      await waitFor(() => expect(screen.getByRole('status')).not.toHaveTextContent(/Switching|For this session/))
      const said = screen.getByRole('status').textContent
      cleanup()
      return said
    }
    expect(await pick()).toContain('this is done on the machine Caprock runs on')
    history.replaceState(null, '', `/?machine=${'m'.repeat(43)}`)
    try {
      expect(await pick()).toBe('That computer runs an older Caprock that cannot change this yet: update Caprock there.')
    } finally {
      history.replaceState(null, '', '/')
    }
  })

  it('in the message field opens upwards, and is absent where nothing can be changed', () => {
    const at = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ top: 600, bottom: 644, left: 300, right: 420, width: 120, height: 44, x: 300, y: 600, toJSON: () => ({}) })
    try {
      render(<ModelChip field s={session()} className="" />)
      // The words being typed keep the keyboard.
      expect(fireEvent.mouseDown(chip())).toBe(false)
      fireEvent.click(chip())
      const menu = screen.getByRole('menu', { name: 'Model and effort' })
      expect(menu.style.bottom).toBe(`${window.innerHeight - 596}px`)
      expect(menu.style.top).toBe('')
      expect(menu.style.maxHeight).toBe('580px')
      cleanup()
      for (const s of [session({ owned: false }), session({ status: 'ended' }), session({ agent: 'opencode', model: 'gpt-6.2' }), session({ model: '', model_display: '' })]) {
        expect(render(<ModelChip field s={s} className="" />).container).toBeEmptyDOMElement()
        cleanup()
      }
    } finally {
      at.mockRestore()
    }
  })

  it('switches a Codex session among the models Codex lists, and its effort', async () => {
    h.catalog.mockResolvedValue({ agents: [{ id: 'codex', label: 'Codex', installed: true, ready: true, observed: true, prompt: true, models: [
      { id: 'gpt-6.2-sol', label: 'GPT-6.2-Sol' }, { id: 'gpt-6.1-terra', label: 'GPT-6.1 Terra' }, { id: 'gpt-6-astra', label: 'GPT-6-Astra · refused', refused: true },
    ] }] })
    h.set.mockResolvedValue({ session_id: 'x', model: 'GPT-6.1 Terra', effort: 'medium' })
    const s = session({ agent: 'codex', model: 'gpt-6.2-sol', model_display: 'GPT-6.2 Sol', effort: 'low' })
    render(<ModelChip field s={s} className="" />)
    fireEvent.click(chip())
    fireEvent.click(await screen.findByRole('menuitemradio', { name: /^GPT-6\.1 Terra/ }))
    await waitFor(() => expect(h.set).toHaveBeenCalledWith(s.session_id, { model: 'gpt-6.1-terra' }))
    await waitFor(() => expect(chip()).toHaveTextContent('GPT-6.1 Terra · medium'))

    fireEvent.click(chip())
    const now = await screen.findByRole('menuitemradio', { name: /^GPT-6\.1 Terra/ })
    expect(now).toHaveAttribute('aria-checked', 'true')
    // None of Claude's models, and not the one this sign-in was refused.
    expect([...document.querySelectorAll('[data-model-row]')].map((r) => r.getAttribute('data-model-row'))).toEqual(['gpt-6.2-sol', 'gpt-6.1-terra'])
    fireEvent.click(screen.getByRole('menuitemradio', { name: 'max effort' }))
    await waitFor(() => expect(h.set).toHaveBeenLastCalledWith(s.session_id, { effort: 'max' }))
  })

  it('is words alone where the model cannot be changed from here', () => {
    for (const s of [
      session({ owned: false }), session({ detached: true }), session({ status: 'ended' }),
      session({ agent: 'opencode', model: 'gpt-6.2', model_display: 'GPT-6.2' }),
      session({ agent: 'codex', model: 'openai/gpt-6.2', model_display: 'GPT-6.2' }),
      session({ agent: 'codex', model: 'gpt-oss:20b', model_display: 'gpt-oss' }),
      session({ model: 'deepseek-v4', model_display: 'DeepSeek V4' }),
    ]) {
      render(<ModelChip s={s} className="" />)
      expect(screen.queryByRole('button')).toBeNull()
      expect(document.querySelector('[data-hero-model]')).toHaveTextContent(s.model_display!)
      cleanup()
    }
    h.canControl = false
    render(<ModelChip s={session()} className="" />)
    expect(screen.queryByRole('button')).toBeNull()
  })
})
