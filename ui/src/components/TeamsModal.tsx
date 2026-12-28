/**
 * What Caprock Teams gives a lead — shown, then said in four lines.
 *
 * The previous dialog was a wall of text: a paragraph and eight bullets under
 * two headings, and the owner called it bad. A lead decides from a picture of
 * the thing, so the dialog now opens with one: the Week card at team scale —
 * laptops, pull requests, cost per PR, the share spent re-reading context —
 * with the same characters and an agent and repository strip. Every figure in
 * it is an example and the picture is tagged "Example team" (rule 6); nothing
 * on it is anyone's data.
 *
 * Then the reader's own number when there is one (this machine alone), four
 * benefits with icons, one line on trust and one on the price's shape.
 *
 * The trust line claims exactly what the team page and .ai/17-teams.md claim:
 * it runs on the team's own infrastructure and receives counters only —
 * prompts and code never leave a laptop. The price is a shape, not a figure:
 * by how many developers the server serves, with a link to the
 * pricing page. A figure copied here would eventually contradict that page.
 *
 * Rule 11: the team version is presented as the product. Nothing here says
 * pilot, coming soon or not built.
 */
import { useState } from 'react'
import { fmtUSD } from '@/lib/format'
import { api, errText, isPairedDevice } from '@/lib/api'
import { usePromptsHydrated, usePromptStore } from '@/lib/prompts'
import { markOfferAnswered, teamModalQuestion, type Offer } from '@/lib/offer'
import { Choice, OFFER_DISCLOSURE, OFFER_THANKS } from './OfferStrip'
import './OfferStrip.css'
import { AgentCharacter, type Character } from './Characters'
import { Benefit, Icon, MiniCard, UpsellDialog } from './UpsellDialog'
import { extTitle } from '@/lib/externalLinks'
import { sellsHere } from '@/native/platform'
import { TEAMS_URL } from '@/lib/nudges'
import { NotSoldHere } from './NotSoldHere'

// The window's three links carry their own `ref=app-modal`, so a visit that
// starts here is told from one that starts on the banner or a card, which keep
// `ref=app` (lib/nudges.ts). It is the only attribution (rule 4).
const TEAMS = TEAMS_URL.replace('ref=app', 'ref=app-modal')
const BOOK = 'https://caprock.dev/book/?ref=app-modal'
const PRICING = 'https://caprock.dev/pricing/?ref=app-modal'
// The free server has a tag of its own: who came for it is told from who came
// for the price or a call.
const INSTALL = 'https://caprock.dev/teams/install/?ref=window-free'
// "Send to my lead" opens a letter in the developer's own mail program, with no
// address: they type their lead's. Nothing is sent from here. `ref=app-lead` is
// its own attribution (H386): who reads the team page from a forwarded letter
// is told from every other visit that starts in the app.
const LEAD_URL = 'https://caprock.dev/teams/?ref=app-lead'
const LEAD_MAIL =
  `mailto:?subject=${encodeURIComponent('Caprock Teams for our team')}` +
  `&body=${encodeURIComponent(
    'We run coding agents across the team. Caprock Teams shows what they cost by repository and by pull request, ' +
    `on a server we run ourselves. It is free for up to 5 developers. ${LEAD_URL}`)}`

export interface TeamsFact {
  costUSD: number
  projects: number
  /** How the window reads in a sentence: "in the last 30 days", "all time". */
  window: string
}

/** The example team. Illustrative figures, consistent with each other. */
const EXAMPLE = {
  laptops: 8,
  prs: 412,
  perPR: '≈$2.90',
  reread: '61%',
  agents: [
    { who: 'lead' as Character, name: 'Claude Code', cost: '$830' },
    { who: 'crowd' as Character, name: 'Subagents', cost: '$240' },
    { who: 'codex' as Character, name: 'Codex', cost: '$125' },
  ],
  repos: [
    { name: 'api', share: 46 },
    { name: 'web', share: 31 },
    { name: 'infra', share: 23 },
  ],
}

