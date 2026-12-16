/**
 * Settings (#/settings).
 *
 * The owner's verdict on the screen this replaced (translated): "honestly,
 * NOTHING here is understandable, and it should be easy and simple." It was
 * one panel of mixed checkboxes, a plan you could see but had to change
 * somewhere else, a phone switch that took a paragraph to explain, and a
 * diagnostic table nobody but us reads.
 *
 * Now: short sections with plain titles, in the order people come here for
 * them — the phone first, because that is what the owner opened it for. Every
 * option says in one line what happens when it is on. Anything only a few
 * people need (the memory experiment, storage composition, the daemon's own
 * figures) is one click down, not on screen.
 *
 * A paired device sees only what it may: appearance (stored in its own
 * browser), storage and the install details. Settings and pairing change on
 * the machine Caprock runs on (ADR-029), and the daemon refuses them anyway.
 */
import { TeamsSetting } from '@/components/TeamsSetting'
import { TalksSetting } from '@/components/TalksSetting'
import { useEffect, useRef, useState, type CSSProperties } from 'react'
import { ThemePicker } from '@/components/ThemePicker'
import { FaceDefaultSetting } from '@/components/SessionFace'
import { api, isPairedDevice, type Status } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { StarLink } from '@/components/StarStrip'
import { SettingsNav, sectionScrollMargin, useSettingsFrame } from '@/components/SettingsNav'
import { NothingMatches, SettingsFilterContext, SettingsSearchField, useFindKey, useSettingsSearch, useShownIds } from '@/components/SettingsSearch'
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
import { Choice, Details, Section, Toggle } from '@/components/SettingsParts'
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
import { parseHash } from '@/lib/router'
import { CopySkipped, copySkippedText, movedPct } from '@/components/MoveNotice'

/**
 * The page's own way out (lib/settingsClose.ts): a × beside the heading, and
 * Escape from anywhere on the page but a field or an open dialog. In the app
 * both do what the Settings tab's × does.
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

function SettingsHeading({ onClose, explain, onExplain }: { onClose: () => void; explain?: boolean; onExplain?: (v: boolean) => void }) {
  return (
    <div data-settings-keep="" className="flex items-center gap-3 px-1 pt-1">
      <h1 className="min-w-0 flex-1 text-[28px] font-semibold tracking-[-0.01em] text-fg">Settings</h1>
      {onExplain && (
        <label className="flex min-h-9 cursor-pointer items-center gap-2.5 text-[15px] text-fg">
          <input type="checkbox" data-settings-switch="" className="h-4 w-4 accent-[var(--color-accent)]" checked={!!explain} onChange={(e) => onExplain(e.target.checked)} />
          Show explanations
        </label>
      )}
      <CloseButton onClick={onClose} label="Close settings" title="Close settings (Esc)" />
    </div>
  )
}

/**
 * #/settings/phone and #/settings/telegram: once the page has drawn, bring
 * that section into view, unfolded and lit for a moment (Pairing's
 * revealSection); #/settings/brain then scrolls on to its backup. Only scrolls: a link never shows a pairing code, which
 * turns network access on — that takes a click (openSettingsSection).
 */
function useSectionLink(ready: boolean) {
  const [hash, setHash] = useState(() => location.hash)
  useEffect(() => {
    const on = () => setHash(location.hash)
    window.addEventListener('hashchange', on)
    return () => window.removeEventListener('hashchange', on)
  }, [])
  const route = parseHash(hash)
  const section = route.name === 'settings' ? route.section : undefined
  useEffect(() => {
    if (ready && section) revealWhenDrawn(settingsSectionId(section), settingsSectionInner(section))
  }, [ready, section])
}

