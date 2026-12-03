/**
 * What a project's agents are told, at a glance and a click away (owner,
 * 2026-10-14, translated: "I want to understand whether this project has a
 * prompt set up — that's important — and by a click see it if I want").
 * Two rows, because two things reach an agent:
 *
 *  - **Caprock's instructions** (`defaults.system_prompt`): appended to the
 *    system prompt of every Claude Code session Caprock starts in the
 *    project (`--append-system-prompt`), and every Codex and Grok session's
 *    developer instructions. "Set · 12 lines" or "None"; Show reads it
 *    whole, Edit (Add when none) changes it in place.
 *  - **The repository's own files** (`CLAUDE.md`, `.claude/CLAUDE.md`,
 *    `AGENTS.md`, a multi-repo project's members' too): read by the agents
 *    themselves, Caprock or not. Show reads them through the project's file
 *    API, one at a time.
 *
 * Shown where an agent is started (New agent) and on the project's page.
 * New agent passes `compact` (owner, 2026-11-24; reshaped 2026-12-03): under
 * a small *What the agent reads first* label, one framed box of two one-line
 * rows — *Project instructions* "from Caprock, for this project only" with
 * its state ("none yet", "Set · 12 lines") and *Write* (*Edit* when set) and
 * *Draft for me* (*Update*), then *Repository files* with the file names and
 * *Show*. The explanations are the rows' and buttons' hover text; the one
 * line kept is the warning that this agent is not given them. *Suggest
 * updates* moves into the editor and the draft's review, beside their
 * buttons, rather than standing as a line of its own.
 *
 * Kept current by 2nd Brain's reader (ADR-122; owner, 2026-12-03,
 * translated: "I'm too lazy to write them, but every time I start a session
 * I think: it would be great to update it"): *Draft* (*Update* when set)
 * asks the reader the user chose in 2nd Brain for short, project-specific
 * instructions from the project's decisions, without repeating the
 * repository's own files; the row says *Drafting…* with Cancel, then opens
 * a review — the draft to edit, what it adds and removes, a line of why per
 * change, the read's reported cost — saved only by Save. *Suggest updates*
 * lets the daemon draft one in the background after a new decision, at most
 * once a day; it waits on the row as *Update suggested · Review*.
 */
import { useCallback, useEffect, useRef, useState } from 'react'
import { errText } from '@/lib/api'
import { instructionsPatch, projectsApi, suggestPatch, type InstructionsDraft, type Project } from '@/lib/projects'
import { filesApi } from '@/lib/files'
import { DRAFT_WHY, READER_SETTING, diffSummary, draftUsage, lineDiff } from '@/lib/instructionsDraft'
import { instructionsState, repoFilesLabel } from '@/lib/projectWizard'

export const INSTRUCTIONS_HINT = 'given to every Claude Code, Codex and Grok session Caprock starts in this project'

/** The agents Caprock hands its instructions to. */
const TAKES_INSTRUCTIONS = new Set(['claude', 'codex', 'grok'])

