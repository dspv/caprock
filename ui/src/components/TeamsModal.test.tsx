/**
 * The team window's links: each one carries the card's own `ref=app`, so a
 * visit that starts in the window is counted as coming from the app.
 */
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { TeamsModal } from './TeamsModal'
import { TEAMS_URL } from '@/lib/nudges'

describe('TeamsModal', () => {
  it('opens the site with ref=app from every link', () => {
    render(<TeamsModal onClose={() => {}} />)
    const href = (name: string) => (screen.getByText(name).closest('a') as HTMLAnchorElement).href
    expect(href('See the team page')).toBe(TEAMS_URL)
    expect(href('Book a demo')).toBe('https://caprock.dev/book/?ref=app')
    expect(href('Pricing')).toBe('https://caprock.dev/pricing/?ref=app')
    for (const name of ['See the team page', 'Book a demo', 'Pricing']) {
      expect(new URL(href(name)).search).toBe('?ref=app')
    }
  })
})
