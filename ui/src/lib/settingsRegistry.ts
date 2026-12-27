/**
 * Every Settings section, where it lives and what finds it (owner,
 * 2026-12-16, translated: "Settings is a huge list you have to dig through").
 *
 * Settings is a home with six cards (screens/Status.tsx); each card is a page
 * of the sections listed here under it, in this order, and `#/settings/all`
 * is every section on one page, A to Z. This table is the one place that
 * says which card a section is on, so:
 *
 * - a link to a section (`openSettings(id)`, components/Pairing.tsx) routes
 *   to its card and lights it there;
 * - the search on the home finds a section whose page is not drawn, by its
 *   title, its `keywords` (the words people type for it) and its `labels`
 *   (its main controls' names, as drawn);
 * - Settings.registry.test.tsx renders every section and fails when one is
 *   drawn with no entry here, or an entry's label is no longer on screen.
 *
 * `id` is the section's DOM id (SettingsParts' Section): unchanged by the
 * regrouping, so a fold kept in the browser and every old link still apply.
 */
import type { SettingsCard } from './router'

/** What a section needs to be drawn, as the page decides it. */
export type SettingsGate =
  /** The computer Caprock runs on; a paired device never sees it (ADR-029). */
  | 'owner'
  /** The desktop app's layout (isAppMode), not the plain dashboard. */
  | 'app'
  /** The desktop app's shell itself (isTauri). */
  | 'tauri'
  /** A computer enrolled in a Caprock Teams server (ADR-120). */
  | 'teams'

export interface SettingsContext {
  owner: boolean
  app: boolean
  tauri: boolean
  teams: boolean
}

export interface SettingsEntry {
  /** The section's DOM id. */
  id: string
  /** Its title, as its header draws it. */
  title: string
  card: SettingsCard
  /** The heading it sits under on its card's page, where the card has them. */
  group?: string
  gates: SettingsGate[]
  /** Words people type for it that its title does not say. */
  keywords: string[]
  /** Its main controls' names, as drawn (the drift test checks each is on screen). */
  labels: string[]
}

export interface CardInfo {
  id: SettingsCard
  title: string
  /** One line on the card: what is inside. */
  blurb: string
}

/** The six cards, in the home's order. */
export const CARDS: readonly CardInfo[] = [
  { id: 'agents', title: 'Agents', blurb: 'How agents start, sign-ins, limits, projects' },
  { id: 'devices', title: 'Devices', blurb: 'Computers, servers, your phone, keep awake' },
  { id: 'apps', title: 'Apps & alerts', blurb: 'Alerts, Telegram, GitHub, Omi, Mail, Talks, Teams' },
  { id: 'second-brain', title: '2nd Brain', blurb: 'What your agents remember · backup' },
  { id: 'look', title: 'Look & input', blurb: 'Theme, size, terminal, shortcuts, voice' },
  { id: 'updates', title: 'Updates & privacy', blurb: "Updates, what's sent, disk space, version" },
]

const START = 'Start'
const LIMITS = 'Sign-ins & limits'
const PROJECTS = 'Projects'

