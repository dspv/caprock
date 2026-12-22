/**
 * An HTML page an Orca agent showed in its reply (`::orca-visual{…}`,
 * lib/orcaVisual.ts; .ai/04-ui.md § Chat, *Orca visuals*): read from the
 * computer the session runs on, its pictures put in there
 * (`GET /v1/sessions/{id}/visual`), and drawn where its line was.
 *
 * The frame runs no script (`sandbox="allow-same-origin"` without
 * `allow-scripts`) and loads nothing from anywhere: a policy put at the top
 * of the page allows only the data: pictures and fonts it carries and its
 * own styles, so showing it sends nothing off the computer (CLAUDE.md rule
 * 4). A page that draws its chart with a library from a CDN shows what its
 * HTML and CSS draw without it. A link in it opens in the browser, as a link
 * in a reply does. Orca's theme variables (`--background`, `--chart-1`, …)
 * are set from Caprock's, so a page written for Orca takes this theme.
 */
import { useEffect, useMemo, useRef, useState } from 'react'
import { api } from '@/lib/api'
import { openLink } from '@/lib/termlinks'
import { useApi } from '@/lib/useApi'
import { useTheme } from '@/lib/theme'

const POLICY = "default-src 'none'; img-src data:; style-src 'unsafe-inline'; font-src data:; media-src data:; form-action 'none'; base-uri 'none'"

/** Orca's theme variable, and Caprock's it is read from. */
const TOKENS: readonly [string, string][] = [
  ['--background', '--color-bg'], ['--foreground', '--color-fg'],
  ['--card', '--color-panel'], ['--card-foreground', '--color-fg'],
  ['--popover', '--color-panel'], ['--popover-foreground', '--color-fg'],
  ['--primary', '--color-accent'], ['--primary-foreground', '--color-on-danger'],
  ['--secondary', '--color-panel-2'], ['--secondary-foreground', '--color-fg'],
  ['--muted', '--color-panel-2'], ['--muted-foreground', '--color-fg-muted'],
  ['--accent', '--color-panel-2'], ['--accent-foreground', '--color-fg'],
  ['--destructive', '--color-danger'], ['--destructive-foreground', '--color-on-danger'],
  ['--border', '--color-border'], ['--input', '--color-border'], ['--ring', '--color-accent'],
  ['--radius', '--radius-panel'], ['--font-sans', '--font-sans'], ['--font-mono', '--font-mono'],
  ['--chart-1', '--sub-1'], ['--chart-2', '--sub-2'], ['--chart-3', '--sub-3'], ['--chart-4', '--sub-4'], ['--chart-5', '--sub-5'],
]

/** The page as the frame shows it: the policy and the theme first, a refresh or a base dropped. */
export function visualDoc(html: string, vars: string, scheme: string): string {
  const head = `<meta http-equiv="Content-Security-Policy" content="${POLICY}">` +
    `<style>:root{color-scheme:${scheme};${vars}}body{margin:0;font-family:var(--font-sans,system-ui);color:var(--foreground);}</style>`
  const page = html.replace(/<meta\b[^>]*http-equiv\s*=\s*["']?refresh[^>]*>/gi, '').replace(/<base\b[^>]*>/gi, '')
  const doctype = /^\s*<!doctype[^>]*>/i.exec(page)
  return doctype ? doctype[0] + head + page.slice(doctype[0].length) : head + page
}

function themeVars(): string {
  const cs = getComputedStyle(document.documentElement)
  return TOKENS.map(([orca, ours]) => {
    const v = cs.getPropertyValue(ours).trim()
    return v ? `${orca}:${v};` : ''
  }).join('')
}

export function ChatVisual({ sessionId, file, title }: { sessionId: string; file: string; title: string }) {
  const page = useApi(() => api.sessionVisual(sessionId, file), [sessionId, file], { live: false })
  const [theme] = useTheme()
  const doc = useMemo(() => (page.data ? visualDoc(page.data.html, themeVars(), theme === 'dark' ? 'dark' : 'light') : ''), [page.data, theme])
  const ref = useRef<HTMLIFrameElement>(null)
  const [height, setHeight] = useState(160)

  useEffect(() => {
    const f = ref.current
    if (!f || !doc) return
    let ro: ResizeObserver | undefined
    const fit = () => {
      const d = f.contentDocument
      if (d?.documentElement) setHeight(Math.max(40, d.documentElement.scrollHeight))
    }
    const onClick = (e: MouseEvent) => {
      const a = (e.target as Element | null)?.closest?.('a')
      const href = a?.getAttribute('href')
      if (!href || href.startsWith('#')) return
      e.preventDefault()
      openLink(a!.href || href)
    }
    const onLoad = () => {
      fit()
      f.contentDocument?.addEventListener('click', onClick)
      const body = f.contentDocument?.body
      if (body && 'ResizeObserver' in window) {
        ro = new ResizeObserver(fit)
        ro.observe(body)
      }
    }
    f.addEventListener('load', onLoad)
    return () => {
      f.removeEventListener('load', onLoad)
      ro?.disconnect()
    }
  }, [doc])

  const label = title || file
  if (page.error) {
    return <p data-chat-visual={file} data-visual-state="missing" className="my-1.5 text-[12.5px] text-fg-faint">{label}: the page is not on that computer any more.</p>
  }
  if (!page.data) {
    return <p data-chat-visual={file} data-visual-state="loading" className="my-1.5 text-[12.5px] text-fg-faint">Loading {label}…</p>
  }
  return (
    <figure data-chat-visual={file} className="my-2 grid min-w-0 gap-1">
      <iframe
        ref={ref}
        title={label}
        sandbox="allow-same-origin"
        referrerPolicy="no-referrer"
        srcDoc={doc}
        className="block w-full border-0 bg-transparent"
        style={{ height }}
      />
      {page.data.missing.length > 0 && (
        <figcaption className="text-[11.5px] text-fg-faint">
          {page.data.missing.length === 1 ? 'One picture is' : `${page.data.missing.length} pictures are`} not on that computer any more.
        </figcaption>
      )}
    </figure>
  )
}
