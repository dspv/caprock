import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'

// In the iOS app: the chat field learns what the user corrected in dictated
// words before sending (lib/dictationLearn), and dictates into its session.
const rec = vi.hoisted(() => ({ opts: null as null | { sessionId?: string; onText: (t: string) => void; onEnd: (e?: string) => void } }))
vi.mock('@/native/platform', () => ({ isNativeApp: () => true }))
vi.mock('@/lib/speech', async (orig) => ({
  ...(await orig<typeof import('@/lib/speech')>()),
  speechSupport: () => 'ok',
  startDictation: (o: NonNullable<typeof rec.opts>) => {
    rec.opts = o
    return { stop: () => o.onEnd() }
  },
}))

import { TerminalKeys } from './TerminalKeys'
import { learnedTerms, resetLearnedMemo } from '@/lib/dictationLearn'

describe('learning from a corrected dictation', () => {
  beforeEach(() => {
    localStorage.clear()
    sessionStorage.clear()
    resetLearnedMemo()
    rec.opts = null
  })

  it('keeps the words the user typed over what was heard, and dictates into the session', async () => {
    const submitText = vi.fn(async () => true)
    render(<TerminalKeys send={vi.fn()} submitText={submitText} sessionId="s1" voice />)
    const field = screen.getByLabelText('Type to the session') as HTMLTextAreaElement
    fireEvent.click(screen.getByRole('button', { name: 'Dictate' }))
    expect(rec.opts?.sessionId).toBe('s1')
    act(() => rec.opts!.onText('check the cap rock dashboard'))
    fireEvent.click(screen.getByRole('button', { name: 'Stop dictating' }))
    expect(field.value).toBe('check the cap rock dashboard')
    fireEvent.change(field, { target: { value: 'check the Caprock dashboard' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(submitText).toHaveBeenCalledWith('check the Caprock dashboard'))
    expect(learnedTerms()).toEqual(['Caprock'])
  })

  it('learns nothing from a message that was typed, not dictated', async () => {
    const submitText = vi.fn(async () => true)
    render(<TerminalKeys send={vi.fn()} submitText={submitText} sessionId="s1" voice />)
    const field = screen.getByLabelText('Type to the session') as HTMLTextAreaElement
    fireEvent.change(field, { target: { value: 'check the Caprock dashboard' } })
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    await waitFor(() => expect(submitText).toHaveBeenCalled())
    expect(learnedTerms()).toEqual([])
  })
})