export function StatusScreen() {
  const close = useCloseSettings()
  useSettingsEscape(close)
  const st = useApi(() => api.status(), [], { live: false, intervalMs: 5000 })
  const page = useRef<HTMLDivElement>(null)
  const [explain, setExplain] = useExplain()
  const search = useSettingsSearch(page)
  const shown = useShownIds(search)
  // The sticky header's height: the menu sits below it, and a section
  // scrolled to lands below it (`--settings-top`, SettingsParts' Section).
  const frame = useSettingsFrame()
  // ⌘F: the search field that is drawn — the menu's from `xl`, else the one
  // above the sections.
  useFindKey(() => {
    const f = [...document.querySelectorAll<HTMLInputElement>('input[data-settings-search]')].find((i) => i.getClientRects().length > 0)
    f?.focus()
    f?.select()
  })
  const s = st.data
  useSectionLink(!!s)
  const head = <SettingsHeading onClose={close} explain={explain} onExplain={setExplain} />
  if (st.error && !s) return <div className="mx-auto grid w-full max-w-3xl gap-3">{head}<Empty title="Cannot reach the daemon">{st.error.message}</Empty></div>
  if (!s) return <div className="mx-auto grid w-full max-w-3xl gap-3">{head}<div className="px-1 text-fg-muted">loading…</div></div>
  const owner = !isPairedDevice()
  return (
    <SettingsFilterContext.Provider value={shown}>
    <div data-settings-page="" style={{ '--settings-top': `${sectionScrollMargin(frame)}px` } as CSSProperties} className="flex w-full justify-center gap-6">
    <SettingsNav root={page} search={search} frame={frame} />
    <div ref={page} data-settings-explain={explain ? 'on' : 'off'} data-settings-filtering={shown ? '' : undefined} className="grid w-full max-w-3xl gap-4">
      {head}
      {/* Where the menu is not drawn, its search sits above the sections. */}
      <SettingsSearchField search={search} className="xl:hidden" />
      {search.query.trim() && search.matches.length === 0 && <NothingMatches query={search.query} className="px-1" />}
      {/* Problems first: each one means something is not being captured or
        * cannot be started, and none of them is a preference. */}
      <Problems s={s} />
      {/* The phone first, then Telegram beside it, everywhere: in the app
        * it was eighth of eleven and the owner could not find it from the
        * sidebar's "phone, Telegram" (2026-10-13). #/settings/phone and
        * #/settings/telegram land on them. */}
      {owner && <Pairing />}
      {owner && <PhoneAlerts />}
      {owner && <TelegramChatSection />}
      {/* The other computers this one reaches (ADR-067): the sidebar's
        * + lands here with Connect a computer open, #/settings/computers too. */}
      {owner && <Computers />}
      {/* Servers the user brings and ready servers (ADR-114), apart from
        * the computers since 2026-12-16; #/settings/servers lands here. */}
      {owner && <Servers />}
      {/* Caprock Teams (ADR-120): only on a computer that joined a Teams
        * server; a solo install never sees this section. */}
      {owner && s.teams && <TeamsSetting />}
      {/* Talks (ADR-110): the people you talk with through your agents. */}
      {owner && <TalksSetting />}
      {/* After the phone and Telegram, in the desktop app what you change
        * while working: how a new agent starts, how the window and terminal
        * look, which editor opens. */}
      {isAppMode() && (
        <>
          {owner && <SpawnModeSetting />}
          {owner && <KeepAwakeSetting />}
          <AgentCloseSetting />
          {owner && <SavedPromptsSetting />}
          {owner && <TemplatesSetting />}
          <AppearanceSection />
          <TerminalSettings />
          {isTauri() && <BrowserSetting />}
          {/* Windows and Linux only: the shell offers no voice model on a Mac (ADR-104). */}
          {owner && isTauri() && <VoiceInputSetting />}
          {owner && <StatuslineSetting />}
          {owner && <EditorSetting />}
          {owner && <DefaultFolderSetting />}
          {owner && <WorktreeCleanupSetting />}
          {owner && <SubscriptionsSetting />}
          {owner && <LimitSetting />}
          {owner && <ApiErrorSetting />}
          {owner && <NeighboursSetting />}
          {owner && <OtherAppsSetting />}
          {owner && <CustomAgentsSection />}
          {owner && isTauri() && <DesktopNotifications />}
          {owner && isTauri() && <GlobalHotkey />}
          <GitHubSettings />
          {owner && <PlanSection />}
          {owner && <WindowStopSection />}
        </>
      )}
      {!isAppMode() && (
        <>
          {owner && isTauri() && <DesktopNotifications />}
          {owner && <PlanSection />}
          {owner && <WindowStopSection />}
          <AppearanceSection />
          {owner && isTauri() && <VoiceInputSetting />}
          {owner && <SpawnModeSetting />}
          {owner && <KeepAwakeSetting />}
          {owner && <SavedPromptsSetting />}
          {owner && <TemplatesSetting />}
          {owner && <StatuslineSetting />}
          {owner && <EditorSetting />}
          {owner && <DefaultFolderSetting />}
          {owner && <WorktreeCleanupSetting />}
          {owner && <SubscriptionsSetting />}
          {owner && <LimitSetting />}
          {owner && <ApiErrorSetting />}
          {owner && <NeighboursSetting />}
          {owner && <OtherAppsSetting />}
          {owner && <CustomAgentsSection />}
          <GitHubSettings />
          {owner && isTauri() && <GlobalHotkey />}
        </>
      )}
      {/* Mail is an app of its own (ADR-057, 2026-12-10): its one way in from Caprock. */}
      {owner && <CaprockMailSetting />}
      {owner && <UpdatesSetting />}
      {owner && <PrivacySection />}
      {owner && <MemorySection />}
      {owner && <BrainSection />}
      {/* Omi (ADR-128): the user's Omi memories into 2nd Brain, off until connected. */}
      {owner && <OmiSetting />}
      {/* 2nd Brain's readers: the user's own agents, over MCP (ADR-078). */}
      {owner && <McpSetting executable={s.executable} />}
      <StoragePanel owner={owner} />
      <AboutSection s={s} />
    </div>
    </div>
    </SettingsFilterContext.Provider>
  )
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

/** Second Brain built automatically (ADR-063): free for everyone, off
 *  until the user says yes (owner decision, 2026-10-14). */
function BrainSection() {
  return (
    <>
      <BrainAutoSetting />
      {/* A copy of 2nd Brain in the user's vault (ADR-117): off per folder. */}
      <BrainObsidianCopy />
    </>
  )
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
