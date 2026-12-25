import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Terminal as Xterm } from '@xterm/xterm'
import { api, deviceToken, isPairedDevice } from '@/lib/api'
import { SpawnDialog } from './SpawnDialog'
import { TerminalKeys } from './TerminalKeys'
import { TerminalQueue } from './TerminalQueue'
import { takeDraft } from '@/lib/draft'
import { PermissionPrompt } from './PermissionPrompt'
import { downscalePhoto } from '@/lib/downscale'
import { TermClient, type TermState } from '@/lib/termv2'
import { offersManualRetry, onNetworkWake, type LinkStatus } from '@/lib/reconnect'
import { ConnectionState } from './ConnectionState'
import { attachTerminalInput } from '@/lib/xtermInput'
import { machinePageId } from '@/lib/machinepage'
import { registerBenchTerminal } from '@/lib/benchhook'
import { coalescedWriter, DESK_WRITE_MS, PHONE_WRITE_MS } from '@/lib/termwrite'
import { touchScreen } from '@/lib/phone'
import { attachTerminalLinks } from '@/lib/termlinks'
import { DASH_GROUND, TERMINAL_MIN_CONTRAST, TERMINAL_THEMES } from '@/lib/termthemes'
import { modeOfRoot, themeRow } from '@/lib/themes'
import { FitAddon } from '@xterm/addon-fit'
import { WebglAddon } from '@xterm/addon-webgl'
import '@xterm/xterm/css/xterm.css'
import { clearGlyphAtlas, loadTerminalFont, watchTerminalFont } from '@/lib/termfont'
import { healAtlasMerges } from '@/lib/termatlas'
import { contextGone, disposeWebgl, watchContextLoss } from '@/lib/termgl'
import { blinkWhileVisible, suspendWhileHidden } from '@/lib/visible'

/**
 * The terminal's palette: graphite, in BOTH app themes, fixed at build time.
 *
 * It used to be read from the theme tokens when the terminal opened. Two
 * defects came out of that (owner reports, 2026-10-04). On paper, Claude Code's
 * dim text and status line — drawn for a dark background, as every TUI assumes —
 * were grey on cream and unreadable. And the colours were read ONCE, at mount:
 * switch the app to dark with a terminal open and it stayed paper, faint text
 * on a light ground, so either theme could end up wrong. A terminal is a dark
 * surface the way a code block is; the page around it stays paper.
 *
 * These are the dark palette's values (tokens.css), written out rather than
 * read from CSS so no theme switch can reach them. `--color-term-*` carries the
 * same two surface colours for the container around the canvas.
 */
export const TERMINAL_THEME = {
  background: '#1b1b1a',
  foreground: '#e8e6e2',
  cursor: '#feb157',
  cursorAccent: '#1b1b1a',
  selectionBackground: '#3a3835',
} as const

/**
 * A cool or a violet palette gets a terminal in its own temperature (owner,
 * 2026-10-11): the same rule — a dark surface whatever the page — in the
 * dark palette the app palette names (`dashTerminal` in lib/themes.ts): this
 * one for the warm palettes, Dark Cold's for the cool ones, Dark Side's for
 * Dark Side, Night's for Night. Read on mount and again whenever <html>'s palette changes, so a
 * theme switch with a terminal open reaches it.
 */
export function dashTerminalTheme(root: HTMLElement | null = typeof document === 'undefined' ? null : document.documentElement): Record<string, string> {
  const which = themeRow(modeOfRoot(root))!.dashTerminal
  if (which === 'caprock') return { ...TERMINAL_THEME }
  const ground = DASH_GROUND[which]
  const own = TERMINAL_THEMES.find((t) => t.id === which)!
  return { ...own.colors, background: ground, cursorAccent: ground }
}
/** How long the terminal must have been quiet (no typing) before WebGL is set up. */
export const WEBGL_QUIET_MS = 1500

/** Scrollback on a phone's terminal (TerminalView, `light`). */
export const PHONE_SCROLLBACK = 2000

/** The terminal's text size on a desktop. */
export const DESK_TERM_FONT = 12
/** A touch screen's range for it, A− to A+ or a pinch. */
export const TERM_FONT_MIN = 8
export const TERM_FONT_MAX = 22
const TERM_FONT_KEY = 'caprock.phone.termFont'

