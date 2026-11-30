/**
 * The outcome card of a Talk (ADR-110 P2): it shows the decision, the open
 * points, who does what and the sources, each side's Accept, and this side's
 * buttons — Accept for this side only, Edit as a new version, Copy for Slack
 * as plain text, Keep in 2nd Brain here.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { cardStatus, formatActions, parseActions, proposedBy, TalkOutcomeCard } from './TalkOutcomeCard'
import { talksApi, type TalkCard } from '@/lib/talks'

function card(over: Partial<TalkCard> = {}): TalkCard {
  return {
    side: 'them', seq: 2, hash: 'h2', version: 2, author: { kind: 'agent', name: 'Ana' }, at: 0,
    outcome: { version: 2, decision: 'Launch on the 3rd', open: ['the venue'], actions: [{ who: 'Ana', what: 'book the room', by: 'Friday' }], sources: ['memory 12'] },
    current: true, accepted_by_me: false, accepted_by_them: false, agreed: false,
    text: 'Outcome: launch (version 2, proposed, not yet agreed)\nDecision: Launch on the 3rd',
    ...over,
  }
}

afterEach(() => { vi.restoreAllMocks() })

describe('the outcome card', () => {
  it('shows the current version, its parts and where it stands', () => {
    render(<TalkOutcomeCard talk="t_1" cards={[card({ current: false, version: 1, hash: 'h1', outcome: { version: 1, decision: 'Launch on the 1st' } }), card()]} partner="Ana" canControl onChanged={() => {}} />)
    expect(screen.getByRole('heading', { name: 'Outcome card · version 2' })).toBeTruthy()
    expect(screen.getByText('Launch on the 3rd')).toBeTruthy()
    expect(screen.getByText('the venue')).toBeTruthy()
    expect(screen.getByText('book the room')).toBeTruthy()
    expect(screen.getByText('memory 12')).toBeTruthy()
    expect(screen.getByText("Proposed by Ana's agent")).toBeTruthy()
    expect(screen.getByText('Not accepted yet by either of you')).toBeTruthy()
    expect(screen.getByText('Earlier versions (1)')).toBeTruthy()
    for (const b of ['Accept', 'Edit', 'Copy for Slack', 'Keep in 2nd Brain']) expect(screen.getByRole('button', { name: new RegExp(b) })).toBeTruthy()
  })

  it('accepts the current version by its hash, for this side', async () => {
    const accept = vi.spyOn(talksApi, 'acceptOutcome').mockResolvedValue(card({ accepted_by_me: true }))
    const changed = vi.fn()
    render(<TalkOutcomeCard talk="t_1" cards={[card()]} partner="Ana" canControl onChanged={changed} />)
    fireEvent.click(screen.getByRole('button', { name: 'Accept' }))
    await waitFor(() => expect(changed).toHaveBeenCalled())
    expect(accept).toHaveBeenCalledWith('t_1', 'h2')
  })

  it('offers no Accept once this side accepted, and says it waits for them', () => {
    render(<TalkOutcomeCard talk="t_1" cards={[card({ accepted_by_me: true })]} partner="Ana" canControl onChanged={() => {}} />)
    expect(screen.queryByRole('button', { name: 'Accept' })).toBeNull()
    expect(screen.getByText('You accepted · waiting for Ana')).toBeTruthy()
  })

  it('reads agreed only when both accepted', () => {
    render(<TalkOutcomeCard talk="t_1" cards={[card({ accepted_by_me: true, accepted_by_them: true, agreed: true })]} partner="Ana" canControl onChanged={() => {}} />)
    expect(screen.getByText('Agreed by you and Ana')).toBeTruthy()
    expect(cardStatus({ agreed: false, accepted_by_me: false, accepted_by_them: true }, 'Ana')).toBe('Ana accepted · waiting for you')
  })

  it('proposes an edit as a new version, from the current words', async () => {
    const propose = vi.spyOn(talksApi, 'proposeOutcome').mockResolvedValue(card({ version: 3 }))
    render(<TalkOutcomeCard talk="t_1" cards={[card()]} partner="Ana" canControl onChanged={() => {}} />)
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }))
    const decision = screen.getByLabelText('Decision') as HTMLTextAreaElement
    expect(decision.value).toBe('Launch on the 3rd')
    fireEvent.change(decision, { target: { value: 'Launch on the 5th' } })
    fireEvent.click(screen.getByRole('button', { name: 'Propose this version' }))
    await waitFor(() => expect(propose).toHaveBeenCalled())
    expect(propose).toHaveBeenCalledWith('t_1', { decision: 'Launch on the 5th', open: ['the venue'], actions: [{ who: 'Ana', what: 'book the room', by: 'Friday' }], sources: ['memory 12'] })
  })

  it('copies the plain text and keeps the card in 2nd Brain', async () => {
    const write = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText: write }, configurable: true })
    const keep = vi.spyOn(talksApi, 'keepOutcome').mockResolvedValue({ node: { id: 7 }, created: true })
    render(<TalkOutcomeCard talk="t_1" cards={[card()]} partner="Ana" canControl onChanged={() => {}} />)
    fireEvent.click(screen.getByRole('button', { name: /Copy for Slack/ }))
    await waitFor(() => expect(write).toHaveBeenCalledWith(card().text))
    fireEvent.click(screen.getByRole('button', { name: 'Keep in 2nd Brain' }))
    await waitFor(() => expect(screen.getByRole('button', { name: 'Kept in 2nd Brain' })).toBeTruthy())
    expect(keep).toHaveBeenCalledWith('t_1', 'h2')
  })

  it('shows a device without control the card and Copy only', () => {
    render(<TalkOutcomeCard talk="t_1" cards={[card()]} partner="Ana" canControl={false} onChanged={() => {}} />)
    expect(screen.queryByRole('button', { name: 'Accept' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Edit' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Keep in 2nd Brain' })).toBeNull()
    expect(screen.getByRole('button', { name: /Copy for Slack/ })).toBeTruthy()
  })

  it('shows nothing with no card, and the editor of a first one when asked', () => {
    const { container, rerender } = render(<TalkOutcomeCard talk="t_1" cards={[]} partner="Ana" canControl onChanged={() => {}} />)
    expect(container.textContent).toBe('')
    rerender(<TalkOutcomeCard talk="t_1" cards={[]} partner="Ana" canControl compose onChanged={() => {}} />)
    expect(screen.getByRole('heading', { name: 'New outcome card' })).toBeTruthy()
  })

  it('reads and writes who does what as one line each', () => {
    const acts = [{ who: 'Ana', what: 'book the room', by: 'Friday' }, { who: '', what: 'tell the team' }]
    expect(formatActions(acts)).toBe('Ana: book the room (by Friday)\ntell the team')
    expect(parseActions(formatActions(acts))).toEqual(acts)
    expect(parseActions('  \nDima: write: the post\n')).toEqual([{ who: 'Dima', what: 'write: the post' }])
    expect(proposedBy({ side: 'me', author: { kind: 'person', name: '' } }, 'Ana')).toBe('you')
    expect(proposedBy({ side: 'them', author: { kind: 'person', name: '' } }, 'Ana')).toBe('Ana')
  })
})
