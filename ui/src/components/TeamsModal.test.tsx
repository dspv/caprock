/**
 * The team window: its links carry their own `ref=app-modal`, and it asks the
 * team question inline (lib/offer.ts `team-modal`), sending nothing until Send.
 */
import { act, fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { TeamsModal } from './TeamsModal'
import { TEAMS_URL } from '@/lib/nudges'
import { api } from '@/lib/api'
import { isDue, markAnswered, resetPrompts, resetPromptsHydrated, hydratePrompts } from '@/lib/prompts'
import { forcedOffer, offerForToday } from '@/lib/offer'

const settle = () => act(() => new Promise((r) => setTimeout(r, 30)))

beforeEach(() => {
  resetPrompts(); resetPromptsHydrated(); vi.restoreAllMocks()
  hydratePrompts({})
})

describe('TeamsModal', () => {
  it('opens the site with ref=app-modal from every link', () => {
    render(<TeamsModal onClose={() => {}} />)
    const href = (name: string) => (screen.getByText(name).closest('a') as HTMLAnchorElement).href
    expect(href('See the team page')).toBe('https://caprock.dev/teams/?ref=app-modal')
    expect(href('Book a demo')).toBe('https://caprock.dev/book/?ref=app-modal')
    expect(href('Pricing')).toBe('https://caprock.dev/pricing/?ref=app-modal')
    for (const name of ['See the team page', 'Book a demo', 'Pricing']) {
      expect(new URL(href(name)).search).toBe('?ref=app-modal')
    }
  })

  // The same words as the README (#1529): cost per merged pull request first.
  it('says what each merged pull request cost, with the four points in order', () => {
    const { container } = render(<TeamsModal onClose={() => {}} />)
    expect(screen.getByRole('dialog', { name: 'Caprock Teams' })).toBeTruthy()
    expect(screen.getByRole('heading').textContent).toBe('What each merged pull request cost')
    expect(screen.getByText('Across every agent and every way your company pays, on a server your team runs. Estimated at API list prices.')).toBeTruthy()
    expect([...container.ownerDocument.querySelectorAll('[role="dialog"] li')].map((l) => l.textContent)).toEqual([
      'Cost per merged pull request and per release',
      'Claude Code, Codex and the rest in one total, split by agent and model',
      'Which repository is eating the budget',
      'Loops flagged on every machine, for anyone on the team to see',
    ])
  })

  it('offers a letter to the lead in the mail program, with no address and its own tag', () => {
    render(<TeamsModal onClose={() => {}} />)
    const a = screen.getByText('Send to my lead').closest('a') as HTMLAnchorElement
    expect(a.getAttribute('href')!.startsWith('mailto:?')).toBe(true)
    const q = new URLSearchParams(a.getAttribute('href')!.slice('mailto:?'.length))
    expect(q.get('subject')).toBe('Caprock Teams for our team')
    expect(q.get('body')).toBe('We run coding agents across the team. Caprock Teams shows what they cost by repository and by pull request, on a server we run ourselves. It is free for up to 5 developers. https://caprock.dev/teams/?ref=app-lead')
    expect(q.get('body')).not.toContain('—')
  })

  it('names the free server and links its install page with a tag of its own', () => {
    render(<TeamsModal onClose={() => {}} />)
    const link = screen.getByRole('link', { name: 'Install your own server' }) as HTMLAnchorElement
    expect(link.href).toBe('https://caprock.dev/teams/install/?ref=window-free')
    expect(link.target).toBe('_blank')
    expect(link.parentElement?.textContent).toBe('Free for up to 5 developers, for good. Install your own server')
  })

  it('leaves the banner link on ref=app', () => {
    expect(TEAMS_URL).toBe('https://caprock.dev/teams/?ref=app')
  })

  it('asks the team question and sends only on Send', async () => {
    const send = vi.spyOn(api, 'sendOffer').mockResolvedValue({ status: 'sent' })
    render(<TeamsModal onClose={() => {}} />)
    await settle()
    expect(screen.getByText('What would your team need from Caprock?')).toBeTruthy()
    fireEvent.click(screen.getByText('Budgets and rules before the bill'))
    fireEvent.click(screen.getByText('6–20'))
    expect(send).not.toHaveBeenCalled()
    fireEvent.click(screen.getByText('Send'))
    await settle()
    expect(send).toHaveBeenCalledTimes(1)
    expect(send).toHaveBeenCalledWith({ offer: 'team-modal', answers: { q1: 'budgets-rules', q2: '6-20' } })
    expect(isDue('offer-team-modal-sent', Date.now())).toBe(false)
    expect(screen.getByRole('status').textContent).toContain('Thanks')
  })

  it('sends the email when one is typed', async () => {
    const send = vi.spyOn(api, 'sendOffer').mockResolvedValue({ status: 'sent' })
    render(<TeamsModal onClose={() => {}} />)
    await settle()
    fireEvent.click(screen.getByText('Sharing what agents learned'))
    fireEvent.click(screen.getByText('2–5'))
    fireEvent.change(document.querySelector('input[type="email"]')!, { target: { value: 'a@b.co' } })
    fireEvent.click(screen.getByText('Send'))
    await settle()
    expect(send).toHaveBeenCalledWith({ offer: 'team-modal', answers: { q1: 'shared-memory', q2: '2-5' }, email: 'a@b.co' })
  })

  it('sends nothing when the window is closed unanswered', async () => {
    const send = vi.spyOn(api, 'sendOffer').mockResolvedValue({ status: 'sent' })
    const onClose = vi.fn()
    render(<TeamsModal onClose={onClose} />)
    await settle()
    fireEvent.click(screen.getByText('Close'))
    expect(onClose).toHaveBeenCalled()
    expect(send).not.toHaveBeenCalled()
    expect(isDue('offer-team-modal-no', Date.now())).toBe(true)
  })

  it.each(['team-needs', 'team-invite', 'team-steady'] as const)('is not asked after %s was answered', async (id) => {
    markAnswered(`offer-${id}-sent` as 'offer-team-needs-sent', Date.now())
    render(<TeamsModal onClose={() => {}} />)
    await settle()
    expect(screen.queryByText('What would your team need from Caprock?')).toBeNull()
    expect(screen.getByText('Book a demo')).toBeTruthy()
    expect(screen.getByText('See the team page')).toBeTruthy()
  })

  it.each(['team-needs', 'team-invite', 'team-steady'] as const)('is not asked after %s was dismissed', async (id) => {
    markAnswered(`offer-${id}-no` as 'offer-team-needs-no', Date.now())
    render(<TeamsModal onClose={() => {}} />)
    await settle()
    expect(screen.queryByText('What would your team need from Caprock?')).toBeNull()
  })

  it('is never a strip, and no team strip is picked and the team cards yield to it once answered', () => {
    expect(forcedOffer('?offer=team-modal')).toBe(null)
    markAnswered('offer-team-modal-sent', Date.now())
    const now = Date.now()
    expect(offerForToday({ days: 9 }, now, Math.random, true)?.id).toBe('local-models')
  })
})
