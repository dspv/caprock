import { describe, expect, it } from 'vitest'
import type { CatalogEntry, Event } from './api'
import { toMessages } from './chat'
import { openTurn } from './chatActivity'
import { availableChoice, quickModels, rememberedQuickChoice } from '@/components/QuickChat'
import { rememberCatalog } from '@/components/AgentPicker'

/**
 * A Codex request refused for its model (2026-12-10): the chat sat under the
 * prompt saying "answering…" for ten minutes. The daemon stores the refusal
 * as a `throttle` event; the chat ends the turn on it and says why.
 */
const at = (s: number) => new Date(Date.UTC(2026, 11, 10, 20, 32, s)).toISOString()
const prompt: Event = { id: 1, ts: at(19), session_id: 's', source: 'codex' as Event['source'], kind: 'turn.user', payload: { prompt: 'Plan a three-day trip to the coast.' } }
const refused: Event = {
  id: 2, ts: at(20), session_id: 's', source: 'codex' as Event['source'], kind: 'throttle',
  payload: { error: 'model gpt-6.2-astra not available', message: "The 'gpt-6.2-astra' model is not supported when using Codex with a ChatGPT account.", model: 'gpt-6.2-astra' },
}

describe('a Codex request that failed', () => {
  it('shows the reason under the prompt, with the model and the message to send again', () => {
    const ms = toMessages([prompt, refused])
    expect(ms.map((m) => m.kind)).toEqual(['user', 'failure'])
    const f = ms[1]!
    expect(f.text).toBe('Codex refused: the model gpt-6.2-astra is not available on this ChatGPT sign-in. Pick another model.')
    expect(f.refusedModel).toBe('gpt-6.2-astra')
    expect(f.retry).toBe('Plan a three-day trip to the coast.')
  })

  it('any other error says Codex stopped, in its own words', () => {
    const other = { ...refused, payload: { error: 'boom', message: 'Upstream is down', model: '' } }
    const f = toMessages([prompt, other])[1]!
    expect(f.text).toBe('Codex stopped: Upstream is down')
    expect(f.refusedModel).toBeUndefined()
  })

  it('ends the turn: nothing says it is thinking any more', () => {
    expect(openTurn([prompt])).not.toBeNull()
    expect(openTurn([prompt, refused])).toBeNull()
  })
})

const codex = (models: CatalogEntry['models'], def = 'gpt-6.1-sol'): CatalogEntry => ({ id: 'codex', label: 'Codex', installed: true, ready: true, models, default: def, observed: true, prompt: true })

describe('a remembered chat model', () => {
  const listed = codex([{ id: 'gpt-6.1-sol', label: 'gpt-6.1-sol' }, { id: 'gpt-6-astra', label: 'gpt-6-astra' }, { id: 'gpt-6-luna', label: 'gpt-6-luna', refused: true }])

  it('the catalog no longer lists falls back to the default, never sent', () => {
    expect(availableChoice({ agent: 'codex', model: 'gpt-6.2-astra' }, listed)).toEqual({ agent: 'codex', model: '' })
    expect(availableChoice({ agent: 'codex', model: 'gpt-6-astra' }, listed).model).toBe('gpt-6-astra')
  })

  it('the sign-in refused is neither offered nor kept', () => {
    expect(quickModels('codex', listed).map(([v]) => v)).toEqual(['', 'gpt-6-astra'])
    expect(availableChoice({ agent: 'codex', model: 'gpt-6-luna' }, listed).model).toBe('')
  })

  it('is resolved where every start reads it: ⌥⌘N, the Now screen, a phone', () => {
    localStorage.setItem('caprock.quickchat', JSON.stringify({ agent: 'codex', model: 'gpt-6.2-astra' }))
    try {
      rememberCatalog([])
      expect(rememberedQuickChoice(['codex']).model).toBe('gpt-6.2-astra')
      rememberCatalog([listed])
      expect(rememberedQuickChoice(['codex']).model).toBe('')
    } finally {
      rememberCatalog([])
      localStorage.clear()
    }
  })

  it('stays as picked while the catalog is unread or lists nothing, and for Claude', () => {
    expect(availableChoice({ agent: 'codex', model: 'gpt-6.2-astra' }, undefined).model).toBe('gpt-6.2-astra')
    expect(availableChoice({ agent: 'codex', model: 'gpt-6.2-astra' }, codex([])).model).toBe('gpt-6.2-astra')
    expect(availableChoice({ agent: 'claude', model: 'opus' }, { ...listed, id: 'claude' }).model).toBe('opus')
  })
})
