/**
 * New agent on the phone (.ai/04-ui.md § The phone home, *New agent*): the
 * choices its sheet offers and the defaults it opens on, kept here so they
 * are tested without a DOM (components/PhoneNewAgent.tsx).
 *
 * Owner, 2026-12-16 (translated): "On my phone I can't start an agent
 * session, only a chat — that's very, very bad; I barely use chats. Let the
 * choices there be fewer and simpler, but this must be done." So the sheet
 * asks four things — the computer (only with more than one), the project,
 * the agent, an optional first message — and everything else is the
 * computer's own default: the permission mode Settings → Agents → New sessions →
 * Start in names (the daemon applies it to a start that names none), the
 * agent's default model, no worktree, the default sign-in. The rest sits
 * behind one *More*.
 */
import type { MachineChoice } from './machineswitch'

/** The agents the sheet puts first: the two the owner works with. */
export const MAIN_AGENTS = ['claude', 'codex'] as const

/**
 * The installed agents split into the ones shown at once and the ones under
 * More. `installed` is already what this device may start (installed, and
 * on a paired phone no custom agent). With neither main agent installed,
 * the others are shown at once, so the sheet is never empty while it could
 * start something.
 */
export function agentChoices(installed: readonly string[]): { main: string[]; more: string[] } {
  const main = MAIN_AGENTS.filter((a) => installed.includes(a)) as string[]
  const more = installed.filter((a) => !main.includes(a))
  return main.length ? { main, more } : { main: more, more: [] }
}

/** The agent the sheet opens on: the last one started from here while it is
 *  still installed, else Claude Code, else Codex, else the first there is. */
export function defaultAgent(remembered: string | undefined, installed: readonly string[]): string {
  if (remembered && installed.includes(remembered)) return remembered
  for (const a of MAIN_AGENTS) if (installed.includes(a)) return a
  return installed[0] ?? ''
}

/** What a project row is searched by. */
export interface Searchable { name: string; root: string }

/**
 * The projects matching what was typed, in the order given (most recently
 * used first): each word must appear in the name or the folder, any case.
 * Nothing typed: all of them.
 */
export function searchProjects<T extends Searchable>(list: readonly T[], query: string): T[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (!words.length) return list.slice()
  return list.filter((p) => {
    const hay = `${p.name}\n${p.root}`.toLowerCase()
    return words.every((w) => hay.includes(w))
  })
}

/** How the home's New agent button is drawn for this device. */
export interface NewAgentAccess {
  /** Whether it can be pressed. */
  enabled: boolean
  /** One line under it on a device that may not start one; '' otherwise. */
  why: string
}

/** The line a view-only phone reads under New agent. */
export const VIEW_ONLY_WHY = 'View only. To start agents from this phone, open Caprock on your computer: Settings → Devices → Use on your phone → Allow control.'

/**
 * New agent is always drawn, so a phone that may only watch learns why it
 * cannot start one (the daemon refuses its POST /v1/agents anyway).
 */
export function newAgentAccess(canControl: boolean): NewAgentAccess {
  return canControl ? { enabled: true, why: '' } : { enabled: false, why: VIEW_ONLY_WHY }
}

/**
 * The computers the sheet lets the user pick between: the ones this phone is
 * paired with (lib/machineswitch), only when there are two or more, and only
 * those it holds a token for. One computer: no row at all.
 */
export function computerChoices(list: readonly MachineChoice[] | undefined): MachineChoice[] {
  const paired = (list ?? []).filter((m) => m.paired || m.current || m.why)
  return paired.length > 1 ? paired : []
}

/** The address the phone reopens at after switching computers in the sheet:
 *  the home with the sheet open again, now reading that computer. */
export const REOPEN_NEW_AGENT = '#/?open=agent'

/** The Start button's words: *Start Claude Code in alpha*. */
export function startLabel(agentName: string, place: string): string {
  const who = agentName || 'agent'
  return place ? `Start ${who} in ${place}` : `Start ${who}`
}