export function ProjectInstructions({ project, agent, onSaved, compact = false }: {
  project: Project
  /** The agent about to start, when there is one: another agent is told it gets none of Caprock's. */
  agent?: string
  onSaved?: (p: Project) => void
  /** No explanation lines: they are the hover text instead (New agent). */
  compact?: boolean
}) {
  const saved = project.defaults?.system_prompt ?? ''
  const state = instructionsState(saved)
  const files = project.instruction_files ?? []
  const [editing, setEditing] = useState(false)
  const [showOwn, setShowOwn] = useState(false)
  const [showFiles, setShowFiles] = useState(false)
  const [text, setText] = useState(saved)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const takes = !agent || TAKES_INSTRUCTIONS.has(agent)
  const ownWhy = takes ? `Claude Code · Codex · Grok${!state.set ? ' — set them once, and every new session here starts with them.' : ''}` : 'Not given to this agent: Claude Code, Codex and Grok only'
  const filesWhy = files.length ? 'Read by the agents themselves, whoever starts them' : 'Nothing in the repository itself tells agents what to do'
  // Compact, the explanation is each row's and button's hover text.
  const ownTip = compact ? ownWhy : undefined
  const filesTip = compact ? filesWhy : undefined

  const save = async () => {
    setBusy(true)
    setError('')
    try {
      const p = await projectsApi.patch(project.id, instructionsPatch(project.defaults, text))
      onSaved?.(p)
      setEditing(false)
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(false)
    }
  }

  // A draft by 2nd Brain's reader (ADR-122): written here (drafting), or
  // by the daemon (project.instructions_draft), then reviewed.
  const [drafting, setDrafting] = useState(false)
  const [pending, setPending] = useState<InstructionsDraft | null>(null)
  const [reviewing, setReviewing] = useState(false)
  const [draftText, setDraftText] = useState('')
  const [noDraft, setNoDraft] = useState<InstructionsDraft['why'] | ''>('')
  const [draftError, setDraftError] = useState('')
  const [suggest, setSuggest] = useState(!!project.defaults?.suggest_instruction_updates)
  const abort = useRef<AbortController | null>(null)
  const remoteState = project.instructions_draft
  const elsewhere = remoteState === 'drafting' && !drafting

  useEffect(() => setSuggest(!!project.defaults?.suggest_instruction_updates), [project.defaults?.suggest_instruction_updates])

  // Only a listed project has drafts, and its view says when one waits:
  // nothing is asked otherwise.
  const listed = /^\d+$/.test(project.id)
  const loadPending = useCallback(() => {
    if (remoteState !== 'ready') {
      setPending((p) => (p && remoteState === undefined ? null : p))
      return
    }
    let alive = true
    projectsApi.pendingInstructions(project.id).then(
      (v) => { if (alive) setPending(v.draft && v.draft.drafted ? v.draft : null) },
      () => { /* an older daemon, or a paired device: no drafts here */ },
    )
    return () => { alive = false }
  }, [project.id, remoteState])
  // Read again whenever the project says its draft changed.
  useEffect(() => loadPending(), [loadPending])

  const openReview = (d: InstructionsDraft) => {
    setPending(d)
    setDraftText(d.text)
    setReviewing(true)
    setEditing(false)
    setShowOwn(false)
  }

  const draft = async () => {
    const ctl = new AbortController()
    abort.current = ctl
    setDrafting(true)
    setNoDraft('')
    setDraftError('')
    setReviewing(false)
    try {
      const d = await projectsApi.draftInstructions(project.id, ctl.signal)
      if (ctl.signal.aborted) return
      if (d.drafted) openReview(d)
      else setNoDraft(d.why ?? 'failed')
    } catch (e) {
      if (!ctl.signal.aborted) setDraftError(errText(e))
    } finally {
      if (abort.current === ctl) {
        abort.current = null
        setDrafting(false)
      }
    }
  }

  // Cancel stops the read on the daemon too: the request goes, and the
  // DELETE stops one the daemon started itself.
  const cancelDraft = () => {
    abort.current?.abort()
    abort.current = null
    setDrafting(false)
    projectsApi.dismissInstructions(project.id).catch(() => {})
  }

  const discard = async () => {
    setReviewing(false)
    setPending(null)
    try {
      await projectsApi.dismissInstructions(project.id)
    } catch (e) {
      setDraftError(errText(e))
    }
  }

  const saveDraft = async () => {
    setBusy(true)
    setDraftError('')
    try {
      // The daemon clears the draft once the instructions it saves changed.
      const p = await projectsApi.patch(project.id, instructionsPatch(project.defaults, draftText))
      onSaved?.(p)
      if (draftText.trim() === saved.trim()) await projectsApi.dismissInstructions(project.id).catch(() => {})
      setReviewing(false)
      setPending(null)
    } catch (e) {
      setDraftError(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const toggleSuggest = async (on: boolean) => {
    setSuggest(on)
    try {
      const p = await projectsApi.patch(project.id, suggestPatch(project.defaults, on))
      onSaved?.(p)
    } catch (e) {
      setSuggest(!on)
      setDraftError(errText(e))
    }
  }

  const draftLabel = state.set ? 'Update' : 'Draft'
  const draftTip = `${state.set ? 'Update' : 'Draft'} them with 2nd Brain’s reader, from this project’s decisions; you review before anything is saved`
  const showDrafting = drafting || elsewhere
  const showSuggested = !!pending && !reviewing && !showDrafting && !editing
  const suggestBox = (pad: boolean) => takes && listed ? (
    <label className={`flex w-fit items-center gap-1.5 text-[12.5px] leading-snug text-fg-muted ${pad ? 'pl-[18px]' : ''}`} title="After a session here, when 2nd Brain kept a new decision: at most once a day, a draft waits for your review. Nothing is saved by itself.">
      <input type="checkbox" className="h-3.5 w-3.5 accent-[var(--color-accent)]" checked={suggest} onChange={(e) => void toggleSuggest(e.target.checked)} aria-label="Suggest updates after new decisions" />
      Suggest updates after new decisions
    </label>
  ) : null
  const startEdit = () => { setText(saved); setEditing(true); setShowOwn(false) }

  // What follows the instructions' row in either layout: the text, the
  // draft's progress and review, the editor. Compact, the *Suggest updates*
  // switch is part of the editor and the review rather than a line of its own.
  const ownBody = (
    <>
      {!compact && state.set && !editing && !reviewing && !showOwn && (
        <p className="line-clamp-2 whitespace-pre-wrap pl-[18px] text-[13px] leading-snug text-fg" title={saved}>{saved}</p>
      )}
      {state.set && !editing && !reviewing && showOwn && (
        <pre aria-label="Project instructions text" className="app-scroll ml-[18px] max-h-[240px] overflow-auto whitespace-pre-wrap rounded-[8px] bg-[var(--app-row-hover)] px-3 py-2 font-[family-name:var(--font-sans)] text-[13px] leading-relaxed text-fg">{saved}</pre>
      )}
      {showDrafting && (
        <div aria-live="polite" className="flex min-w-0 items-center gap-2 pl-[18px]" data-instructions-drafting>
          <span aria-hidden="true" className="h-1.5 w-1.5 shrink-0 animate-pulse rounded-full bg-accent" />
          <span className="min-w-0 text-[13px] text-fg">Drafting…</span>
          <span className="min-w-0 truncate text-[12.5px] text-fg-muted">2nd Brain’s reader is reading this project’s decisions</span>
          <button type="button" onClick={cancelDraft} className="ml-auto h-[26px] shrink-0 rounded-[6px] px-2 text-[12.5px] text-fg-muted hover:text-fg">Cancel</button>
        </div>
      )}
      {showSuggested && pending && (
        <div className="flex min-w-0 items-center gap-2 pl-[18px]" data-instructions-suggested>
          <span aria-hidden="true" className="h-1.5 w-1.5 shrink-0 rounded-full bg-accent" />
          <span className="min-w-0 truncate text-[13px] text-fg">{pending.auto ? 'Update suggested' : 'Draft ready'}</span>
          <span aria-hidden="true" className="text-fg-faint">·</span>
          <button type="button" onClick={() => openReview(pending)} className="h-[26px] shrink-0 rounded-[6px] border border-[var(--app-hairline)] px-2 text-[12.5px] text-accent hover:bg-[var(--app-row-hover)]">Review</button>
        </div>
      )}
      {noDraft && !showDrafting && (
        <p role="status" className="pl-[18px] text-[12.5px] leading-snug text-fg-muted" data-instructions-nodraft={noDraft}>
          {DRAFT_WHY[noDraft].text}
          {DRAFT_WHY[noDraft].fix && <> <a href={READER_SETTING} className="text-accent hover:underline">{DRAFT_WHY[noDraft].fix}</a></>}
        </p>
      )}
      {draftError && !reviewing && <p role="alert" className="truncate pl-[18px] text-[12px] text-danger" title={draftError}>{draftError}</p>}
      {reviewing && pending && (
        <DraftReview
          draft={pending}
          text={draftText}
          onText={setDraftText}
          busy={busy}
          error={draftError}
          onSave={() => void saveDraft()}
          onDiscard={() => void discard()}
          extra={compact ? suggestBox(false) : null}
        />
      )}
      {editing && (
        <div className="grid min-w-0 gap-2 pl-[18px]">
          <textarea
            aria-label="Project instructions"
            className="input min-h-[120px] resize-y leading-relaxed"
            // .input is unlayered and sets mono 12px: prose says so inline.
            style={{ fontFamily: 'var(--font-sans)', fontSize: 13.5, padding: '8px 10px', borderRadius: 7 }}
            autoFocus
            placeholder="Use the Makefile, never npm. Commit with Conventional Commits. Answer in English."
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              // ⌘↩ saves here rather than starting the agent.
              if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.nativeEvent.isComposing) { e.preventDefault(); e.stopPropagation(); if (!busy) void save() }
            }}
          />
          <div className="flex flex-wrap items-center gap-2">
            {compact && suggestBox(false)}
            {error && <p role="alert" className="mr-auto min-w-0 truncate text-[12px] text-danger" title={error}>{error}</p>}
            <button type="button" onClick={() => setEditing(false)} className="ml-auto h-[30px] rounded-[7px] px-3 text-[13px] text-fg-muted hover:text-fg">Cancel</button>
            <button type="button" disabled={busy} onClick={() => void save()} className="h-[30px] rounded-[7px] bg-accent px-3.5 text-[13px] font-medium text-bg disabled:opacity-50">
              {busy ? 'Saving…' : 'Save'}
            </button>
          </div>
        </div>
      )}
    </>
  )

  if (compact) {
    // New agent (owner, 2026-12-03): under a small label, one framed box of
    // two rows — Caprock's own instructions and the repository's files —
    // each a line with its state and its buttons.
    const idle = !editing && !reviewing
    return (
      <div className="grid min-w-0 gap-1.5" data-instructions-compact>
        <span className="text-[13px] font-medium text-fg-muted">What the agent reads first</span>
        <section aria-label="Instructions for agents here" className="grid min-w-0 grid-cols-[minmax(0,1fr)] overflow-hidden rounded-[8px] border border-[var(--app-hairline)]">
          <div className="flex min-w-0 items-center gap-2 px-2.5 py-[6px]">
            <StateDot on={state.set} />
            <span className="min-w-0 flex-1 truncate text-[13px] text-fg-muted" title={ownTip}>
              <span className="font-medium text-fg">Project instructions</span>{' '}
              <span className="text-[12px] text-fg-faint">from Caprock, for this project only</span>
            </span>
            <span aria-label="Project instructions state" className={`shrink-0 whitespace-nowrap text-[12px] tabular-nums ${state.set ? 'text-fg' : 'text-fg-faint'}`}>{state.set ? state.label : 'none yet'}</span>
            <span className="flex shrink-0 items-center gap-1">
              {state.set && idle && (
                <PanelButton small label={`${showOwn ? 'Hide' : 'Show'} project instructions`} tip={ownTip} onClick={() => setShowOwn((v) => !v)} expanded={showOwn}>{showOwn ? 'Hide' : 'Show'}</PanelButton>
              )}
              {idle && (
                <PanelButton small label={`${state.set ? 'Edit' : 'Write'} project instructions`} tip={ownTip} onClick={startEdit}>{state.set ? 'Edit' : 'Write'}</PanelButton>
              )}
              {idle && !showDrafting && takes && listed && (
                <PanelButton small label={`${draftLabel} project instructions with 2nd Brain`} tip={draftTip} onClick={() => void draft()}>{state.set ? 'Update' : 'Draft for me'}</PanelButton>
              )}
            </span>
          </div>
          <div className="grid min-w-0 gap-1.5 px-2.5 pb-2 empty:hidden">
            {!takes && <p className="pl-[18px] text-[12.5px] leading-snug text-fg-muted">Not given to this agent: Claude Code, Codex and Grok only</p>}
            {ownBody}
          </div>
          <div className="flex min-w-0 items-center gap-2 border-t border-[var(--app-hairline)] px-2.5 py-[6px]">
            <StateDot on={files.length > 0} />
            <span className="min-w-0 flex-1 truncate text-[13px]" title={filesTip}>
              <span className="font-medium text-fg">Repository files</span>{' '}
              <span aria-label="Repository instruction files" className={`mono text-[12px] ${files.length ? 'text-fg' : 'text-fg-faint'}`}>
                {files.length ? repoFilesLabel(files) : 'no CLAUDE.md or AGENTS.md'}
              </span>
            </span>
            {files.length > 0 && (
              <PanelButton small label={`${showFiles ? 'Hide' : 'Show'} the repository’s files`} tip={filesTip} onClick={() => setShowFiles((v) => !v)} expanded={showFiles}>{showFiles ? 'Hide' : 'Show'}</PanelButton>
            )}
          </div>
          {showFiles && files.length > 0 && <div className="grid min-w-0 px-2.5 pb-2"><RepoFiles projectId={project.id} files={files} /></div>}
        </section>
      </div>
    )
  }

  return (
    <section aria-label="Instructions for agents here" className="grid min-w-0 grid-cols-[minmax(0,1fr)] overflow-hidden rounded-[10px] border border-[var(--app-hairline)]">
      <div className="grid min-w-0 gap-1.5 px-3.5 py-3">
        <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1.5">
          <StateDot on={state.set} />
          <span className="text-[13.5px] font-medium text-fg" title={ownTip}>Project instructions</span>
          <span aria-label="Project instructions state" className={`text-[13.5px] tabular-nums ${state.set ? 'text-fg' : 'text-fg-muted'}`}>{state.label}</span>
          <span className="ml-auto flex shrink-0 items-center gap-1">
            {state.set && !editing && !reviewing && (
              <PanelButton label={`${showOwn ? 'Hide' : 'Show'} project instructions`} tip={ownTip} onClick={() => setShowOwn((v) => !v)} expanded={showOwn}>{showOwn ? 'Hide' : 'Show'}</PanelButton>
            )}
            {!editing && !reviewing && (
              <PanelButton label={`${state.set ? 'Edit' : 'Add'} project instructions`} tip={ownTip} onClick={startEdit}>{state.set ? 'Edit' : 'Add'}</PanelButton>
            )}
            {!editing && !reviewing && !showDrafting && takes && listed && (
              <PanelButton label={`${draftLabel} project instructions with 2nd Brain`} tip={draftTip} onClick={() => void draft()}>{draftLabel}</PanelButton>
            )}
          </span>
        </div>
        <p className="pl-[18px] text-[12.5px] leading-snug text-fg-muted">
          {takes ? 'Claude Code · Codex · Grok' : 'Not given to this agent: Claude Code, Codex and Grok only'}
          {!state.set && !editing && !reviewing && <span className="text-fg-faint"> — set them once, and every new session here starts with them.</span>}
        </p>
        {suggestBox(true)}
        {ownBody}
      </div>
      <div className="grid min-w-0 gap-1.5 border-t border-[var(--app-hairline)] px-3.5 py-3">
        <div className="flex min-w-0 items-center gap-2.5">
          <StateDot on={files.length > 0} />
          <span className="shrink-0 text-[13.5px] font-medium text-fg" title={filesTip}>Repository’s own</span>
          <span aria-label="Repository instruction files" className={`mono min-w-0 truncate text-[12.5px] ${files.length ? 'text-fg' : 'text-fg-muted'}`} title={files.join(', ')}>
            {files.length ? repoFilesLabel(files) : 'no CLAUDE.md or AGENTS.md'}
          </span>
          {files.length > 0 && (
            <span className="ml-auto shrink-0">
              <PanelButton label={`${showFiles ? 'Hide' : 'Show'} the repository’s files`} tip={filesTip} onClick={() => setShowFiles((v) => !v)} expanded={showFiles}>{showFiles ? 'Hide' : 'Show'}</PanelButton>
            </span>
          )}
        </div>
        <p className="pl-[18px] text-[12.5px] leading-snug text-fg-muted">{filesWhy}</p>
        {showFiles && files.length > 0 && <RepoFiles projectId={project.id} files={files} />}
      </div>
    </section>
  )
}

