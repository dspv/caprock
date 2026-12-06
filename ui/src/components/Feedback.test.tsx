import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const opened: string[] = []
const browser = vi.hoisted(() => ({ broken: false }))
vi.mock('@/lib/nudges', async (orig) => ({
  ...(await orig<typeof import('@/lib/nudges')>()),
  openExternal: (url: string) => {
    if (browser.broken) throw new Error('no browser')
    opened.push(url)
  },
}))
// The daemon's POST /v1/support (Report a bug's route), standing in: what
// Send hands it, and whether it answers ok or with the daemon's 502.
const daemon = vi.hoisted(() => ({ bodies: [] as unknown[], fail: null as null | { status: number; error: string } }))
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return {
    ...actual,
    api: {
      ...actual.api,
      status: () => Promise.reject(new Error('down')),
      sendSupport: async (m: unknown) => {
        daemon.bodies.push(m)
        if (daemon.fail) throw new actual.ApiError(daemon.fail.status, `${daemon.fail.status}`, { error: daemon.fail.error })
        return { ok: true }
      },
    },
  }
})

// The desktop app's shell, switched on per test: its clipboard, its window
// capture and its reader for dropped files (app/src-tauri/src/capture.rs).
const native = vi.hoisted(() => ({
  tauri: false,
  capture: false,
  clip: [] as Uint8Array[],
  captured: 0,
  release: null as null | (() => void),
  readable: {} as Record<string, Uint8Array>,
}))
vi.mock('@/lib/appmode', async (orig) => ({
  ...(await orig<typeof import('@/lib/appmode')>()),
  isTauri: () => native.tauri,
}))
vi.mock('@/lib/shell', async (orig) => {
  const actual = await orig<typeof import('@/lib/shell')>()
  return {
    ...actual,
    captureSupported: () => native.capture,
    shell: {
      ...actual.shell,
      clipboardImage: async (b: Uint8Array) => { native.clip.push(b) },
      captureWindow: () => new Promise<ArrayBuffer>((resolve) => {
        native.release = () => { native.captured++; resolve(new Uint8Array([137, 80, 78, 71]).buffer) }
      }),
      readDroppedImage: async (path: string) => {
        const b = native.readable[path]
        if (!b) throw new Error('over 10 MB')
        return b.buffer
      },
    },
  }
})

import { DRAFT_KEY, FeedbackButton, THANKS_MS } from './Feedback'
import { currentScreen } from '@/lib/feedback'
import { DROP_PATHS_EVENT } from '@/lib/xtermInput'

const params = (u: string) => new URL(u).searchParams
const png = (name: string) => new File([new Uint8Array(8)], name, { type: 'image/png' })

/** A paste of image files, as the browser delivers ⌘V of a screenshot. */
async function paste(files: File[]) {
  const ev = new Event('paste', { bubbles: true, cancelable: true }) as Event & { clipboardData: unknown }
  ev.clipboardData = { files, items: [] }
  await act(async () => { document.dispatchEvent(ev) })
}

let written: Blob[]
let refuse: boolean

beforeEach(() => {
  opened.length = 0
  daemon.bodies = []
  daemon.fail = null
  browser.broken = false
  native.tauri = false
  native.capture = false
  native.clip = []
  native.captured = 0
  native.release = null
  native.readable = {}
  written = []
  refuse = false
  try { localStorage.removeItem(DRAFT_KEY) } catch { /* none */ }
  let n = 0
  URL.createObjectURL = vi.fn(() => `blob:shot-${++n}`)
  URL.revokeObjectURL = vi.fn()
  vi.stubGlobal('ClipboardItem', class { constructor(public data: Record<string, Blob>) {} })
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: {
      write: vi.fn(async (items: { data: Record<string, Blob> }[]) => {
        if (refuse) throw new Error('NotAllowedError')
        written.push(items[0]!.data['image/png']!)
      }),
    },
  })
})
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); vi.useRealTimers() })

