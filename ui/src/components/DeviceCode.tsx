/**
 * A one-time code to enter from this computer: the GitHub CLI's on
 * github.com/login/device, or Codex's (`codex login --device-auth`) on the
 * page it printed (`url`, https only). Shown by a linked computer's setup
 * (RemoteSetup) and by the Connectors section's *Codex as a helper* Sign in
 * for a session on another computer (CockpitConnectors).
 */
import { useState } from 'react'
import { openExternal } from '@/lib/nudges'
import { extProps } from '@/lib/externalLinks'
import { GITHUB_DEVICE_URL } from '@/lib/remotesetup'

const BUTTON = 'shrink-0 rounded-[6px] bg-accent px-3 py-1 text-[12.5px] font-semibold text-panel hover:brightness-110 disabled:opacity-50'

export function DeviceCode({ code, url }: { code: string; url?: string }) {
  const [copied, setCopied] = useState('')
  let page = 'github.com/login/device'
  if (url) {
    try {
      const u = new URL(url)
      page = u.host + u.pathname
    } catch {
      return null
    }
  }
  const site = url ? 'the sign-in page' : 'GitHub'
  return (
    <div data-device-code className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-2 rounded-[8px] border border-dashed border-accent/60 px-4 py-3">
      <span className="grid gap-0.5">
        <span className="text-[12px] text-fg-muted">Enter this code on {site}</span>
        <span className="mono select-all text-[22px] font-semibold tracking-[0.12em] text-fg" data-device-code-value>{code}</span>
      </span>
      <button
        type="button"
        className={BUTTON}
        {...extProps(page)}
        onClick={() => {
          void navigator.clipboard?.writeText(code).then(() => setCopied('Copied.'), () => setCopied(''))
          openExternal(url ?? GITHUB_DEVICE_URL)
        }}
      >
        Copy and open
      </button>
      <span className="text-[12px] text-fg-faint">{copied ? `${copied} ` : ''}Opens {page} here. The row ticks when {url ? 'the sign-in is done there' : 'GitHub says yes'}.</span>
    </div>
  )
}
