/**
 * Claude's faces (owner, 2026-10-14: "make at least 6–9 variants of this
 * little guy, just for fun, so you can change it and they get assigned,
 * e.g. randomly", translated). Eight looks of the same pebble construction
 * (components/Characters.tsx); a session gets one from a hash of its id, so
 * it keeps its face in the hero, on the Now screen and on a phone. A click
 * on the hero's portrait picks another for that session; Settings →
 * Appearance sets the default: a face per session at random (the default),
 * or one fixed face for every session.
 *
 * Rubber ducks (owner, 2026-10-14: "a whole series of rubber ducks that sit
 * next to you; it's basically a programmer thing", translated) are faces
 * too, in a group of their own. They join the random pool only when the
 * default says so: FACES keeps its eight, in their order, so the hash still
 * lands every session on the face it had before the ducks came.
 *
 * Pumpkins (owner, 2026-10-16: "a collection of pumpkins for Halloween",
 * translated) are a third group, kept the same way: their own tab, their own
 * pool, and never in FACES or in the faces-and-ducks pool, so nobody's
 * hashed face moves.
 *
 * New Year faces and Dobermans (owner, 2026-11-17, both sets approved from
 * a mockup) are a fourth and fifth group, kept the same way: a tab and a
 * pool each, appended to ALL_FACES and to nothing else. On screen the
 * dobermans are Dobies (owner, 2026-11-17); the stored ids keep `dobie-*`
 * and `random-dobermans`.
 *
 * Seasons (owner, 2026-12-07): the pumpkins are offered in October only —
 * the rest of the year their tab and Settings row are hidden, unless this
 * viewer's default is a pumpkin. A session already wearing one keeps it
 * (2026-12-08: a pick no longer keeps the tab). The Holiday table (a sixth group: tangerine, Olivier salad,
 * herring under a fur coat, champagne, aspic, a caviar sandwich, Grandfather
 * Frost and the midnight chimes) is featured from December 1 to January 14
 * and selectable all year.
 *
 * Kept per viewer, in this browser's storage. Storage that throws or holds
 * garbage reads as nothing chosen, so the hashed face still shows.
 */
import { useEffect, useState } from 'react'

/** Claude's faces, and the default random pool: never reorder or extend, or every hashed session changes face. */
export const FACES = ['cap', 'beanie', 'headphones', 'crown', 'wizard', 'tuft', 'bandana', 'propeller'] as const
/** The rubber ducks: a group of their own, and a pool only when the default asks for one. */
export const DUCKS = ['duck', 'duck-glasses', 'duck-headset', 'duck-party', 'duck-pirate', 'duck-hoodie', 'duck-sleepy', 'duck-rainbow'] as const
/** The Halloween pumpkins: a group and a pool of their own, like the ducks. */
export const PUMPKINS = ['pumpkin', 'pumpkin-witch', 'pumpkin-vampire', 'pumpkin-ghost', 'pumpkin-cat', 'pumpkin-mummy', 'pumpkin-monster', 'pumpkin-lantern'] as const
/** The New Year faces: a group and a pool of their own. */
export const NEW_YEAR = ['ny-santa', 'ny-snowman', 'ny-reindeer', 'ny-tree', 'ny-elf', 'ny-bauble', 'ny-santa-duck', 'ny-gingerbread'] as const
/** The dobermans, in the breed's four coats with rust markings: a group and a pool of their own. */
export const DOBERMANS = ['dobie-black', 'dobie-red', 'dobie-blue', 'dobie-fawn', 'dobie-floppy', 'dobie-tongue', 'dobie-cool', 'dobie-sleepy'] as const
/** The Holiday table: the New Year's Eve dishes, Grandfather Frost and the midnight chimes; a group and a pool of their own. */
export const TABLE = ['nyt-tangerine', 'nyt-olivier', 'nyt-herring', 'nyt-champagne', 'nyt-aspic', 'nyt-caviar', 'nyt-frost', 'nyt-chimes'] as const
/** The faces-and-ducks pool: fixed at the sixteen it had, so the pumpkins moved nobody in it. */
/**
 * *Every set*: each face but the pumpkins, which stay October's (owner,
 * 2026-12-08). It was the faces and the ducks alone, and a user who wanted a
 * face from every tab found the new sessions all from the first (owner,
 * 2026-12-23). The faces lead, so the pool's first face stays the cap.
 */
