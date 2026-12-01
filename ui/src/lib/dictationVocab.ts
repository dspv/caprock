/**
 * The words the iPhone app's dictation is told to expect (.ai/04-ui.md
 * § The iOS app, *Words it expects*): Apple's recogniser takes a list of
 * phrases (SFSpeechRecognitionRequest.contextualStrings) and favours them,
 * so "Caprock" is written as Caprock and not "cap rock".
 *
 * Rebuilt for every dictation from what the app already knows, in this
 * order, and cut at MAX_PHRASES (Apple's guidance is to keep the list to
 * about a hundred short phrases):
 *
 *  1. Fixed product and developer terms (FIXED_TERMS).
 *  2. 2nd Brain's named entities (GET /v1/brain/dictation): the current
 *     project's first, then the most used.
 *  3. The current project and branch, the session's name, the other
 *     projects and sessions, the models in use.
 *  4. What the user corrected after dictating (lib/dictationLearn).
 *
 * The middle tiers have a budget each so a big 2nd Brain never crowds out
 * the projects and the corrections; what a tier leaves unused goes to the
 * ones after it. Built on the phone from reads the app makes anyway (and
 * one more, the names, from the user's own computer): nothing new leaves
 * the phone or the computer, and the list goes only to the recogniser on
 * the device.
 */
import { api, type SessionSummary } from './api'
import { projectsApi } from './projects'
import { readCache } from './swr'
import { learnedTerms } from './dictationLearn'

/** The most phrases handed to the recogniser. */
export const MAX_PHRASES = 100
/** The longest phrase kept, in words and in characters. */
const MAX_WORDS = 4
const MAX_CHARS = 40

/** Words the recogniser gets wrong in this work: the products, the agents, the tools. */
export const FIXED_TERMS: readonly string[] = [
  'Caprock', 'Claude', 'Claude Code', 'Codex', 'Cursor', 'OpenCode', 'Gemini', 'DeepSeek', 'Hermes',
  'Opus', 'Sonnet', 'Haiku', 'Fable', 'Anthropic', '2nd Brain', 'subagent', 'MCP',
  'GitHub', 'GitLab', 'pull request', 'PR', 'commit', 'rebase', 'worktree', 'merge', 'branch', 'repo',
  'diff', 'CI', 'lint', 'changelog', 'npm', 'TypeScript', 'Vite', 'SQLite', 'Tailscale', 'TestFlight',
]

/** A tier of phrases, in priority order, with how many it may take before the others have had theirs. */
export interface Tier {
  phrases: readonly string[]
  /** Its share; absent, as many as fit. */
  budget?: number
}

