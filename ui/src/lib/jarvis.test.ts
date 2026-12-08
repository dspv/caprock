import { afterEach, describe, expect, it } from 'vitest'
import { briefLines, ciTask, handledText, headlineParts, JARVIS_MUTED_KEY, JARVIS_NOT_NOW_KEY, loadMuted, loadNotNow, needKey, NOT_NOW_MS, notNowShown, parseCommand, routeCommand, saveMuted, saveNotNow, shownOf, suggest } from './jarvis'
import { JNOW, jarvisBriefFixture, jarvisFixture } from './jarvis.fixture'

afterEach(() => localStorage.clear())

const names = ['caprock', 'caprock-web', 'my notes']

describe('Jarvis, pure', () => {
  it('parses @project text, the longest project name first, names with spaces too', () => {
    expect(parseCommand('@caprock-web fix the footer', names)).toEqual({ kind: 'send', project: 'caprock-web', text: 'fix the footer' })
    expect(parseCommand('@caprock ship it', names)).toEqual({ kind: 'send', project: 'caprock', text: 'ship it' })
    expect(parseCommand('@My Notes tidy up', names)).toEqual({ kind: 'send', project: 'my notes', text: 'tidy up' })
    expect(parseCommand('fix the footer', names)).toEqual({ kind: 'hint', text: 'Start with @project, then what to do' })
    expect(parseCommand('@nowhere do it', names)).toEqual({ kind: 'hint', text: 'No project named nowhere' })
    expect(parseCommand('@caprock', names).kind).toBe('hint')
  })

  it('suggests project names while the first word after @ is typed', () => {
    expect(suggest('@cap', names)).toEqual(['caprock', 'caprock-web'])
    expect(suggest('@web', names)).toEqual(['caprock-web'])
    expect(suggest('@caprock do', names)).toEqual([])
    expect(suggest('cap', names)).toEqual([])
  })

  it('routes to the most recently active agent Caprock started, else to a new session in the folder', () => {
    const d = jarvisFixture()
    const r = routeCommand(d, 'caprock')
    expect(r.kind).toBe('queue')
    if (r.kind === 'queue') { expect(r.agent.session_id).toBe('a2'); expect(r.of).toBe(2) }
    // caprock-web: a4 is Caprock's, x1 is not; a4 takes it.
    const w = routeCommand(d, 'caprock-web')
    expect(w.kind === 'queue' && w.agent.session_id).toBe('a4')
    // Only a session from the person's own terminal: never typed into, a new one starts.
    d.agents = d.agents.filter((a) => a.session_id === 'x1')
    expect(routeCommand(d, 'caprock-web')).toEqual({ kind: 'spawn', dir: '/w/caprock-web', skipped: 1 })
    expect(routeCommand(d, 'notes')).toEqual({ kind: 'spawn', dir: undefined, skipped: 0 })
  })

  it('keeps the muted projects across visits, and survives storage that throws', () => {
    saveMuted(new Set(['caprock-web']))
    expect(localStorage.getItem(JARVIS_MUTED_KEY)).toBe('["caprock-web"]')
    expect([...loadMuted()]).toEqual(['caprock-web'])
    saveMuted(new Set())
    expect(localStorage.getItem(JARVIS_MUTED_KEY)).toBeNull()
    localStorage.setItem(JARVIS_MUTED_KEY, '{not json')
    expect(loadMuted().size).toBe(0)
  })

  it('hides a muted project everywhere, and narrows to one picked project', () => {
    const d = jarvisFixture()
    const s = shownOf(d, new Set(['caprock-web']))
    // The task runner's approval (no session, no project) stays: no chip owns it.
    expect(s.needs.map((n) => n.session_id)).toEqual(['a1', 'a2', ''])
    expect(shownOf(d, new Set(), 'caprock').needs.map((n) => n.kind)).toEqual(['permission', 'question', 'approval'])
    expect(s.agents.map((a) => a.session_id)).toEqual(['a1', 'a2'])
    expect(shownOf(d, new Set(), 'caprock-web').agents.map((a) => a.session_id)).toEqual(['a4', 'x1'])
  })

  it('writes the headline in the owner’s order, stuck only when there is any', () => {
    const h = jarvisFixture().headline
    expect(headlineParts(h).map((p) => p.text)).toEqual(['3 working', '2 waiting for you', '101 sessions today'])
    expect(headlineParts({ ...h, stuck: 1 }).map((p) => p.text)).toContain('1 stuck')
  })

  it('writes the brief as labelled lines, each fact a link to its source', () => {
    const b = jarvisBriefFixture().brief!
    const lines = briefLines(b)
    expect(lines.map((l) => l.label)).toEqual(['Today', 'Broke', 'Spend'])
    const text = (i: number) => lines[i]!.parts.map((p) => p.text).join('')
    expect(text(0)).toBe('4 sessions finished: Release notes (caprock), Fix the login (caprock-web) and 2 more.')
    expect(lines[0]!.parts.filter((p) => 'session' in p).map((p) => (p as { session: string }).session)).toEqual(['e1', 'e2'])
    expect(text(1)).toBe('CI red on master in api: CI.')
    expect(lines[1]!.project).toBe('api')
    expect(lines[1]!.parts.some((p) => 'url' in p)).toBe(true)
    expect(text(2)).toBe('$12.40 today, $48.10 yesterday, at API list price.')
    // Twelve hours back from 08:00 reads as overnight; a muted project is not named.
    const at8 = new Date(JNOW); at8.setHours(20, 0, 0, 0); at8.setDate(at8.getDate() - 1)
    const muted = briefLines({ ...b, since: at8.getTime() }, new Set(['caprock', 'api']))
    expect(muted[0]!.label).toBe('Overnight')
    expect(muted[0]!.parts.map((p) => p.text).join('')).toBe('4 sessions finished: Fix the login (caprock-web) and 3 more.')
    expect(muted.map((l) => l.kind)).toEqual(['finished', 'spend'])
    // An older daemon sends no brief.
    expect(briefLines(undefined)).toEqual([])
  })

  it('hides a card for an hour on Not now, per browser, and brings it back', () => {
    const needs = jarvisBriefFixture().needs_you
    const ci = needs.find((n) => n.kind === 'ci')!
    expect(needKey(ci)).toBe('ci:api')
    const hidden = new Map([[needKey(ci), JNOW + NOT_NOW_MS]])
    saveNotNow(hidden)
    expect(notNowShown(needs, loadNotNow(JNOW), JNOW)).toHaveLength(needs.length - 1)
    expect(notNowShown(needs, loadNotNow(JNOW), JNOW + NOT_NOW_MS + 1)).toHaveLength(needs.length)
    // An expired entry is dropped on load.
    expect(loadNotNow(JNOW + NOT_NOW_MS + 1).size).toBe(0)
    localStorage.setItem(JARVIS_NOT_NOW_KEY, 'not json')
    expect(loadNotNow(JNOW).size).toBe(0)
  })

  it('says what Hand to agent sends and what Caprock handled', () => {
    const ci = jarvisBriefFixture().needs_you.find((n) => n.kind === 'ci')!
    expect(ciTask(ci)).toBe('Fix the red CI on master: CI / test (windows-latest). https://github.com/ada/api/actions/runs/1/job/2')
    const [idle, morning] = jarvisBriefFixture().handled!
    expect(handledText(idle!)).toBe('Ended Tidy the inbox in notes after 2 h idle with no tab open')
    expect(handledText(morning!)).toBe('Sent the morning summary to Telegram')
  })
})
