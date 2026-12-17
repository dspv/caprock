import { describe, expect, it } from 'vitest'
import { BREW_INSTALL, cltRequested, failedText, gitWait, isPrompt, needThere, plainLine, toolWait, waitsText } from './setupstatus'

describe('a setup step’s words', () => {
  it('never quotes a shell prompt, an escape sequence or an emoji', () => {
    expect(isPrompt('dimas@DimaSs-MacBook-Pro ~ %')).toBe(true)
    expect(isPrompt('me@box:~/dev$')).toBe(true)
    expect(isPrompt('PS C:\\Users\\me>')).toBe(true)
    expect(isPrompt('Installed 3 packages')).toBe(false)
    expect(plainLine('dimas@DimaSs-MacBook-Pro ~ %')).toBe('')
    expect(plainLine('\x1b[1;32m✅ Installation complete!\x1b[0m')).toBe('Installation complete!')
    expect(plainLine(undefined)).toBe('')
  })

  it('knows Apple’s Command Line Tools window when macOS says it opened', () => {
    expect(cltRequested('xcode-select: note: install requested for command line developer tools')).toBe(true)
    expect(cltRequested('git config: xcode-select: note: No developer tools were found, requesting install.')).toBe(true)
    expect(cltRequested('xcode-select: error: command line tools are already installed')).toBe(false)
    expect(failedText('xcode-select: note: install requested for command line developer tools', 'Git', 'M5')).toBe('Waits for you: click Install in the Command Line Tools window on M5.')
  })

  it('maps known outcomes to short sentences', () => {
    expect(failedText('zsh: command not found: brew', 'Node.js', 'M5')).toBe('Did not run: a tool it needs is not there yet.')
    expect(failedText('✅ Installation complete!', 'Claude Code', 'M5')).toBe('Installed, but M5 does not find Claude Code yet.')
    expect(failedText('Installing…', 'X', 'M5', true)).toBe('Checking it on M5…')
    expect(waitsText('homebrew')).toBe('Waits for Homebrew')
    expect(waitsText('gh')).toBe('Waits for the GitHub CLI')
  })

  it('reads a wait from the report, and Homebrew from an older Caprock’s sentence', () => {
    expect(toolWait({ state: 'missing', needs: 'homebrew' })).toBe('homebrew')
    expect(toolWait({ state: 'missing', detail: 'Agents open pull requests. Install Homebrew there first (brew.sh), then it installs from here.' })).toBe('homebrew')
    expect(toolWait({ state: 'ok', needs: 'homebrew' })).toBeUndefined()
    const mac = { os: 'darwin', items: [{ key: 'git' as const, state: 'missing' as const, label: 'Git', detail: '', command: 'xcode-select --install' }] }
    expect(gitWait(mac)).toBeUndefined()
    expect(gitWait(mac, 'xcode-select: note: install requested for command line developer tools')).toBe('command_line_tools')
    expect(gitWait({ ...mac, items: [{ ...mac.items[0]!, needs: 'command_line_tools' }] })).toBe('command_line_tools')
  })

  it('names the computer in the person’s own steps, with brew.sh’s command, and no emoji', () => {
    const clt = needThere('command_line_tools', 'MBP-M5')
    const brew = needThere('homebrew', 'MBP-M5')
    expect(clt.title).toBe('On MBP-M5: click Install in the Command Line Tools window (5–10 min)')
    expect(brew.title).toBe('On MBP-M5: install Homebrew, paste this in Terminal there')
    expect(brew.detail).toContain('Mac password')
    expect(brew.command).toBe(BREW_INSTALL)
    for (const s of [clt.title, clt.detail, brew.title, brew.detail]) expect(/\p{Extended_Pictographic}/u.test(s)).toBe(false)
  })
})