/**
 * The review of a draft: the text to edit, what it adds and removes against
 * the instructions now, one line of why per change, and what the read cost
 * as the reader reported it. Save saves what is in the editor; Discard drops
 * the draft. Nothing is saved without Save.
 */
function DraftReview({ draft, text, onText, busy, error, onSave, onDiscard, extra }: {
  draft: InstructionsDraft
  text: string
  onText: (t: string) => void
  busy: boolean
  error: string
  onSave: () => void
  onDiscard: () => void
  /** Beside Discard and Save: compact, the *Suggest updates* switch. */
  extra?: React.ReactNode
}) {
  const diff = lineDiff(draft.base, text)
  const changed = diff.filter((l) => l.kind !== 'same')
  const usage = draftUsage(draft)
  return (
    <div className="grid min-w-0 gap-2 pl-[18px]" data-instructions-review>
      <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
        <span className="text-[13px] font-medium text-fg">{draft.auto ? 'Suggested update' : 'Draft'}</span>
        <span className="text-[12.5px] text-fg-muted" data-instructions-diffsum>{diffSummary(diff)}</span>
        {usage && <span className="ml-auto text-[12px] tabular-nums text-fg-faint" data-instructions-usage title="As the reader reported it">{usage}</span>}
      </div>
      <textarea
        aria-label="Drafted project instructions"
        className="input min-h-[120px] resize-y leading-relaxed"
        style={{ fontFamily: 'var(--font-sans)', fontSize: 13.5, padding: '8px 10px', borderRadius: 7 }}
        value={text}
        onChange={(e) => onText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.nativeEvent.isComposing) { e.preventDefault(); e.stopPropagation(); if (!busy) onSave() }
        }}
      />
      {changed.length > 0 && (
        <ul aria-label="Changes against the instructions now" className="app-scroll grid max-h-[140px] min-w-0 gap-px overflow-auto rounded-[8px] bg-[var(--app-row-hover)] px-2.5 py-1.5 text-[12.5px] leading-snug">
          {changed.map((l, i) => (
            <li key={i} className={`flex min-w-0 gap-1.5 ${l.kind === 'add' ? 'text-ok' : 'text-danger line-through decoration-[var(--app-hairline-strong)]'}`}>
              <span aria-hidden="true" className="mono w-2 shrink-0">{l.kind === 'add' ? '+' : '−'}</span>
              <span className="sr-only">{l.kind === 'add' ? 'Added: ' : 'Removed: '}</span>
              <span className="min-w-0 [overflow-wrap:anywhere]">{l.text}</span>
            </li>
          ))}
        </ul>
      )}
      {draft.reasons.length > 0 && (
        <ul aria-label="Why" className="grid min-w-0 gap-0.5 text-[12.5px] leading-snug text-fg-muted">
          {draft.reasons.map((r, i) => (
            <li key={i} className="flex min-w-0 gap-1.5"><span aria-hidden="true" className="text-fg-faint">why</span><span className="min-w-0 [overflow-wrap:anywhere]">{r}</span></li>
          ))}
        </ul>
      )}
      <div className="flex flex-wrap items-center gap-2">
        {extra}
        {error && <p role="alert" className="mr-auto min-w-0 truncate text-[12px] text-danger" title={error}>{error}</p>}
        <button type="button" onClick={onDiscard} className="ml-auto h-[30px] rounded-[7px] px-3 text-[13px] text-fg-muted hover:text-fg">Discard</button>
        <button type="button" disabled={busy} onClick={onSave} className="h-[30px] rounded-[7px] bg-accent px-3.5 text-[13px] font-medium text-bg disabled:opacity-50">
          {busy ? 'Saving…' : 'Save'}
        </button>
      </div>
    </div>
  )
}

