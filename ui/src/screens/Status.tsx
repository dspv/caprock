/**
 * Settings (#/settings).
 *
 * The owner's verdict on the screen this replaced (translated): "honestly,
 * NOTHING here is understandable, and it should be easy and simple." Then,
 * 2026-12-16, of the one long page it became: "a huge list you have to dig
 * through".
 *
 * Now a home and six cards (lib/settingsRegistry.ts says which section is on
 * which). The home (#/settings, components/SettingsHome.tsx) is the problems,
 * if any, a large search over every setting, the six cards, five shortcuts
 * and *All settings A–Z*. A card's page (#/settings/agents …) is a big tile
 * per section (components/SettingsTiles.tsx), then its sections in its order,
 * folded until a tile, a link or their title opens one; #/settings/all is
 * every section on one page, A to Z, unfolded. Each
 * section is the component it always was, with the id it always had: only
 * where it is drawn changed. Every option still says in one line what happens
 * when it is on; anything few people need is one click down.
 *
 * A paired device sees only what it may: appearance (stored in its own
 * browser), GitHub, storage and the install details, so only the cards
 * holding those. Settings and pairing change on the machine Caprock runs on
 * (ADR-029), and the daemon refuses them anyway.
 */
import { TeamsSetting } from '@/components/TeamsSetting'
import { TalksSetting } from '@/components/TalksSetting'
import { Fragment, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode, type RefObject } from 'react'
import { ThemePicker } from '@/components/ThemePicker'
import { FaceDefaultSetting } from '@/components/SessionFace'
import { api, isPairedDevice, type Status } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { StarLink } from '@/components/StarStrip'
import { SettingsNav, scrollBox, sectionScrollMargin, useSettingsFrame } from '@/components/SettingsNav'
import { NothingMatches, SearchResults, SettingsFilterContext, SettingsSearchField, isOnPage, useFindKey, useSettingsSearch, useShownIds } from '@/components/SettingsSearch'
import { SettingsHome } from '@/components/SettingsHome'
import { fmtDuration, fmtUSD } from '@/lib/format'
import { Empty } from '@/components/ui'
import { PlanOptions, PlanSuggestion, usePlan } from '@/components/PlanPicker'
import { AccountPlans, planText } from '@/components/AccountPlan'
import { subscriptionsFor, useSubscriptionList } from '@/components/SubscriptionPicker'
import { Computers } from '@/components/Computers'
import { Servers } from '@/components/Servers'
import { Pairing, revealWhenDrawn, settingsSectionId, settingsSectionInner } from '@/components/Pairing'
import { PhoneAlerts } from '@/components/PhoneAlerts'
import { AdminKeyStatus } from '@/components/AdminKeyStatus'
import { TelegramChat } from '@/components/TelegramChat'
import { DesktopNotifications } from '@/components/DesktopNotifications'
import { StoragePanel } from '@/components/Storage'
import { Choice, Details, FoldByDefault, Section, Toggle } from '@/components/SettingsParts'
import { SettingsTiles } from '@/components/SettingsTiles'
import { GlobalHotkey } from '@/components/GlobalHotkey'
import { isAppMode, isMacPlatform, isTauri } from '@/lib/appmode'
import { useSidebarMode, type SidebarMode } from '@/lib/sidebarMode'
import { UI_SCALES, setUiScale, useUiScale, type UiScale } from '@/lib/uiscale'
import { TerminalSettings } from '@/components/TerminalSettings'
import { BrowserSetting } from '@/components/BrowserSetting'
import { CaprockMailSetting } from '@/components/CaprockMailSetting'
import { StatuslineSetting } from '@/components/StatuslineSetting'
import { EditorSetting } from '@/components/EditorSetting'
import { DefaultFolderSetting } from '@/components/DefaultFolderSetting'
import { CustomAgentsSetting } from '@/components/CustomAgentsSetting'
import { SavedPromptsSetting } from '@/components/SavedPromptsSetting'
import { TemplatesSetting } from '@/components/TemplatesSetting'
import { SubscriptionsSetting } from '@/components/SubscriptionsSetting'
import { LimitSetting } from '@/components/LimitSetting'
import { ApiErrorSetting } from '@/components/ApiErrorSetting'
import { NeighboursSetting } from '@/components/NeighboursSetting'
import { OtherAppsSetting } from '@/components/OtherApps'
import { SpawnModeSetting } from '@/components/SpawnModeSetting'
import { KeepAwakeSetting } from '@/components/KeepAwake'
import { AgentCloseSetting } from '@/components/AgentCloseSetting'
import { WorktreeCleanupSetting } from '@/components/WorktreeCleanupSetting'
import { GitHubSettings } from '@/components/GitHubSettings'
import { WindowStopSetting } from '@/components/WindowStopSetting'
import { BrainAutoSetting } from '@/components/BrainAutoSetting'
import { BrainObsidianCopy } from '@/components/BrainObsidianCopy'
import { McpSetting } from '@/components/McpSetting'
import { OmiSetting } from '@/components/OmiSetting'
import { SharedPictures } from '@/components/SharedPictures'
import { UpdatesSetting } from '@/components/UpdatesSetting'
import { VoiceInputSetting } from '@/components/VoiceInputSetting'
import { CloseButton, dialogOpen } from '@/components/Dialog'
import { escapeLeavesPage, useCloseSettings } from '@/lib/settingsClose'
import { CaprockItself } from '@/components/ResourceMeter'
import { InviteSetting } from '@/components/InviteColleague'
import { signIns } from '@/lib/subscriptions'
import { useRoute, type Route, type SettingsPage } from '@/lib/router'
import { allSorted, cardInfo, cardOf, sectionsOf, type SettingsContext, type SettingsEntry } from '@/lib/settingsRegistry'
import { CopySkipped, copySkippedText, movedPct } from '@/components/MoveNotice'

