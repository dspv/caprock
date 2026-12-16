/**
 * The question before closing a shell that is running a program — "Shell 1
 * is running claude. Close and stop it?" — as iTerm, Terminal and VS Code
 * ask it (.ai/21-app.md § Shell tabs). An idle shell never gets here: its tab
 * closes and the shell ends with it. *Close project* asks the same way about
 * all its busy shells at once (`project`).
 */
import { useEffect, useRef } from 'react'
import { KeyChip, Sheet, SheetButton, SHEET_CLOSE_KEY_ROOM, SHEET_CLOSE_ROOM } from './Sheet'
import { keys } from '@/lib/appkeys'
import { AGENT_CANCEL_KEY, AGENT_KEEP_KEY, AGENT_STOP_KEY, agentCloseKey } from '@/lib/agentClose'
import { isMacPlatform } from '@/lib/appmode'
import { fmtMem, useSessionResources } from '@/lib/resources'
import { AGENT_END_QUESTION, CHAT_CLOSE_QUESTION, agentCloseChoices, chatsCloseQuestion, agentIdle, agentStillWorking, closeQuestion, projectCloseQuestion, type ClosingShell } from '@/lib/closeShell'

/**
 * The one question before closing a quick chat that is still answering
 * (.ai/21-app.md § Quick chat). An idle chat never gets here: its tab
 * closes and the chat ends with it.
 */
export function CloseChatConfirm({ onStop, onKeep, onCancel, agent = false, closed }: {
  onStop: () => void
  onKeep: () => void
  onCancel: () => void
  /** An agent Caprock started, chosen to end with its tab, rather than a quick chat. */
  agent?: boolean
  /**
   * A bulk close (a project's *Close tabs*): the tabs are closed already, and
   * this many of their chats are still answering. No Cancel — Escape keeps
   * them running, as *Keep running* does.
   */
  closed?: number
}) {
  if (closed !== undefined) {
    return (
      <Sheet
        label="Stop chats that are answering"
        width={560}
        onClose={onKeep}
        footer={
          <>
            <SheetButton onClick={onKeep}>Keep running</SheetButton>
            <SheetButton danger autoFocus onClick={onStop}>Stop</SheetButton>
          </>
        }
      >
        <div className={`grid gap-1.5 py-4 pl-5 ${SHEET_CLOSE_ROOM}`}>
          <p className="text-[13.5px] font-medium text-fg">{chatsCloseQuestion(closed)}</p>
          <p className="text-[12.5px] text-fg-muted">
            Their tabs are closed. Stopping ends their processes; the conversations are kept and can be continued. Kept running, each stays in the sidebar under Running, no tab, while it works.
          </p>
        </div>
      </Sheet>
    )
  }
  return (
    <Sheet
      label={agent ? 'End an agent that is answering' : 'Close a chat that is answering'}
      width={560}
      onClose={onCancel}
      footer={
        <>
          <SheetButton onClick={onCancel}>Cancel</SheetButton>
          <SheetButton onClick={onKeep}>Keep it running, close tab</SheetButton>
          <SheetButton danger autoFocus onClick={onStop}>Stop and close</SheetButton>
        </>
      }
    >
      <div className={`grid gap-1.5 py-4 pl-5 ${SHEET_CLOSE_ROOM}`}>
        <p className="text-[13.5px] font-medium text-fg">{agent ? AGENT_END_QUESTION : CHAT_CLOSE_QUESTION}</p>
        <p className="text-[12.5px] text-fg-muted">
          {agent
            ? 'Stopping ends its process; the conversation is kept and can be continued. Kept running, it stays in the sidebar under Running, no tab.'
            : 'Stopping ends its process; the conversation is kept and can be continued. Kept running, it stays under Outside projects.'}
        </p>
      </div>
    </Sheet>
  )
}

/**
 * Closing the tab of an agent Caprock started that is working or waiting on
 * you (lib/agentClose.ts): one short line and two buttons, each with a few
 * words under it (owner, 2026-10-17, translated: the dialog had one button,
 * which may be the wrong choice; then: too much text, and unclear which one
 * is recommended). *Keep it running* is the recommended one, drawn filled.
 * From 2026-10-15 it was *Close tab* and a quiet *Stop it instead* link,
 * and stopping was easy to miss. *Keep it running* is in focus, so ⌘W then
 * Enter still closes the tab and lets the agent work on; Escape cancels.
 * Each way out shows its key as a chip (owner, 2026-12-01, translated:
 * "noticeable keyboard shortcuts"): ↩ on Keep (Enter off macOS), ⌘⌫ on
 * Stop (Ctrl+Backspace), a deliberate chord since stopping is the heavier
 * choice, and Esc beside the ×. A key acts only while the focus is in this
 * sheet: pressed with it anywhere else, the key is swallowed and the focus
 * comes back to Keep, so no field behind the sheet sees it.
 * An idle agent gets here only when Settings → Agents → Closing a tab has *Always ask
 * before closing an agent's tab* on (`idle`): the same buttons, its line
 * saying it is idle; otherwise it ends with its tab and a toast says the
 * conversation is saved.
 */
