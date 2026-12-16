import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { Subscription, SubscriptionsResponse } from '@/lib/api'

function sub(over: Partial<Subscription>): Subscription {
  return {
    id: 'default', agent: 'claude', label: 'Default', default: true, dir: '/h/.claude', signed_in: true, login_command: 'claude auth login',
    windows: [], sessions_7d: 0, cost_7d_usd: 0, running: 0, ...over,
  }
}

const m = vi.hoisted(() => ({
  list: vi.fn(), add: vi.fn(), remove: vi.fn(), update: vi.fn(),
  settings: vi.fn(async () => ({ update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0 } as Record<string, unknown>)),
  save: vi.fn(async () => ({})),
}))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      subscriptions: m.list, addSubscription: m.add, removeSubscription: m.remove, updateSubscription: m.update,
      settings: m.settings, saveSettings: m.save,
    },
  }
})

import { SubscriptionsSetting } from './SubscriptionsSetting'
import { SetupShellContext } from '@/lib/setupShell'
import { SubscriptionNote, SubscriptionPicker } from './SubscriptionPicker'
import { AccountPlans } from './AccountPlan'

function response(claude: Subscription[]): SubscriptionsResponse {
  return {
    agents: [
      { agent: 'claude', label: 'Claude Code', installed: true, subscriptions: claude },
      { agent: 'codex', label: 'Codex', installed: false, subscriptions: [sub({ agent: 'codex', dir: '/h/.codex', signed_in: false })] },
    ],
    home: '/h',
  }
}

