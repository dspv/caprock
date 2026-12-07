import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, render, screen } from '@testing-library/react'
import { DOBERMANS, NEW_YEAR, TABLE, TABLE_HINT_KEY, isDobie, isNewYear, isTableFace, tableSeason, faceSetsShown, DUCKS, DUCK_HINT_EVERY, PUMPKIN_HINT_KEY, pumpkinSeason, FACES, PUMPKINS, FACES_KEY, FACE_DEFAULT_KEY, FACE_NAME, MAX_PICKS, duckHintDone, duckHintDue, faceFor, hashedFace, hasOwnFace, isDuck, isPumpkin, saveFaceDefault, setSessionFace } from './faces'
import { DUCK_HINT_LINGER, DUCK_HINT_QUIET, FaceDefaultSetting, PickableFace, SessionCharacter } from '@/components/SessionFace'

// A neutral day, neither October nor the New Year holidays, unless a test says otherwise.
const onDate = (d: Date) => { vi.useFakeTimers({ toFake: ['Date'] }); vi.setSystemTime(d) }
beforeEach(() => onDate(new Date(2027, 5, 14, 9)))
afterEach(() => { localStorage.clear(); vi.restoreAllMocks(); vi.useRealTimers() })

describe('faces', () => {
  it('gives a session the same face every time, and spreads sessions over all eight', () => {
    expect(hashedFace('8f1d2c3b-aaaa-bbbb')).toBe(hashedFace('8f1d2c3b-aaaa-bbbb'))
    expect(faceFor('8f1d2c3b-aaaa-bbbb')).toBe(hashedFace('8f1d2c3b-aaaa-bbbb'))
    const seen = new Set(Array.from({ length: 200 }, (_, i) => hashedFace(`session-${i}`)))
    expect([...seen].sort()).toEqual([...FACES].sort())
  })
  it('keeps a pick per session, and puts it back on the default', () => {
    const other = FACES.find((f) => f !== hashedFace('s1'))!
    setSessionFace('s1', other)
    expect(faceFor('s1')).toBe(other)
    expect(hasOwnFace('s1')).toBe(true)
    expect(JSON.parse(localStorage.getItem(FACES_KEY)!)).toEqual({ s1: other })
    setSessionFace('s1', null)
    expect(faceFor('s1')).toBe(hashedFace('s1'))
    expect(hasOwnFace('s1')).toBe(false)
  })
  it('a fixed default dresses every session without a pick of its own', () => {
    setSessionFace('mine', 'crown')
    saveFaceDefault('wizard')
    expect(localStorage.getItem(FACE_DEFAULT_KEY)).toBe('wizard')
    expect(faceFor('any')).toBe('wizard')
    expect(faceFor('mine')).toBe('crown')
    expect(faceFor(undefined)).toBe('wizard')
    saveFaceDefault('random')
    expect(faceFor(undefined)).toBe('cap')
  })
  it('keeps the newest picks only', () => {
    for (let i = 0; i < MAX_PICKS + 5; i++) setSessionFace(`s${i}`, 'tuft')
    const kept = Object.keys(JSON.parse(localStorage.getItem(FACES_KEY)!))
    expect(kept).toHaveLength(MAX_PICKS)
    expect(kept).not.toContain('s0')
    expect(kept).toContain(`s${MAX_PICKS + 4}`)
  })
  it('falls back to the hashed face when storage throws or holds garbage', () => {
    localStorage.setItem(FACES_KEY, '{not json')
    localStorage.setItem(FACE_DEFAULT_KEY, 'top hat')
    expect(faceFor('s2')).toBe(hashedFace('s2'))
    localStorage.setItem(FACES_KEY, JSON.stringify({ s2: 'top hat' }))
    expect(faceFor('s2')).toBe(hashedFace('s2'))
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('denied') })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('denied') })
    expect(faceFor('s2')).toBe(hashedFace('s2'))
    expect(() => setSessionFace('s2', 'crown')).not.toThrow()
    expect(() => saveFaceDefault('crown')).not.toThrow()
  })
})