const EVERY_SET = [...FACES, ...DUCKS, ...NEW_YEAR, ...TABLE, ...DOBERMANS] as const
export const ALL_FACES = [...FACES, ...DUCKS, ...PUMPKINS, ...NEW_YEAR, ...DOBERMANS, ...TABLE] as const
export type ClaudeFace = (typeof FACES)[number]
export type Duck = (typeof DUCKS)[number]
export type Pumpkin = (typeof PUMPKINS)[number]
export type NewYear = (typeof NEW_YEAR)[number]
export type Dobie = (typeof DOBERMANS)[number]
export type TableFace = (typeof TABLE)[number]
export type Face = ClaudeFace | Duck | Pumpkin | NewYear | Dobie | TableFace
/** A random pool — faces only (the default), ducks, pumpkins, New Year faces, the Holiday table or dobies (the dobermans) only, or faces and ducks — or one fixed face for all. */
export type FacePool = 'random' | 'random-ducks' | 'random-pumpkins' | 'random-newyear' | 'random-table' | 'random-dobermans' | 'random-all'
export type FaceDefault = FacePool | Face
export const FACE_POOLS: readonly FacePool[] = ['random', 'random-ducks', 'random-pumpkins', 'random-newyear', 'random-table', 'random-dobermans', 'random-all']

/** A set of faces: a tab in the face menu and a row in Settings → Look & input → Appearance. The ids are stored nowhere. */
export type FaceSet = 'faces' | 'ducks' | 'pumpkins' | 'newyear' | 'table' | 'dobermans'
/** The sets, in tab order; faceSetsShown says which of them show now. */
export const FACE_SETS: readonly FaceSet[] = ['faces', 'ducks', 'pumpkins', 'newyear', 'table', 'dobermans']
/**
 * Each set's names and emblem, shared by the face menu's tabs and Settings so
 * they cannot drift (owner, 2026-11-17, from a mockup): `short` is the word
 * under the tab's emblem face, `name` its accessible name and tooltip, `pool`
 * the "one per session" choice that draws from it.
 */
export const FACE_SET: Record<FaceSet, { short: string; name: string; emblem: Face; faces: readonly Face[]; pool: FacePool }> = {
  faces: { short: 'Face', name: 'Faces', emblem: 'beanie', faces: FACES, pool: 'random' },
  ducks: { short: 'Duck', name: 'Ducks', emblem: 'duck', faces: DUCKS, pool: 'random-ducks' },
  pumpkins: { short: 'Pumpkin', name: 'Pumpkins', emblem: 'pumpkin', faces: PUMPKINS, pool: 'random-pumpkins' },
  newyear: { short: 'Winter', name: 'New Year faces', emblem: 'ny-tree', faces: NEW_YEAR, pool: 'random-newyear' },
  table: { short: 'Table', name: 'Holiday table', emblem: 'nyt-tangerine', faces: TABLE, pool: 'random-table' },
  dobermans: { short: 'Dobie', name: 'Dobies', emblem: 'dobie-red', faces: DOBERMANS, pool: 'random-dobermans' },
}

