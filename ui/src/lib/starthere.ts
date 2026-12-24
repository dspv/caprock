/**
 * Start here: the newcomer's home and checklist, as rules (components/StartHere.tsx
 * draws them; .ai/04-ui.md § Start here is the written version).
 *
 * A new user (translated): "I downloaded it, but the UI is a mess, I didn't
 * understand anything about how to set it up … I need there to be 1 button."
 * The owner's condition: nothing changes for anyone already using Caprock.
 * So the newcomer is decided once, on the first open, and kept:
 *
 *  - **A newcomer** is an install whose daemon had kept no prompt answer when
 *    it was first opened (lib/prompts.ts `isFreshInstall`), with no project
 *    the user added (one Caprock found in past Claude Code sessions, source
 *    `session`, does not count: someone who used Claude Code before is new to
 *    Caprock all the same) and no session Caprock started on this computer. Then, and only then,
 *    `start-here-new` is noted, a fact kept for good with the prompts. An
 *    upgraded install has answers, projects or sessions it started, so it
 *    never qualifies, and a computer that qualified once stays one: the
 *    checklist does not vanish on the next open because the prompts are no
 *    longer empty.
 *  - **The one-box home** ("What should we work on?") leads Home while the
 *    newcomer has not started an agent (`start-here-agent` not noted).
 *  - **The checklist** follows the first agent, ticks itself from what the
 *    sessions and paired devices say, each tick kept for good, and leaves for
 *    good once every step is done or on *Hide* (`start-here-hidden`).
 *
 * Nothing here is sent anywhere: the marks are the dashboard's own prompts,
 * kept in the local daemon's settings (rule 4).
 */
import type { PromptKind } from '@/lib/prompts'

export type StepKey = 'agent' | 'message' | 'two' | 'phone'

export interface Step {
  key: StepKey
  label: string
}

/** The checklist, in the order it is done. */
export const STEPS: readonly Step[] = [
  { key: 'agent', label: 'Start an agent' },
  { key: 'message', label: 'Send it a message' },
  { key: 'two', label: 'Run two agents at once' },
  { key: 'phone', label: 'Connect your phone' },
]

/** The prompt mark that keeps a step ticked. */
export function stepMark(k: StepKey): PromptKind {
  return `start-here-${k}` as PromptKind
}

/** The example tasks under the box: plain, the kind of thing a newcomer asks first. */
export const EXAMPLE_TASKS: readonly string[] = [
  'Build a simple to-do list web page I can open in my browser',
  'Write a script that renames my photos by the date they were taken',
  'Explain what a git repository is, in plain words',
]

/**
 * Whether this computer is a newcomer's, read once on the first open: the
 * daemon had kept no answer to any card or question, and Caprock has no
 * project and has started no session here. A computer that joined another
 * one (Connect a computer, `secondary`) runs agents for it and is not one.
 */
/** Projects the user added, as opposed to ones found in past sessions. */
export function addedProjects(list: ReadonlyArray<{ source?: string }>): number {
  return list.filter((p) => p.source !== 'session').length
}

export function qualifiesAsNewcomer(f: { fresh: boolean; projects: number; ownedSessions: number; secondary: boolean }): boolean {
  return f.fresh && f.projects === 0 && f.ownedSessions === 0 && !f.secondary
}

type SessionFacts = { owned: boolean; status: string; detached?: boolean; stats?: { turns?: number } }

/**
 * What the sessions and paired devices say is done, now. A step once true is
 * noted and stays ticked whatever these say later (a session that ends, a
 * phone unpaired).
 *
 * - **Start an agent**: a session Caprock started (`owned`).
 * - **Send it a message**: one of those has answered at least once — a turn
 *   is only taken on a message.
 * - **Two agents at once**: two of them alive together.
 * - **Connect your phone**: a phone is paired (api.isPhoneDevice), or the
 *   setup strip already saw one (`setup-phone-done`).
 */
export function stepsSeen(sessions: readonly SessionFacts[], phones: number): Record<StepKey, boolean> {
  const owned = sessions.filter((s) => s.owned)
  const alive = owned.filter((s) => s.status !== 'ended' && !s.detached)
  return {
    agent: owned.length > 0,
    message: owned.some((s) => (s.stats?.turns ?? 0) > 0),
    two: alive.length >= 2,
    phone: phones > 0,
  }
}

/** Every step ticked: the checklist has nothing left to say. */
export function allDone(done: Record<StepKey, boolean>): boolean {
  return STEPS.every((s) => done[s.key])
}

/**
 * Who sees what. `marked`: `start-here-new` was noted on this computer;
 * `here`: this window is the computer's own wide screen (not a paired device,
 * a phone-width window, a machine page or a computer that runs agents for
 * another); `hidden`: *Hide* was pressed.
 */
export function startHereState(f: { marked: boolean; here: boolean; hidden: boolean; done: Record<StepKey, boolean> }): { home: boolean; checklist: boolean } {
  const newcomer = f.marked && f.here
  const home = newcomer && !f.done.agent
  return { home, checklist: newcomer && !home && !f.hidden && !allDone(f.done) }
}
