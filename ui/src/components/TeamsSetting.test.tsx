import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import type { TeamView, TeamPatch } from '@/lib/api'

const h = vi.hoisted(() => ({
  view: undefined as unknown as TeamView,
  saved: [] as unknown[],
  left: 0,
}))

vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      team: async () => h.view,
      saveTeam: async (p: TeamPatch) => {
        h.saved.push(p)
        h.view = { ...h.view, ...p }
        return h.view
      },
      teamPreview: async () => ({
        summary: { buckets: 3, sessions: 2, repos: ['https://github.com/ex/service'], cost_usd: 4.5, commits: 1, loops: 0, skipped: { personal: 1, excluded: 0 } },
        pages: [{ major: 1, buckets: [] }],
      }),
      teamShared: async () => ({
        team: 'Platform', receive: true,
        memories: [{ id: 'm1', kind: 'decision', title: 'Errors are 422', text: 'Validation errors return 422.', revision: 1, updated_at: 1 }],
        proposals: [{ id: 'p1', memory: 4, title: 'Tabs', sent_at: 1, state: 'rejected', reason: 'we use spaces' }],
      }),
      leaveTeam: async () => {
        h.left++
        return { left: true, server_deleted: true }
      },
    },
  }
})

import { TeamsSetting, SENT_LINE } from './TeamsSetting'

beforeEach(() => {
  h.saved = []
  h.left = 0
  h.view = {
    team: 'Platform', server: 'https://teams.example.com', joined_at: 1, report: true, receive: true,
    hide_email: false, hide_branch: false, hide_dir: false, exclude: [], running: true, rules: 3,
  }
})

describe('TeamsSetting', () => {
  it('says how many team rules this computer holds', async () => {
    render(<TeamsSetting />)
    expect(await screen.findByText(/3 team rules on this computer/)).toBeTruthy()
  })

  it('lists the team memories and what became of the ones proposed', async () => {
    render(<TeamsSetting />)
    expect(await screen.findByText(/Team memories · 1 · you proposed 1/)).toBeTruthy()
    fireEvent.click(screen.getByText(/Team memories · 1/))
    expect(await screen.findByText('Validation errors return 422.')).toBeTruthy()
    expect(screen.getByText(/not taken: we use spaces/)).toBeTruthy()
  })

  it('names the team and says what is sent', async () => {
    render(<TeamsSetting />)
    expect(await screen.findByText('Platform')).toBeTruthy()
    expect(SENT_LINE).toContain('never to caprock.dev')
    expect(SENT_LINE).toContain('Never prompts')
  })

  it('shows the person code and how to join another computer with it', async () => {
    h.view = { ...h.view, person: 'q3Zb0x_7Lr2Vd9Kp4WmT8A' }
    const { container } = render(<TeamsSetting />)
    await screen.findByText('Platform')
    const p = container.querySelector('[data-team-person]')
    expect(p?.textContent).toContain('caprock team join --same-as q3Zb0x_7Lr2Vd9Kp4WmT8A https://teams.example.com')
    expect(p?.textContent).toContain('&person=q3Zb0x_7Lr2Vd9Kp4WmT8A')
  })

  it('saves a switch and an exclusion', async () => {
    render(<TeamsSetting />)
    fireEvent.click(await screen.findByLabelText(/Leave my Git email out/))
    expect(h.saved).toContainEqual({ hide_email: true })
    fireEvent.change(screen.getByLabelText('Repository or folder never to report'), { target: { value: 'https://github.com/ex/secret' } })
    fireEvent.click(screen.getByRole('button', { name: 'Exclude' }))
    expect(h.saved).toContainEqual({ exclude: ['https://github.com/ex/secret'] })
  })

  it('previews the next report', async () => {
    render(<TeamsSetting />)
    fireEvent.click(await screen.findByRole('button', { name: 'Show what the next report sends' }))
    expect(await screen.findByText(/3 hourly buckets from 2 sessions/)).toBeTruthy()
    expect(screen.getByText(/1 in folders labelled Personal/)).toBeTruthy()
  })

  it('asks before leaving, then says what happened', async () => {
    render(<TeamsSetting />)
    fireEvent.click(await screen.findByRole('button', { name: 'Leave this team…' }))
    expect(h.left).toBe(0)
    fireEvent.click(screen.getByRole('button', { name: 'Leave' }))
    expect(await screen.findByText(/the server deleted its data/)).toBeTruthy()
    expect(h.left).toBe(1)
  })
})