/**
 * The page's own way out (lib/settingsClose.ts): a × beside the heading, and
 * Escape from anywhere on the page but a field or an open dialog. On the home
 * both close Settings (in the app, what the Settings tab's × does); on a card's
 * page, or every section A–Z, both go back to the home.
 */
function useSettingsEscape(close: () => void) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!dialogOpen() && escapeLeavesPage(e)) { e.preventDefault(); close() }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [close])
}

const EXPLAIN_KEY = 'caprock-settings-explain'

/** Whether Settings shows its explanations; off by default, kept per viewer. */
function useExplain(): [boolean, (v: boolean) => void] {
  const [v, setV] = useState(() => { try { return localStorage.getItem(EXPLAIN_KEY) === 'on' } catch { return false } })
  return [v, (next) => { setV(next); try { localStorage.setItem(EXPLAIN_KEY, next ? 'on' : 'off') } catch { /* private window */ } }]
}

/** The home's heading: Settings and the × that closes it. */
function SettingsHeading({ onClose }: { onClose: () => void }) {
  return (
    <div data-settings-keep="" className="flex items-center gap-3 px-1 pt-1">
      <h1 className="min-w-0 flex-1 text-[28px] font-semibold tracking-[-0.01em] text-fg">Settings</h1>
      <CloseButton onClick={onClose} label="Close settings" title="Close settings (Esc)" />
    </div>
  )
}

/** A card's page heading: the way back to the home, the card's name, the explanations switch, and × (back too). */
function PageHeading({ title, onBack, explain, onExplain }: { title: string; onBack: () => void; explain: boolean; onExplain: (v: boolean) => void }) {
  return (
    <div data-settings-keep="" className="grid gap-1 px-1 pt-1">
      <a href="#/settings" data-settings-back="" className="inline-flex w-fit items-center gap-1.5 text-[14px] text-fg-muted hover:text-fg">
        <span aria-hidden>←</span> Settings
      </a>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <h1 className="min-w-0 flex-1 text-[28px] font-semibold tracking-[-0.01em] text-fg">{title}</h1>
        <label className="flex min-h-9 cursor-pointer items-center gap-2.5 text-[15px] text-fg">
          <input type="checkbox" data-settings-switch="" className="h-4 w-4 accent-[var(--color-accent)]" checked={explain} onChange={(e) => onExplain(e.target.checked)} />
          Show explanations
        </label>
        <CloseButton onClick={onBack} label="Back to Settings" title="Back to Settings (Esc)" />
      </div>
    </div>
  )
}