export const FACE_NAME: Record<Face, string> = {
  cap: 'Hard hat',
  beanie: 'Beanie',
  headphones: 'Headphones',
  crown: 'Crown',
  wizard: 'Wizard',
  tuft: 'Tuft',
  bandana: 'Bandana',
  propeller: 'Propeller cap',
  duck: 'Rubber duck',
  'duck-glasses': 'Debugger duck',
  'duck-headset': 'On-call duck',
  'duck-party': 'Party duck',
  'duck-pirate': 'Pirate duck',
  'duck-hoodie': 'Hacker duck',
  'duck-sleepy': 'Sleepy duck',
  'duck-rainbow': 'Rainbow duck',
  pumpkin: "Jack-o'-lantern",
  'pumpkin-witch': 'Witch pumpkin',
  'pumpkin-vampire': 'Vampire pumpkin',
  'pumpkin-ghost': 'Ghost pumpkin',
  'pumpkin-cat': 'Black cat pumpkin',
  'pumpkin-mummy': 'Mummy pumpkin',
  'pumpkin-monster': 'Monster pumpkin',
  'pumpkin-lantern': 'Lantern pumpkin',
  'ny-santa': 'Santa',
  'ny-snowman': 'Snowman',
  'ny-reindeer': 'Reindeer',
  'ny-tree': 'Christmas tree',
  'ny-elf': 'Elf',
  'ny-bauble': 'Bauble',
  'ny-santa-duck': 'Santa duck',
  'ny-gingerbread': 'Gingerbread',
  'dobie-black': 'Black & rust',
  'dobie-red': 'Red & rust',
  'dobie-blue': 'Blue & rust',
  'dobie-fawn': 'Fawn & rust',
  'dobie-floppy': 'Floppy ears',
  'dobie-tongue': 'Tongue out',
  'dobie-cool': 'Cool dobie',
  'dobie-sleepy': 'Sleepy dobie',
  'nyt-tangerine': 'Tangerine',
  'nyt-olivier': 'Olivier salad',
  'nyt-herring': 'Herring under a fur coat',
  'nyt-champagne': 'Champagne',
  'nyt-aspic': 'Aspic',
  'nyt-caviar': 'Caviar sandwich',
  'nyt-frost': 'Grandfather Frost',
  'nyt-chimes': 'Midnight chimes',
}

export const POOL_NAME: Record<FacePool, string> = {
  random: 'A face per session',
  'random-ducks': 'A duck per session',
  'random-pumpkins': 'A pumpkin per session',
  'random-newyear': 'A New Year face per session',
  'random-table': 'A holiday dish per session',
  'random-dobermans': 'A dobie per session',
  'random-all': 'Every set',
}

/** A session's own pick: `{ [session_id]: face }`. */
export const FACES_KEY = 'caprock.faces.sessions'
/** 'random' (or another pool), or the one face every session wears. */
export const FACE_DEFAULT_KEY = 'caprock.faces.default'
/** Said on window when a pick or the default changes, so every portrait agrees at once. */
export const FACES_EVENT = 'caprock:faces'
/** The most picks kept; the oldest goes first. */
export const MAX_PICKS = 300

export function isFace(v: unknown): v is Face {
  return typeof v === 'string' && (ALL_FACES as readonly string[]).includes(v)
}

export function isDuck(v: unknown): v is Duck {
  return typeof v === 'string' && (DUCKS as readonly string[]).includes(v)
}

export function isPumpkin(v: unknown): v is Pumpkin {
  return typeof v === 'string' && (PUMPKINS as readonly string[]).includes(v)
}

export function isNewYear(v: unknown): v is NewYear {
  return typeof v === 'string' && (NEW_YEAR as readonly string[]).includes(v)
}

export function isDobie(v: unknown): v is Dobie {
  return typeof v === 'string' && (DOBERMANS as readonly string[]).includes(v)
}

export function isTableFace(v: unknown): v is TableFace {
  return typeof v === 'string' && (TABLE as readonly string[]).includes(v)
}

export function isPool(v: unknown): v is FacePool {
  return typeof v === 'string' && (FACE_POOLS as readonly string[]).includes(v)
}

function poolOf(pool: FacePool): readonly Face[] {
  switch (pool) {
    case 'random-ducks': return DUCKS
    case 'random-pumpkins': return PUMPKINS
    case 'random-newyear': return NEW_YEAR
    case 'random-table': return TABLE
    case 'random-dobermans': return DOBERMANS
    case 'random-all': return EVERY_SET
    default: return FACES
  }
}

/**
 * FNV-1a over the id: the same session lands on the same face everywhere, on
 * every device. The default pool is the eight faces and only them, so the
 * ducks moved nobody.
 */
export function hashedFace(sessionId: string, pool: FacePool = 'random'): Face {
  return hashedFrom(sessionId, poolOf(pool))
}

