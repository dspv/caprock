/**
 * Bringing this computer's terminal and cloud CLI profiles to a linked one
 * (ADR-129). Two ticks only — *Terminal like this one* and *Cloud CLI
 * profiles* — in the setup plan and on the computer's page (owner,
 * 2026-12-17: keep it minimal). What goes, by name, sits behind *What
 * goes*; dotfile lines that look like secrets stay here unless included,
 * said in one quiet line.
 */
import { ApiError } from './api'

/** One dotfile line that looks like a secret: named and masked, never its value. */
export interface SecretLine { id: string; file: string; line: number; name: string; masked: string }

export interface PluginInfo { kind: 'plugin' | 'theme'; name: string; source: 'git' | 'files'; origin?: string; commit?: string }
export interface FontInfo { family: string; verified: boolean; note?: string }

export interface TerminalOffer {
  oh_my_zsh: boolean
  plugins: PluginInfo[]
  dotfiles: string[]
  secrets: SecretLine[]
  fonts: FontInfo[]
  iterm2: boolean
  iterm2_profiles?: number
}

export interface CloudOffer { provider: 'aws' | 'hcloud' | 'wrangler'; label: string; profiles: string[]; sso?: string[]; files: string[]; note?: string }
export interface SignInThere { id: string; label: string; command: string }

/** The two ticks' muted lines. */
export const TERMINAL_LINE = 'zsh, Oh My Zsh plugins, iTerm2 settings'
export const CLOUD_LINE = 'AWS, Hetzner, Cloudflare profiles'

/** The items a copy brings. */
export const COPY_WHATS = ['terminal', 'aws', 'hcloud', 'wrangler'] as const
export type CopyWhat = (typeof COPY_WHATS)[number]
export const isCopy = (w: string): w is CopyWhat => (COPY_WHATS as readonly string[]).includes(w)
export const COPY_LABEL: Record<CopyWhat, string> = { terminal: 'Terminal', aws: 'AWS', hcloud: 'Hetzner Cloud', wrangler: 'Cloudflare Wrangler' }

/** What goes with the terminal, one short line each, names only. */
export function terminalGoes(t: TerminalOffer | undefined): string[] {
  if (!t) return []
  const out: string[] = []
  if (t.oh_my_zsh) {
    const names = t.plugins.map((p) => p.name)
    out.push(names.length ? `Oh My Zsh with ${names.join(', ')}` : 'Oh My Zsh')
  }
  if (t.dotfiles.length) out.push(t.dotfiles.join(' '))
  const fonts = t.fonts.filter((f) => f.verified).map((f) => f.family)
  if (fonts.length) out.push(fonts.join(', '))
  for (const f of t.fonts.filter((x) => !x.verified)) out.push(`Not ${f.family}: ${f.note ?? 'no checksum to verify it by'}`)
  if (t.iterm2) out.push(t.iterm2_profiles ? `iTerm2, its settings and ${t.iterm2_profiles} dynamic profile${t.iterm2_profiles === 1 ? '' : 's'}` : 'iTerm2 and its settings')
  return out
}

/** What goes with the cloud tick: each provider's profile names. */
export function cloudGoes(c: readonly CloudOffer[], there: readonly SignInThere[] = []): string[] {
  const out = c.map((x) => `${x.label}: ${x.profiles.join(', ') || x.files.join(', ')}${x.note ? `. ${x.note}` : ''}`)
  for (const s of there) out.push(`${s.label}: sign in there with ${s.command}`)
  return out
}

/** The quiet line for the lines that stay here, or none. */
export function staysLine(secrets: readonly SecretLine[], included: readonly string[]): string | undefined {
  const n = secrets.filter((s) => !included.includes(s.id)).length
  if (!secrets.length) return undefined
  const lines = (k: number) => (k === 1 ? '1 line that looks like a key' : `${k} lines that look like keys`)
  return n === 0 ? `${lines(secrets.length)} ${secrets.length === 1 ? 'goes' : 'go'} too` : `${lines(n)} ${n === 1 ? 'stays' : 'stay'} here`
}

/** This computer's own offer (GET /v1/carry/offer); none from a Caprock before it. */
export async function fetchOwnOffer(): Promise<{ terminal?: TerminalOffer; cloud: CloudOffer[]; sign_in_there: SignInThere[] } | undefined> {
  const res = await fetch('/v1/carry/offer', { headers: { Accept: 'application/json' } })
  if (!res.ok) {
    if (res.status === 404 || res.status === 501) return undefined
    throw new ApiError(res.status, `${res.status} ${res.statusText}`, undefined)
  }
  const b = (await res.json()) as { offer?: { terminal?: TerminalOffer; cloud?: CloudOffer[]; sign_in_there?: SignInThere[] } }
  return { terminal: b.offer?.terminal, cloud: b.offer?.cloud ?? [], sign_in_there: b.offer?.sign_in_there ?? [] }
}