/**
 * Which Settings page a route draws: the home, a card, or every section.
 * An older link to one part (#/settings/phone) draws that part's card.
 */
export function settingsView(r: Route): 'home' | SettingsPage {
  if (r.name !== 'settings') return 'home'
  if (r.card) return r.card
  if (r.section) return cardOf(settingsSectionId(r.section)) ?? 'all'
  return 'home'
}

/**
 * #/settings/phone, #/settings/telegram …: once the page has drawn, bring
 * that section into view, unfolded and lit for a moment (revealSection);
 * #/settings/brain then scrolls on to its backup. Only scrolls: a link never
 * shows a pairing code, which turns network access on — that takes a click
 * (openSettingsSection).
 */
function useSectionLink(ready: boolean, route: Route) {
  const section = route.name === 'settings' ? route.section : undefined
  useEffect(() => {
    if (ready && section) revealWhenDrawn(settingsSectionId(section), settingsSectionInner(section))
  }, [ready, section])
}

/** A card's page starts at its top, not where the page before it was scrolled to. */
function useTopOnChange(view: string, page: RefObject<HTMLElement | null>) {
  const was = useRef(view)
  useLayoutEffect(() => {
    if (was.current === view) return
    was.current = view
    const el = page.current
    const box = el ? scrollBox(el) : null
    if (box) box.scrollTop = 0
    else if (document.scrollingElement) document.scrollingElement.scrollTop = 0
  }, [view, page])
}

export function StatusScreen() {
  const route = useRoute()
  const view = settingsView(route)
  const closeSettings = useCloseSettings()
  const toHome = useCallback(() => { location.hash = '#/settings' }, [])
  const close = view === 'home' ? closeSettings : toHome
  useSettingsEscape(close)
  const st = useApi(() => api.status(), [], { live: false, intervalMs: 5000 })
  const page = useRef<HTMLDivElement>(null)
  const [explain, setExplain] = useExplain()
  const s = st.data
  const ctx = useMemo<SettingsContext>(() => ({ owner: !isPairedDevice(), app: isAppMode(), tauri: isTauri(), teams: !!s?.teams }), [s?.teams])
  const search = useSettingsSearch(page, ctx, s ? view : 'loading')
  const shown = useShownIds(search)
  // The sticky header's height: the menu sits below it, and a section
  // scrolled to lands below it (`--settings-top`, SettingsParts' Section).
  const frame = useSettingsFrame()
  // ⌘F: the search field that is drawn — the home's, the menu's from `xl`,
  // else the one above the sections.
  useFindKey(() => {
    const f = [...document.querySelectorAll<HTMLInputElement>('input[data-settings-search]')].find((i) => i.getClientRects().length > 0)
    f?.focus()
    f?.select()
  })
  useSectionLink(!!s, route)
  useTopOnChange(view, page)

  if (st.error && !s) return <div className="mx-auto grid w-full max-w-3xl gap-3"><SettingsHeading onClose={closeSettings} /><Empty title="Cannot reach the daemon">{st.error.message}</Empty></div>
  if (!s) return <div className="mx-auto grid w-full max-w-3xl gap-3"><SettingsHeading onClose={closeSettings} /><div className="px-1 text-fg-muted">loading…</div></div>

  if (view === 'home') {
    return (
      <SettingsHome s={s} ctx={ctx} search={search} heading={<SettingsHeading onClose={closeSettings} />}>
        {/* Problems first: each one means something is not being captured or
          * cannot be started, and none of them is a preference. */}
        <Problems s={s} />
      </SettingsHome>
    )
  }

  const entries = view === 'all' ? allSorted(ctx) : sectionsOf(view, ctx)
  const title = view === 'all' ? 'All settings' : cardInfo(view).title
  const q = search.query.trim()
  const elsewhere = q ? search.matches.filter((m) => !isOnPage(page.current, m)) : []
  const hereCount = q ? search.matches.length - elsewhere.length : 0
  return (
    <SettingsFilterContext.Provider value={shown}>
    <div data-settings-page="" data-settings-view={view} style={{ '--settings-top': `${sectionScrollMargin(frame)}px` } as CSSProperties} className="flex w-full justify-center gap-6">
    <SettingsNav root={page} search={search} frame={frame} />
    <div ref={page} data-settings-explain={explain ? 'on' : 'off'} data-settings-filtering={shown ? '' : undefined} className="grid w-full max-w-3xl gap-4">
      <PageHeading title={title} onBack={toHome} explain={explain} onExplain={setExplain} />
      {/* Where the menu is not drawn, its search sits above the sections. */}
      <SettingsSearchField search={search} className="xl:hidden" />
      {q && hereCount === 0 && elsewhere.length === 0 && <NothingMatches query={q} className="px-1" />}
      {elsewhere.length > 0 && (
        <div data-settings-keep="" data-settings-elsewhere="" className="grid gap-2">
          <p className="px-1 text-[13px] font-medium text-fg-muted">Elsewhere in Settings</p>
          <SearchResults search={search} matches={elsewhere} label="Elsewhere in Settings" />
        </div>
      )}
      {/* A card's page: its tiles first, its sections folded under them. */}
      {view !== 'all' && !q && <SettingsTiles card={view} s={s} ctx={ctx} />}
      <FoldByDefault.Provider value={view !== 'all'}>
        <SectionList entries={entries} s={s} grouped={view !== 'all'} />
      </FoldByDefault.Provider>
    </div>
    </div>
    </SettingsFilterContext.Provider>
  )
}