/** FNV-1a over the key, landing on one of `faces`: the same key, the same face. */
export function hashedFrom<F extends Face>(key: string, faces: readonly F[]): F {
  let h = 0x811c9dc5
  for (let i = 0; i < key.length; i++) {
    h ^= key.charCodeAt(i)
    h = Math.imul(h, 0x01000193)
  }
  return faces[(h >>> 0) % faces.length]!
}

function readPicks(): Record<string, Face> {
  try {
    const raw = JSON.parse(localStorage.getItem(FACES_KEY) ?? '{}') as unknown
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {}
    const out: Record<string, Face> = {}
    for (const [k, v] of Object.entries(raw as Record<string, unknown>)) if (isFace(v)) out[k] = v
    return out
  } catch { return {} }
}

export function loadFaceDefault(): FaceDefault {
  try {
    const v = localStorage.getItem(FACE_DEFAULT_KEY)
    return isFace(v) || isPool(v) ? v : 'random'
  } catch { return 'random' }
}

/**
 * Whether this viewer's default in Settings is a pumpkin or their pool. A
 * session that wears one by pick does not count: it keeps its face, but the
 * menu offers no pumpkins outside October (owner, 2026-12-08, translated:
 * "I asked you to hide the pumpkins in the face menu and you left them").
 */
export function pumpkinsChosen(): boolean {
  const d = loadFaceDefault()
  return d === 'random-pumpkins' || isPumpkin(d)
}

/**
 * The sets the face menu and Settings show now, in tab order: every set,
 * except the pumpkins outside October unless the default is a pumpkin.
 */
export function faceSetsShown(now: number): FaceSet[] {
  const pumpkins = pumpkinSeason(now) || pumpkinsChosen()
  return FACE_SETS.filter((s) => s !== 'pumpkins' || pumpkins)
}

/** What a pool shows with no session to hash: the first of what it picks from. */
function poolFace(pool: FacePool): Face {
  return pool === 'random-all' ? 'cap' : poolOf(pool)[0]!
}

/** The face a session wears: its own pick, else the fixed default, else its hash in the default's pool. */
export function faceFor(sessionId: string | undefined): Face {
  const d = loadFaceDefault()
  if (!sessionId) return isPool(d) ? poolFace(d) : d
  const pick = readPicks()[sessionId]
  if (pick) return pick
  return isPool(d) ? hashedFace(sessionId, d) : d
}

/** Whether the session wears a face it was given by hand. */
export function hasOwnFace(sessionId: string): boolean {
  return sessionId in readPicks()
}

function say() {
  try { window.dispatchEvent(new CustomEvent(FACES_EVENT)) } catch { /* no window */ }
}

/** Gives a session a face; null puts it back on the default. */
export function setSessionFace(sessionId: string, face: Face | null) {
  const picks = readPicks()
  delete picks[sessionId]
  if (face) picks[sessionId] = face
  const keys = Object.keys(picks)
  for (const k of keys.slice(0, Math.max(0, keys.length - MAX_PICKS))) delete picks[k]
  try { localStorage.setItem(FACES_KEY, JSON.stringify(picks)) } catch { /* for this page only */ }
  say()
}

export function saveFaceDefault(d: FaceDefault) {
  try { localStorage.setItem(FACE_DEFAULT_KEY, d) } catch { /* for this page only */ }
  say()
}

/** Re-renders on a change here or in another tab. */
function useFacesVersion(): number {
  const [v, setV] = useState(0)
  useEffect(() => {
    const bump = () => setV((n) => n + 1)
    const onStorage = (e: StorageEvent) => { if (e.key === FACES_KEY || e.key === FACE_DEFAULT_KEY) bump() }
    window.addEventListener(FACES_EVENT, bump)
    window.addEventListener('storage', onStorage)
    return () => {
      window.removeEventListener(FACES_EVENT, bump)
      window.removeEventListener('storage', onStorage)
    }
  }, [])
  return v
}

export function useSessionFace(sessionId: string | undefined): Face {
  useFacesVersion()
  return faceFor(sessionId)
}

