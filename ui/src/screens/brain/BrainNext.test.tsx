import { describe, expect, it } from 'vitest'
import type { BrainNode } from '@/lib/api'
import { defaultProject } from './BrainNext'

const mem = (id: number, project: string, created_at: number, imported_from?: 'omi'): BrainNode =>
  ({ id, kind: 'finding', title: `m${id}`, summary: '', source: { project }, created_at, imported_from } as unknown as BrainNode)

describe('What your next session gets', () => {
  it('opens on the newest project, never on Omi, which no session is handed', () => {
    const memories = [mem(1, 'acme-api', 10), mem(2, 'Omi', 99, 'omi'), mem(3, 'shop', 20)]
    expect(defaultProject(memories, [])).toBe('shop')
    // Only Omi memories: the project with the most that is not Omi.
    expect(defaultProject([mem(2, 'Omi', 99, 'omi')], [{ project: 'Omi', count: 900 }, { project: 'acme-api', count: 3 }])).toBe('acme-api')
  })
})