/** The touch screen's text size, as last set on this device. */
export function readTermFont(): number {
  try {
    const n = Number(localStorage.getItem(TERM_FONT_KEY))
    return Number.isFinite(n) && n >= TERM_FONT_MIN && n <= TERM_FONT_MAX ? Math.round(n) : DESK_TERM_FONT
  } catch {
    return DESK_TERM_FONT
  }
}

function saveTermFont(n: number): void {
  try { localStorage.setItem(TERM_FONT_KEY, String(n)) } catch { /* storage refused: it lasts the page */ }
}

/**
 * A pinch on `el` sets the text size: the size at the start times how far
 * the two fingers moved apart, whole pixels, within the range. The page's own
 * zoom is held off while two fingers are down; one finger still scrolls.
 */
export function pinchFont(el: HTMLElement, current: () => number, set: (n: number) => void): () => void {
  let d0 = 0
  let f0 = 0
  const dist = (e: TouchEvent) => {
    const [a, b] = [e.touches[0], e.touches[1]]
    return a && b ? Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY) : 0
  }
  const down = (e: TouchEvent) => {
    if (e.touches.length !== 2) { d0 = 0; return }
    d0 = dist(e)
    f0 = current()
  }
  const move = (e: TouchEvent) => {
    if (e.touches.length !== 2 || !d0) return
    e.preventDefault()
    const n = Math.max(TERM_FONT_MIN, Math.min(TERM_FONT_MAX, Math.round(f0 * (dist(e) / d0))))
    if (n !== current()) set(n)
  }
  const up = (e: TouchEvent) => { if (e.touches.length < 2) d0 = 0 }
  el.addEventListener('touchstart', down, { passive: true })
  el.addEventListener('touchmove', move, { passive: false })
  el.addEventListener('touchend', up)
  el.addEventListener('touchcancel', up)
  return () => {
    el.removeEventListener('touchstart', down)
    el.removeEventListener('touchmove', move)
    el.removeEventListener('touchend', up)
    el.removeEventListener('touchcancel', up)
  }
}

/** How long a terminal may stay silent before it is reported as not starting. */
export const START_TIMEOUT_MS = 30_000

/**
 * What the terminal area says before the session's first output: starting,
 * with the seconds counting, or — after START_TIMEOUT_MS or a closed socket —
 * that nothing came, with a retry. Drawn over the canvas, in the terminal's
 * own dark palette, and gone at the first byte.
 */
function TerminalStart({ phase, since, onRetry }: { phase: 'waiting' | 'silent' | 'closed'; since: number; onRetry: () => void }) {
  const [now, setNow] = useState(Date.now())
  useEffect(() => {
    if (phase !== 'waiting') return
    const id = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(id)
  }, [phase])
  const secs = Math.max(0, Math.floor((now - since) / 1000))
  return (
    <div
      role="status"
      className="absolute inset-0 flex flex-col items-center justify-center gap-3 px-4 text-center pointer-events-none"
      style={{ color: TERMINAL_THEME.foreground }}
    >
      {phase === 'waiting' ? (
        <p className="mono text-[13px]">
          Starting the session… <span className="opacity-60">{secs} s</span>
        </p>
      ) : (
        <>
          <p className="mono text-[13px]">
            {phase === 'silent'
              ? `Nothing from the session in ${START_TIMEOUT_MS / 1000} s.`
              : 'The session closed before it printed anything.'}
          </p>
          <button
            type="button"
            onClick={onRetry}
            className="pointer-events-auto rounded-sm border px-3 py-1.5 text-[12px]"
            style={{ borderColor: TERMINAL_THEME.cursor, color: TERMINAL_THEME.cursor }}
          >
            Retry
          </button>
        </>
      )}
    </div>
  )
}