function TeamPicture() {
  const e = EXAMPLE
  return (
    <MiniCard tag="Example team" label={`Example team week: ${e.laptops} laptops, ${e.prs} PRs, ${e.perPR} per PR, ${e.reread} of the cost re-reading context. Illustrative figures.`}>
      <p className="wk-eyebrow" style={{ fontSize: 11 }}>{e.laptops} laptops · one week</p>
      <p className="mt-1 text-[24px] font-extrabold leading-[1.05] tracking-[-0.025em] text-fg">
        The team shipped <span className="text-accent">{e.prs} PRs</span>.
      </p>
      <div className="mt-2.5 grid grid-cols-2 gap-x-4 border-y border-border py-2">
        <p><span className="font-mono text-[20px] font-bold text-fg">{e.perPR}</span> <span className="text-[11.5px] text-fg-muted">per PR</span></p>
        <p><span className="font-mono text-[20px] font-bold text-fg">{e.reread}</span> <span className="text-[11.5px] text-fg-muted">re-reading context</span></p>
      </div>
      <div className="mt-2.5 grid grid-cols-3 gap-1.5">
        {e.agents.map((a) => (
          <div key={a.name} className="flex items-center gap-1.5 rounded-[9px] border border-border bg-panel-2/70 px-1.5 py-1">
            <AgentCharacter who={a.who} size={26} />
            <div className="min-w-0 leading-tight">
              <p className="truncate text-[11px] font-semibold text-fg">{a.name}</p>
              <p className="font-mono text-[10.5px] text-fg-muted">{a.cost}</p>
            </div>
          </div>
        ))}
      </div>
      <div className="mt-2.5 flex h-2 overflow-hidden rounded-full">
        {e.repos.map((r, i) => (
          <div key={r.name} style={{ width: `${r.share}%`, opacity: 1 - i * 0.28 }} className="bg-accent" />
        ))}
      </div>
      <p className="mt-1 flex gap-3 font-mono text-[10.5px] text-fg-muted">
        {e.repos.map((r) => <span key={r.name}>{r.name} {r.share}%</span>)}
      </p>
    </MiniCard>
  )
}

export function TeamsModal(props: { fact?: TeamsFact; onClose: () => void }) {
  // The iOS app sells nothing and links to no shop (ADR-083).
  if (!sellsHere()) return <NotSoldHere title="Caprock Teams" onClose={props.onClose} />
  return <TeamsOffer {...props} />
}

/**
 * The team question, inline in the window (lib/offer.ts `team-modal`): the
 * same two questions and optional email as the strip. Nothing is sent before
 * Send, and the window's opening is not counted. Not shown on a paired phone,
 * which may not send it, nor to an install that answered or dismissed a team
 * card: those see the window as it was.
 */
function TeamQuestion() {
  usePromptStore() // re-render when a mark changes, here or from the daemon
  const hydrated = usePromptsHydrated()
  const [answers, setAnswers] = useState<Record<string, string>>({})
  const [email, setEmail] = useState('')
  const [sending, setSending] = useState(false)
  const [sent, setSent] = useState(false)
  const [error, setError] = useState('')
  // Held once shown, so an answer sent here does not remove the thanks.
  const [held, setHeld] = useState<Offer | null>(null)
  const today = hydrated && !isPairedDevice() ? teamModalQuestion(Date.now()) : null
  if (!held && today) setHeld(today)
  const offer = held ?? today
  if (!offer) return null
  if (sent) return <p className="mb-3 text-[13px] text-fg-muted" role="status">{OFFER_THANKS}</p>

  const emailOk = email.trim() === '' || /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())
  const ready = offer.questions.every((q) => !!answers[q.key]) && emailOk && !sending
  const send = async () => {
    setSending(true)
    setError('')
    try {
      const e = email.trim()
      await api.sendOffer({ offer: offer.id, answers, ...(e ? { email: e } : {}) })
      markOfferAnswered(offer, 'sent', Date.now())
      setSent(true)
    } catch (err) {
      setError(errText(err) || 'Could not send. Nothing was saved; try again.')
    } finally {
      setSending(false)
    }
  }
  return (
    <form
      aria-label={offer.title}
      className="of-form mb-3 rounded-md border border-border bg-panel-2 px-3 py-2.5 text-[13px]"
      style={{ ['--bn-tone' as string]: 'var(--color-accent)' }}
      onSubmit={(e) => { e.preventDefault(); if (ready) void send() }}
    >
      <p className="font-semibold text-fg">{offer.title}</p>
      {offer.questions.map((q) => (
        <Choice key={q.key} q={q} value={answers[q.key] ?? ''} onChange={(v) => setAnswers((a) => ({ ...a, [q.key]: v }))} />
      ))}
      <label className="of-row">
        <span className="of-q">{offer.emailLabel}</span>
        <input
          type="email"
          className="of-email"
          value={email}
          maxLength={254}
          autoComplete="email"
          aria-invalid={!emailOk || undefined}
          onChange={(e) => setEmail(e.target.value)}
        />
      </label>
      {error && <p className="of-error" role="alert">{error}</p>}
      <div className="flex items-center gap-3">
        <button type="submit" disabled={!ready}
          className="rounded-md bg-accent px-3 py-1.5 text-[13px] font-semibold text-panel hover:bg-accent-strong disabled:opacity-50">
          {sending ? 'Sending…' : 'Send'}
        </button>
        <span className="of-disclose">{OFFER_DISCLOSURE}</span>
      </div>
    </form>
  )
}