/** A page's sections, under their group's heading where the card has groups (Agents). */
function SectionList({ entries, s, grouped }: { entries: SettingsEntry[]; s: Status; grouped: boolean }) {
  if (!grouped || !entries.some((e) => e.group)) return <>{entries.map((e) => <Fragment key={e.id}>{sectionFor(e.id, s)}</Fragment>)}</>
  const groups: { name: string; list: SettingsEntry[] }[] = []
  for (const e of entries) {
    const last = groups[groups.length - 1]
    if (last && last.name === (e.group ?? '')) last.list.push(e)
    else groups.push({ name: e.group ?? '', list: [e] })
  }
  return (
    <>
      {groups.map((g) => (
        <div key={g.name} data-settings-group={g.name} className="grid gap-4">
          {g.name && <p className="px-1 pt-2 text-[13px] font-semibold uppercase tracking-[0.06em] text-fg-faint">{g.name}</p>}
          {g.list.map((e) => <Fragment key={e.id}>{sectionFor(e.id, s)}</Fragment>)}
        </div>
      ))}
    </>
  )
}

/**
 * The component that draws each section, by its id (lib/settingsRegistry.ts).
 * Which ones a page draws is the registry's gates (owner, app, Tauri, Teams),
 * the same tests this page made inline before the cards.
 */