export function CloseAgentChoice({ title, many, idle = false, onKeep, onEnd, onCancel }: {
  /** The tab's name, for the sentence. */
  title: string
  /** More than one agent in the closing tab still working (a split). */
  many: boolean
  /** Its agents are idle, asked about because Settings says always ask. */
  idle?: boolean
  onKeep: () => void
  onEnd: () => void
  onCancel: () => void
}) {
  const choices = agentCloseChoices(many)
  const mac = isMacPlatform()
  const root = useRef<HTMLDivElement>(null)
  const acts = useRef({ keep: onKeep, end: onEnd })
  acts.current = { keep: onKeep, end: onEnd }
  // In the capture phase, before the focused button turns the same Enter
  // into a click and before anything behind the sheet sees the key.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.isComposing) return
      const which = agentCloseKey(e, mac)
      if (!which) return
      const sheet = root.current?.closest('[role="dialog"]')
      if (!sheet) return
      const focus = document.activeElement
      // Enter on another button of the sheet (Stop, the ×) presses that one.
      if (which === 'keep' && focus instanceof HTMLButtonElement && sheet.contains(focus) && focus.dataset.agentClose !== 'keep') return
      e.preventDefault()
      e.stopPropagation()
      if (e.repeat) return
      if (!sheet.contains(focus)) {
        sheet.querySelector<HTMLElement>('[data-agent-close="keep"]')?.focus()
        return
      }
      acts.current[which]()
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [mac])
  // Keep is recommended and drawn filled; Stop is outlined.
  const rows = [
    { key: 'keep', c: choices.keep, act: onKeep, focus: true, hint: keys(AGENT_KEEP_KEY, mac), aria: 'Enter' },
    { key: 'end', c: choices.end, act: onEnd, focus: false, hint: keys(AGENT_STOP_KEY, mac), aria: mac ? 'Meta+Backspace' : 'Control+Backspace' },
  ] as const
  return (
    <Sheet label="Close an agent's tab" width={600} onClose={onCancel} closeKeyHint={keys(AGENT_CANCEL_KEY, mac)}>
      <div ref={root} className="grid gap-4 px-5 py-4">
        <p className={`text-[13.5px] leading-[1.5] text-fg ${SHEET_CLOSE_KEY_ROOM}`}>{idle ? agentIdle(title, many) : agentStillWorking(title, many)}</p>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {rows.map(({ key, c, act, focus, hint, aria }) => (
            <div key={key} className="grid min-w-0 content-start gap-1.5">
              <button type="button" autoFocus={focus} data-agent-close={key} aria-describedby={`agent-close-${key}`} aria-keyshortcuts={aria} title={`${c.label} (${hint})`} onClick={act}
                className={`inline-flex h-[34px] w-full items-center justify-center gap-2 whitespace-nowrap rounded-[7px] px-4 text-[14px] font-medium ${focus ? 'bg-accent text-panel hover:opacity-90' : 'border border-[var(--app-hairline-strong)] text-fg hover:bg-[var(--app-row-hover)]'}`}>
                {c.label}
                <KeyChip primary={focus}>{hint}</KeyChip>
              </button>
              <p id={`agent-close-${key}`} className="text-center text-[12.5px] leading-[1.45] text-fg-muted">{c.says}</p>
            </div>
          ))}
        </div>
      </div>
    </Sheet>
  )
}

/**
 * The question before closing a busy shell. Its buttons follow the agent
 * tab's question (CloseAgentChoice): keeping it running is the default —
 * drawn filled, in focus, Enter — and stopping takes a chord of its own,
 * ⌘Enter (Ctrl+Enter off macOS), so ⌘W then Enter never ends a program
 * (owner, 2026-11-20, translated: "keyboard shortcuts are missing", and the
 * red button's label was white on a pastel red, 2.1:1 in Dark Pastel). It
 * lists what runs in each shell, as the inspector's Processes does, and
 * names an agent session running there, so you see what a stop ends.
 */
