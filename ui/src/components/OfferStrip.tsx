/**
 * The offer survey's card (lib/offer.ts, ADR-062): one question about a
 * feature Caprock may build.
 *
 * Drawn by the banner system in its edge form, like the Mail and star
 * strips: in the page's flow above the status strip, so it never covers a
 * terminal or a permission prompt. It waits for the keyboard to be still,
 * stays away while a session waits on a permission prompt (`busy`), holds
 * the single offer slot (lib/nudges.ts) and never shows on a paired phone,
 * which may not send it. Which offer, and whether today, is lib/offer.ts.
 *
 * The question for teams is asked only where the team signal holds (GET
 * /v1/team-signal, counts only, read from git on this machine).
 *
 * The first-run question ("How did you find Caprock?", lib/offer.ts
 * `found-via`) is the same card with one row of choices, no email, Skip in
 * place of "Not interested", from the first open and ahead of the setup
 * strip; never at phone width.
 *
 * `first-size` is the same one-press shape, asked a later day. Its thanks to
 * a team carries one link and so stays until closed. So does the thanks to
 * the question for teams: the step there is the one for the size sent.
 *
 * After "6 or more" is sent to `first-size`, its thanks gets a second step
 * (`size-write`): the team's size in one press and a required email, with its
 * own Send, "No thanks" and ×. It stays until one of them, is never shown for
 * another answer, and sends nothing before its own Send.
 *
 * A survey card is the headline, one line, two one-click questions and an
 * optional email. Send is the only thing that sends anything, and the line
 * under it says what and where. "Not interested" and × send nothing; every
 * answer is final.
 */
import { useEffect, useState } from 'react'
import { api, errText, isPairedDevice } from '@/lib/api'
import { useApi } from '@/lib/useApi'
import { notePrompt, usePromptsHydrated, usePromptStore } from '@/lib/prompts'
import { teamEligible, useNudgeSlot } from '@/lib/nudges'
import { useNarrowScreen } from '@/lib/phone'
import { extTitle } from '@/lib/externalLinks'
import {
  firstQuestion, forcedOffer, markOfferAnswered, markShown, offerForToday, OFFER_QUIET_MS,
  SIZE_WRITE, SMALL_WRITE, sizeWriteDue, smallWriteDue, useKeyboardQuiet, type Offer, type OfferQuestion, type ThanksLink,
} from '@/lib/offer'
import { Banner, BannerButton, BannerDismiss } from './Banner'
import './OfferStrip.css'

/** What Send discloses, word for word (owner, 2026-10-14). */
export const OFFER_DISCLOSURE = "Sends these answers, and your email if you add one, to caprock.dev. Nothing else."
export const OFFER_THANKS = 'Thanks — that helps us decide.'
const EMAIL_LABEL = "Email, if you want to hear when it's ready (optional)"