export function useFaceDefault(): [FaceDefault, (d: FaceDefault) => void] {
  useFacesVersion()
  return [loadFaceDefault(), saveFaceDefault]
}

/**
 * The cockpit's "try a duck?" line (owner, 2026-10-14). It shows at most
 * once a day, and never again once the duck panel has been opened or the
 * line closed twice. Per viewer; storage that throws or holds garbage reads
 * as "already done", so a broken store never nags.
 *
 * In October it says "try a pumpkin?" instead (owner, 2026-10-16), with the
 * same rules and a record of its own, so finding the ducks never hides the
 * pumpkins, nor the other way round. From December 1 to January 14 it says
 * "try the holiday table?" (owner, 2026-12-07), again with a record of its own.
 */
export const DUCK_HINT_KEY = 'caprock.faces.duckHint'
export const PUMPKIN_HINT_KEY = 'caprock.faces.pumpkinHint'
export const TABLE_HINT_KEY = 'caprock.faces.tableHint'
export const DUCK_HINT_EVERY = 24 * 60 * 60 * 1000
/** Closes asked for before the line stops for good. */
export const DUCK_HINT_CLOSES = 2

/** What the line offers: the ducks, in October the pumpkins, over the New Year holidays the Holiday table. */
export type HintKind = 'ducks' | 'pumpkins' | 'table'

/** Halloween season: all of October, on this machine's calendar. */
export function pumpkinSeason(now: number): boolean {
  return new Date(now).getMonth() === 9
}

/** The New Year holidays: December 1 to January 14, on this machine's calendar. */
export function tableSeason(now: number): boolean {
  const d = new Date(now)
  return d.getMonth() === 11 || (d.getMonth() === 0 && d.getDate() <= 14)
}

export function hintKindAt(now: number): HintKind {
  return pumpkinSeason(now) ? 'pumpkins' : tableSeason(now) ? 'table' : 'ducks'
}

/** Whether a face belongs to the set a hint offers. */
export function inHintSet(kind: HintKind, face: Face): boolean {
  return kind === 'pumpkins' ? isPumpkin(face) : kind === 'table' ? isTableFace(face) : isDuck(face)
}

type Hint = { shown: number; closed: number; done: boolean }

function hintKey(kind: HintKind): string {
  return kind === 'pumpkins' ? PUMPKIN_HINT_KEY : kind === 'table' ? TABLE_HINT_KEY : DUCK_HINT_KEY
}

function readHint(kind: HintKind): Hint {
  try {
    const raw = localStorage.getItem(hintKey(kind))
    if (raw === null) return { shown: 0, closed: 0, done: false }
    const v = JSON.parse(raw) as Partial<Hint> | null
    if (!v || typeof v !== 'object') return { shown: 0, closed: 0, done: true }
    return {
      shown: typeof v.shown === 'number' ? v.shown : 0,
      closed: typeof v.closed === 'number' ? v.closed : 0,
      done: v.done === true,
    }
  } catch { return { shown: 0, closed: 0, done: true } }
}

function writeHint(kind: HintKind, h: Hint) {
  try { localStorage.setItem(hintKey(kind), JSON.stringify(h)) } catch { /* for this page only */ }
}

/** Whether the line may show now: not done, closed fewer than twice, not shown in the last day. */
export function duckHintDue(now: number, kind: HintKind = 'ducks'): boolean {
  const h = readHint(kind)
  return !h.done && h.closed < DUCK_HINT_CLOSES && now - h.shown >= DUCK_HINT_EVERY
}

/** The line went up: the day's one showing is spent. */
export function duckHintShown(now: number, kind: HintKind = 'ducks') {
  writeHint(kind, { ...readHint(kind), shown: now })
}

/** × on the line: twice and it is gone for good. */
export function duckHintClosed(kind: HintKind = 'ducks') {
  const h = readHint(kind)
  writeHint(kind, { ...h, closed: h.closed + 1 })
}

/** The group was found (its tab opened, or one picked): its line never shows again. */
export function duckHintDone(kind: HintKind = 'ducks') {
  const h = readHint(kind)
  if (!h.done) writeHint(kind, { ...h, done: true })
}