describe('the portrait', () => {
  it('draws Claude in its session face, another agent in its own mark', () => {
    const { container } = render(<><SessionCharacter agent="claude" sessionId="s3" /><SessionCharacter agent="codex" sessionId="s3" /></>)
    const svgs = container.querySelectorAll('svg')
    expect(svgs[0]!.getAttribute('data-face')).toBe(hashedFace('s3'))
    expect(svgs[1]!.hasAttribute('data-face')).toBe(false)
  })
  it('a click on the portrait picks a face that every portrait of the session follows', () => {
    const pick = FACES.find((f) => f !== hashedFace('s4'))!
    const { container } = render(
      <>
        <PickableFace agent="claude" sessionId="s4"><SessionCharacter agent="claude" sessionId="s4" /></PickableFace>
        <div data-elsewhere><SessionCharacter agent="claude" sessionId="s4" /></div>
      </>,
    )
    fireEvent.click(screen.getByRole('button', { name: "Change this session's face" }))
    const items = screen.getAllByRole('menuitemradio')
    expect(items).toHaveLength(8)
    expect(items.find((b) => b.getAttribute('aria-checked') === 'true')).toBeDefined()
    act(() => { fireEvent.click(items[FACES.indexOf(pick)]!) })
    expect(screen.queryByRole('menu')).toBeNull()
    expect(container.querySelector('[data-elsewhere] svg')!.getAttribute('data-face')).toBe(pick)
    expect(faceFor('s4')).toBe(pick)
  })
  it('is not a button for an agent without faces', () => {
    render(<PickableFace agent="gemini" sessionId="s5"><SessionCharacter agent="gemini" sessionId="s5" /></PickableFace>)
    expect(screen.queryByRole('button')).toBeNull()
  })
  it('Settings picks one face for every session, or a face per session', () => {
    render(<FaceDefaultSetting />)
    expect(screen.getByRole('radio', { name: 'A face per session' })).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(screen.getByRole('radio', { name: 'Headphones' }))
    expect(screen.getByRole('radio', { name: 'Headphones' })).toHaveAttribute('aria-checked', 'true')
    expect(faceFor('whatever')).toBe('headphones')
  })
})

