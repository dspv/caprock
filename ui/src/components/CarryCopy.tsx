/**
 * The two ticks of ADR-129 — *Terminal like this one* and *Cloud CLI
 * profiles* — each with one muted line, and what goes behind *What goes*.
 * In the setup plan (*Set it up like this computer*) they start as this
 * computer has them: ticked when it has a terminal or profiles to bring.
 * Dotfile lines that look like secrets stay here, said in one quiet line;
 * *show* lists them masked, each with *include anyway*.
 */
import { useEffect, useRef, useState } from 'react'
import { CLOUD_LINE, TERMINAL_LINE, cloudGoes, fetchOwnOffer, staysLine, terminalGoes, type CloudOffer, type SecretLine, type SignInThere, type TerminalOffer } from '@/lib/carrycopy'

export interface CopyTicks {
  terminal: boolean; setTerminal: (v: boolean) => void
  cloud: boolean; setCloud: (v: boolean) => void
  include: string[]; setInclude: (v: string[]) => void
  /** What this computer has: the ticks show only for what it has. */
  offer?: { terminal?: TerminalOffer; cloud: CloudOffer[]; sign_in_there: SignInThere[] }
}

/** The ticks, mirroring this computer once its offer is read, until the user changes one. */
export function useCopyTicks(): CopyTicks {
  const [terminal, setT] = useState(false)
  const [cloud, setC] = useState(false)
  const [include, setInclude] = useState<string[]>([])
  const [offer, setOffer] = useState<CopyTicks['offer']>()
  const touched = useRef(false)
  useEffect(() => {
    let gone = false
    fetchOwnOffer().then((o) => {
      if (gone || !o) return
      setOffer(o)
      if (!touched.current) { setT(!!o.terminal); setC(o.cloud.length > 0) }
    }, () => { /* a Caprock before it: no ticks */ })
    return () => { gone = true }
  }, [])
  return {
    terminal, setTerminal: (v) => { touched.current = true; setT(v) },
    cloud, setCloud: (v) => { touched.current = true; setC(v) },
    include, setInclude, offer,
  }
}

/** The plan's part of the ticks: what POST /v1/machines/join-key takes. */
export function copyPlan(c: CopyTicks | undefined): { terminal?: boolean; include_lines?: string[]; cloud?: string[] } {
  if (!c) return {}
  const out: { terminal?: boolean; include_lines?: string[]; cloud?: string[] } = {}
  if (c.terminal && c.offer?.terminal) {
    out.terminal = true
    const known = new Set(c.offer.terminal.secrets.map((s) => s.id))
    const inc = c.include.filter((id) => known.has(id))
    if (inc.length) out.include_lines = inc
  }
  if (c.cloud && c.offer?.cloud.length) out.cloud = c.offer.cloud.map((x) => x.provider)
  return out
}

const TICK = 'h-3.5 w-3.5 shrink-0 accent-[var(--color-accent)]'

/** The two ticks, as rows of the plan form. Nothing shows for what this computer lacks. */
export function CopyTickRows({ c }: { c: CopyTicks }) {
  const t = c.offer?.terminal
  const cl = c.offer?.cloud ?? []
  if (!t && cl.length === 0) return null
  return (
    <>
      {t && (
        <div className="grid min-w-0 gap-0.5" data-join-terminal-row>
          <label className="flex min-w-0 items-start gap-1.5">
            <input type="checkbox" className={`${TICK} mt-[3px]`} checked={c.terminal} onChange={(e) => c.setTerminal(e.target.checked)} data-join-terminal />
            <span><b className="font-medium">Terminal like this one</b> <span className="text-fg-muted">— {TERMINAL_LINE}</span></span>
          </label>
          {c.terminal && <WhatGoes lines={terminalGoes(t)} secrets={t.secrets} include={c.include} setInclude={c.setInclude} />}
        </div>
      )}
      {cl.length > 0 && (
        <div className="grid min-w-0 gap-0.5" data-join-cloud-row>
          <label className="flex min-w-0 items-start gap-1.5">
            <input type="checkbox" className={`${TICK} mt-[3px]`} checked={c.cloud} onChange={(e) => c.setCloud(e.target.checked)} data-join-cloud />
            <span><b className="font-medium">Cloud CLI profiles</b> <span className="text-fg-muted">— {CLOUD_LINE}</span></span>
          </label>
          {c.cloud && <WhatGoes lines={cloudGoes(cl, c.offer?.sign_in_there)} />}
        </div>
      )}
    </>
  )
}

/**
 * *What goes* folded, then — only when there are flagged lines — one quiet
 * line saying how many stay here, with *show* listing them masked.
 */
export function WhatGoes({ lines, secrets = [], include = [], setInclude }: {
  lines: string[]
  secrets?: readonly SecretLine[]
  include?: string[]
  setInclude?: (v: string[]) => void
}) {
  const [showing, setShowing] = useState(false)
  const stays = staysLine(secrets, include)
  return (
    <div className="grid min-w-0 gap-0.5 pl-5 text-[12px] text-fg-faint">
      <details data-what-goes>
        <summary className="cursor-pointer hover:text-fg">What goes</summary>
        <ul className="mt-0.5 grid min-w-0 gap-0.5">
          {lines.map((l) => <li key={l} className="min-w-0 break-words">{l}</li>)}
        </ul>
        <span className="block">Only to your own computer, through your end-to-end encrypted link. A file already there is kept as &lt;name&gt;.caprock-backup.</span>
      </details>
      {stays && setInclude && (
        <div className="grid min-w-0 gap-0.5" data-secret-lines>
          <span>
            {stays} · <button type="button" className="underline hover:text-fg" aria-expanded={showing} onClick={() => setShowing((v) => !v)} data-secret-lines-show>{showing ? 'hide' : 'show'}</button>
          </span>
          {showing && (
            <ul className="grid min-w-0 gap-0.5">
              {secrets.map((s) => (
                <li key={s.id} className="flex min-w-0 items-baseline gap-1.5" data-secret-line={s.id}>
                  <code className="mono min-w-0 truncate" title={`${s.file}, line ${s.line}`}>{s.masked}</code>
                  <label className="flex shrink-0 items-center gap-1">
                    <input type="checkbox" className={TICK} checked={include.includes(s.id)}
                      onChange={(e) => setInclude(e.target.checked ? [...include, s.id] : include.filter((x) => x !== s.id))} />
                    include anyway
                  </label>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  )
}