function openForm(screenName = 'Cost') {
  render(<FeedbackButton screen={screenName} />)
  fireEvent.click(screen.getByRole('button', { name: 'Feedback' }))
  return screen.getByRole('dialog', { name: 'Message the developer' })
}
const box = () => screen.getByRole('textbox', { name: 'Your message' }) as HTMLTextAreaElement
const emailBox = () => screen.getByRole('textbox', { name: 'Your email or Telegram, if you want an answer' }) as HTMLInputElement
const side = (name: 'Message Dima' | 'GitHub issue') => screen.getByRole('radio', { name }) as HTMLButtonElement
const where = () => document.querySelector('[data-feedback-where]')!.textContent
const sendButton = () => screen.getByRole('button', { name: 'Send to Dima' }) as HTMLButtonElement
const githubButton = () => screen.getByRole('button', { name: 'Open on GitHub' }) as HTMLButtonElement

/** Send, and wait for the daemon's answer to land. */
async function sendNow() {
  await act(async () => { fireEvent.click(sendButton()) })
}

/** Switch to the GitHub side and press its one button. */
function openOnGitHub() {
  fireEvent.click(side('GitHub issue'))
  fireEvent.click(githubButton())
}

/** Owner, 2026-12-06: two ways, chosen first, one button that says what happens. */
describe('the feedback box', () => {
  it('opens on Message Dima: his card, one box, a screenshot area, a contact line and one button', () => {
    const dialog = openForm()
    expect(screen.getByRole('heading', { name: 'Message the developer' })).toBeTruthy()
    expect(side('Message Dima')).toHaveAttribute('aria-checked', 'true')
    expect(side('GitHub issue')).toHaveAttribute('aria-checked', 'false')
    expect(where()).toBe('Dima builds CaprockPrivate. Goes straight to him. He reads every message.')
    // His photo is bundled, never fetched from GitHub; in the switch it is
    // decoration beside his name, and GitHub's mark is decoration too.
    const photo = screen.getByRole('img', { name: 'Dima' }) as HTMLImageElement
    expect(photo.getAttribute('src')).not.toMatch(/github/)
    expect(side('Message Dima').querySelector('img')!.getAttribute('alt')).toBe('')
    expect(side('GitHub issue').querySelector('svg')!.getAttribute('aria-hidden')).toBe('true')
    expect(document.activeElement).toBe(box())
    expect(box().placeholder).toBe("Hey, what's up? Tell me what broke or what you need.")
    expect(screen.getByRole('button', { name: /^Add a screenshot/ }).textContent).toBe('Add a screenshotDrop it here, paste it, or click to choose')
    expect(screen.getAllByRole('textbox')).toEqual([box(), emailBox()])
    expect(emailBox().placeholder).toBe('Your email or Telegram, if you want an answer (optional)')
    // No kind, no diagnostics, no second button on this side.
    expect(screen.queryByRole('radio', { name: 'Bug' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Details' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Open on GitHub' })).toBeNull()
    expect(sendButton().disabled).toBe(true)
    // Rule 4 (ADR-073): every field that goes, before the button.
    expect(document.querySelector('[data-feedback-goes]')!.textContent).toBe('Sends your words, the screenshots shown, your email or Telegram if given, and Caprock version and OS. Nothing else.')
    expect(dialog.textContent).not.toMatch(/Dmitriy/)
  })

  it('on the GitHub side: public, the kind and Details, no email, and one button', () => {
    openForm()
    fireEvent.click(side('GitHub issue'))
    expect(where()).toBe('Public issue on GitHubThe Caprock team picks it up fast. Needs a GitHub account.')
    expect(box().placeholder).toBe('Describe the bug or the idea.')
    expect(screen.queryByRole('textbox', { name: 'Your email or Telegram, if you want an answer' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Send to Dima' })).toBeNull()
    expect(githubButton().disabled).toBe(true)
    expect(['Bug', 'Idea', 'Question'].map((n) => screen.getByRole('radio', { name: n }).textContent)).toEqual(['Bug', 'Idea', 'Question'])
    expect(screen.queryByRole('checkbox')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Details' }))
    expect(screen.getByRole('checkbox', { name: 'Include diagnostics' })).toBeTruthy()
    expect(screen.getByText('Screen: Cost')).toBeTruthy()
  })

  it('always opens on Dima, whatever side was chosen last time', () => {
    openForm()
    fireEvent.click(side('GitHub issue'))
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    fireEvent.click(screen.getByRole('button', { name: 'Feedback' }))
    expect(side('Message Dima')).toHaveAttribute('aria-checked', 'true')
  })

  it('opens on GitHub: the first line is the title, then thanks, then it closes', () => {
    vi.useFakeTimers()
    openForm()
    fireEvent.change(box(), { target: { value: 'History is blank\nafter a restart' } })
    openOnGitHub()
    expect(daemon.bodies).toEqual([])
    expect(opened).toHaveLength(1)
    expect(opened[0]).toMatch(/^https:\/\/github\.com\/dspv\/caprock\/issues\/new\?/)
    const q = params(opened[0]!)
    expect(q.get('title')).toBe('History is blank')
    expect(q.get('labels')).toBe('bug')
    expect(q.get('body')).toContain('after a restart')
    expect(q.get('body')).toContain('Screen: Cost')
    expect(screen.getByRole('status').textContent).toBe('Opened on GitHub — thanks')
    act(() => { vi.advanceTimersByTime(THANKS_MS) })
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('sends with ⌘↩ on macOS, and never on a bare Enter', async () => {
    vi.spyOn(navigator, 'platform', 'get').mockReturnValue('MacIntel')
    openForm()
    expect(sendButton().querySelector('kbd')?.textContent).toBe('⌘↩')
    fireEvent.change(box(), { target: { value: 'What is session total' } })
    fireEvent.keyDown(box(), { key: 'Enter', code: 'Enter' })
    expect(daemon.bodies).toHaveLength(0)
    await act(async () => { fireEvent.keyDown(box(), { key: 'Enter', code: 'Enter', metaKey: true }) })
    expect(daemon.bodies).toHaveLength(1)
    expect(opened).toHaveLength(0)
  })

  it('sends with Ctrl+Enter on Windows and Linux, labelled that way', async () => {
    vi.spyOn(navigator, 'platform', 'get').mockReturnValue('Win32')
    openForm()
    expect(sendButton().getAttribute('aria-keyshortcuts')).toBe('Control+Enter')
    expect(sendButton().querySelector('kbd')?.textContent).toBe('Ctrl+Enter')
    fireEvent.change(box(), { target: { value: 'Cost per branch' } })
    await act(async () => { fireEvent.keyDown(box(), { key: 'Enter', code: 'Enter', ctrlKey: true }) })
    expect(daemon.bodies).toHaveLength(1)
  })

  it('⌘↩ does whichever side is chosen', () => {
    vi.spyOn(navigator, 'platform', 'get').mockReturnValue('MacIntel')
    openForm()
    fireEvent.change(box(), { target: { value: 'Cost per branch' } })
    fireEvent.click(side('GitHub issue'))
    fireEvent.keyDown(box(), { key: 'Enter', code: 'Enter', metaKey: true })
    expect(opened).toHaveLength(1)
    expect(daemon.bodies).toHaveLength(0)
  })

  it('takes the kind and leaves the diagnostics out from Details', () => {
    openForm('Lifetime')
    fireEvent.click(side('GitHub issue'))
    fireEvent.click(screen.getByRole('button', { name: 'Details' }))
    fireEvent.click(screen.getByRole('radio', { name: 'Idea' }))
    fireEvent.click(screen.getByRole('checkbox', { name: 'Include diagnostics' }))
    fireEvent.change(box(), { target: { value: 'Show cost per branch' } })
    fireEvent.click(githubButton())
    expect(params(opened[0]!).get('labels')).toBe('enhancement')
    expect(params(opened[0]!).get('body')).not.toContain('Screen: Lifetime')
  })

  it('keeps the draft after Escape, and forgets it once sent', async () => {
    openForm()
    fireEvent.change(box(), { target: { value: 'The chart is crooked' } })
    fireEvent.keyDown(box(), { key: 'Escape' })
    expect(screen.queryByRole('dialog')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Feedback' }))
    expect(box().value).toBe('The chart is crooked')
    await sendNow()
    fireEvent.click(screen.getByRole('button', { name: 'Done' }))
    fireEvent.click(screen.getByRole('button', { name: 'Feedback' }))
    expect(box().value).toBe('')
  })

  it('keeps the words when the browser cannot be opened, and the GitHub way tries again', () => {
    browser.broken = true
    openForm()
    fireEvent.change(box(), { target: { value: 'Blank screen' } })
    openOnGitHub()
    expect(screen.getByRole('alert').textContent).toContain('Your words are kept')
    expect(box().value).toBe('Blank screen')
    browser.broken = false
    fireEvent.click(githubButton())
    expect(opened).toHaveLength(1)
  })

  it('takes pasted screenshots up to four, each with a ×', async () => {
    openForm()
    await paste([png('1.png'), png('2.png')])
    expect(screen.getAllByRole('img', { name: /^Screenshot/ })).toHaveLength(2)
    await paste([png('3.png'), png('4.png'), png('5.png')])
    expect(screen.getAllByRole('img', { name: /^Screenshot/ })).toHaveLength(4)
    expect(screen.getByText(/Up to 4 screenshots/)).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Remove screenshot 2' }))
    expect(screen.getAllByRole('img', { name: /^Screenshot/ })).toHaveLength(3)
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:shot-2')
  })

  it('takes a screenshot dropped anywhere on the sheet, and opens it alone as an issue', async () => {
    const dialog = openForm()
    await act(async () => {
      fireEvent.dragOver(dialog, { dataTransfer: { files: [], types: ['Files'] } })
    })
    expect(screen.getByText('Drop to attach')).toBeTruthy()
    await act(async () => {
      fireEvent.drop(dialog, { dataTransfer: { files: [png('d.png')], types: ['Files'] } })
    })
    expect(screen.getAllByRole('img', { name: /^Screenshot/ })).toHaveLength(1)
    // A screenshot alone is a report, either way.
    expect(sendButton().disabled).toBe(false)
    fireEvent.click(side('GitHub issue'))
    expect(githubButton().disabled).toBe(false)
    await act(async () => { fireEvent.click(githubButton()) })
    expect(params(opened[0]!).get('title')).toBe('Screenshot from Cost')
  })

  it('opens the issue, puts screenshot 1 on the clipboard, and Copy next cycles', async () => {
    openForm()
    const a = png('a.png'); const b = png('b.png')
    await paste([a, b])
    fireEvent.change(box(), { target: { value: 'Chart is crooked' } })
    fireEvent.click(side('GitHub issue'))
    await act(async () => { fireEvent.click(githubButton()) })
    expect(params(opened[0]!).get('body')).toContain('Screenshots: 2 — paste them here')
    expect(written).toEqual([a])
    expect(screen.getByRole('status').textContent).toContain('Screenshot 1 of 2 is on your clipboard')

    await act(async () => { fireEvent.click(screen.getByRole('button', { name: /Copy next/ })) })
    expect(written).toEqual([a, b])
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: /Copy next/ })) })
    expect(written).toEqual([a, b, a])

    fireEvent.click(screen.getByRole('button', { name: 'Done' }))
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(opened).toHaveLength(1)
  })

  it('offers saving the screenshots when the clipboard refuses, never a dead end', async () => {
    refuse = true
    openForm()
    await paste([png('a.png'), png('b.png')])
    fireEvent.change(box(), { target: { value: 'Chart is crooked' } })
    fireEvent.click(side('GitHub issue'))
    await act(async () => { fireEvent.click(githubButton()) })
    expect(screen.getByRole('status').textContent).toContain('save the screenshots')
    expect(screen.queryByRole('button', { name: /Copy next/ })).toBeNull()
    const clicks: string[] = []
    const spy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) { clicks.push(this.download) })
    fireEvent.click(screen.getByRole('button', { name: 'Save screenshots' }))
    spy.mockRestore()
    expect(clicks).toEqual(['caprock-feedback-1.png', 'caprock-feedback-2.png'])
  })

  it('closes with its ×, Escape and the backdrop like every dialog', () => {
    render(<FeedbackButton screen="Now" />)
    fireEvent.click(screen.getByRole('button', { name: 'Feedback' }))
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(screen.queryByRole('dialog')).toBeNull()

    fireEvent.click(screen.getByRole('button', { name: 'Feedback' }))
    const backdrop = screen.getByRole('dialog').parentElement!
    fireEvent.mouseDown(backdrop)
    fireEvent.click(backdrop)
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('has a labelled row for the app sidebar that names the screen in front', () => {
    render(<FeedbackButton variant="row" />)
    const row = screen.getByRole('button', { name: 'Send feedback' })
    expect(row.textContent).toContain('Send feedback')
    expect(currentScreen('#/app', true)).toBe('App tabs')
    expect(currentScreen('#/cost', true)).toBe('Cost')
    expect(currentScreen('', false)).toBe('Home')
  })
})

/** Message Dima goes to Caprock support, through Report a bug's route (ADR-073). */
describe('writing to Dima', () => {
  it('sends the words after [feedback] — nothing else — and thanks with one star line', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    openForm()
    fireEvent.change(box(), { target: { value: '  History is blank\nafter a restart  ' } })
    await sendNow()
    expect(daemon.bodies).toEqual([{ text: '[feedback] History is blank\nafter a restart' }])
    expect(opened).toEqual([])
    expect(screen.getByRole('status').textContent).toBe('Sent to Dima. Thank you.')
    expect(screen.queryByText('He answers by email.')).toBeNull()
    expect(localStorage.getItem(DRAFT_KEY)).toBeNull()

    // The star: one quiet line with a link, no pop-up, and the sheet stays
    // until Done (it does not vanish under the reader's eyes).
    const star = document.querySelector('[data-feedback-star]')!
    expect(star.textContent).toBe('If Caprock helps you, a star on GitHub helps others find it.')
    fireEvent.click(screen.getByRole('button', { name: 'a star on GitHub' }))
    expect(opened).toEqual(['https://github.com/dspv/caprock'])
    act(() => { vi.advanceTimersByTime(THANKS_MS * 5) })
    expect(screen.getByRole('dialog')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Done' }))
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('carries the email, trimmed, and says the answer comes by email', async () => {
    openForm()
    fireEvent.change(box(), { target: { value: 'Does it read Codex too?' } })
    fireEvent.change(emailBox(), { target: { value: ' someone@example.com ' } })
    await sendNow()
    expect(daemon.bodies).toEqual([{ text: '[feedback] Does it read Codex too?', email: 'someone@example.com' }])
    expect(screen.getByText('He answers by email.')).toBeTruthy()
  })

  it('carries a Telegram name as the text\'s last line, since the route\'s email takes an address only', async () => {
    openForm()
    fireEvent.change(box(), { target: { value: 'Does it read Codex too?' } })
    fireEvent.change(emailBox(), { target: { value: 't.me/some_one' } })
    await sendNow()
    expect(daemon.bodies).toEqual([{ text: '[feedback] Does it read Codex too?\n\nContact: Telegram @some_one' }])
    expect(screen.getByText('He answers on Telegram.')).toBeTruthy()
  })

  it('leaves an email typed before switching to GitHub out of the issue', () => {
    openForm()
    fireEvent.change(box(), { target: { value: 'Does it read Codex too?' } })
    fireEvent.change(emailBox(), { target: { value: 'someone@example.com' } })
    openOnGitHub()
    expect(opened[0]).not.toContain('example.com')
  })

  it('sends the screenshots attached, as the bug sheet sends them, and none from the clipboard way', async () => {
    openForm()
    await paste([png('a.png'), png('b.png')])
    fireEvent.change(box(), { target: { value: 'Chart is crooked' } })
    fireEvent.click(sendButton())
    await vi.waitFor(() => expect(daemon.bodies).toHaveLength(1))
    const body = daemon.bodies[0] as { text: string; screenshots: { name: string; type: string; data: string }[] }
    expect(body.text).toBe('[feedback] Chart is crooked')
    expect(body.screenshots.map((s) => [s.name, s.type])).toEqual([['a.png', 'image/png'], ['b.png', 'image/png']])
    expect(body.screenshots.every((s) => s.data.length > 0)).toBe(true)
    expect(written).toEqual([])
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toBe('Sent to Dima. Thank you.'))
  })

  it('sends a screenshot alone, named after the screen', async () => {
    openForm('Lifetime')
    await paste([png('a.png')])
    fireEvent.click(sendButton())
    await vi.waitFor(() => expect(daemon.bodies).toHaveLength(1))
    expect((daemon.bodies[0] as { text: string }).text).toBe('[feedback] Screenshot from Lifetime')
  })

  it('takes at most three screenshots to Dima, and says so with four', async () => {
    openForm()
    await paste([png('1.png'), png('2.png'), png('3.png'), png('4.png')])
    fireEvent.change(box(), { target: { value: 'Four views of it' } })
    await sendNow()
    expect(screen.getByRole('alert').textContent).toContain('At most 3 screenshots go to Dima')
    expect(daemon.bodies).toEqual([])
  })

  it('keeps the words when it is not sent, says why, and offers Open on GitHub instead', async () => {
    daemon.fail = { status: 502, error: 'caprock.dev answered 503' }
    openForm()
    fireEvent.change(box(), { target: { value: 'Blank screen' } })
    await sendNow()
    const alert = screen.getByRole('alert').textContent!
    expect(alert).toContain('Not sent: caprock.dev answered 503.')
    expect(alert).toContain('Your words are kept')
    expect(box().value).toBe('Blank screen')
    expect(localStorage.getItem(DRAFT_KEY)).toBe('Blank screen')
    fireEvent.click(screen.getByRole('button', { name: 'Open on GitHub instead' }))
    expect(params(opened[0]!).get('title')).toBe('Blank screen')
  })

  it('goes on a second try once the site answers', async () => {
    daemon.fail = { status: 502, error: 'could not reach caprock.dev' }
    openForm()
    fireEvent.change(box(), { target: { value: 'Blank screen' } })
    await sendNow()
    expect(screen.getByRole('alert').textContent).toContain('could not reach caprock.dev')
    daemon.fail = null
    await sendNow()
    expect(daemon.bodies).toHaveLength(2)
    expect(screen.getByRole('status').textContent).toBe('Sent to Dima. Thank you.')
  })

  it('refuses a text too long or an email that is not one, before asking the daemon', async () => {
    openForm()
    fireEvent.change(box(), { target: { value: 'x'.repeat(8000) } })
    await sendNow()
    expect(screen.getByRole('alert').textContent).toContain('At most 8,000 characters')
    fireEvent.change(box(), { target: { value: 'Short enough' } })
    fireEvent.change(emailBox(), { target: { value: 'someone@nowhere' } })
    await sendNow()
    expect(screen.getByRole('alert').textContent).toContain('does not look like an address')
    fireEvent.change(emailBox(), { target: { value: 'not a contact' } })
    await sendNow()
    expect(screen.getByRole('alert').textContent).toContain('That is not an email or a Telegram name (@name or t.me/name).')
    expect(daemon.bodies).toEqual([])
  })
})

describe('the feedback box in the desktop app', () => {
  it('puts the screenshot on the clipboard through the shell, not the webview', async () => {
    native.tauri = true
    openForm()
    await paste([png('a.png')])
    fireEvent.change(box(), { target: { value: 'Chart is crooked' } })
    fireEvent.click(side('GitHub issue'))
    await act(async () => { fireEvent.click(githubButton()) })
    expect(native.clip).toHaveLength(1)
    expect(written).toEqual([])
    expect(screen.getByRole('status').textContent).toContain('is on your clipboard')
  })

  it('offers Capture window only where the shell can, hidden while it captures', async () => {
    openForm()
    expect(screen.queryByRole('button', { name: 'Capture window' })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))

    native.tauri = true
    native.capture = true
    fireEvent.click(screen.getByRole('button', { name: 'Feedback' }))
    fireEvent.click(screen.getByRole('button', { name: 'Capture window' }))
    const backdrop = document.querySelector('[data-dialog-backdrop]')!
    expect(backdrop.className).toContain('invisible')
    await vi.waitFor(() => expect(native.release).not.toBeNull())
    await act(async () => { native.release!() })
    await vi.waitFor(() => expect(screen.getAllByRole('img', { name: /^Screenshot/ })).toHaveLength(1))
    expect(native.captured).toBe(1)
    expect(backdrop.className).not.toContain('invisible')
  })

  it('attaches an image dropped on the window (the drop-paths event), and leaves out anything else with a note', async () => {
    native.tauri = true
    native.readable = { '/Users/me/Desktop/shot.PNG': new Uint8Array([1, 2, 3]) }
    openForm()
    await act(async () => {
      window.dispatchEvent(new CustomEvent(DROP_PATHS_EVENT, {
        detail: { paths: ['/Users/me/Desktop/shot.PNG', '/Users/me/notes.txt'], x: 10, y: 10 },
      }))
    })
    await vi.waitFor(() => expect(screen.getAllByRole('img', { name: /^Screenshot/ })).toHaveLength(1))
    expect(screen.getByRole('status').textContent).toContain('Only images can be attached.')

    await act(async () => {
      window.dispatchEvent(new CustomEvent(DROP_PATHS_EVENT, { detail: { paths: ['C:\\big.jpg'], x: 10, y: 10 } }))
    })
    await vi.waitFor(() => expect(screen.getByRole('status').textContent).toContain('over 10 MB'))
    expect(screen.getAllByRole('img', { name: /^Screenshot/ })).toHaveLength(1)
  })
})