function TeamsOffer({ fact, onClose }: { fact?: TeamsFact; onClose: () => void }) {
  const measured = !!fact && fact.costUSD > 0 && fact.projects > 0
  return (
    <UpsellDialog
      label="Caprock Teams"
      eyebrow="Caprock Teams"
      title="What each merged pull request cost"
      line="Across every agent and every way your company pays, on a server your team runs. Estimated at API list prices."
      onClose={onClose}
      picture={<TeamPicture />}
      actions={
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <a href={BOOK} target="_blank" title={extTitle()} rel="noreferrer" onClick={onClose}
            className="rounded-md bg-accent px-3 py-2.5 text-center text-[14px] font-semibold text-panel no-underline hover:bg-accent-strong">
            Book a demo
          </a>
          <a href={TEAMS} target="_blank" title={extTitle()} rel="noreferrer"
            className="rounded-md border border-border-strong px-3 py-2.5 text-center text-[14px] text-fg no-underline hover:border-accent hover:text-accent">
            See the team page
          </a>
        </div>
      }
      footer={
        <div className="flex items-center gap-3">
          <a href={PRICING} target="_blank" title={extTitle()} rel="noreferrer" className="whitespace-nowrap text-fg-muted no-underline hover:text-fg">Pricing</a>
          <a href={LEAD_MAIL} title={extTitle('Opens a letter in your mail program; nothing is sent from here')} className="whitespace-nowrap text-fg-muted no-underline hover:text-fg">Send to my lead</a>
          <span className="whitespace-nowrap text-fg-faint">links open a new tab</span>
          <button type="button" onClick={onClose} className="ml-auto text-fg-muted hover:text-fg">Close</button>
        </div>
      }
    >
      {measured && (
        /* The reader's own number, before any claim. */
        <p className="mb-3 rounded-md border border-border bg-panel-2 px-3 py-2 text-[13px] leading-snug text-fg-muted">
          On this machine alone: <span className="num text-fg">{fmtUSD(fact!.costUSD)}</span> across{' '}
          <span className="num text-fg">{fact!.projects}</span> {fact!.projects === 1 ? 'project' : 'projects'}{' '}
          {fact!.window}. Your team has one of these on every laptop.
        </p>
      )}
      <TeamQuestion />
      <ul className="space-y-2">
        <Benefit icon={Icon.pr}>Cost per merged pull request and per release</Benefit>
        <Benefit icon={Icon.stack}>Claude Code, Codex and the rest in one total, split by agent and model</Benefit>
        <Benefit icon={Icon.pie}>Which repository is eating the budget</Benefit>
        <Benefit icon={Icon.loop}>Loops flagged on every machine, for anyone on the team to see</Benefit>
      </ul>
      <div className="mt-3 space-y-1 border-t border-border pt-3 text-[12.5px] leading-snug text-fg-muted">
        <p className="flex items-start gap-2">
          <span aria-hidden className="mt-[1px] text-ok">{Icon.shield}</span>
          <span>Runs on your own infrastructure and receives counters only — prompts and code never leave a laptop.</span>
        </p>
        <p className="flex items-start gap-2">
          <span aria-hidden className="mt-[1px] text-accent">{Icon.coin}</span>
          <span>Priced by the number of developers, never a share of your AI spend. Every developer keeps the free Caprock.</span>
        </p>
        <p className="flex items-start gap-2">
          <span aria-hidden className="mt-[1px] text-accent">{Icon.stack}</span>
          <span>Free for up to 5 developers, for good. <a href={INSTALL} target="_blank" title={extTitle()} rel="noreferrer" className="text-accent underline">Install your own server</a></span>
        </p>
      </div>
    </UpsellDialog>
  )
}