/** Every section, by card, in each card's order. */
export const SETTINGS: readonly SettingsEntry[] = [
  // Agents
  { id: 'settings-new-sessions', title: 'New sessions', card: 'agents', group: START, gates: ['owner'],
    keywords: ['permission', 'permissions', 'bypass', 'skip', 'dangerous', 'mode', 'idle', 'agent', 'agents', 'codex', 'gemini', 'opencode'],
    labels: ['Start in', 'End idle chats after'] },
  { id: 'settings-closing-a-tab', title: 'Closing a tab', card: 'agents', group: START, gates: ['app'],
    keywords: ['close', 'tab', 'end', 'kill', 'stop'],
    labels: ["Agent's tab"] },
  { id: 'settings-custom-agents', title: 'Custom agents', card: 'agents', group: START, gates: ['owner'],
    keywords: ['agent', 'agents', 'codex', 'gemini', 'opencode', 'cli', 'own'],
    labels: ['Custom agents'] },
  { id: 'settings-statusline', title: 'Status line', card: 'agents', group: START, gates: ['owner'],
    keywords: ['statusline', 'status', 'bar'],
    labels: ['In Claude Code'] },
  { id: 'subscriptions', title: 'Subscriptions', card: 'agents', group: LIMITS, gates: ['owner'],
    keywords: ['account', 'accounts', 'login', 'log', 'signin', 'sign', 'profile', 'openrouter', 'deepseek', 'kimi', 'provider'],
    labels: ['Subscriptions'] },
  { id: 'settings-plan', title: 'Plan', card: 'agents', group: LIMITS, gates: ['owner'],
    keywords: ['pay', 'paid', 'price', 'pricing', 'pro', 'max', 'ultra', 'chatgpt', 'team', 'seat', 'billing'],
    labels: ['Your plan:'] },
  { id: 'limit-reached', title: 'When a limit is reached', card: 'agents', group: LIMITS, gates: ['owner'],
    keywords: ['limit', 'rate', 'quota', 'kimi', 'deepseek', 'fallback', 'switch', 'continue'],
    labels: ['When a limit is reached'] },
  { id: 'api-error', title: 'After an API error', card: 'agents', group: LIMITS, gates: ['owner'],
    keywords: ['error', 'overloaded', 'resume', 'retry', '500', '529'],
    labels: ['Resume after API errors'] },
  { id: 'settings-pause-at-the-plan-limit', title: 'Pause at the plan limit', card: 'agents', group: LIMITS, gates: ['owner'],
    keywords: ['limit', 'quota', 'pause', 'window', 'stop'],
    labels: ['Pause at'] },
  { id: 'settings-projects', title: 'Projects', card: 'agents', group: PROJECTS, gates: ['owner'],
    keywords: ['folder', 'directory', 'path', 'default'],
    labels: ['Projects'] },
  { id: 'settings-worktrees', title: 'Worktrees', card: 'agents', group: PROJECTS, gates: ['owner'],
    keywords: ['worktree', 'worktrees', 'branch', 'copy', 'copies', 'cleanup'],
    labels: ['Finished copies'] },
  { id: 'project-templates', title: 'Project templates', card: 'agents', group: PROJECTS, gates: ['owner'],
    keywords: ['template', 'templates', 'scaffold', 'new project'],
    labels: ['Project templates'] },
  { id: 'saved-prompts', title: 'Saved prompts and commands', card: 'agents', group: PROJECTS, gates: ['owner'],
    keywords: ['prompt', 'prompts', 'snippet', 'snippets', 'command', 'commands', 'slash'],
    labels: ['Saved prompts and commands'] },
  { id: 'settings-other-apps', title: 'Sessions from other apps', card: 'agents', group: PROJECTS, gates: ['owner'],
    keywords: ['import', 'orca', 't3', 'cursor', 'conductor', 'other', 'apps', 'history'],
    labels: ['Orca', 'T3 Code', 'Turn a tool off'] },
  { id: 'neighbours', title: 'Sessions in one repository', card: 'agents', group: PROJECTS, gates: ['owner'],
    keywords: ['neighbour', 'neighbours', 'neighbor', 'neighbors', 'parallel', 'same', 'repository', 'repo'],
    labels: ['Sessions in one repository'] },

  // Devices
  { id: 'settings-phone', title: 'Use on your phone', card: 'devices', gates: ['owner'],
    keywords: ['phone', 'mobile', 'iphone', 'ios', 'android', 'tablet', 'qr', 'pair', 'pairing', 'remote', 'anywhere', 'tailscale'],
    labels: ['Use on your phone'] },
  { id: 'settings-computers', title: 'Computers', card: 'devices', gates: ['owner'],
    keywords: ['computer', 'computers', 'mac', 'pc', 'laptop', 'machine', 'machines', 'connect', 'link', 'code', 'join'],
    labels: ['Bring my Git and GitHub/GitLab sign-ins to computers I link'] },
  { id: 'settings-servers', title: 'Servers', card: 'devices', gates: ['owner'],
    keywords: ['server', 'servers', 'vm', 'vps', 'virtual', 'ssh', 'cloud', 'hetzner', 'digitalocean', 'ready', 'host'],
    labels: ['Servers'] },
  { id: 'settings-keep-awake', title: 'Keep awake', card: 'devices', gates: ['owner'],
    keywords: ['sleep', 'awake', 'caffeinate', 'lid', 'battery', 'power'],
    labels: ['Stay awake'] },
  { id: 'settings-desktop-notifications', title: 'Desktop notifications', card: 'devices', gates: ['owner', 'tauri'],
    keywords: ['notification', 'notifications', 'notify', 'alert', 'alerts', 'sound', 'banner', 'menu bar'],
    labels: ['When a session needs you'] },

  // Apps & alerts
  { id: 'telegram', title: 'Telegram', card: 'apps', gates: ['owner'],
    keywords: ['token', 'bot', 'botfather', 'telegram', 'alert', 'alerts', 'notify', 'notification', 'notifications', 'message'],
    labels: ['Telegram'] },
  { id: 'settings-chat-from-telegram', title: 'Chat from Telegram', card: 'apps', gates: ['owner'],
    keywords: ['chat', 'reply', 'telegram', 'talk'],
    labels: ['Chat from Telegram'] },
  { id: 'settings-github', title: 'GitHub', card: 'apps', gates: [],
    keywords: ['git', 'pull', 'pr', 'ci', 'actions', 'gh', 'token', 'review'],
    labels: ['GitHub'] },
  { id: 'settings-omi', title: 'Omi', card: 'apps', gates: ['owner'],
    keywords: ['wearable', 'pendant', 'necklace', 'conversations', 'integration', 'integrations'],
    labels: ['Omi'] },
  { id: 'settings-pocket', title: 'Pocket', card: 'apps', gates: ['owner'],
    keywords: ['wearable', 'recorder', 'voice recorder', 'heypocket', 'recordings', 'meetings', 'integration', 'integrations'],
    labels: ['Pocket'] },
  { id: 'settings-caprock-mail', title: 'Caprock Mail', card: 'apps', gates: ['owner'],
    keywords: ['mail', 'email', 'imap', 'inbox'],
    labels: ['Caprock Mail'] },
  { id: 'talks', title: 'Talks', card: 'apps', gates: ['owner'],
    keywords: ['talk', 'talks', 'person', 'people', 'invite', 'colleague'],
    labels: ['Talks'] },
  { id: 'settings-teams', title: 'Teams', card: 'apps', gates: ['owner', 'teams'],
    keywords: ['team', 'teams', 'company', 'usage', 'report'],
    labels: ['Send usage reports'] },

  // 2nd Brain
  { id: 'settings-memory-between-sessions', title: 'Memory between sessions', card: 'second-brain', gates: ['owner'],
    keywords: ['memory', 'remember', 'recall', 'context'],
    labels: ['Claude knows what you did here last time'] },
  { id: 'settings-2nd-brain', title: '2nd Brain', card: 'second-brain', gates: ['owner'],
    keywords: ['brain', 'graph', 'notes', 'second', 'backup', 'restore', 'cloud', 'memories'],
    labels: ['Build it from finished sessions'] },
  { id: 'settings-2nd-brain-in-obsidian', title: '2nd Brain in Obsidian', card: 'second-brain', gates: ['owner'],
    keywords: ['obsidian', 'vault', 'markdown', 'notes'],
    labels: ['2nd Brain in Obsidian'] },
  { id: 'settings-use-caprock-from-your-agents-mcp', title: 'Use Caprock from your agents (MCP)', card: 'second-brain', gates: ['owner'],
    keywords: ['mcp', 'tools', 'tool', 'agents', 'agent', 'claude', 'codex', 'server', 'integration'],
    labels: ['Use the full path to caprock'] },

  // Look & input
  { id: 'settings-appearance', title: 'Appearance', card: 'look', gates: [],
    keywords: ['theme', 'dark', 'light', 'colour', 'color', 'palette', 'mode', 'sidebar', 'zoom', 'scale', 'size', 'face'],
    labels: ['Sidebar'] },
  { id: 'settings-terminal', title: 'Terminal', card: 'look', gates: ['app'],
    keywords: ['font', 'shell', 'cursor', 'scrollback', 'composer', 'colours', 'colors', 'line height'],
    labels: ['Font', 'Composer: type in a box under the agent'] },
  { id: 'settings-global-shortcut', title: 'Global shortcut', card: 'look', gates: ['owner', 'tauri'],
    keywords: ['keys', 'shortcut', 'shortcuts', 'hotkey', 'keyboard', 'chord'],
    labels: ['Global shortcut'] },
  { id: 'settings-voice-input', title: 'Voice input', card: 'look', gates: ['owner', 'tauri'],
    keywords: ['voice', 'mic', 'microphone', 'dictation', 'dictate', 'speech', 'whisper'],
    labels: ['Voice input'] },
  { id: 'settings-editor', title: 'Editor', card: 'look', gates: ['owner'],
    keywords: ['ide', 'vscode', 'vs', 'code', 'cursor', 'zed', 'open', 'editor'],
    labels: ['Open in'] },
  { id: 'settings-in-app-browser-beta', title: 'In-app browser (beta)', card: 'look', gates: ['app', 'tauri'],
    keywords: ['browser', 'web', 'page', 'video'],
    labels: ['Open web pages in a Caprock tab'] },

  // Updates & privacy
  { id: 'settings-updates', title: 'Updates', card: 'updates', gates: ['owner'],
    keywords: ['update', 'upgrade', 'version', 'release', 'new'],
    labels: ['Tell me when a new version is out'] },
  { id: 'settings-privacy', title: 'Privacy', card: 'updates', gates: ['owner'],
    keywords: ['privacy', 'telemetry', 'data', 'tracking', 'sent', 'share'],
    labels: ['Privacy'] },
  { id: 'settings-storage', title: 'Storage', card: 'updates', gates: [],
    keywords: ['disk', 'database', 'space', 'storage', 'cleanup', 'retention', 'data folder', 'compress'],
    labels: ['Storage'] },
  { id: 'settings-about-this-install', title: 'About this install', card: 'updates', gates: [],
    keywords: ['version', 'bug', 'report', 'pid', 'uptime', 'about', 'install', 'invite'],
    labels: ['About this install'] },
]