function sectionFor(id: string, s: Status): ReactNode {
  switch (id) {
    // Agents
    case 'settings-new-sessions': return <SpawnModeSetting />
    case 'settings-closing-a-tab': return <AgentCloseSetting />
    case 'settings-custom-agents': return <CustomAgentsSection />
    case 'settings-statusline': return <StatuslineSetting />
    case 'subscriptions': return <SubscriptionsSetting />
    case 'settings-plan': return <PlanSection />
    case 'limit-reached': return <LimitSetting />
    case 'api-error': return <ApiErrorSetting />
    case 'settings-pause-at-the-plan-limit': return <WindowStopSection />
    case 'settings-projects': return <DefaultFolderSetting />
    case 'settings-worktrees': return <WorktreeCleanupSetting />
    case 'project-templates': return <TemplatesSetting />
    case 'saved-prompts': return <SavedPromptsSetting />
    case 'settings-other-apps': return <OtherAppsSetting />
    case 'neighbours': return <NeighboursSetting />
    // Devices. The phone and the other computers this one reaches (ADR-067):
    // the sidebar's + lands on Computers with Connect a computer open.
    case 'settings-phone': return <Pairing />
    case 'settings-computers': return <Computers />
    // Servers the user brings and ready servers (ADR-114).
    case 'settings-servers': return <Servers />
    case 'settings-keep-awake': return <KeepAwakeSetting />
    case 'settings-desktop-notifications': return <DesktopNotifications />
    // Apps & alerts
    case 'telegram': return <PhoneAlerts />
    case 'settings-chat-from-telegram': return <TelegramChatSection />
    case 'settings-github': return <GitHubSettings />
    // Omi (ADR-128): the user's Omi memories into 2nd Brain, off until connected.
    case 'settings-omi': return <OmiSetting />
    // Mail is an app of its own (ADR-057, 2026-12-10): its one way in from Caprock.
    case 'settings-caprock-mail': return <CaprockMailSetting />
    // Talks (ADR-110): the people you talk with through your agents.
    case 'talks': return <TalksSetting />
    // Caprock Teams (ADR-120): only on a computer that joined a Teams server.
    case 'settings-teams': return <TeamsSetting />
    // 2nd Brain
    case 'settings-memory-between-sessions': return <MemorySection />
    // Second Brain built automatically (ADR-063), and its backup (ADR-119).
    case 'settings-2nd-brain': return <BrainAutoSetting />
    // A copy of 2nd Brain in the user's vault (ADR-117): off per folder.
    case 'settings-2nd-brain-in-obsidian': return <BrainObsidianCopy />
    // 2nd Brain's readers: the user's own agents, over MCP (ADR-078).
    case 'settings-use-caprock-from-your-agents-mcp': return <McpSetting executable={s.executable} />
    // Look & input
    case 'settings-appearance': return <AppearanceSection />
    case 'settings-terminal': return <TerminalSettings />
    case 'settings-global-shortcut': return <GlobalHotkey />
    // Windows and Linux only: the shell offers no voice model on a Mac (ADR-104).
    case 'settings-voice-input': return <VoiceInputSetting />
    case 'settings-editor': return <EditorSetting />
    case 'settings-in-app-browser-beta': return <BrowserSetting />
    // Updates & privacy
    case 'settings-updates': return <UpdatesSetting />
    case 'settings-privacy': return <PrivacySection />
    case 'settings-storage': return <StoragePanel owner={!isPairedDevice()} />
    case 'settings-about-this-install': return <AboutSection s={s} />
    default: return null
  }
}


function PlanSection() {
  const [plan, savePlan] = usePlan()
  // More than one Claude Code sign-in: a plan per account (AccountPlan).
  const all = useSubscriptionList().all
  const accounts = signIns(subscriptionsFor(all, 'claude'))
  // Codex's sign-ins each keep their own plan — ChatGPT's or the OpenAI API —
  // shown once one is signed in or has a plan: a Claude plan never stands for them.
  const codexAccounts = signIns(subscriptionsFor(all, 'codex'))
  const showCodex = codexAccounts.some((s) => s.signed_in || s.plan || !s.default)
  if (!plan) return null
  const current = planText(plan, fmtUSD) || 'not set'
  const own = accounts.find((a) => a.default)
  return (
    <Section title="Plan">
      {accounts.length > 1 ? (
        <div className="grid gap-2">
          <p className="text-[12px] leading-relaxed text-fg-muted">
            How you pay for each Claude Code account, so Caprock can set its sessions&rsquo; usage against the right plan. It never guesses, so it asks; where Claude Code names an account&rsquo;s plan, it offers that to confirm. An account with no plan of its own uses the main one, your own sign-in&rsquo;s.
          </p>
          <AccountPlans list={accounts} main={plan} saveMain={savePlan} />
        </div>
      ) : (
        <div className="grid gap-2">
          <div className="flex flex-wrap items-baseline gap-x-2">
            <span className="text-fg">Your plan:</span>
            <span className={`mono ${plan.plan_kind ? 'text-fg' : 'text-accent'}`}>{current}</span>
          </div>
          <p className="text-[12px] leading-relaxed text-fg-muted">
            How you pay for Claude Code, so Caprock can set your usage against it. It never guesses, so it asks.
          </p>
          {own && <PlanSuggestion sub={own} current={plan} onUse={savePlan} />}
          <div className="max-w-sm rounded-md border border-border p-1.5">
            <PlanOptions plan={plan} onSave={savePlan} />
          </div>
        </div>
      )}
      {showCodex && (
        <div className="mt-3 grid gap-2" data-codex-plans>
          <h3 className="text-[12px] font-medium text-fg-muted">Codex</h3>
          <p className="text-[12px] leading-relaxed text-fg-muted">
            How you pay for each Codex sign-in — a ChatGPT plan or the OpenAI API — so its sessions are set against it. Your Claude plan never stands for Codex; where Codex&rsquo;s own sign-in names its ChatGPT plan, Caprock offers that to confirm.
          </p>
          <AccountPlans list={codexAccounts} main={plan} saveMain={savePlan} />
        </div>
      )}
      <AdminKeyStatus />
    </Section>
  )
}

