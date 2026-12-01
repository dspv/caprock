import { beforeEach, describe, expect, it, vi } from 'vitest'

// In the iOS app: lib/speech hands dictation to native/speech with the
// session's vocabulary and applies the corrections learned.
const native = vi.hoisted(() => ({
  start: vi.fn(),
  gather: vi.fn(async (_id?: string) => ['Caprock', 'VoxDei']),
}))
vi.mock('@/native/platform', () => ({ isNativeApp: () => true }))
vi.mock('@/native/speech', () => ({ startNativeDictation: native.start }))
vi.mock('@/lib/dictationVocab', () => ({ gatherVocabulary: native.gather }))

import { startDictation } from './speech'
import { learnFromEdit, resetLearnedMemo } from './dictationLearn'

async function settle() {
  for (let i = 0; i < 10; i++) await Promise.resolve()
  await new Promise((r) => setTimeout(r, 0))
}

describe('dictation in the iOS app, from the chat field', () => {
  beforeEach(() => {
    localStorage.clear()
    resetLearnedMemo()
    native.start.mockReset()
    native.start.mockReturnValue({ stop: vi.fn() })
  })

  it("passes the session's vocabulary to the recogniser", async () => {
    startDictation({ lang: 'en-US', sessionId: 's1', onText: vi.fn(), onEnd: vi.fn() })
    await settle()
    expect(native.start).toHaveBeenCalledTimes(1)
    const opts = native.start.mock.calls[0]![0] as { lang: string; vocabulary: () => Promise<string[]> }
    expect(opts.lang).toBe('en-US')
    await expect(opts.vocabulary()).resolves.toEqual(['Caprock', 'VoxDei'])
    expect(native.gather).toHaveBeenCalledWith('s1')
  })

  it('applies a correction the user made twice to what is heard', async () => {
    learnFromEdit('deploy cap rock', 'deploy Caprock', 1)
    learnFromEdit('restart cap rock', 'restart Caprock', 2)
    const onText = vi.fn()
    startDictation({ lang: 'en-US', onText, onEnd: vi.fn() })
    await settle()
    const opts = native.start.mock.calls[0]![0] as { onText: (t: string) => void }
    opts.onText('open cap rock')
    expect(onText).toHaveBeenLastCalledWith('open Caprock')
  })
})