const BY_ID = new Map(SETTINGS.map((e) => [e.id, e]))

/** A section's entry by its DOM id. */
export function settingsEntry(id: string): SettingsEntry | undefined {
  return BY_ID.get(id)
}

/** The card a section is on; undefined for one not listed (a problem, drawn on the home). */
export function cardOf(id: string): SettingsCard | undefined {
  return BY_ID.get(id)?.card
}

export function cardInfo(card: SettingsCard): CardInfo {
  return CARDS.find((c) => c.id === card)!
}

/** Whether the page draws this section here: every gate it has holds. */
export function shownHere(e: SettingsEntry, ctx: SettingsContext): boolean {
  return e.gates.every((g) => ctx[g])
}

/** A card's sections drawn here, in its order. */
export function sectionsOf(card: SettingsCard, ctx: SettingsContext): SettingsEntry[] {
  return SETTINGS.filter((e) => e.card === card && shownHere(e, ctx))
}

/** The cards with anything in them here: a paired device has fewer. */
export function cardsHere(ctx: SettingsContext): CardInfo[] {
  return CARDS.filter((c) => sectionsOf(c.id, ctx).length > 0)
}

const byTitle = new Intl.Collator('en', { sensitivity: 'base' })

/** Every section drawn here, by title A to Z (#/settings/all). */
export function allSorted(ctx: SettingsContext): SettingsEntry[] {
  return SETTINGS.filter((e) => shownHere(e, ctx)).sort((a, b) => byTitle.compare(a.title, b.title))
}

/** The address of the page a section is on: its card, or every section when it has none. */
export function settingsHref(id: string): string {
  const card = cardOf(id)
  return card ? `#/settings/${card}` : '#/settings/all'
}