export function CloseShellConfirm({ busy, project, onStop, onKeep, onCancel }: {
  busy: readonly ClosingShell[]
  /** Closing a whole project: its name, for the question and the buttons. */
  project?: string
  /** Stop and close: end the shells, close the tab. */
  onStop: () => void
  /** Keep running: the shell stays, a muted row with ■ in the sidebar. */
  onKeep: () => void
  onCancel: () => void
}) {
  const many = busy.length > 1
  const agent = busy.some((b) => b.agent)
  const mac = isMacPlatform()
  const stop = useRef(onStop)
  stop.current = onStop
  // ⌘Enter stops, from wherever the focus is in the sheet. In the capture
  // phase, so the focused button (Keep) is not pressed by the same Enter.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Enter' || e.isComposing || !(mac ? e.metaKey : e.ctrlKey)) return
      e.preventDefault()
      e.stopPropagation()
      stop.current()
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [mac])
  const stopKey = keys(STOP_KEY, mac)
  const keepKey = keys(KEEP_KEY, mac)
  return (
    <Sheet
      label="Close a running shell"
      width={600}
      onClose={onCancel}
      footer={
        <>
          <SheetButton onClick={onCancel} aria-keyshortcuts="Escape" title="Cancel (Esc)" keyHint="Esc">Cancel</SheetButton>
          <SheetButton danger data-close-shell="stop" onClick={onStop} aria-keyshortcuts={mac ? 'Meta+Enter' : 'Control+Enter'} title={`Stop and close (${stopKey})`} keyHint={stopKey}>Stop and close</SheetButton>
          <SheetButton primary autoFocus data-close-shell="keep" onClick={onKeep} aria-keyshortcuts="Enter" title={`Keep running (${keepKey})`} keyHint={keepKey}>
            {project ? `Keep ${many ? 'them' : 'it'} running, close tabs` : 'Keep running, close tab'}
          </SheetButton>
        </>
      }
    >
      <div className={`grid gap-2.5 py-4 pl-5 ${SHEET_CLOSE_ROOM}`}>
        <p className="text-[13.5px] font-medium text-fg">{project ? projectCloseQuestion(project, busy) : closeQuestion(busy)}</p>
        <RunningHere busy={busy} />
        <p className="text-[12.5px] text-fg-muted">
          Stopping ends {many ? 'the shells and what they run' : 'the shell and what it runs'}
          {agent ? '; the agent’s conversation stays in History, to continue later' : ''}. Kept running, {many ? 'they stay' : 'it stays'} in the sidebar as a muted row, to open again or stop with ■.
        </p>
      </div>
    </Sheet>
  )
}

/** Stop and close's chord in the shell question; `keys()` spells it per OS (Ctrl+Enter off macOS). */
export const STOP_KEY = '⌘↩'
/** Keep running's key: Enter, the focused button. */
export const KEEP_KEY = '↩'

/**
 * What runs in each closing shell — name and memory, from the same resource
 * report as the inspector's Processes (lib/resources.ts) — with an agent
 * session running there named beside its program: "claude — “Fix the
 * login page” 260 MB · zsh 3 MB". Nothing while the report has no sample.
 */
function RunningHere({ busy }: { busy: readonly ClosingShell[] }) {
  return (
    <ul data-running-here className="grid gap-1 empty:hidden">
      {busy.map((b) => <ShellProcs key={b.sessionId} shell={b} label={busy.length > 1 ? b.name : undefined} />)}
    </ul>
  )
}

function ShellProcs({ shell, label }: { shell: ClosingShell; label?: string }) {
  const r = useSessionResources(shell.sessionId)
  if (!r || r.top.length === 0) return null
  let named = false
  // The program the shell runs first — it is what Stop ends — then the rest
  // by memory: on Linux the shell itself outweighed a small agent and led.
  const top = [...r.top].sort((a, b) => Number(b.name === shell.program) - Number(a.name === shell.program))
  const parts = top.map((p) => {
    const agent = !named && !!shell.agent && p.name === shell.program
    if (agent) named = true
    return { key: p.pid, name: agent ? `${p.name} — “${shell.agent}”` : p.name, mem: fmtMem(p.mem_bytes) }
  })
  return (
    <li className="text-[12.5px] leading-[1.5] text-fg-muted">
      <span className="text-fg-faint">{label ? `${label}: ` : 'Running here: '}</span>
      {parts.map((p, i) => (
        <span key={p.key} data-running-proc>
          {i > 0 && <span aria-hidden className="text-fg-faint"> · </span>}
          <span className="mono text-fg">{p.name}</span> <span className="num">{p.mem}</span>
        </span>
      ))}
    </li>
  )
}
