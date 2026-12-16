import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

const opened: string[] = []
vi.mock('@/lib/nudges', async (orig) => ({
  ...(await orig<typeof import('@/lib/nudges')>()),
  openExternal: (url: string) => { opened.push(url) },
}))

import { StarLink } from './StarStrip'

/** Settings → Updates & privacy → About this install: a plain link, never a prompt. */
describe('the Star on GitHub link', () => {
  it('opens the repository and marks itself as leaving the dashboard', () => {
    render(<StarLink />)
    const link = screen.getByRole('button', { name: 'Star on GitHub' })
    expect(link).toHaveAttribute('data-ext')
    fireEvent.click(link)
    expect(opened).toEqual(['https://github.com/dspv/caprock'])
  })
})