export function OfferStrip({ now = Date.now(), busy = false, quietMs = OFFER_QUIET_MS }: {
  now?: number
  /** A session is waiting on a permission prompt: do not appear now. */
  busy?: boolean
  quietMs?: number
}) {
  const forced = forcedOffer()
  const hist = useApi(() => api.history('all'), [], { live: false, intervalMs: 600_000, share: 'history:all' })
  const week = useApi(() => api.history('7d'), [], { live: false, intervalMs: 600_000, share: 'history:7d' })
  const sig = useApi(() => api.teamSignal(), [], { live: false, intervalMs: 3_600_000 })
  usePromptStore() // re-render when any mark changes, here or from the daemon
  const hydrated = usePromptsHydrated()
  const narrow = useNarrowScreen()
  const quiet = useKeyboardQuiet(forced ? 0 : quietMs)
  const [sent, setSent] = useState(false)
  // The offer on screen, held once shown so an answer given in the card
  // does not swap it for another one mid-sentence.
  const [held, setHeld] = useState<Offer | null>(null)
  const [answers, setAnswers] = useState<Record<string, string>>({})
  const [email, setEmail] = useState('')
  const [sending, setSending] = useState(false)
  const [error, setError] = useState('')
  // The second step under the thanks of "6 or more": asking, or thanked.
  const [step, setStep] = useState<null | 'ask' | 'thanks'>(null)
  // Which answer the step follows: "6 or more" chooses a size, "2 to 5" sends the answer it was.
  const [small, setSmall] = useState(false)
  const [writeSize, setWriteSize] = useState('')
  const [writeEmail, setWriteEmail] = useState('')

  // Not before the team signal has answered: the question for teams is tried
  // first, and a card picked a moment early would take its day.
  // The first-run question: from the first open, without the keyboard wait,
  // once the daemon's answers are read (so one answered elsewhere is not
  // asked again), never at phone width or on a paired device.
  const first = !isPairedDevice() && !narrow && !busy && hydrated ? firstQuestion(now) : null
  const today = first ?? (!isPairedDevice() && quiet && !busy && !sig.loading
    ? offerForToday(hist.data?.totals, now, Math.random, teamEligible(sig.data), undefined, week.data?.totals.cost_usd ?? 0) : null)
  const offer = forced ?? held ?? today
  const mine = useNudgeSlot(offer?.first ? 'first-question' : 'offer', !!offer)

  useEffect(() => {
    if (!mine || !offer || held) return
    setHeld(offer)
    // A forced card is a preview: it records nothing, so it can be shown again.
    // The first-run question keeps no show marks: only an answer retires it.
    if (!forced && !offer.first) markShown(offer, now)
  }, [mine, offer, held, forced, now])

  const link: ThanksLink | undefined = offer?.oneTap?.link?.answers.includes(answers.q1 ?? '')
    ? offer.oneTap.link
    : offer?.sizeLinks?.[answers.q2 ?? '']

  useEffect(() => {
    // A thanks with a link stays until closed: four seconds is no time to press it.
    if (!sent || link) return
    const t = setTimeout(() => { setSent(false); setHeld(null); setAnswers({}); setEmail('') }, 4000)
    return () => clearTimeout(t)
  }, [sent, link])

  if (!mine || !offer) return null
  const close = () => { if (!forced) markOfferAnswered(offer, 'no', now); setHeld(null); setAnswers({}) }

  if (sent) {
    const done = () => { setSent(false); setHeld(null); setAnswers({}); setStep(null); setSmall(false); setWriteSize(''); setWriteEmail('') }
    const writeOk = /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(writeEmail.trim())
    const writeReady = (small || !!writeSize) && writeOk && !sending
    const noThanks = () => { if (!forced) notePrompt(`offer-${small ? SMALL_WRITE.id : SIZE_WRITE.id}-no`, now); done() }
    const sendWrite = async () => {
      setSending(true)
      setError('')
      try {
        await api.sendOffer(small
          ? { offer: SMALL_WRITE.id, answers: { [SIZE_WRITE.question.key]: SMALL_WRITE.size }, email: writeEmail.trim() }
          : { offer: SIZE_WRITE.id, answers: { [SIZE_WRITE.question.key]: writeSize }, email: writeEmail.trim() })
        if (!forced) notePrompt(`offer-${small ? SMALL_WRITE.id : SIZE_WRITE.id}-sent`, now)
        setStep('thanks')
      } catch (err) {
        setError(errText(err) || 'Could not send. Nothing was saved; try again.')
      } finally {
        setSending(false)
      }
    }
    if (step === 'ask') {
      return (
        <Banner
          id="offer"
          edge
          art="ask"
          role="region"
          label="Question from Caprock"
          className="of-banner"
          title={<span role="status">{offer.oneTap?.thanks}</span>}
          line={<>
            {link && <span className="of-lede">
              <a href={link.url} target="_blank" rel="noreferrer" title={extTitle()} className="text-accent underline">{link.label}</a>
            </span>}
            <span className="of-lede" style={{ marginTop: 8 }}><strong>{SIZE_WRITE.title}</strong></span>
            <form className="of-form" onSubmit={(e) => { e.preventDefault(); if (writeReady) void sendWrite() }}>
              {!small && <Choice q={SIZE_WRITE.question} value={writeSize} onChange={setWriteSize} />}
              <label className="of-row">
                <span className="of-q">{SIZE_WRITE.emailLabel}</span>
                <input
                  type="email"
                  required
                  className="of-email"
                  value={writeEmail}
                  maxLength={254}
                  autoComplete="email"
                  aria-invalid={(writeEmail.trim() !== '' && !writeOk) || undefined}
                  onChange={(e) => setWriteEmail(e.target.value)}
                />
              </label>
              {error && <p className="of-error" role="alert">{error}</p>}
            </form>
          </>}
          foot={<span className="of-disclose">{SIZE_WRITE.disclosure}</span>}
          actions={<>
            <BannerButton disabled={!writeReady} onClick={() => void sendWrite()}>{sending ? 'Sending…' : SIZE_WRITE.send}</BannerButton>
            <BannerDismiss onClick={noThanks}>{SIZE_WRITE.dismiss}</BannerDismiss>
            <BannerDismiss icon onClick={noThanks} aria-label={`Close, ${SIZE_WRITE.dismiss.toLowerCase()}`} title={SIZE_WRITE.dismiss} />
          </>}
        />
      )
    }
    return (
      <Banner
        id="offer"
        edge
        art="done"
        role="region"
        label="Question from Caprock"
        title={<span role="status">{step === 'thanks' ? SIZE_WRITE.thanks : offer.oneTap?.thanks ?? OFFER_THANKS}</span>}
        line={link && <>
          {link.note && `${link.note} `}
          <a href={link.url} target="_blank" rel="noreferrer" title={extTitle()} className="text-accent underline">{link.label}</a>
        </>}
        actions={link && <BannerDismiss icon onClick={done} aria-label="Close" title="Close" />}
      />
    )
  }

  const send = async () => {
    setSending(true)
    setError('')
    try {
      const e = offer.oneTap ? '' : email.trim()
      await api.sendOffer({ offer: offer.id, answers, ...(e ? { email: e } : {}) })
      if (!forced) {
        markOfferAnswered(offer, 'sent', now)
        // "A colleague": the team question may be asked once, from the next open (lib/offer.ts).
        // A fact noted beside the answer, which markOfferAnswered records: not an answer itself.
        if (offer.id === 'found-via' && answers.q1 === 'colleague') notePrompt('found-via-colleague', now)
      }
      // "6 or more": the thanks gets its second step, once (never after it was answered or closed).
      const big = offer.id === 'first-size' && answers.q1 === '6-plus' && (forced || sizeWriteDue(now))
      const few = offer.id === 'first-size' && answers.q1 === '2-5' && !!(forced || smallWriteDue(now))
      setSmall(few)
      setStep(big || few ? 'ask' : null)
      setSent(true)
    } catch (err) {
      setError(errText(err) || 'Could not send. Nothing was saved; try again.')
    } finally {
      setSending(false)
    }
  }

  // A one-press card has no email field: it sends one answer.
  const emailOk = !!offer.oneTap || email.trim() === '' || /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())
  const ready = offer.questions.every((q) => !!answers[q.key]) && emailOk && !sending
  const dismiss = offer.oneTap?.dismiss ?? 'Not interested'
  return (
    <Banner
      id="offer"
      edge
      art="ask"
      role="region"
      label="Question from Caprock"
      className="of-banner"
      title={offer.title}
      line={
        <>
          <span className="of-lede">{offer.line}</span>
          <form className="of-form" onSubmit={(e) => { e.preventDefault(); if (ready) void send() }}>
            {offer.questions.map((q) => (
              // A one-press card's question is its title: not said twice.
              <Choice key={q.key} q={q} bare={!!offer.oneTap} value={answers[q.key] ?? ''} onChange={(v) => setAnswers((a) => ({ ...a, [q.key]: v }))} />
            ))}
            {!offer.oneTap && (
              <label className="of-row">
                <span className="of-q">{offer.emailLabel ?? EMAIL_LABEL}</span>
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
            )}
            {error && <p className="of-error" role="alert">{error}</p>}
          </form>
        </>
      }
      foot={<span className="of-disclose">{offer.oneTap?.disclosure ?? OFFER_DISCLOSURE}</span>}
      actions={<>
        <BannerButton disabled={!ready} onClick={() => void send()}>{sending ? 'Sending…' : 'Send'}</BannerButton>
        <BannerDismiss onClick={close}>{dismiss}</BannerDismiss>
        <BannerDismiss icon onClick={close} aria-label={`Close, ${dismiss.toLowerCase()}`} title={dismiss} />
      </>}
    />
  )
}

export function Choice({ q, value, onChange, bare = false }: { q: OfferQuestion; value: string; onChange: (v: string) => void; bare?: boolean }) {
  return (
    <div className="of-row" role="group" aria-label={q.label}>
      {!bare && <span className="of-q">{q.label}</span>}
      <span className="of-opts">
        {q.options.map((o) => (
          <button key={o.value} type="button" className="of-opt" aria-pressed={value === o.value} onClick={() => onChange(o.value)}>{o.label}</button>
        ))}
      </span>
    </div>
  )
}
