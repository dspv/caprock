import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { AddWithKey } from './JoinKey'
import { WhatGoes } from './CarryCopy'
import { joinApi } from '@/lib/machines'
import { cloudGoes, staysLine, terminalGoes, type CloudOffer, type TerminalOffer } from '@/lib/carrycopy'
import { copySteps, carriedNote, type CarryState } from '@/lib/remotesetup'
import type { SetupReport } from '@/lib/setup'

const terminal: TerminalOffer = {
  oh_my_zsh: true,
  plugins: [{ kind: 'plugin', name: 'zsh-autosuggestions', source: 'git' }, { kind: 'theme', name: 'powerlevel10k', source: 'git' }],
  dotfiles: ['~/.zshrc', '~/.p10k.zsh'],
  secrets: [
    { id: '.zshrc:aaaaaaaaaaaa', file: '.zshrc', line: 3, name: 'GITHUB_TOKEN', masked: 'export GITHUB_TOKEN=••••' },
    { id: '.zshrc:bbbbbbbbbbbb', file: '.zshrc', line: 9, name: 'DB_PASSWORD', masked: 'export DB_PASSWORD=••••' },
  ],
  fonts: [{ family: 'MesloLGS Nerd Font', verified: true }, { family: 'MesloLGS NF', verified: false, note: 'no checksum' }],
  iterm2: true,
  iterm2_profiles: 1,
}
const cloud: CloudOffer[] = [
  { provider: 'aws', label: 'AWS', profiles: ['default', 'prod'], sso: ['prod'], files: ['config', 'credentials'], note: 'Sign in there with aws sso login for prod: the config goes, the sign-in does not.' },
  { provider: 'hcloud', label: 'Hetzner Cloud', profiles: ['work'], files: ['cli.toml'] },
]

function offerFetch(body: unknown) {
  return vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
    if (String(input) === '/v1/carry/offer') return new Response(JSON.stringify(body), { status: 200 })
    return new Response('{}', { status: 404 })
  })
}

describe('the terminal and cloud CLI profiles (ADR-129)', () => {
  afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
  })

  it('mirrors this computer: both ticks on when it has them, all providers in one tick', async () => {
    offerFetch({ offer: { terminal, cloud, sign_in_there: [], gitlab: [] } })
    const make = vi.spyOn(joinApi, 'make').mockResolvedValue({ state: 'waiting', expires_at: Date.now() + 60_000, key: 'cj1-x' })
    render(<AddWithKey />)
    await waitFor(() => expect(document.querySelector<HTMLInputElement>('[data-join-terminal]')?.checked).toBe(true))
    expect(document.querySelector<HTMLInputElement>('[data-join-cloud]')!.checked).toBe(true)
    // Exactly two new ticks, each with its one muted line.
    expect(screen.getByText(/zsh, Oh My Zsh plugins, iTerm2 settings/)).toBeTruthy()
    expect(screen.getByText(/AWS, Hetzner, Cloudflare profiles/)).toBeTruthy()
    // Include one flagged line, then make the key.
    fireEvent.click(document.querySelector('[data-secret-lines-show]')!)
    const inc = document.querySelector<HTMLInputElement>('[data-secret-line=".zshrc:bbbbbbbbbbbb"] input')!
    fireEvent.click(inc)
    fireEvent.click(screen.getByRole('button', { name: 'Add with a key' }))
    await waitFor(() => expect(make).toHaveBeenCalled())
    expect(make.mock.calls[0]![0]).toMatchObject({ terminal: true, include_lines: ['.zshrc:bbbbbbbbbbbb'], cloud: ['aws', 'hcloud'] })
  })

  it('shows no tick for what this computer lacks, and sends none', async () => {
    offerFetch({ offer: { cloud: [], sign_in_there: [], gitlab: [] } })
    const make = vi.spyOn(joinApi, 'make').mockResolvedValue({ state: 'waiting', expires_at: Date.now() + 60_000, key: 'cj1-x' })
    render(<AddWithKey />)
    await new Promise((r) => setTimeout(r, 0))
    expect(document.querySelector('[data-join-terminal]')).toBeNull()
    expect(document.querySelector('[data-join-cloud]')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Add with a key' }))
    await waitFor(() => expect(make).toHaveBeenCalled())
    expect(make.mock.calls[0]![0]).not.toHaveProperty('terminal')
    expect(make.mock.calls[0]![0]).not.toHaveProperty('cloud')
  })

  it('lists flagged lines only masked, behind one quiet line', () => {
    let inc: string[] = []
    const { rerender } = render(<WhatGoes lines={terminalGoes(terminal)} secrets={terminal.secrets} include={inc} setInclude={(v) => { inc = v }} />)
    expect(screen.getByText(/2 lines that look like keys stay here/)).toBeTruthy()
    expect(document.querySelector('[data-secret-line]')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'show' }))
    const items = document.querySelectorAll('[data-secret-line]')
    expect(items).toHaveLength(2)
    expect(items[0]!.textContent).toContain('export GITHUB_TOKEN=••••')
    fireEvent.click(items[0]!.querySelector('input')!)
    expect(inc).toEqual(['.zshrc:aaaaaaaaaaaa'])
    rerender(<WhatGoes lines={[]} secrets={terminal.secrets} include={inc} setInclude={(v) => { inc = v }} />)
    expect(screen.getByText(/1 line that looks like a key stays here/)).toBeTruthy()
    // No flagged lines: no line at all.
    expect(staysLine([], [])).toBeUndefined()
  })

  it('says what goes by name', () => {
    const t = terminalGoes(terminal)
    expect(t[0]).toBe('Oh My Zsh with zsh-autosuggestions, powerlevel10k')
    expect(t).toContain('~/.zshrc ~/.p10k.zsh')
    expect(t.some((l) => l.startsWith('Not MesloLGS NF'))).toBe(true)
    expect(cloudGoes(cloud, [{ id: 'gcloud', label: 'Google Cloud CLI', command: 'gcloud auth login' }])).toEqual([
      'AWS: default, prod. Sign in there with aws sso login for prod: the config goes, the sign-in does not.',
      'Hetzner Cloud: work',
      'Google Cloud CLI: sign in there with gcloud auth login',
    ])
  })

  it('puts two click-only rows on the computer page, behind More until brought', () => {
    const rep = { os: 'darwin', items: [] } as unknown as SetupReport
    const carry: CarryState = { auto: true, offer: { gitlab: [], terminal, cloud }, sent: [] }
    const rows = copySteps(rep, carry)
    expect(rows.map((r) => r.key)).toEqual(['copy:terminal', 'copy:cloud'])
    expect(rows.every((r) => r.who === 'click' && r.optional && r.mark === 'todo')).toBe(true)
    expect(rows[1]!.action).toEqual({ kind: 'copy', whats: ['aws', 'hcloud'], word: 'Bring' })
    // Brought: done, counted no more behind More.
    const sent = [{ what: 'terminal' as const, detail: 'Oh My Zsh', at: 1 }]
    expect(copySteps(rep, { ...carry, sent })[0]!.mark).toBe('done')
    // A Windows computer takes no terminal.
    expect(copySteps({ ...rep, os: 'windows' }, carry).map((r) => r.key)).toEqual(['copy:cloud'])
    expect(carriedNote({ what: 'aws', detail: 'AWS: 2 profiles (default, prod)', at: 1 })).toBe('AWS: 2 profiles (default, prod)')
    expect(carriedNote({ what: 'terminal', detail: 'x', at: 1, removed: 2 })).toBe('Terminal: put back as it was there')
  })
})