/** The plan-window stop: free, live for everyone (2026-11-27). */
function WindowStopSection() {
  return <WindowStopSetting />
}

/** Talking to the agents from Telegram (ADR-047): free, under the alerts it
 *  builds on (owner decision, 2026-11-27: parity with Orca). */
function TelegramChatSection() {
  return <TelegramChat />
}

/** Custom agents (ADR-046): free (owner decision, 2026-11-27: parity with
 *  Orca). */
function CustomAgentsSection() {
  return <CustomAgentsSetting />
}

function AppearanceSection() {
  return (
    <Section title="Appearance">
      {/* The palettes as large swatches, Dark then Light; hovering one tries it on the page. */}
      <ThemePicker size="cards" />
      {isTauri() && <InterfaceSize />}
      <SidebarModeSetting />
      <FaceDefaultSetting />
      <p className="text-[12px] text-fg-muted">Saved in this browser only.</p>
    </Section>
  )
}

/** Projects (Tree) or Tabs (Flat, the tabs' order): lib/sidebarMode.ts. */
function SidebarModeSetting() {
  const [mode, setMode] = useSidebarMode()
  return (
    <div className="space-y-1">
      <Choice<SidebarMode>
        label="Sidebar"
        value={mode}
        options={[{ value: 'tree', label: 'Projects' }, { value: 'flat', label: 'Tabs' }]}
        onChange={setMode}
      />
      <p className="text-[12px] text-fg-muted">
        What sits under Open, which lists every tab in the tabs&rsquo; order: Projects, each folded to a line that unfolds to its sessions; or Tabs, the sessions running with no tab as one list.
      </p>
    </div>
  )
}


/** The desktop app's zoom; a browser has its own (lib/uiscale). */
function InterfaceSize() {
  const scale = useUiScale()
  const isMac = isMacPlatform()
  return (
    <div className="space-y-1">
      <Choice
        label="Interface size"
        value={String(scale)}
        options={UI_SCALES.map((s) => ({ value: String(s), label: `${Math.round(s * 100)}%` }))}
        onChange={(v) => setUiScale(Number(v) as UiScale)}
      />
      <p className="text-[12px] text-fg-muted">
        Or {isMac ? '⌘+ and ⌘−, ⇧⌘0 to reset' : 'Ctrl+Shift+= and Ctrl+Shift+−; reset from ⌘K'}.
      </p>
    </div>
  )
}

function PrivacySection() {
  const [plan] = usePlan()
  if (!plan) return null
  return (
    <Section title="Privacy">
      <p className="text-[12px] leading-relaxed text-fg-muted">
        The release check {plan.update_checks ? 'is on' : 'is off'} (Updates, above): it asks GitHub for the latest version number,
        and with Update automatically the app then downloads that version from GitHub. Apart from it, the Telegram messages you set
        up yourself and GitHub once you connect it, Caprock sends nothing over the internet — except what you send with a click: a
        share card to caprock.dev when you press X, Threads or LinkedIn, a survey answer, a bug report, and on Windows and Linux the
        voice model from huggingface.co when you press Download under Voice input. Everything else stays on this computer.
      </p>
      <SharedPictures />
    </Section>
  )
}