describe('rubber ducks', () => {
  // The hash as it was before the ducks: FNV-1a modulo the eight faces.
  const before = (id: string) => {
    let h = 0x811c9dc5
    for (let i = 0; i < id.length; i++) { h ^= id.charCodeAt(i); h = Math.imul(h, 0x01000193) }
    return ['cap', 'beanie', 'headphones', 'crown', 'wizard', 'tuft', 'bandana', 'propeller'][(h >>> 0) % 8]
  }
  it('move nobody: every hashed session keeps the face it had', () => {
    expect(FACES).toEqual(['cap', 'beanie', 'headphones', 'crown', 'wizard', 'tuft', 'bandana', 'propeller'])
    for (let i = 0; i < 500; i++) {
      const id = `3f2a${i}-session-${i * 7}`
      expect(hashedFace(id)).toBe(before(id))
      expect(faceFor(id)).toBe(before(id))
    }
  })
  it('stay out of the random pool unless the default asks for them', () => {
    const plain = new Set(Array.from({ length: 300 }, (_, i) => faceFor(`s-${i}`)))
    expect([...plain].some(isDuck)).toBe(false)
    saveFaceDefault('random-ducks')
    const ducks = new Set(Array.from({ length: 300 }, (_, i) => faceFor(`s-${i}`)))
    expect([...ducks].sort()).toEqual([...DUCKS].sort())
    expect(faceFor(undefined)).toBe('duck')
    saveFaceDefault('random-all')
    const all = new Set(Array.from({ length: 600 }, (_, i) => faceFor(`s-${i}`)))
    expect(all.size).toBe(16)
    saveFaceDefault('duck-pirate')
    expect(faceFor('any')).toBe('duck-pirate')
  })
  it('a picked duck is kept like any face', () => {
    setSessionFace('d1', 'duck-sleepy')
    expect(faceFor('d1')).toBe('duck-sleepy')
    localStorage.setItem(FACES_KEY, JSON.stringify({ d1: 'duck-goose' }))
    expect(faceFor('d1')).toBe(hashedFace('d1'))
  })
  it('the picker has Faces and Ducks tabs, by click and by key', () => {
    render(<PickableFace agent="claude" sessionId="d2"><SessionCharacter agent="claude" sessionId="d2" /></PickableFace>)
    fireEvent.click(screen.getByRole('button', { name: "Change this session's face" }))
    expect(screen.getByRole('tab', { name: 'Faces' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getAllByRole('menuitemradio').map((b) => b.getAttribute('aria-label'))).toContain('Crown')
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Faces' }), { code: 'ArrowRight' })
    expect(screen.getByRole('tab', { name: 'Ducks' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('tab', { name: 'Ducks' })).toHaveFocus()
    const ducks = screen.getAllByRole('menuitemradio')
    expect(ducks.map((b) => b.getAttribute('aria-label'))).toEqual(DUCKS.map((d) => FACE_NAME[d]))
    act(() => { fireEvent.click(screen.getByRole('menuitemradio', { name: 'Pirate duck' })) })
    expect(faceFor('d2')).toBe('duck-pirate')
    // It opens on the ducks for a session wearing one.
    fireEvent.click(screen.getByRole('button', { name: "Change this session's face" }))
    expect(screen.getByRole('tab', { name: 'Ducks' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('menuitemradio', { name: 'Pirate duck' })).toHaveFocus()
  })
  it('Settings offers the ducks, a duck per session, and both', () => {
    render(<FaceDefaultSetting />)
    fireEvent.click(screen.getByRole('radio', { name: 'A duck per session' }))
    expect(isDuck(faceFor('x'))).toBe(true)
    fireEvent.click(screen.getByRole('radio', { name: 'Rainbow duck' }))
    expect(faceFor('x')).toBe('duck-rainbow')
    expect(screen.getByRole('radio', { name: 'Faces and ducks' })).toHaveAttribute('aria-checked', 'false')
  })
})

describe('pumpkins', () => {
  // October, when the pumpkins are on offer to everyone.
  beforeEach(() => onDate(new Date(2027, 9, 16, 11)))
  it('move nobody: the faces pool and the faces-and-ducks pool keep their hashes', () => {
    for (let i = 0; i < 100; i++) expect(FACES).toContain(hashedFace(`p-${i}`))
    saveFaceDefault('random-all')
    for (let i = 0; i < 300; i++) expect(isPumpkin(faceFor(`p-${i}`))).toBe(false)
  })
  it('a pumpkin per session draws from all eight, and a picked one is kept', () => {
    saveFaceDefault('random-pumpkins')
    const seen = new Set(Array.from({ length: 300 }, (_, i) => faceFor(`p-${i}`)))
    expect([...seen].sort()).toEqual([...PUMPKINS].sort())
    expect(faceFor(undefined)).toBe('pumpkin')
    setSessionFace('p1', 'pumpkin-witch')
    expect(faceFor('p1')).toBe('pumpkin-witch')
  })
  it('the picker has a Pumpkins tab, reached by key, and opens on it for a pumpkin', () => {
    render(<PickableFace agent="claude" sessionId="p2"><SessionCharacter agent="claude" sessionId="p2" /></PickableFace>)
    fireEvent.click(screen.getByRole('button', { name: "Change this session's face" }))
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Faces' }), { code: 'ArrowRight' })
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Ducks' }), { code: 'ArrowRight' })
    expect(screen.getByRole('tab', { name: 'Pumpkins' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getAllByRole('menuitemradio').map((b) => b.getAttribute('aria-label'))).toEqual(PUMPKINS.map((p) => FACE_NAME[p]))
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Pumpkins' }), { code: 'ArrowLeft' })
    expect(screen.getByRole('tab', { name: 'Ducks' })).toHaveAttribute('aria-selected', 'true')
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Ducks' }), { code: 'ArrowRight' })
    act(() => { fireEvent.click(screen.getByRole('menuitemradio', { name: 'Vampire pumpkin' })) })
    expect(faceFor('p2')).toBe('pumpkin-vampire')
    fireEvent.click(screen.getByRole('button', { name: "Change this session's face" }))
    expect(screen.getByRole('tab', { name: 'Pumpkins' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('menuitemradio', { name: 'Vampire pumpkin' })).toHaveFocus()
  })
  it('Settings offers the pumpkins and a pumpkin per session', () => {
    render(<FaceDefaultSetting />)
    fireEvent.click(screen.getByRole('radio', { name: 'A pumpkin per session' }))
    expect(isPumpkin(faceFor('x'))).toBe(true)
    fireEvent.click(screen.getByRole('radio', { name: 'Lantern pumpkin' }))
    expect(faceFor('x')).toBe('pumpkin-lantern')
  })
  it('every pumpkin draws', () => {
    const { container } = render(<>{PUMPKINS.map((p) => { setSessionFace(`d-${p}`, p); return <SessionCharacter key={p} agent="claude" sessionId={`d-${p}`} /> })}</>)
    const svgs = Array.from(container.querySelectorAll('svg'))
    expect(svgs.map((s) => s.getAttribute('data-face'))).toEqual([...PUMPKINS])
    for (const s of svgs) expect(s.querySelectorAll('path, ellipse, circle').length).toBeGreaterThan(5)
  })
})

describe('New Year faces and dobies', () => {
  it('move nobody: the faces pool and the faces-and-ducks pool keep their hashes', () => {
    for (let i = 0; i < 100; i++) expect(FACES).toContain(hashedFace(`n-${i}`))
    saveFaceDefault('random-all')
    for (let i = 0; i < 300; i++) {
      expect(isNewYear(faceFor(`n-${i}`))).toBe(false)
      expect(isDobie(faceFor(`n-${i}`))).toBe(false)
    }
  })
  it('each has a pool of its own that draws from all eight', () => {
    saveFaceDefault('random-newyear')
    expect([...new Set(Array.from({ length: 300 }, (_, i) => faceFor(`n-${i}`)))].sort()).toEqual([...NEW_YEAR].sort())
    expect(faceFor(undefined)).toBe('ny-santa')
    saveFaceDefault('random-dobermans')
    expect([...new Set(Array.from({ length: 300 }, (_, i) => faceFor(`n-${i}`)))].sort()).toEqual([...DOBERMANS].sort())
    expect(faceFor(undefined)).toBe('dobie-black')
    setSessionFace('n1', 'dobie-cool')
    expect(faceFor('n1')).toBe('dobie-cool')
  })
  it('the tabs show each set\'s face over a short name, with the full name for screen readers and on hover', () => {
    render(<PickableFace agent="claude" sessionId="n4"><SessionCharacter agent="claude" sessionId="n4" /></PickableFace>)
    fireEvent.click(screen.getByRole('button', { name: "Change this session's face" }))
    const tabs = screen.getAllByRole('tab')
    // June: no pumpkins for a viewer who never chose one.
    expect(tabs.map((t) => t.textContent)).toEqual(['Face', 'Duck', 'Winter', 'Table', 'Dobie'])
    expect(tabs.map((t) => t.getAttribute('aria-label'))).toEqual(['Faces', 'Ducks', 'New Year faces', 'Holiday table', 'Dobies'])
    expect(tabs.map((t) => t.getAttribute('title'))).toEqual(['Faces', 'Ducks', 'New Year faces', 'Holiday table', 'Dobies'])
    expect(tabs.map((t) => t.querySelector('svg')?.getAttribute('data-face'))).toEqual(['beanie', 'duck', 'ny-tree', 'nyt-tangerine', 'dobie-red'])
  })
  it('in October the tabs are all six, the pumpkins after the ducks', () => {
    onDate(new Date(2027, 9, 3, 12))
    render(<PickableFace agent="claude" sessionId="n6"><SessionCharacter agent="claude" sessionId="n6" /></PickableFace>)
    fireEvent.click(screen.getByRole('button', { name: "Change this session's face" }))
    expect(screen.getAllByRole('tab').map((t) => t.textContent)).toEqual(['Face', 'Duck', 'Pumpkin', 'Winter', 'Table', 'Dobie'])
  })
  it('Home and End jump to the first and the last tab', () => {
    render(<PickableFace agent="claude" sessionId="n5"><SessionCharacter agent="claude" sessionId="n5" /></PickableFace>)
    fireEvent.click(screen.getByRole('button', { name: "Change this session's face" }))
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Faces' }), { code: 'End' })
    expect(screen.getByRole('tab', { name: 'Dobies' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('tab', { name: 'Dobies' })).toHaveFocus()
    expect(screen.getAllByRole('menuitemradio').map((b) => b.getAttribute('aria-label'))).toEqual(DOBERMANS.map((p) => FACE_NAME[p]))
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Dobies' }), { code: 'Home' })
    expect(screen.getByRole('tab', { name: 'Faces' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('tab', { name: 'Faces' })).toHaveFocus()
    expect(screen.getAllByRole('menuitemradio').map((b) => b.getAttribute('aria-label'))).toEqual(FACES.map((p) => FACE_NAME[p]))
  })
  it('the picker has New Year and Dobie tabs, round from Faces, and opens on the one worn', () => {
    render(<PickableFace agent="claude" sessionId="n2"><SessionCharacter agent="claude" sessionId="n2" /></PickableFace>)
    fireEvent.click(screen.getByRole('button', { name: "Change this session's face" }))
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Faces' }), { code: 'ArrowLeft' })
    expect(screen.getByRole('tab', { name: 'Dobies' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getAllByRole('menuitemradio').map((b) => b.getAttribute('aria-label'))).toEqual(DOBERMANS.map((p) => FACE_NAME[p]))
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Dobies' }), { code: 'ArrowLeft' })
    expect(screen.getByRole('tab', { name: 'Holiday table' })).toHaveAttribute('aria-selected', 'true')
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Holiday table' }), { code: 'ArrowLeft' })
    expect(screen.getByRole('tab', { name: 'New Year faces' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getAllByRole('menuitemradio').map((b) => b.getAttribute('aria-label'))).toEqual(NEW_YEAR.map((p) => FACE_NAME[p]))
    act(() => { fireEvent.click(screen.getByRole('menuitemradio', { name: 'Snowman' })) })
    expect(faceFor('n2')).toBe('ny-snowman')
    fireEvent.click(screen.getByRole('button', { name: "Change this session's face" }))
    expect(screen.getByRole('tab', { name: 'New Year faces' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByRole('menuitemradio', { name: 'Snowman' })).toHaveFocus()
  })
  it('opening their tabs does not count as finding the ducks or the pumpkins', () => {
    render(<PickableFace agent="claude" sessionId="n3"><SessionCharacter agent="claude" sessionId="n3" /></PickableFace>)
    fireEvent.click(screen.getByRole('button', { name: "Change this session's face" }))
    fireEvent.click(screen.getByRole('tab', { name: 'New Year faces' }))
    fireEvent.click(screen.getByRole('tab', { name: 'Dobies' }))
    expect(duckHintDue(Date.now() + 2 * DUCK_HINT_EVERY)).toBe(true)
    expect(duckHintDue(Date.now() + 2 * DUCK_HINT_EVERY, 'pumpkins')).toBe(true)
  })
  it('Settings offers both sets and a pool for each', () => {
    render(<FaceDefaultSetting />)
    fireEvent.click(screen.getByRole('radio', { name: 'A New Year face per session' }))
    expect(isNewYear(faceFor('x'))).toBe(true)
    fireEvent.click(screen.getByRole('radio', { name: 'A dobie per session' }))
    expect(isDobie(faceFor('x'))).toBe(true)
    fireEvent.click(screen.getByRole('radio', { name: 'Gingerbread' }))
    expect(faceFor('x')).toBe('ny-gingerbread')
    fireEvent.click(screen.getByRole('radio', { name: 'Floppy ears' }))
    expect(faceFor('x')).toBe('dobie-floppy')
  })
  it('every one of them draws', () => {
    const all = [...NEW_YEAR, ...DOBERMANS]
    const { container } = render(<>{all.map((p) => { setSessionFace(`d-${p}`, p); return <SessionCharacter key={p} agent="claude" sessionId={`d-${p}`} /> })}</>)
    const svgs = Array.from(container.querySelectorAll('svg'))
    expect(svgs.map((s) => s.getAttribute('data-face'))).toEqual(all)
    for (const s of svgs) expect(s.querySelectorAll('path, ellipse, circle').length).toBeGreaterThan(5)
  })
})

describe('pumpkins out of season', () => {
  const openPicker = (id: string) => {
    render(<PickableFace agent="claude" sessionId={id}><SessionCharacter agent="claude" sessionId={id} /></PickableFace>)
    fireEvent.click(screen.getByRole('button', { name: "Change this session's face" }))
  }
  it('are hidden from the face menu and Settings outside October', () => {
    expect(faceSetsShown(Date.now())).not.toContain('pumpkins')
    openPicker('o1')
    expect(screen.queryByRole('tab', { name: 'Pumpkins' })).toBeNull()
    fireEvent.keyDown(document, { code: 'Escape' })
    render(<FaceDefaultSetting />)
    expect(screen.queryByRole('radio', { name: 'A pumpkin per session' })).toBeNull()
    expect(screen.queryByRole('radio', { name: 'Lantern pumpkin' })).toBeNull()
    expect(screen.getByRole('radio', { name: 'A holiday dish per session' })).toBeInTheDocument()
  })
  it('stay hidden from the menu when a session wears one, which keeps its face', () => {
    setSessionFace('o2', 'pumpkin-witch')
    expect(faceFor('o2')).toBe('pumpkin-witch')
    expect(faceSetsShown(Date.now())).not.toContain('pumpkins')
    openPicker('o2')
    expect(screen.queryByRole('tab', { name: 'Pumpkins' })).toBeNull()
    expect(screen.queryByRole('menuitemradio', { name: 'Witch pumpkin' })).toBeNull()
    expect(screen.getByRole('tab', { name: 'Faces' })).toHaveAttribute('aria-selected', 'true')
    expect(faceFor('o2')).toBe('pumpkin-witch')
  })
  it('stay in Settings for a viewer whose default is a pumpkin or their pool', () => {
    saveFaceDefault('random-pumpkins')
    expect(isPumpkin(faceFor('o3'))).toBe(true)
    render(<FaceDefaultSetting />)
    expect(screen.getByRole('radio', { name: 'A pumpkin per session' })).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(screen.getByRole('radio', { name: 'Lantern pumpkin' }))
    expect(faceFor('o3')).toBe('pumpkin-lantern')
    expect(screen.getByRole('radio', { name: 'Lantern pumpkin' })).toHaveAttribute('aria-checked', 'true')
  })
})

describe('the Holiday table', () => {
  it('is eight faces with their own names, a pool, and moves nobody', () => {
    expect(TABLE).toHaveLength(8)
    expect(TABLE.map((f) => FACE_NAME[f])).toEqual(['Tangerine', 'Olivier salad', 'Herring under a fur coat', 'Champagne', 'Aspic', 'Caviar sandwich', 'Grandfather Frost', 'Midnight chimes'])
    for (let i = 0; i < 100; i++) expect(FACES).toContain(hashedFace(`t-${i}`))
    saveFaceDefault('random-all')
    for (let i = 0; i < 300; i++) expect(isTableFace(faceFor(`t-${i}`))).toBe(false)
    saveFaceDefault('random-table')
    expect([...new Set(Array.from({ length: 300 }, (_, i) => faceFor(`t-${i}`)))].sort()).toEqual([...TABLE].sort())
    expect(faceFor(undefined)).toBe('nyt-tangerine')
  })
  it('is offered all year, and picked from its tab', () => {
    expect(faceSetsShown(Date.now())).toContain('table')
    render(<PickableFace agent="claude" sessionId="t1"><SessionCharacter agent="claude" sessionId="t1" /></PickableFace>)
    fireEvent.click(screen.getByRole('button', { name: "Change this session's face" }))
    fireEvent.click(screen.getByRole('tab', { name: 'Holiday table' }))
    expect(screen.getAllByRole('menuitemradio').map((b) => b.getAttribute('aria-label'))).toEqual(TABLE.map((p) => FACE_NAME[p]))
    act(() => { fireEvent.click(screen.getByRole('menuitemradio', { name: 'Grandfather Frost' })) })
    expect(faceFor('t1')).toBe('nyt-frost')
  })
  it('every one of them draws, with eyes', () => {
    const { container } = render(<>{TABLE.map((p) => { setSessionFace(`d-${p}`, p); return <SessionCharacter key={p} agent="claude" sessionId={`d-${p}`} /> })}</>)
    const svgs = Array.from(container.querySelectorAll('svg'))
    expect(svgs.map((s) => s.getAttribute('data-face'))).toEqual([...TABLE])
    for (const s of svgs) {
      expect(s.querySelectorAll('path, ellipse, circle, rect').length).toBeGreaterThan(5)
      // Two dark pupils, each with its white catchlight.
      expect(s.querySelectorAll('circle[fill="#201c16"]').length).toBeGreaterThanOrEqual(2)
      expect(s.querySelectorAll('circle[fill="#fff"]').length).toBeGreaterThanOrEqual(2)
    }
  })
  it('is in season from December 1 to January 14', () => {
    expect(tableSeason(new Date(2026, 11, 1, 0, 5).getTime())).toBe(true)
    expect(tableSeason(new Date(2027, 0, 14, 23, 55).getTime())).toBe(true)
    expect(tableSeason(new Date(2027, 0, 15, 0, 5).getTime())).toBe(false)
    expect(tableSeason(new Date(2026, 10, 30, 23, 55).getTime())).toBe(false)
  })
})

describe('the "try the holiday table?" line in December', () => {
  beforeEach(() => { vi.useFakeTimers(); vi.setSystemTime(new Date(2027, 11, 10, 11)) })
  afterEach(() => { vi.useRealTimers() })
  const portrait = (id = 'y1') => (
    <PickableFace agent="claude" sessionId={id} hint><SessionCharacter agent="claude" sessionId={id} /></PickableFace>
  )
  const wait = (ms: number) => act(() => { vi.advanceTimersByTime(ms) })

  it('offers the table even to someone done with the ducks, and opens its tab', () => {
    duckHintDone()
    render(portrait())
    wait(DUCK_HINT_QUIET + 1000)
    expect(screen.queryByText(/try a duck\?/)).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: /try the holiday table/ }))
    expect(screen.getByRole('tab', { name: 'Holiday table' })).toHaveAttribute('aria-selected', 'true')
    expect(JSON.parse(localStorage.getItem(TABLE_HINT_KEY)!).done).toBe(true)
    expect(duckHintDue(Date.now() + 100 * DUCK_HINT_EVERY, 'table')).toBe(false)
  })
  it('not on a session already at the table', () => {
    setSessionFace('y2', 'nyt-aspic')
    render(portrait('y2'))
    wait(DUCK_HINT_QUIET + 1000)
    expect(screen.queryByText(/try the holiday table\?/)).toBeNull()
  })
})

describe('the "try a duck?" line', () => {
  // June, and after any real keypress an earlier test made: outside October
  // the line offers the ducks.
  let clock = Date.UTC(2027, 5, 14, 9)
  beforeEach(() => { vi.useFakeTimers(); clock += 10 * DUCK_HINT_EVERY; vi.setSystemTime(clock) })
  afterEach(() => { vi.useRealTimers() })
  const portrait = (hint = true, id = 'h1') => (
    <PickableFace agent="claude" sessionId={id} hint={hint}><SessionCharacter agent="claude" sessionId={id} /></PickableFace>
  )
  const wait = (ms: number) => act(() => { vi.advanceTimersByTime(ms) })
  const line = () => screen.queryByText(/try a duck\?/)

  it('shows after a quiet spell, and clicking it opens the ducks; then never again', () => {
    const { rerender } = render(portrait())
    wait(DUCK_HINT_QUIET - 2000)
    expect(line()).toBeNull()
    wait(3000)
    expect(line()).not.toBeNull()
    fireEvent.click(screen.getByRole('button', { name: /try a duck/ }))
    expect(screen.getByRole('tab', { name: 'Ducks' })).toHaveAttribute('aria-selected', 'true')
    expect(duckHintDue(Date.now() + 100 * DUCK_HINT_EVERY)).toBe(false)
    fireEvent.keyDown(document, { code: 'Escape' })
    rerender(portrait(false)); rerender(portrait(true))
    wait(DUCK_HINT_EVERY)
    expect(line()).toBeNull()
  })
  it('never while a prompt is up or the agent works (hint off)', () => {
    render(portrait(false))
    wait(60_000)
    expect(line()).toBeNull()
  })
  it('never while the user types, and a key hides it', () => {
    render(portrait())
    for (let i = 0; i < 20; i++) { wait(1000); fireEvent.keyDown(document, { code: 'KeyA' }) }
    expect(line()).toBeNull()
    wait(DUCK_HINT_QUIET + 1000)
    expect(line()).not.toBeNull()
    fireEvent.keyDown(document, { code: 'KeyA' })
    expect(line()).toBeNull()
  })
  it('at most once a day; gone when ignored; gone for good after two closes', () => {
    const { unmount } = render(portrait())
    wait(DUCK_HINT_QUIET + 1000)
    expect(line()).not.toBeNull()
    wait(DUCK_HINT_LINGER)
    expect(line()).toBeNull()
    wait(60 * 60 * 1000)
    expect(line()).toBeNull()
    unmount()
    for (let n = 0; n < 2; n++) {
      clock += DUCK_HINT_EVERY + 1; vi.setSystemTime(clock)
      const r = render(portrait())
      wait(DUCK_HINT_QUIET + 1000)
      fireEvent.click(screen.getByRole('button', { name: 'Not now' }))
      expect(line()).toBeNull()
      r.unmount()
    }
    clock += 5 * DUCK_HINT_EVERY; vi.setSystemTime(clock)
    render(portrait())
    wait(DUCK_HINT_QUIET + 1000)
    expect(line()).toBeNull()
  })
  it('not on a session already in a duck, nor when storage throws', () => {
    setSessionFace('h2', 'duck')
    const { unmount } = render(portrait(true, 'h2'))
    wait(DUCK_HINT_QUIET + 1000)
    expect(line()).toBeNull()
    unmount()
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('denied') })
    render(portrait())
    wait(DUCK_HINT_QUIET + 1000)
    expect(line()).toBeNull()
  })
})

describe('the "try a pumpkin?" line in October', () => {
  beforeEach(() => { vi.useFakeTimers(); vi.setSystemTime(new Date(2027, 9, 16, 11)) })
  afterEach(() => { vi.useRealTimers() })
  const portrait = (id = 'k1') => (
    <PickableFace agent="claude" sessionId={id} hint><SessionCharacter agent="claude" sessionId={id} /></PickableFace>
  )
  const wait = (ms: number) => act(() => { vi.advanceTimersByTime(ms) })

  it('is October only', () => {
    expect(pumpkinSeason(new Date(2026, 9, 1, 0, 5).getTime())).toBe(true)
    expect(pumpkinSeason(new Date(2026, 9, 31, 23, 55).getTime())).toBe(true)
    expect(pumpkinSeason(new Date(2026, 10, 1, 0, 5).getTime())).toBe(false)
    expect(pumpkinSeason(new Date(2026, 8, 30, 23, 55).getTime())).toBe(false)
  })
  it('offers the pumpkins even to someone done with the ducks, and opens their tab', () => {
    duckHintDone()
    render(portrait())
    wait(DUCK_HINT_QUIET + 1000)
    expect(screen.queryByText(/try a duck\?/)).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: /try a pumpkin/ }))
    expect(screen.getByRole('tab', { name: 'Pumpkins' })).toHaveAttribute('aria-selected', 'true')
    expect(JSON.parse(localStorage.getItem(PUMPKIN_HINT_KEY)!).done).toBe(true)
    expect(duckHintDue(Date.now() + 100 * DUCK_HINT_EVERY, 'pumpkins')).toBe(false)
  })
  it('not on a session already in a pumpkin, but on one in a duck', () => {
    setSessionFace('k2', 'pumpkin-cat')
    const { unmount } = render(portrait('k2'))
    wait(DUCK_HINT_QUIET + 1000)
    expect(screen.queryByText(/try a pumpkin\?/)).toBeNull()
    unmount()
    setSessionFace('k3', 'duck-party')
    render(portrait('k3'))
    wait(DUCK_HINT_QUIET + 1000)
    expect(screen.queryByText(/try a pumpkin\?/)).not.toBeNull()
  })
})