/** A phrase as handed over, or '' when it is not one: trimmed, at most MAX_WORDS short words, with a letter. */
export function cleanPhrase(s: string): string {
  const t = s.replace(/\s+/g, ' ').replace(/^[^\p{L}\p{N}]+|[^\p{L}\p{N}+#]+$/gu, '').trim()
  if (!t || t.length > MAX_CHARS || !/\p{L}/u.test(t)) return ''
  if (t.split(' ').length > MAX_WORDS) return ''
  return t
}

/** A name with dashes and underscores (`caprock-web`) as it is said: `caprock web`. */
export function spokenName(s: string): string {
  return cleanPhrase(s.replace(/[-_./]+/g, ' '))
}

/** Branch prefixes said by nobody: `feat/`, `fix/`, an agent's worktree name. */
const BRANCH_NOISE = /^(feat|feature|fix|bugfix|hotfix|chore|docs|refactor|test|tests|ci|perf|build|style|wip|release|worktree|agent|claude|codex|dependabot|renovate|[0-9a-f]{6,}|\d+)$/i

/** A branch as it is said: `feat/ios-dictation-vocabulary` → `ios dictation vocabulary`; '' for main and master. */
export function spokenBranch(branch: string): string {
  if (!branch || /^(main|master|HEAD|trunk|develop)$/i.test(branch)) return ''
  const words = branch.split(/[-_./]+/).filter((w) => w && !BRANCH_NOISE.test(w))
  return cleanPhrase(words.slice(0, MAX_WORDS).join(' '))
}

/**
 * The phrases, deduplicated without regard to case, at most `max`, in
 * priority: each tier takes up to its budget in order, then whatever room
 * is left goes to what the tiers had over their budgets, in the same order.
 * Empty and over-long phrases are dropped.
 */
export function buildVocabulary(tiers: readonly Tier[], max = MAX_PHRASES): string[] {
  const out: string[] = []
  const seen = new Set<string>()
  const over: string[][] = tiers.map(() => [])
  const take = (p: string): boolean => {
    const c = cleanPhrase(p)
    const k = c.toLowerCase()
    if (!c || seen.has(k) || out.length >= max) return false
    seen.add(k)
    out.push(c)
    return true
  }
  tiers.forEach((tier, i) => {
    let took = 0
    for (const p of tier.phrases) {
      if (tier.budget !== undefined && took >= tier.budget) { over[i]!.push(p); continue }
      if (take(p)) took++
    }
  })
  for (const rest of over) for (const p of rest) take(p)
  return out
}

/** Budgets of tiers 2 and 3 (the fixed terms take all theirs, the corrections what is left). */
export const BRAIN_BUDGET = 30
export const CONTEXT_BUDGET = 25

/** The context tier: the current project and branch and session first, then the rest. */
export function contextPhrases({ current, sessions, projects }: {
  current?: Pick<SessionSummary, 'project' | 'git_branch' | 'name' | 'title' | 'model_display'> | null
  sessions: readonly Pick<SessionSummary, 'project' | 'name' | 'title' | 'model_display' | 'session_id'>[]
  projects: readonly string[]
}): string[] {
  const out: string[] = []
  if (current) {
    out.push(spokenName(current.project ?? ''), spokenBranch(current.git_branch ?? ''), current.name ?? '', current.title ?? '', current.model_display ?? '')
  }
  for (const p of projects) out.push(spokenName(p))
  for (const s of sessions) out.push(spokenName(s.project ?? ''))
  for (const s of sessions) out.push(s.name ?? '', s.title ?? '')
  for (const s of sessions) out.push(s.model_display ?? '')
  return out.filter(Boolean)
}

/** How long a read the vocabulary makes is used again before it is asked anew. */
const FRESH_MS = 5 * 60_000
/** How long a dictation waits for the reads before it starts with what it has. */
export const GATHER_WAIT_MS = 700

interface Kept<T> { at: number; value?: T; inflight?: Promise<T> }
const kept = new Map<string, Kept<unknown>>()

/** `fn`'s answer, read again after FRESH_MS; a failed read answers `fallback`. */
function fresh<T>(key: string, fn: () => Promise<T>, fallback: T, now: number): Promise<T> {
  const k = kept.get(key) as Kept<T> | undefined
  if (k?.value !== undefined && now - k.at < FRESH_MS) return Promise.resolve(k.value)
  if (k?.inflight) return k.inflight
  const p = fn().then(
    (v) => { kept.set(key, { at: Date.now(), value: v }); return v },
    () => { kept.set(key, { at: k?.at ?? 0, value: k?.value }); return k?.value ?? fallback },
  )
  kept.set(key, { at: k?.at ?? 0, value: k?.value, inflight: p })
  return p
}

/** Answers `p`, or `fallback` after `ms` (the read goes on, and is kept for the next time). */
function within<T>(p: Promise<T>, ms: number, fallback: T): Promise<T> {
  return new Promise((resolve) => {
    const t = setTimeout(() => resolve(fallback), ms)
    p.then((v) => { clearTimeout(t); resolve(v) }, () => { clearTimeout(t); resolve(fallback) })
  })
}

/** For tests: forget every kept read. */
export function resetVocabularyReads() {
  kept.clear()
}

/**
 * The phrases for a dictation in `sessionId` (or none): the four tiers from
 * the reads above, each kept for FRESH_MS, the whole waited for at most
 * GATHER_WAIT_MS. A read that fails or is slow leaves its tier out; it
 * never stops the dictation.
 */
export async function gatherVocabulary(sessionId?: string, now = Date.now()): Promise<string[]> {
  const deadline = Date.now() + GATHER_WAIT_MS
  const left = () => Math.max(0, deadline - Date.now())
  const names = (project: string) =>
    fresh(`brain:${project}`, () => api.brainDictation(project, BRAIN_BUDGET).then((r) => (r.names ?? []).map((n) => n.name)), [] as string[], now)
  // The session page keeps its last answer (lib/swr): its project starts the
  // names read at once rather than after the session list.
  const cached = sessionId ? readCache<SessionSummary>(`session:${sessionId}`)?.data : undefined
  const early = cached?.project !== undefined ? names(cached.project) : null
  const sessionsP = fresh('sessions', () => api.sessionsWithTotal(false, '', 40).then((r) => r.items ?? []), [] as SessionSummary[], now)
  const projectsP = fresh('projects', () => projectsApi.list().then((l) => l.map((p) => p.name)), [] as string[], now)
  const [sessions, projects] = await Promise.all([
    within(sessionsP, left(), [] as SessionSummary[]),
    within(projectsP, left(), [] as string[]),
  ])
  const current = sessions.find((s) => s.session_id === sessionId) ?? cached ?? null
  const project = current?.project ?? ''
  const brain = await within(early && cached?.project === project ? early : names(project), left(), [] as string[])
  return buildVocabulary([
    { phrases: FIXED_TERMS },
    { phrases: brain, budget: BRAIN_BUDGET },
    { phrases: contextPhrases({ current, sessions: sessions.filter((s) => s.session_id !== sessionId), projects }), budget: CONTEXT_BUDGET },
    { phrases: learnedTerms() },
  ])
}