function StateDot({ on }: { on: boolean }) {
  return <span aria-hidden="true" className={`h-2 w-2 shrink-0 rounded-full ${on ? 'bg-ok' : 'border border-[var(--app-hairline-strong)]'}`} />
}

function PanelButton({ label, tip, onClick, expanded, small = false, children }: { label: string; tip?: string; onClick: () => void; expanded?: boolean; small?: boolean; children: React.ReactNode }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={tip ? `${label}: ${tip}` : label}
      onClick={onClick}
      aria-expanded={expanded}
      className={`rounded-[7px] border border-[var(--app-hairline)] text-fg hover:bg-[var(--app-row-hover)] ${small ? 'h-[24px] whitespace-nowrap px-2 text-[12px]' : 'h-[28px] px-3 text-[13px]'}`}
    >
      {children}
    </button>
  )
}

/** The repository's instruction files, one shown at a time, read on demand. */
export function RepoFiles({ projectId, files }: { projectId: string; files: readonly string[] }) {
  const [pick, setPick] = useState(files[0] ?? '')
  const [text, setText] = useState<string | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    if (!pick) return
    let alive = true
    setText(null)
    setError('')
    filesApi.read({ projectId, worktree: '' }, pick).then(
      (f) => { if (alive) setText(f.binary ? '' : f.text + (f.truncated ? '\n…' : '')) },
      (e) => { if (alive) setError(errText(e)) },
    )
    return () => { alive = false }
  }, [projectId, pick])
  return (
    <div className="grid min-w-0 gap-1.5 pl-[18px]">
      {files.length > 1 && <FileTabs files={files} pick={pick} onPick={setPick} />}
      {error ? (
        <p role="alert" className="text-[12.5px] text-danger">{error}</p>
      ) : (
        <pre aria-label={`${pick} text`} className="app-scroll max-h-[240px] overflow-auto whitespace-pre-wrap rounded-[8px] bg-[var(--app-row-hover)] px-3 py-2 text-[12px] leading-relaxed text-fg">{text ?? 'Reading…'}</pre>
      )}
    </div>
  )
}

export function FileTabs({ files, pick, onPick }: { files: readonly string[]; pick: string; onPick: (f: string) => void }) {
  return (
    <div role="tablist" aria-label="Instruction files" className="flex min-w-0 flex-wrap gap-1">
      {files.map((f) => (
        <button
          key={f}
          type="button"
          role="tab"
          aria-selected={f === pick}
          onClick={() => onPick(f)}
          className={`mono h-[26px] rounded-[6px] px-2 text-[12px] ${f === pick ? 'bg-[var(--app-row-active)] text-fg' : 'text-fg-muted hover:text-fg'}`}
        >
          {f}
        </button>
      ))}
    </div>
  )
}
