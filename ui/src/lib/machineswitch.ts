/**
 * The paired machines, for a screen inside the dashboard that offers a switch
 * between them.
 *
 * Only the phone's remote page (ui/src/remote, ADR-058) knows the machines;
 * the dashboard it loads does not. With several paired, the remote page
 * hands this over and hides its own machine bar on a phone's session screen,
 * whose details sheet then lists them (components/PhoneSessionBar). The
 * user's other computers are among them, those that are off too, with why
 * (remote/computers.ts). Unset on a computer.
 */
export interface MachineChoice {
  id: string
  name: string
  current: boolean
  /** Paired: it has a token. A machine that does not cannot be read. */
  paired: boolean
  /** Why it cannot be used now, in a word or two (*offline*); absent when it can. */
  why?: string
}

export interface MachineSwitch {
  list(): MachineChoice[]
  /** Switches to that machine and reloads the page at `at` (`#/` when not
   *  given): New agent's Computer row reopens its own sheet there. */
  select(id: string, at?: string): void
  /** How many more computers the user has that this phone was not let into. */
  more?(): number
}

let current: MachineSwitch | null = null

export function provideMachineSwitch(s: MachineSwitch | null): void {
  current = s
}

export function machineSwitch(): MachineSwitch | null {
  return current
}
