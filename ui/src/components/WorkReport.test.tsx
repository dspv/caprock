/**
 * The work report: every total comes from the repositories left in, what is
 * thin or missing is said, titles can go, and nothing is sent.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '@/lib/api'
import { noteStatus, resetStatusSeen } from '@/lib/teamsSeen'
import { reportFigures, reportText, type WorkReport } from '@/lib/workReport'
import { WorkReportButton } from './WorkReport'

const pr = (number: number, cost_usd: number, agents: Record<string, number>, title = `Change ${number}`) =>
  ({ number, title, merged_at: Date.UTC(2026, 11, number, 12), cost_usd, agents })

function fixture(over: Partial<WorkReport> = {}): WorkReport {
  return {
    days: 30, start: '2026-11-26', end: '2026-12-25', github_connected: true,
    repos: [
      { key: 'ada/web', name: 'web', github: true,
        agents: [{ agent: 'claude', cost_usd: 50, no_pr_usd: 10 }, { agent: 'codex', cost_usd: 20, no_pr_usd: 0 }],
        prs: [pr(1, 12, { claude: 12 }), pr(2, 20, { claude: 5, codex: 15 }), pr(3, 0, { claude: 0 }), pr(4, 16, { claude: 16 }), pr(5, 12, { claude: 12 })] },
      { key: 'ada/secret', name: 'secret', github: true, agents: [{ agent: 'claude', cost_usd: 100, no_pr_usd: 100 }], prs: [pr(9, 140, { claude: 140 }, 'Hidden work')] },
      { key: '', name: '', github: false, agents: [{ agent: 'claude', cost_usd: 7, no_pr_usd: 7 }], prs: [] },
    ],
    ...over,
  }
}

describe('the figures', () => {
  it('add up the repositories left in, and the average leaves out a pull request with no cost', () => {
    const all = reportFigures(fixture())
    expect([all.merged, all.average, all.spend, all.noPR]).toEqual([6, 40, 177, 117])
    const f = reportFigures(fixture(), ['ada/secret', ''])
    expect([f.merged, f.average, f.spend, f.noPR]).toEqual([5, 15, 70, 10])
    expect(f.repos.map((r) => r.name)).toEqual(['web'])
    expect(f.agents).toEqual([
      { agent: 'claude', name: 'Claude Code', prs: 5, onPRs: 45, spend: 50 },
      { agent: 'codex', name: 'Codex', prs: 1, onPRs: 15, spend: 20 },
    ])
    expect(f.notes).toEqual(['1 merged pull request has no recorded cost and is not in the average.'])
  })

  it('says when there is little to go on', () => {
    const rep = fixture({ recorded_from: '2026-12-10', github_connected: false, reading: true })
    rep.repos = [{ key: '/home/ada/tool', name: 'tool', github: false, agents: [{ agent: 'claude', cost_usd: 1, no_pr_usd: 1 }], prs: [] }]
    const f = reportFigures(rep)
    expect(f.average).toBeUndefined()
    // Its merges are not known, so its spend is not said to be tied to none.
    expect([f.spend, f.noPR, f.repos[0]!.spend, f.repos[0]!.noPR]).toEqual([0, 0, 1, undefined])
    const notes = f.notes.join('\n')
    for (const s of ['since Dec 10, 2026', 'so there is no average', 'still being read', 'GitHub is not connected', '1 repository is not on GitHub ($1.00 spent)']) expect(notes).toContain(s)
    expect(reportFigures(fixture(), ['ada/web', '']).notes[0]).toBe('Only 1 merged pull request: too few for the average to say much.')
  })

  it('says which pull requests an agent in the cloud opened, and that its spend is not in them', () => {
    const rep = fixture()
    rep.repos[0]!.prs[0] = { ...rep.repos[0]!.prs[0]!, cloud_agent: 'cursor' }
    expect(reportFigures(rep).notes).toContain('1 merged pull request was opened by an agent in the cloud (Cursor). What it spent there is not counted, so its cost is higher than shown.')
    rep.repos[0]!.prs[1] = { ...rep.repos[0]!.prs[1]!, cloud_agent: 'claude' }
    const f = reportFigures(rep)
    expect(f.notes).toContain('2 merged pull requests were opened by an agent in the cloud (Claude, Cursor). What it spent there is not counted, so their costs are higher than shown.')
    // The figures are what was recorded: nothing is added for the cloud.
    expect(f.average).toBe(40)
    const t = reportText(f, { titles: false })
    expect(t).toContain('- web #1 · Dec 1 · $12 + cloud')
    expect(t).toContain('- web #5 · Dec 5 · $12\n')
    // A repository taken out takes its cloud agents with it.
    expect(reportFigures(rep, ['ada/web']).notes.join(' ')).not.toContain('cloud')
  })

  it('as text name no repository taken out, no title when titles are off, and no path', () => {
    const t = reportText(reportFigures(fixture(), ['ada/secret']), { titles: false, teamURL: 'https://caprock.dev/teams/' })
    expect(t).not.toMatch(/secret|Hidden work|Change 1/)
    expect(t).toContain('- web #5 · Dec 5 · $12')
    expect(t).toContain('not a bill')
    expect(t.endsWith('Caprock Teams shows the same for the whole team: https://caprock.dev/teams/')).toBe(true)
    expect(reportText(reportFigures(fixture()), { titles: true })).toContain('#5 Change 5')
  })
})

describe('the sheet', () => {
  beforeEach(() => { localStorage.clear(); resetStatusSeen() })
  afterEach(() => { vi.restoreAllMocks(); resetStatusSeen() })
  const page = () => document.querySelector('[data-work-report-page]')?.textContent ?? ''

  it('shows the whole page, takes a repository and the titles out of it, and remembers', async () => {
    const ask = vi.spyOn(api, 'workReport').mockResolvedValue(fixture())
    const { unmount } = render(<WorkReportButton />)
    expect(ask).not.toHaveBeenCalled()
    fireEvent.click(screen.getByText('Work report'))
    await waitFor(() => expect(page()).toContain('Hidden work'))
    expect(ask).toHaveBeenCalledWith(30)
    expect(page()).toContain('$117of $177 spent is tied to no pull request')
    fireEvent.click(screen.getByLabelText('secret'))
    fireEvent.click(screen.getByLabelText('Pull request titles'))
    expect(page()).not.toMatch(/secret|Hidden work|Change 5/)
    expect(page()).toContain('$17of $77 spent')
    fireEvent.click(screen.getByText('90 days'))
    await waitFor(() => expect(ask).toHaveBeenLastCalledWith(90))
    unmount()
    render(<WorkReportButton />)
    fireEvent.click(screen.getByText('Work report'))
    await waitFor(() => expect(page()).toContain('$77'))
    expect(page()).not.toMatch(/secret|Change 5/)
  })

  it('offers nothing to copy once everything is out', async () => {
    vi.spyOn(api, 'workReport').mockResolvedValue({ ...fixture(), repos: fixture().repos.slice(0, 1) })
    render(<WorkReportButton />)
    fireEvent.click(screen.getByText('Work report'))
    fireEvent.click(await screen.findByLabelText('web'))
    expect(screen.getByText('Every repository is unticked.')).toBeTruthy()
    expect((screen.getByText('Copy image') as HTMLButtonElement).disabled).toBe(true)
    expect((screen.getByText('Copy as text') as HTMLButtonElement).disabled).toBe(true)
  })

  it('has the Teams line, but not on a computer already in a Teams server', async () => {
    vi.spyOn(api, 'workReport').mockResolvedValue(fixture())
    const { unmount } = render(<WorkReportButton />)
    fireEvent.click(screen.getByText('Work report'))
    await waitFor(() => expect(page()).toContain('Caprock Teams shows the same for the whole team: caprock.dev/teams'))
    unmount()
    noteStatus({ teams: { server: 'x' } })
    render(<WorkReportButton />)
    fireEvent.click(screen.getByText('Work report'))
    await waitFor(() => expect(page()).toContain('Made with Caprock'))
    expect(page()).not.toContain('Teams')
  })
})