/** What each agent gets from Memory between sessions (ADR-115). */
const MEMORY_HINT =
  'When you start Claude in a folder, it is handed the last thing a session there wrote — a few paragraphs, from the past two weeks. Quick chats are skipped. ' +
  'Every agent is also told that 2nd Brain exists and how to search it: Claude Code and Gemini CLI when the session opens, Codex, Grok Build, Hermes and OpenCode in the instructions of a session Caprock starts, Cursor once its hooks are on (Cost).'
const RECALL_HINT =
  'When a prompt names a product, person, project or topic that 2nd Brain knows from a few memories, up to three of them go with that prompt — to whichever model the session uses. Each memory at most once per session. ' +
  'Claude Code, and Gemini CLI sessions Caprock starts; the other agents have no prompt hook that can add to a prompt, so they search 2nd Brain themselves.'

function MemorySection() {
  const [plan, savePlan] = usePlan()
  if (!plan) return null
  const on = plan.memory !== false
  return (
    <Section title="Memory between sessions">
      {/* Says what Claude gets, not how: "a new session" was our jargon, and
        * "remind Claude" read as an instruction to the reader. */}
      <Toggle
        checked={on}
        onChange={(v) => savePlan({ memory: v })}
        label="Claude knows what you did here last time"
        hint={MEMORY_HINT}
      />
      {on && (
        <Toggle
          checked={plan.memory_recall !== false}
          onChange={(v) => savePlan({ memory_recall: v })}
          label="Bring matching memories into my prompts"
          hint={RECALL_HINT}
        />
      )}
      {on && (
        <Details summary="Experiments">
          <Toggle
            checked={(plan.memory_holdout_pct ?? 0) > 0}
            onChange={(v) => savePlan({ memory_holdout_pct: v ? 25 : 0 })}
            label="Measure whether it helps"
            hint="One new session in four starts without it, and the Memory screen compares how fast each kind gets to its first edit."
          />
        </Details>
      )}
    </Section>
  )
}

/** Things that are wrong, each with the one action that fixes it. */
function Problems({ s }: { s: Status }) {
  const missingHooks = s.hooks ? (s.hooks.missing ?? []) : []
  return (
    <>
      {/* A dead tailer meant nothing was being captured while every other row
        * on this screen looked healthy. */}
      {s.ingest_error && (
        <Section title="Nothing new is being recorded" explained>
          <p className="text-fg-muted">
            <span className="mono text-fg break-all">{s.ingest_error}</span>. Check that
            <span className="mono text-fg"> ~/.claude</span> is readable, then restart with
            <span className="mono text-fg"> caprock down &amp;&amp; caprock up</span>.
          </p>
        </Section>
      )}
      {/* Without the copy there is no going back to an older release, and the
        * log was the one place that said so (03-contracts.md § Session key DDL). */}
      {s.upgrade_copy_skipped && (
        <Section title="No safety copy was made before the upgrade" explained>
          <CopySkipped skip={s.upgrade_copy_skipped} />
          <p className="mt-2 text-fg-muted">
            Nothing is lost and Caprock works as usual; only installing an older Caprock over this database is not
            possible.
          </p>
        </Section>
      )}
      {!s.claude_available && (
        <Section title="Claude Code was not found" explained>
          <p className="text-fg-muted">
            Caprock cannot start sessions for you, but it still records every session you start yourself. Install
            Claude Code, or make sure <span className="mono">claude</span> is on the PATH Caprock was started with.
          </p>
        </Section>
      )}
      {missingHooks.length > 0 && (
        <Section title="Live activity is a few seconds late" explained>
          <p className="text-fg-muted">
            Some Claude Code hooks are missing (<span className="mono break-words">{missingHooks.join(', ')}</span>). Run{' '}
            <span className="mono text-fg">caprock hooks install</span> to see activity as it happens.
          </p>
        </Section>
      )}
    </>
  )
}