/** Live terminal for an owned session over /v1/agents/:id/term (Phase 1). */
export function TerminalView({
  sessionId,
  owned,
  // The directory this session runs in, so the offer to start one can be taken
  // in a single click rather than sending someone to another screen to retype
  // a path they can see.
  cwd,
  ended = false,
  detached = false,
  canContinue = true,
  resume,
}: {
  sessionId: string
  owned: boolean
  cwd?: string
  /** The session is over: there is no process, whoever started it. */
  ended?: boolean
  /** Caprock started it, and its terminal closed when Caprock restarted. */
  detached?: boolean
  /** Whether `resume` can actually continue it; when not, it carries the reason instead. */
  canContinue?: boolean
  /** What to offer instead of a terminal once it has ended — continuing it. */
  resume?: ReactNode
}) {
  const [spawning, setSpawning] = useState(false)
  const host = useRef<HTMLDivElement>(null)
  // Until the session's first output, the terminal is a black panel that
  // could be broken or could be a `claude --resume` still starting — the
  // owner waited on one for over half a minute (2026-10-04) with nothing to
  // say which. `start` says which: waiting (with the seconds), or failed.
  const [start, setStart] = useState<{ phase: 'waiting' | 'ready' | 'silent' | 'closed'; since: number }>({ phase: 'waiting', since: Date.now() })
  const [attempt, setAttempt] = useState(0)
  // The connection, for the pill over the terminal: while it is down, what is
  // typed waits and is sent on reconnect (protocol v2), so the pill says so.
  const [conn, setConn] = useState<TermState>('connecting')
  // The same, with the attempt and the next try, for the state indicator.
  const [link, setLink] = useState<LinkStatus>({ phase: 'connecting', attempt: 0, nextAt: null, downSince: null })
  const heardRef = useRef<() => number>(() => 0)
  // "Reconnect now", by hand, once the retries have failed a few times.
  const reconnectRef = useRef<() => void>(() => {})
  // Typed while offline past the queue's limit: those keys were not kept.
  const [refused, setRefused] = useState(false)
  // The keys bar types through the same socket as the keyboard. Set while a
  // socket exists; a no-op otherwise.
  const sendRef = useRef<(d: string) => void>(() => {})
  // The keys bar's photo button attaches through the same path as a drop.
  const attachRef = useRef<(files: File[]) => Promise<void>>(async () => {})
  // A phone types from the bar under the terminal, not into xterm: focusing
  // the canvas would raise the on-screen keyboard over the very output the
  // person is reading.
  const phone = isPairedDevice()
  // A touch device gets a light terminal: no WebGL, no blinking cursor, a
  // shorter scrollback, and output handed over at most ten times a second
  // (lib/termwrite coalescedWriter). Measured at 390px under a 4x CPU
  // throttle, a busy session's terminal took a third of the main thread with
  // WebGL on (.ai/04-ui.md § From a phone). A desktop is unchanged.
  const [light] = useState(touchScreen)
  // The text size on a touch screen: pinched, or A− and A+ over the canvas,
  // kept per device (.ai/04-ui.md § From a phone, *The terminal on a phone*).
  const [fontSize, setFontSize] = useState(() => (light ? readTermFont() : DESK_TERM_FONT))
  const fontNow = useRef(fontSize)
  fontNow.current = fontSize
  const termRef = useRef<Xterm | null>(null)
  const fitRef = useRef<FitAddon | null>(null)
  useEffect(() => {
    const term = termRef.current
    if (!term || term.options.fontSize === fontSize) return
    term.options.fontSize = fontSize
    try { fitRef.current?.fit() } catch { /* not laid out yet */ }
    if (light) saveTermFont(fontSize)
  }, [fontSize, light])
  // What the Changes tab left for the field ("In <file> around line N: ").
  const [draft] = useState(() => takeDraft(sessionId))
  useEffect(() => {
    if (!host.current || !owned) return
    setStart({ phase: 'waiting', since: Date.now() })
    let gotOutput = false
    const css = getComputedStyle(document.documentElement)
    const v = (name: string, fallback: string) => css.getPropertyValue(name).trim() || fallback
    // Before the terminal opens and measures its cell (lib/termfont).
    loadTerminalFont()
    const term = new Xterm({
      // The resolved stack, not `var(--font-mono)`. xterm renders glyphs onto a
      // canvas and hands this string to the 2D context, which does not resolve
      // CSS custom properties — it saw an invalid family and fell back to the
      // system monospace. On Cyrillic that fallback is a different face
      // entirely, which is what made the terminal unreadable for the one user
      // who moved onto it full-time.
      convertEol: false, cursorBlink: !light, fontFamily: v('--font-mono', 'monospace'), fontSize: fontNow.current,
      // A copy: xterm keeps the object it is given.
      theme: dashTerminalTheme(),
      // Readable whatever a program paints behind its text (lib/termthemes).
      minimumContrastRatio: TERMINAL_MIN_CONTRAST,
      // 10k lines: a build log or a long `claude` session scrolls past 5k
      // easily, and losing the start of what you are reading is the moment a
      // terminal stops being one you can work in.
      scrollback: light ? PHONE_SCROLLBACK : 10000,
    })
    const fit = new FitAddon()
    term.loadAddon(fit)
    term.open(host.current)
    termRef.current = term
    fitRef.current = fit
    // A touch screen types through the field under the terminal: a tap on
    // the canvas focuses xterm's hidden textarea, and on a phone that raised
    // the keyboard over the very output being read (audit, 2026-11-26). No
    // keyboard for it (`inputmode=none`), and the focus let go of at once.
    const helper = term.textarea
    const letGo = () => helper?.blur()
    if (light && helper) {
      helper.setAttribute('inputmode', 'none')
      helper.addEventListener('focus', letGo)
    }
    // Two fingers change the text size, as a pinch does a page's.
    const unpinch = light ? pinchFont(host.current, () => fontNow.current, (n) => setFontSize(n)) : () => {}
    // No blink while the page is out of sight: each one is a frame drawn.
    const unblink = blinkWhileVisible(term, !light)
    const themeWatch = typeof MutationObserver === 'undefined' ? null : new MutationObserver(() => { term.options.theme = dashTerminalTheme() })
    themeWatch?.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'data-dark', 'data-tone'] })
    const unbench = registerBenchTerminal(sessionId, term)
    // URLs and OSC 8 links open on Cmd/Ctrl+click (lib/termlinks).
    const links = attachTerminalLinks(term)

    try { fit.fit() } catch { /* not yet laid out */ }
    // Input first: the keyboard goes to the terminal the moment it exists.
    if (!phone) term.focus()
    // Every subset the face ships, asked for by name, and a re-measure with a
    // fresh glyph atlas whenever a face finishes loading (lib/termfont).
    //
    // Subsets load lazily, triggered by a matching character appearing in the
    // DOM — but the terminal paints to a canvas, so its text never enters the
    // DOM and the request is never made. And xterm measures the cell from the
    // font that is loaded WHEN IT OPENS, keeping that cell after the real face
    // arrives; a refit alone does not measure again.
    const unfont = watchTerminalFont(term, () => { try { fit.fit() } catch { /* gone */ } })
    const proto = location.protocol === 'https:' ? 'wss' : 'ws'
    const url = `${proto}://${location.host}/v1/agents/${encodeURIComponent(sessionId)}/term`
    // Nothing in 30 s is not a slow start any more: say so, and offer a retry.
    const silentTimer = window.setTimeout(() => {
      if (!gotOutput) setStart((st) => (st.phase === 'waiting' ? { ...st, phase: 'silent' } : st))
    }, START_TIMEOUT_MS)

    // WebGL rendering, where the machine has it — but LATE.
    //
    // The canvas renderer repaints the whole grid; the WebGL one uploads a
    // texture atlas once and draws from it, which is the difference between a
    // build log scrolling smoothly and the tab stuttering. Setting it up is
    // synchronous GPU work on the main thread: creating the context took
    // 1.5 s in the owner's Chrome (2026-10-04) and compiling its shaders
    // another 0.4 s, and it used to run before the socket even opened — so
    // the page froze on open and the first keystrokes waited behind it. Now
    // the socket, the first output and the keyboard come first; WebGL is
    // swapped in once the terminal has shown something and the user has not
    // typed for a moment, when a short pause costs nothing.
    //
    // Every failure path falls back rather than throwing: a machine with no
    // WebGL, a driver that refuses, or a context lost when the GPU is reset
    // must all leave a working terminal behind. A slower terminal is a cost;
    // a blank one is a broken product.
    let disposed = false
    let lastInput = 0
    let webglTimer = 0
    // The addon in use and what drops it (lib/termgl).
    let gl: { addon: WebglAddon; lost: () => void } | undefined
    const checkGl = () => { if (gl && contextGone(gl.addon)) gl.lost() }
    const inputSub = term.onData(() => { lastInput = Date.now() })
    const loadWebgl = () => {
      webglTimer = 0
      if (disposed || light || gl) return
      if (!gotOutput || Date.now() - lastInput < WEBGL_QUIET_MS) {
        webglTimer = window.setTimeout(loadWebgl, WEBGL_QUIET_MS)
        return
      }
      try {
        const webgl = new WebglAddon()
        let unwatch = () => {}
        const lost = () => {
          // The GPU dropped the context — a sleep/wake, a driver reset, or
          // WebKit letting it go, with or without telling (lib/termgl).
          // Disposing the addon returns xterm to its DOM renderer in this
          // frame rather than leaving a canvas that has stopped painting,
          // and a fresh context follows after the quiet wait.
          if (gl?.addon !== webgl) return
          gl = undefined
          unwatch()
          disposeWebgl(webgl)
          term.refresh(0, term.rows - 1)
          if (!disposed && !webglTimer) webglTimer = window.setTimeout(loadWebgl, WEBGL_QUIET_MS)
        }
        webgl.onContextLoss(lost)
        term.loadAddon(webgl)
        gl = { addon: webgl, lost }
        unwatch = watchContextLoss(webgl, lost)
        // The atlas is shared with every other terminal: a page merge must
        // not leave this one drawing from a stale texture (lib/termatlas).
        healAtlasMerges(webgl, term, () => clearGlyphAtlas(term))
      } catch {
        // No WebGL here. The default renderer is already drawing, so there
        // is nothing to do and nothing worth telling the user.
      }
    }
    if (!light) webglTimer = window.setTimeout(loadWebgl, WEBGL_QUIET_MS)
    // At most one write per PHONE_WRITE_MS on a phone, DESK_WRITE_MS
    // elsewhere; every byte, in order (lib/termwrite).
    const out = coalescedWriter(term, light ? PHONE_WRITE_MS : DESK_WRITE_MS)
    // Terminal protocol v2 (lib/termv2): output arrives with its offsets and
    // input goes numbered, so a reconnect — Caprock restarting, a dropped
    // network, a phone waking — picks up from the last byte this terminal
    // has, without clearing it, and every key is typed exactly once.
    //
    // The session outlives the daemon (ADR-033), so a closed socket is not
    // the session ending: the client reconnects forever, with backoff. It
    // used to give up after 60 attempts and ask for a reload, and to write
    // "reconnecting" into the terminal itself, which then sat in the
    // scrollback; the pill over the terminal says it now.
    //
    // Input is binary and control is text. Everything used to go as text and
    // the daemon treated all of it as keystrokes, which left no way to tell
    // it the window had changed size — so the PTY kept the size it was born
    // with, 120x40, forever, and arrows moved a selection nobody could see.
    setConn('connecting')
    setRefused(false)
    const client = new TermClient({
      url,
      // A paired controller's token rides as a subprotocol, as on /v1/live:
      // a browser's WebSocket cannot set a header (ADR-034).
      deviceToken: deviceToken(),
      callbacks: {
        // Never a scroll to the bottom here: someone scrolled back to read
        // stays where they are while output arrives (the scrolling rule).
        write: (data, done) => {
          out.write(data, done)
          // Output to a canvas whose context is gone is output nobody sees.
          checkGl()
          if (!gotOutput && data.length > 0) {
            gotOutput = true
            setStart((st) => ({ ...st, phase: 'ready' }))
            // One size after the first output: a TUI that drew before the
            // socket's first resize arrived redraws at the window's real size.
            try { fit.fit() } catch { /* not laid out yet */ }
            sendSize(term.cols, term.rows)
          }
        },
        reset: () => { out.drop(); term.reset() },
        open: () => {
          // The PTY was created before this socket existed, so the first
          // thing it hears has to be the size the window actually is.
          try { fit.fit() } catch { /* not laid out yet */ }
          sendSize(term.cols, term.rows)
        },
        state: (st) => {
          setConn(st)
          if (st === 'live') setRefused(false)
          if (st === 'ended') {
            term.write('\r\n\x1b[2m[session ended]\x1b[0m\r\n')
            if (!gotOutput) setStart((s0) => ({ ...s0, phase: 'closed' }))
          }
          // The owner took control away from this phone. Reconnecting would
          // only be refused again.
          if (st === 'revoked') term.write('\r\n\x1b[33m[this device can no longer control sessions — ask on the machine Caprock runs on]\x1b[0m\r\n')
        },
        status: setLink,
      },
    })
    heardRef.current = () => client.heardAt
    const send = (d: string) => { if (!client.send(d)) setRefused(true) }
    const dataSub = term.onData(send)
    sendRef.current = send

    // Tell the daemon the size, on connect and whenever it changes.
    //
    // `fit()` only resizes the canvas; without this the two disagree and every
    // line wraps in the wrong place. Sent on `onResize` rather than from the
    // ResizeObserver directly, because that is the point at which xterm has
    // settled on a column count — the observer fires mid-layout, sometimes
    // with a width of zero.
    const sendSize = (cols: number, rows: number) => client.resize(cols, rows)
    const sizeSub = term.onResize(({ cols, rows }) => sendSize(cols, rows))
    client.start()

    // One PTY, several terminals (the app, a browser, a phone): it is the size
    // of the one in use (internal/api/termsize.go). Typing claims it on the
    // daemon's side. On a desktop, so does looking: the window gaining focus,
    // the page coming back into view, a click in the terminal. A touch device
    // only watches until it types — picking a phone up is not taking the
    // session over, and its 45 columns would squeeze the desktop's agent.
    //
    // The claim carries the size the terminal has now, so a PTY left at
    // another terminal's size is put right by looking. And on every device,
    // going out of sight (the page hidden, a phone locked or sent to the
    // background) gives the PTY back to a terminal still in sight at once:
    // waiting for the socket to be taken for dead left the desktop drawn at
    // the phone's width (Vova, 2026-10-13).
    const claim = () => { if (document.visibilityState === 'visible') client.focus(term.cols, term.rows) }
    const away = () => { if (document.visibilityState === 'hidden') client.blur() }
    const gone = () => client.blur()
    const hostEl = host.current
    const textarea = term.textarea
    document.addEventListener('visibilitychange', away)
    window.addEventListener('pagehide', gone)
    // Back in view or in front: a WebGL context lost meanwhile is replaced
    // now, not drawn on (lib/termgl).
    const look = () => { if (document.visibilityState === 'visible') checkGl() }
    window.addEventListener('focus', look)
    document.addEventListener('visibilitychange', look)
    if (!light) {
      window.addEventListener('focus', claim)
      document.addEventListener('visibilitychange', claim)
      hostEl.addEventListener('pointerdown', claim)
      textarea?.addEventListener('focus', claim)
      // Opening the terminal is looking at it.
      claim()
    }

    // Back from sleep, the network, the back/forward cache or a network
    // change: reconnect now rather than at the end of a backoff.
    const unwake = onNetworkWake(() => client.wake())
    // Out of sight, the socket goes after a moment; the wake above resumes it
    // from the last byte (lib/termv2 suspendWhileHidden).
    const unsuspend = suspendWhileHidden(client)
    reconnectRef.current = () => client.reconnectNow()

    // Keys, copy, paste and dropped files: lib/xtermInput.ts, shared with the
    // app's terminal tabs so the two can never type differently.
    // On the machine page, a session on another computer: a drop is sent there (issue #1346).
    const machine = machinePageId()
    const input = attachTerminalInput(term, host.current, send, machine ? { remote: { machine, session: sessionId } } : {})
    // A photo from the phone's camera or library: made small enough to send
    // first (downscalePhoto), then the same path as a dropped file.
    attachRef.current = async (files) => {
      const photos = await Promise.all(files.map((f) => downscalePhoto(f)))
      await input.sendFiles(photos)
    }

    // fit() writes to the DOM, and this observer watches the element it
    // writes to — so calling it straight from the callback lets a resize
    // trigger a resize. Idle that settles after a frame; under a TUI that
    // repaints on every keystroke (Gemini CLI does) it becomes a visible
    // flicker on every key. Coalesce into one fit per frame, and skip the
    // write entirely when the geometry has not actually changed.
    let raf = 0
    let last = ''
    const refit = () => {
      raf = 0
      const el = host.current
      if (!el) return
      const geom = `${el.clientWidth}x${el.clientHeight}:${grid?.clientHeight ?? 0}`
      if (geom === last) return
      last = geom
      try { fit.fit() } catch { /* not laid out yet */ }
    }
    const ro = new ResizeObserver(() => {
      if (raf) return
      raf = requestAnimationFrame(refit)
    })
    ro.observe(host.current)
    // The grid as well: a renderer swap (WebGL, or back after a context loss)
    // changes the cell size and keeps the row count, so the grid grows with
    // the box unchanged — at 390px it ran 62px past it, over the keys bar's
    // field (WP-13's 320px screenshot). Its new size is a reason to fit.
    const grid = term.element?.querySelector('.xterm-screen')
    if (grid) ro.observe(grid)
    return () => {
      input.dispose()
      if (raf) cancelAnimationFrame(raf)
      disposed = true
      window.clearTimeout(silentTimer)
      window.clearTimeout(webglTimer)
      // The context back to the GPU now, not when the canvas is collected (lib/termgl).
      const g = gl
      gl = undefined
      disposeWebgl(g?.addon)
      inputSub.dispose()
      unwake()
      reconnectRef.current = () => {}
      sendRef.current = () => {}
      attachRef.current = async () => {}
      window.removeEventListener('focus', claim)
      document.removeEventListener('visibilitychange', claim)
      document.removeEventListener('visibilitychange', away)
      window.removeEventListener('pagehide', gone)
      window.removeEventListener('focus', look)
      document.removeEventListener('visibilitychange', look)
      hostEl.removeEventListener('pointerdown', claim)
      textarea?.removeEventListener('focus', claim)
      helper?.removeEventListener('focus', letGo)
      unpinch()
      termRef.current = null
      fitRef.current = null
      ro.disconnect(); dataSub.dispose(); sizeSub.dispose(); out.dispose(); unsuspend(); client.dispose(); unbench(); links.dispose(); unfont(); unblink(); themeWatch?.disconnect(); term.dispose()
    }
  }, [sessionId, owned, attempt, phone])
  if (!owned && detached) {
    // Caprock started this session and its terminal closed when Caprock
    // restarted. Since ADR-033 a session's terminal is held outside the
    // daemon and outlives a restart, so what is left here is a session
    // started by an older release, or one whose terminal holder died.
    //
    // It used to say "Caprock restarted since this session began, and its
    // terminal went with that run" over a "branch here" button, and the owner
    // could not tell what had happened or what the button would do. Plain
    // words now: what happened, that nothing is lost, and the one thing to do.
    return (
      <div className="flex flex-col items-center gap-3 px-4 py-10 text-center">
        <p className="text-[14px] text-fg">This session’s terminal was closed when Caprock restarted.</p>
        {/* Only when there is a button to point at: with the transcript or
          * the folder gone, `resume` says why instead, and "the conversation
          * is saved" would be the one false sentence on the screen. */}
        {canContinue && (
          <p className="max-w-[52ch] text-[12px] leading-relaxed text-fg-muted">
            The conversation is saved — <span className="text-fg">Continue it here</span> resumes it in a new terminal.
          </p>
        )}
        {resume}
      </div>
    )
  }
  if (!owned && ended) {
    // An ended session has no process to attach to, and it used to get the
    // copy written for a live one: "You started this session yourself …
    // This one keeps running" — wrong on both counts for a session Caprock
    // started and that has stopped. What there is to do is carry it on.
    return (
      <div className="flex flex-col items-center gap-3 px-4 py-10 text-center">
        <p className="text-[14px] text-fg">This session has ended, so there is no terminal to attach to.</p>
        {resume}
      </div>
    )
  }
  if (!owned) {
    // Says what to do first, and why second.
    //
    // It used to open with "This is an externally started session — Caprock
    // observes it but never writes into a terminal it does not own", which is
    // an accurate sentence written for the people who built this. A reader saw
    // a wall of text where a terminal should be, could not tell what was being
    // asked of them, and had no idea whether they had done something wrong.
    // Nothing here is the reader's fault and nothing needs fixing — there is
    // simply one button that produces a terminal, so that button is the
    // message.
    return (
      <div className="flex flex-col items-center gap-3 px-4 py-10 text-center">
        <p className="text-[14px] text-fg">You started this session yourself, so it has no terminal here.</p>

        {/* The button names the thing it creates, and the line under it says
          * what happens to what is already running.
          *
          * Two passes at this were still too vague. "Start a session in
          * Caprock" was a link to the main screen. "Start one here" replaced it
          * with an action but left "one" undefined — a reader could reasonably
          * expect it to attach to, restart, or take over the session they were
          * looking at. It does none of those: it launches a second `claude`
          * process. Anything that runs a program and touches nothing else has
          * to say both halves. */}
        <button
          onClick={() => setSpawning(true)}
          className="rounded-sm bg-accent px-3.5 py-2 text-[13px] font-medium text-bg hover:brightness-110"
        >
          Start a session here →
        </button>
        {/* One paragraph, not three. The two that used to follow this both said
          * the same thing — your session is safe — and the second said it as an
          * apology for a policy the reader had not questioned. What they need
          * to know is what the button does. */}
        <p className="max-w-[52ch] text-[12px] leading-relaxed text-fg-faint">
          Opens a second <span className="mono">claude</span> in{' '}
          {cwd ? <span className="mono text-fg-muted">{cwd}</span> : 'this repository'}, with a
          terminal you can type in. This one keeps running.
        </p>
        {spawning && <SpawnDialog available onClose={() => setSpawning(false)} initialCwd={cwd ?? ''} />}
      </div>
    )
  }
  return (
    <>
      {/* The canvas's own ground, in both themes: see TERMINAL_THEME. The
        * padding is the same colour so the dark surface reads as one block
        * rather than a canvas floating on paper. */}
      <div className="relative bg-term-bg border border-term-border rounded-sm p-1.5">
        {/* Shorter on a narrow screen, so the keys bar under it stays in view. */}
        <div ref={host} data-term-host data-term-session={sessionId} className="h-[52vh] sm:h-[70vh]" />
        {light && start.phase === 'ready' && (
          <div data-term-font className="absolute bottom-2 right-2 z-10 flex overflow-hidden rounded-full border" style={{ background: TERMINAL_THEME.background, borderColor: TERMINAL_THEME.selectionBackground, color: TERMINAL_THEME.foreground }}>
            <button type="button" aria-label="Smaller terminal text" disabled={fontSize <= TERM_FONT_MIN} onClick={() => setFontSize((n) => Math.max(TERM_FONT_MIN, n - 1))} className="grid h-10 w-11 place-items-center text-[13px] disabled:opacity-40">A−</button>
            <button type="button" aria-label="Larger terminal text" disabled={fontSize >= TERM_FONT_MAX} onClick={() => setFontSize((n) => Math.min(TERM_FONT_MAX, n + 1))} className="grid h-10 w-11 place-items-center border-l text-[16px] disabled:opacity-40" style={{ borderColor: TERMINAL_THEME.selectionBackground }}>A+</button>
          </div>
        )}
        {start.phase !== 'ready' && (
          <TerminalStart phase={start.phase} since={start.since} onRetry={() => setAttempt((n) => n + 1)} />
        )}
        {(conn === 'reconnecting' || conn === 'catching-up' || conn === 'revoked' || refused) && (
          <div
            className="pointer-events-none absolute left-3 right-3 top-3 z-20 ml-auto grid w-fit max-w-full gap-0.5 rounded-lg border px-2.5 py-1 text-[11px]"
            style={{ background: TERMINAL_THEME.background, borderColor: TERMINAL_THEME.cursor, color: TERMINAL_THEME.cursor }}
          >
            {/* Not the phase alone: how many tries, and when the next one is. */}
            <ConnectionState link={link} heardAt={() => heardRef.current()} />
            {refused
              ? <span>Offline — keys past the first 4 KB were not kept</span>
              : conn === 'reconnecting' && <span>Typed keys will be sent</span>}
            {offersManualRetry(link, Date.now()) && (
              <button type="button" className="pointer-events-auto justify-self-start underline" onClick={() => reconnectRef.current()}>
                Reconnect now
              </button>
            )}
          </div>
        )}
      </div>
      <PermissionPrompt sessionId={sessionId} />
      {/* What waits in the session's queue (ADR-053), as the chat shows it:
        * Edit, Cancel, Send now. Under the terminal, never over its rows. */}
      <TerminalQueue sessionId={sessionId} />
      {/* Said once, under the terminal, because there is no way to discover it.
        *
        * A user who wants a second line presses Enter, watches half a thought
        * get submitted, and concludes multi-line prompts are not possible
        * here. Shift+Enter has worked since v0.30.1 and he still could not
        * find it — which is a discovery problem, not a missing feature.
        *
        * Shift+Enter leads because it is what people expect; Ctrl+J is named
        * because it is the one that works in every terminal with no setup, so
        * it is the answer when someone's keyboard or OS eats the others. */}
      {/* A keyboard without Esc, Tab, arrows or Ctrl: on a phone always, and
        * on a narrow touch screen. Never under a mouse: a desktop has the
        * keys, and a narrow window there is still a desktop (owner,
        * 2026-11-28: "half-mobile"). */}
      <div className={phone ? '' : touchScreen() ? 'sm:hidden' : 'hidden'}>
        <TerminalKeys
          send={(d) => sendRef.current(d)}
          attach={(files) => attachRef.current(files)}
          initial={draft}
          state={conn}
          sessionId={sessionId}
          isPromptWaiting={() => api.permission(sessionId).then((r) => r.permission !== null)}
          chips
          pickers
        />
      </div>
      <div className="hidden border-t border-border px-3 py-1.5 text-[11px] text-fg-faint sm:block">
        <span className="mono text-fg-muted">Shift</span>+
        <span className="mono text-fg-muted">Enter</span> for a new line —{' '}
        <span className="mono text-fg-muted">Option</span>+
        <span className="mono text-fg-muted">Enter</span> and{' '}
        <span className="mono text-fg-muted">Ctrl</span>+
        <span className="mono text-fg-muted">J</span> do the same.
      </div>
    </>
  )
}