describe('Settings → Agents → Subscriptions', () => {
  // A tester, 2026-10-12: "I can't change the default account."
  it('makes another the default, renames the own one, and forgets the remembered picks', async () => {
    localStorage.setItem('caprock.subscription.claude.p1', 'default')
    localStorage.setItem('caprock.subscription.codex.p1', 'cd34')
    m.list.mockResolvedValue(response([sub({ label: 'Own sign-in', preferred: true }), sub({ id: 'a1', label: 'Work', default: false, account: 'ann@work.example' })]))
    m.update.mockResolvedValue(sub({ id: 'a1', label: 'Work', default: false, preferred: true }))
    render(<SubscriptionsSetting />)
    await screen.findByText('Work')
    // The default is labelled, and only the other one offers Make default.
    expect(screen.getByTitle('New sessions start on it when you pick none')).toHaveTextContent('default')
    expect(screen.getAllByRole('button', { name: 'Make default' })).toHaveLength(1)
    fireEvent.click(screen.getByRole('button', { name: 'Make default' }))
    await waitFor(() => expect(m.update).toHaveBeenCalledWith('a1', { agent: 'claude', make_default: true }))
    expect(localStorage.getItem('caprock.subscription.claude.p1')).toBeNull()
    expect(localStorage.getItem('caprock.subscription.codex.p1')).toBe('cd34')
    // The own sign-in can be renamed too.
    m.update.mockClear()
    fireEvent.click(screen.getAllByRole('button', { name: 'Rename' })[0]!)
    fireEvent.change(screen.getByLabelText('Subscription name'), { target: { value: 'Home' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(m.update).toHaveBeenCalledWith('default', { agent: 'claude', label: 'Home' }))
  })

  // "I have different plans on the accounts and it's unclear what to choose here."
  it('sets a plan per account; the own one is the main plan', async () => {
    m.update.mockClear()
    m.update.mockResolvedValue(sub({ id: 'a1', default: false }))
    const saveMain = vi.fn()
    const list = [
      sub({ label: 'Own sign-in', account: 'me@example.com' }),
      sub({ id: 'a1', label: 'Work', default: false, plan: { kind: 'flat', label: 'Max 20×', usd_per_month: 200 } }),
      sub({ id: 'b2', label: 'Personal', default: false }),
    ]
    render(<AccountPlans list={list} main={{ update_checks: false, plan_kind: 'flat', plan_label: 'Pro', plan_usd_per_month: 20 }} saveMain={saveMain} />)
    expect(screen.getByRole('button', { name: 'Plan for Work' })).toHaveTextContent('Max 20× · $200.00/mo')
    // No plan of its own: the main one shows, and says so.
    expect(screen.getByRole('button', { name: 'Plan for Personal' })).toHaveTextContent('Pro · $20.00/mo')
    expect(screen.getByText(/No plan of its own/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Plan for Personal' }))
    fireEvent.click(screen.getByRole('button', { name: /^Max\s*\$100/ }))
    await waitFor(() => expect(m.update).toHaveBeenCalledWith('b2', { plan: { kind: 'flat', label: 'Max', usd_per_month: 100 } }))
    // Back to the main plan.
    fireEvent.click(screen.getByRole('button', { name: 'Plan for Work' }))
    fireEvent.click(screen.getByRole('button', { name: /The main plan/ }))
    await waitFor(() => expect(m.update).toHaveBeenCalledWith('a1', { plan: null }))
    // The own sign-in's is the main plan.
    fireEvent.click(screen.getByRole('button', { name: 'Plan for Own sign-in' }))
    fireEvent.click(screen.getByRole('button', { name: /^Ultra/ }))
    expect(saveMain).toHaveBeenCalledWith({ plan_kind: 'flat', plan_label: 'Ultra', plan_usd_per_month: 200 })
  })

  it('adds one and types its sign-in into a shell tab', async () => {
    m.list.mockResolvedValue(response([sub({ account: 'me@example.com' })]))
    const added = sub({ id: 'ab12cd34', label: 'Work', default: false, dir: '/d/profiles/ab12cd34', signed_in: false, env_var: 'CLAUDE_CONFIG_DIR', login_command: "CLAUDE_CONFIG_DIR='/d/profiles/ab12cd34' claude auth login" })
    m.add.mockResolvedValueOnce(added)
    const setup = vi.fn()
    render(<SetupShellContext.Provider value={setup}><SubscriptionsSetting /></SetupShellContext.Provider>)
    expect(await screen.findByText('me@example.com')).toBeInTheDocument()
    // Codex is not installed and has only its Default: not listed.
    expect(screen.queryByRole('list', { name: 'Codex subscriptions' })).toBeNull()
    fireEvent.change(screen.getByPlaceholderText('Work Max'), { target: { value: 'Work' } })
    fireEvent.click(screen.getByRole('button', { name: 'Add subscription' }))
    await waitFor(() => expect(m.add).toHaveBeenCalledWith('claude', 'Work'))
    await waitFor(() => expect(setup).toHaveBeenCalledWith(added.login_command, '/h'))
  })

  // No cap and no licence (owner decision, 2026-11-27: parity with Orca): a
  // fourth sign-in is added like the first.
  it('adds a fourth sign-in without a licence or a Premium path', async () => {
    m.list.mockResolvedValue(response([sub({}), sub({ id: 'a1', label: 'Work', default: false }), sub({ id: 'b2', label: 'Home', default: false })]))
    m.add.mockClear()
    m.add.mockResolvedValueOnce(sub({ id: 'c3', label: 'Client', default: false }))
    render(<SubscriptionsSetting />)
    await screen.findByText('Home')
    expect(screen.queryByText(/the free number|Premium/)).toBeNull()
    fireEvent.change(screen.getByPlaceholderText('Work Max'), { target: { value: 'Client' } })
    fireEvent.click(screen.getByRole('button', { name: 'Add subscription' }))
    await waitFor(() => expect(m.add).toHaveBeenCalledWith('claude', 'Client'))
    expect(screen.queryByText('More sign-ins, each a pick away')).toBeNull()
  })

  it('asks before removing, and shows the command to copy in a browser', async () => {
    m.list.mockResolvedValue(response([sub({}), sub({ id: 'a1', label: 'Work', default: false, signed_in: false, login_command: 'X=1 claude auth login' })]))
    m.remove.mockResolvedValueOnce(undefined)
    render(<SubscriptionsSetting />)
    await screen.findByText('Work')
    fireEvent.click(screen.getAllByRole('button', { name: 'Sign in' })[0]!)
    expect(await screen.findByText('X=1 claude auth login')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }))
    expect(screen.getByText(/Its folder is deleted/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Remove Work' }))
    await waitFor(() => expect(m.remove).toHaveBeenCalledWith('a1'))
  })

  // The Keychain is outside the folder and Caprock never touches it: removing
  // names the item and offers the agent's own sign-out, typed, not run.
  it('names the Keychain item before removing and types the sign-out into a shell tab', async () => {
    const work = sub({
      id: 'a1', label: 'Work', default: false, dir: '/d/profiles/a1',
      login_command: "CLAUDE_CONFIG_DIR='/d/profiles/a1' claude auth login",
      logout_command: "CLAUDE_CONFIG_DIR='/d/profiles/a1' claude auth logout",
      keychain_item: 'Claude Code-credentials-1a2b3c4d',
    })
    m.list.mockResolvedValue(response([sub({}), work]))
    m.remove.mockClear()
    const setup = vi.fn()
    render(<SetupShellContext.Provider value={setup}><SubscriptionsSetting /></SetupShellContext.Provider>)
    await screen.findByText('Work')
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }))
    expect(screen.getByText('Claude Code-credentials-1a2b3c4d')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Sign out first' }))
    expect(setup).toHaveBeenCalledWith(work.logout_command, '/h')
    expect(m.remove).not.toHaveBeenCalled()
  })

  it('says which shell credentials a session on an added subscription runs without', async () => {
    const r = response([sub({}), sub({ id: 'a1', label: 'Work', default: false })])
    r.agents[0]!.ignored_env = ['ANTHROPIC_API_KEY']
    m.list.mockResolvedValue(r)
    render(<SubscriptionsSetting />)
    const note = await screen.findByText(/Your shell sets/)
    expect(note).toHaveTextContent('Your shell sets ANTHROPIC_API_KEY.')
    expect(note).toHaveTextContent('starts without it')
    expect(note).toHaveTextContent('sessions on your own sign-in keep it')
  })
})

// Claude Code on DeepSeek (owner, 2026-10-13, translated: "in sessions you
// should be able to use DeepSeek").
describe('DeepSeek', () => {
  const deepseek = sub({ id: 'deepseek', label: 'DeepSeek', default: false, dir: '', login_command: '', provider: 'deepseek', account: 'your DeepSeek API key', plan: { kind: 'metered', label: 'DeepSeek API' } })

  it('saves a pasted key write-only, shows only its mask, and removes it', async () => {
    m.save.mockClear()
    m.settings.mockResolvedValueOnce({ update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0, deepseek_key_set: false })
    m.list.mockResolvedValue(response([sub({})]))
    render(<SubscriptionsSetting />)
    const input = await screen.findByLabelText('DeepSeek API key')
    expect(input).toHaveAttribute('type', 'password')
    // It says where the work goes before anything is set.
    expect(screen.getAllByText(/api\.deepseek\.com/).length).toBeGreaterThan(0)
    expect(screen.getAllByText(/Caprock itself sends nothing/).length).toBeGreaterThan(0)
    fireEvent.change(input, { target: { value: '  sk-pasted-key-0000  ' } })
    m.settings.mockResolvedValue({ update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0, deepseek_key_set: true, deepseek_key_hint: 'sk-…0000' })
    fireEvent.click(within(screen.getByLabelText('DeepSeek')).getByRole('button', { name: 'Save key' }))
    await waitFor(() => expect(m.save).toHaveBeenCalledWith({ deepseek_api_key: 'sk-pasted-key-0000' }))
    expect(await screen.findByText('sk-…0000')).toBeInTheDocument()
    expect(screen.queryByDisplayValue(/sk-pasted/)).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }))
    await waitFor(() => expect(m.save).toHaveBeenCalledWith({ deepseek_api_key: '' }))
  })

  // Kimi is DeepSeek's twin (ADR-090): the same write-only field, its own key.
  it('saves a Kimi key write-only and says it goes to api.moonshot.ai', async () => {
    m.save.mockClear()
    m.settings.mockResolvedValue({ update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0, kimi_key_set: false })
    m.list.mockResolvedValue(response([sub({})]))
    render(<SubscriptionsSetting />)
    const input = await screen.findByLabelText('Kimi API key')
    expect(input).toHaveAttribute('type', 'password')
    expect(within(screen.getByLabelText('Kimi')).getAllByText(/api\.moonshot\.ai/).length).toBeGreaterThan(0)
    fireEvent.change(input, { target: { value: 'sk-kimi-0000' } })
    fireEvent.click(within(screen.getByLabelText('Kimi')).getByRole('button', { name: 'Save key' }))
    await waitFor(() => expect(m.save).toHaveBeenCalledWith({ kimi_api_key: 'sk-kimi-0000' }))
  })

  // OpenRouter (owner, 2026-12-04, translated: "developers sometimes want to
  // use other models too"): the same block, starting on Claude.
  it('saves an OpenRouter key write-only and says Claude is the start and /model the rest', async () => {
    m.save.mockClear()
    m.settings.mockResolvedValue({ update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0, openrouter_key_set: false })
    m.list.mockResolvedValue(response([sub({})]))
    render(<SubscriptionsSetting />)
    const input = await screen.findByLabelText('OpenRouter API key')
    expect(input).toHaveAttribute('type', 'password')
    const block = screen.getByLabelText('OpenRouter')
    expect(within(block).getAllByText(/openrouter\.ai/).length).toBeGreaterThan(0)
    expect(block).toHaveTextContent(/starts on Claude/)
    expect(block).toHaveTextContent(/Models other than Claude may fail on tools/)
    expect(block).not.toHaveTextContent(/subscription key|BYOK|bring your own/i)
    fireEvent.change(input, { target: { value: 'sk-or-0000' } })
    fireEvent.click(within(block).getByRole('button', { name: 'Save key' }))
    await waitFor(() => expect(m.save).toHaveBeenCalledWith({ openrouter_api_key: 'sk-or-0000' }))
  })

  it('counts the turns it could not price instead of hiding them in the week', async () => {
    const or = sub({ id: 'openrouter', label: 'OpenRouter', default: false, dir: '', login_command: '', provider: 'openrouter', account: 'your OpenRouter API key', plan: { kind: 'metered', label: 'OpenRouter API' }, sessions_7d: 2, cost_7d_usd: 0.5, unpriced_turns_7d: 3 })
    m.settings.mockResolvedValue({ update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0, openrouter_key_set: true, openrouter_key_hint: 'sk-or-…0000' })
    m.list.mockResolvedValue(response([sub({}), or]))
    render(<SubscriptionsSetting />)
    expect(await screen.findByText(/\+ 3 unpriced turns/)).toBeInTheDocument()
  })

  // The same key for Codex and OpenCode (ADR-125): the block names all three,
  // and OpenCode's list (its own setup and OpenRouter) is not a sign-in group.
  it('names Codex and OpenCode on the key, and shows no OpenCode sign-in group', async () => {
    m.settings.mockResolvedValue({ update_checks: false, plan_kind: '', plan_label: '', plan_usd_per_month: 0, openrouter_key_set: true, openrouter_key_hint: 'sk-or-…0000' })
    const r = response([sub({})])
    r.agents.push({
      agent: 'opencode', label: 'OpenCode', installed: true,
      subscriptions: [
        sub({ agent: 'opencode', label: 'Your OpenCode setup', dir: '', login_command: '', preferred: true }),
        sub({ agent: 'opencode', id: 'openrouter', label: 'OpenRouter', default: false, dir: '', login_command: '', provider: 'openrouter' }),
      ],
    })
    m.list.mockResolvedValue(r)
    render(<SubscriptionsSetting />)
    const block = await screen.findByLabelText('OpenRouter')
    expect(block).toHaveTextContent(/Claude Code, Codex and OpenCode on your OpenRouter key/)
    expect(screen.queryByText('Your OpenCode setup')).toBeNull()
    expect(screen.queryByLabelText('OpenCode subscriptions')).toBeNull()
  })

  it('says in the launcher where Codex and OpenCode on OpenRouter run and send', () => {
    for (const agent of ['codex', 'opencode'] as const) {
      const own = sub({ agent })
      const or = sub({ agent, id: 'openrouter', label: 'OpenRouter', default: false, dir: '', login_command: '', provider: 'openrouter' })
      const { unmount } = render(<SubscriptionNote list={[own, or]} value="openrouter" onUse={() => {}} />)
      const note = screen.getByRole('note')
      expect(note).toHaveTextContent(agent === 'codex' ? /^Codex runs on Claude/ : /^OpenCode starts on Claude/)
      expect(note).toHaveTextContent(/openrouter\.ai/)
      expect(note).not.toHaveTextContent(/\/model/)
      unmount()
    }
  })

  it('says in the launcher that an OpenRouter session goes to openrouter.ai', () => {
    const or = sub({ id: 'openrouter', label: 'OpenRouter', default: false, dir: '', login_command: '', provider: 'openrouter' })
    render(<SubscriptionNote list={[sub({}), or]} value="openrouter" onUse={() => {}} />)
    expect(screen.getByRole('note')).toHaveTextContent(/openrouter\.ai/)
    expect(screen.getByRole('note')).not.toHaveTextContent(/deepseek/i)
  })

  it('is not a sign-in: no row, no Make default or Remove, and not counted toward the free number', async () => {
    m.list.mockResolvedValue(response([sub({}), sub({ id: 'a1', label: 'Work', default: false }), deepseek]))
    render(<SubscriptionsSetting />)
    await screen.findByText('Work')
    const rows = screen.getByRole('list', { name: 'Claude Code subscriptions' })
    expect(rows.querySelectorAll('li')).toHaveLength(2)
    expect(screen.queryByText(/the free number/)).toBeNull()
    // Remove is a sign-in row's action: only the added "Work" row has one.
    // The DeepSeek block's own Remove deletes the key (SecretField), not a
    // sign-in, so it is checked apart: no Make default or sign-in Remove there.
    expect(within(rows).getAllByRole('button', { name: 'Remove' })).toHaveLength(1)
    const ds = screen.getByLabelText('DeepSeek')
    expect(rows.contains(ds)).toBe(false)
    expect(within(ds).queryByRole('button', { name: /Make default/ })).toBeNull()
    expect(within(ds).queryByRole('button', { name: /Sign in/ })).toBeNull()
  })

  it('says in the launcher what it sends where, and is never offered as the way past a limit', () => {
    const soon = Date.now() / 1000 + 3600
    const full = sub({ windows: [{ window: 'five_hour', used_percentage: 95, resets_at: soon, observed_at: 0 }] })
    const { unmount } = render(<SubscriptionNote list={[full, deepseek]} value="deepseek" onUse={() => {}} />)
    expect(screen.getByRole('note')).toHaveTextContent(/api\.deepseek\.com/)
    expect(screen.getByRole('note')).toHaveTextContent(/Caprock sends nothing/)
    unmount()
    render(<SubscriptionNote list={[full, deepseek]} value="default" onUse={() => {}} />)
    expect(screen.getByRole('note')).toHaveTextContent('5% of its 5-hour window left')
    expect(screen.queryByRole('button', { name: 'DeepSeek' })).toBeNull()
  })

  it('names itself in the picker as a key, not a sign-in', () => {
    render(<SubscriptionPicker list={[sub({ label: 'Own sign-in', preferred: true }), deepseek]} value="default" onChange={() => {}} />)
    expect(screen.getByRole('option', { name: 'DeepSeek · your API key' })).toBeInTheDocument()
  })
})

describe('the near-limit note', () => {
  const soon = Date.now() / 1000 + 3600
  const list = [
    sub({ windows: [{ window: 'five_hour', used_percentage: 93, resets_at: soon, observed_at: 0 }] }),
    sub({ id: 'a1', label: 'Personal', default: false, windows: [{ window: 'five_hour', used_percentage: 12, resets_at: soon, observed_at: 0 }] }),
  ]
  it('says how full the chosen one is and offers one with room for this session', () => {
    const use = vi.fn()
    render(<SubscriptionNote list={list} value="default" onUse={use} />)
    expect(screen.getByRole('note')).toHaveTextContent('Default: 7% of its 5-hour window left')
    fireEvent.click(screen.getByRole('button', { name: 'Personal' }))
    expect(use).toHaveBeenCalledWith('a1')
  })
  it('says nothing when the chosen one has room', () => {
    const { container } = render(<SubscriptionNote list={list} value="a1" onUse={() => {}} />)
    expect(container).toBeEmptyDOMElement()
  })
})