/** The daemon's own figures — for a bug report, not for deciding anything. */
function AboutSection({ s }: { s: Status }) {
  const rows: [string, string][] = [
    ['version', s.version],
    ['url', s.url],
    ['pid', String(s.pid)],
    ['uptime', fmtDuration(s.uptime_s * 1000)],
    ['data dir', s.data_dir],
    ['pricing', `${s.pricing.version} · ${s.pricing.models} models · fetched ${s.pricing.fetched_at}${s.pricing.user_override ? ' · user override' : ''}`],
    ['pricing source', s.pricing.source],
    ['loop rule', `≥ ${s.loop_k} same-tool calls in ${s.loop_t_minutes} min · ${s.active_loops} active`],
    ['events stored', `${s.events.toLocaleString()}${s.retention_days > 0 ? ` · pruned after ${s.retention_days}d` : ' · kept forever (see Storage)'}`],
    ['orchestration', s.orchestration ? 'on (--hive)' : 'off'],
    // A feature that acts before you type is one nobody can see working. This
    // says whether it can, and for how much — and names the screen to look at.
    ['memory', s.memory && s.memory.repos > 0
      ? `on in ${s.memory.repos} ${s.memory.repos === 1 ? 'folder' : 'folders'}${s.memory.held ? `, held since ${s.memory.held}` : ''} — search it under Memory`
      : 'nothing to carry over yet — it starts once a session leaves something behind'],
    // Spawning needs the binary. When it is missing every spawn control is
    // disabled and nothing anywhere said why.
    ['claude', s.claude_available
      ? 'found on PATH — Caprock can start sessions for you'
      : 'not found on PATH — Caprock cannot start sessions, but still observes every session you start yourself'],
    ['dashboard', s.ui_built ? 'embedded build' : 'dev server / placeholder'],
  ]
  if (s.hooks) rows.push(['hooks', `${(s.hooks.installed ?? []).length}/${(s.hooks.installed ?? []).length + (s.hooks.missing ?? []).length} events registered in ${s.hooks.settings_path}${s.hooks.shim_exists ? '' : ' (shim missing)'}`])
  if (s.desktop) {
    // Percentages of a plan window, not tokens or cost — the file holds nothing
    // else, and implying otherwise would be an invented number. The app only
    // samples while it is running, so a stale reading says so.
    const d = s.desktop
    rows.push([
      'claude desktop',
      `${d.five_hour_pct}% of the 5-hour window · ${d.seven_day_pct}% of the 7-day${d.stale ? ' · last seen ' + new Date(d.at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) + ', app closed since' : ' · now'}`,
    ])
  }
  // A distinct key: React renders these rows keyed by name, and the live
  // ingest row below uses 'ingest'.
  if (s.ingest_error) rows.push(['ingest error', `STOPPED: ${s.ingest_error} — nothing is being captured`])
  if (s.events_move) rows.push(['upgrade', `moving older events into the upgraded database: ${s.events_move.moved.toLocaleString()} of ${s.events_move.total.toLocaleString()} (${movedPct(s.events_move)}%)`])
  if (s.upgrade_copy_skipped) rows.push(['upgrade copy', copySkippedText(s.upgrade_copy_skipped)])
  if (s.ingest) rows.push(['ingest', `${s.ingest.files_known} transcripts · ${s.ingest.events_stored} events stored · ${s.ingest.events_deduped} deduped · ${s.ingest.lines_malformed} malformed lines · backfill ${s.ingest.backfill_done ? 'done' : 'running'}`])
  return (
    <Section title="About this install">
      <p className="text-fg-muted">
        Caprock <span className="mono text-fg">{s.version}</span> · running for {fmtDuration(s.uptime_s * 1000)} ·{' '}
        <span className="num text-fg">{s.events.toLocaleString()}</span> events recorded ·{' '}
        <StarLink />
      </p>
      <InviteSetting />
      <CaprockItself owner={!isPairedDevice()} />
      <Details summary="Details">
        {/* Scrolls inside itself on a narrow screen rather than pushing the
          * page sideways — the fault on a phone is a body that scrolls
          * horizontally, not a table that is cut off. */}
        <div className="overflow-x-auto">
          <table className="w-full text-[12px]">
            <tbody>
              {rows.map(([k, v]) => (
                <tr key={k} className="border-b border-border/60 last:border-0">
                  <td className="w-32 py-1 pr-3 align-top text-fg-muted">{k}</td>
                  <td className="mono break-all py-1">{v}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </Details>
    </Section>
  )
}
