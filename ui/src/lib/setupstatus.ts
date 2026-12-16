/**
 * The words a setup step shows as its status (the owner's new MacBook,
 * 2026-12-17): never a run's raw output — a shell prompt, an installer's
 * emoji, a stub's note — but a short plain sentence for each known outcome.
 * The raw output stays one click away, behind *Show output*.
 *
 * A brand-new Mac is the usual start, not an error: it has neither Apple's
 * Command Line Tools (which carry Git) nor Homebrew (which the tools install
 * with). Those two are the person's own steps on that computer, said once,
 * in order, at the top; every step that only waits for them is grey and runs
 * by itself once they are there.
 */
import type { SetupReport } from './setup'

/** brew.sh's one-line install, as the page shows it (read 2026-12-17). */
export const BREW_INSTALL = '/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"'

/** What a step waits for: the report's `needs`, a join step's `waits`, or a step's key it runs after. */
export type Wait = 'command_line_tools' | 'homebrew' | 'git' | 'gh' | 'glab' | 'node' | 'gh_auth' | 'glab_auth' | string

/** A wait as a person reads it, after "Waits for". */
export function waitName(w: Wait): string {
  switch (w) {
    case 'command_line_tools': return 'the Command Line Tools'
    case 'homebrew': return 'Homebrew'
    case 'git': return 'Git'
    case 'gh': return 'the GitHub CLI'
    case 'glab': return 'the GitLab CLI'
    case 'node': return 'Node.js'
    case 'gh_auth': return 'the GitHub sign-in'
    case 'glab_auth': return 'the GitLab sign-in'
    case 'sign_ins': return 'the sign-ins'
  }
  return w
}

/** "Waits for Homebrew", grey: it runs by itself once that is there. */
export function waitsText(w: Wait): string {
  return `Waits for ${waitName(w)}`
}

// eslint-disable-next-line no-control-regex
const ANSI = /\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07/g
// Pictographs, emoji, dingbats, and the joiners and selectors that build them.
const EMOJI = /[\u{1F000}-\u{1FFFF}\u{2600}-\u{27BF}\u{2B00}-\u{2BFF}\u{FE0F}\u{200D}\u{20E3}]/gu

/** Whether a line is a shell's prompt (zsh's `me@host ~ %`, bash's `$`, PowerShell's `PS C:\>`), not output. */
export function isPrompt(line: string): boolean {
  const t = line.trim()
  if (!t) return false
  return /^[^\s@]+@[^\s]+(\s+\S+)*\s*[%$#>]$/.test(t) || /^[%$#>]$/.test(t) || /^PS [A-Za-z]:\\.*>$/.test(t)
}

/** A line fit to quote: no escape sequences, no emoji, one line; "" for a prompt or nothing. */
export function plainLine(line: string | undefined): string {
  if (!line) return ''
  const t = line.replace(ANSI, '').replace(EMOJI, '').replace(/\s+/g, ' ').trim()
  return isPrompt(t) ? '' : t
}

/** macOS opening its Command Line Tools installer: `xcode-select --install`, or a /usr/bin stub. */
export function cltRequested(line: string | undefined): boolean {
  const l = (line ?? '').toLowerCase()
  return l.includes('install requested for command line developer tools') || l.includes('no developer tools were found')
}

/** How long after a run ends its step may still read "not there" while that computer reads its login shell again. */
export const SETTLE_MS = 20_000

/**
 * A finished run whose step is not done, in words: a known cause said
 * plainly, else that it did not finish, with its output one click away.
 * `checking` while that computer may not have caught up with it yet.
 */
export function failedText(line: string | undefined, label: string, name: string, checking = false): string {
  const l = plainLine(line).toLowerCase()
  if (cltRequested(l)) return `Waits for you: click Install in the Command Line Tools window on ${name}.`
  if (checking) return `Checking it on ${name}…`
  if (/command not found|executable file not found|is not installed here|not recognized as/.test(l)) return 'Did not run: a tool it needs is not there yet.'
  if (/installation complete|installed successfully|successfully installed/.test(l)) return `Installed, but ${name} does not find ${label} yet.`
  return `Did not finish. Show output has what it printed.`
}

/** A running step's line: never its raw output. */
export function runningText(word: string, name: string): string {
  return word === 'Install' ? `Installing on ${name}…` : `Running on ${name}…`
}

/** One of the person's own steps on that computer. */
export interface NeedThere {
  id: 'command_line_tools' | 'homebrew'
  title: string
  detail: string
  command?: string
}

/** The person's own steps there, in words, in order. */
export function needThere(id: NeedThere['id'], name: string): NeedThere {
  if (id === 'command_line_tools') {
    return {
      id,
      title: `On ${name}: click Install in the Command Line Tools window (5–10 min)`,
      detail: 'Apple opened it there; it carries Git. What waits for it goes on by itself.',
    }
  }
  return {
    id,
    title: `On ${name}: install Homebrew, paste this in Terminal there`,
    detail: 'It asks for your Mac password there. Node.js and the CLIs install by themselves once it is there.',
    command: BREW_INSTALL,
  }
}

/** Waits that are the person's own steps there (the rest are other steps). */
export const OWN_WAITS: readonly string[] = ['command_line_tools', 'homebrew']

/** A tool row's wait: its `needs`, or, from a Caprock there before the field, Homebrew in its sentence. */
export function toolWait(t: { state: string; needs?: string; detail?: string; command?: string }): string | undefined {
  if (t.state === 'ok' || t.state === 'not_needed') return undefined
  if (t.needs) return t.needs
  if (!t.command && /Install Homebrew there first/.test(t.detail ?? '')) return 'homebrew'
  return undefined
}

/** Git's wait on a Mac: Apple's window, once that computer says it opened (or its run printed so). */
export function gitWait(rep: SetupReport | undefined, gitRunLine?: string): string | undefined {
  const git = rep?.items.find((i) => i.key === 'git')
  if (!git || git.state === 'ok' || git.state === 'not_needed') return undefined
  if (git.needs === 'command_line_tools') return 'command_line_tools'
  if (rep?.os === 'darwin' && cltRequested(gitRunLine)) return 'command_line_tools'
  return undefined
}
