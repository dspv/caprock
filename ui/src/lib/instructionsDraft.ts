/**
 * A project's instructions drafted by 2nd Brain's reader (ADR-122): what
 * the review shows beside the draft — the lines it adds and removes against
 * the instructions now, why there is no draft, and what the read cost as the
 * reader reported it (never an estimate, rule 6).
 */
import type { InstructionsDraft } from './projects'
import { fmtTokensShort, fmtUSD } from './format'

export interface DiffLine {
  kind: 'same' | 'add' | 'del'
  text: string
}

const lines = (s: string) => s.split('\n').map((l) => l.trimEnd()).filter((l) => l.trim() !== '')

/**
 * The draft against the instructions now, line by line (blank lines aside):
 * the longest run of lines both keep, and the rest as removed or added, in
 * order. Instructions are a few dozen lines, so the table is small.
 */
export function lineDiff(before: string, after: string): DiffLine[] {
  const a = lines(before)
  const b = lines(after)
  const n = a.length
  const m = b.length
  const A = (i: number) => a[i] ?? ''
  const B = (j: number) => b[j] ?? ''
  // lcs(i, j): the longest common run of a[i:] and b[j:], one flat table.
  const table = new Array<number>((n + 1) * (m + 1)).fill(0)
  const lcs = (i: number, j: number) => table[i * (m + 1) + j] ?? 0
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      table[i * (m + 1) + j] = A(i).trim() === B(j).trim() ? lcs(i + 1, j + 1) + 1 : Math.max(lcs(i + 1, j), lcs(i, j + 1))
    }
  }
  const out: DiffLine[] = []
  let i = 0
  let j = 0
  while (i < n && j < m) {
    if (A(i).trim() === B(j).trim()) {
      out.push({ kind: 'same', text: B(j) })
      i++
      j++
    } else if (lcs(i + 1, j) >= lcs(i, j + 1)) {
      out.push({ kind: 'del', text: A(i++) })
    } else {
      out.push({ kind: 'add', text: B(j++) })
    }
  }
  while (i < n) out.push({ kind: 'del', text: A(i++) })
  while (j < m) out.push({ kind: 'add', text: B(j++) })
  return out
}

/** "2 added · 1 removed", or "No changes". */
export function diffSummary(d: DiffLine[]): string {
  const add = d.filter((l) => l.kind === 'add').length
  const del = d.filter((l) => l.kind === 'del').length
  if (!add && !del) return 'No changes'
  return [add && `${add} added`, del && `${del} removed`].filter(Boolean).join(' · ')
}

const READER: Record<string, string> = { claude: 'Claude Code', codex: 'Codex', cursor: 'Cursor', gemini: 'Gemini CLI' }

/**
 * "Claude Code · 5.2k tokens · $0.0040": who wrote it and what it cost, as
 * the reader reported it. Without reported tokens only the reader; without
 * a reported cost no cost.
 */
export function draftUsage(d: InstructionsDraft): string {
  const parts: string[] = []
  if (d.reader) parts.push(READER[d.reader] ?? d.reader)
  if (d.usage) parts.push(`${fmtTokensShort((d.tokens_in ?? 0) + (d.tokens_out ?? 0))} tokens`)
  if (d.usage && d.cost_reported && typeof d.cost_usd === 'number') parts.push(fmtUSD(d.cost_usd))
  return parts.join(' · ')
}

/** Why there is no draft, and the setting that fixes it. */
export const DRAFT_WHY: Record<NonNullable<InstructionsDraft['why']>, { text: string; fix?: string }> = {
  off: { text: '2nd Brain reading is off, so there is nothing to draft them with.', fix: 'Turn it on' },
  no_reader: { text: 'No coding agent is set up for 2nd Brain to draft with.', fix: 'Choose one' },
  limit: { text: 'Today’s 2nd Brain limit is reached; drafting works again as the day rolls over.', fix: 'Limits' },
  failed: { text: 'The draft could not be written.' },
}

/** Where the reader, its limit and its switch are set. */
export const READER_SETTING = '#/settings/brain'
