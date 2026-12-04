/**
 * No regex lookbehind in the UI. Safari and every iPhone web view before iOS
 * 16.4 cannot parse `(?<=…)` or `(?<!…)`: a regex literal with one is a
 * syntax error when its module loads, so the whole chunk fails (Caprock for
 * iPhone, which installs on iOS 15, showed its error screen instead of the
 * app), and a `new RegExp` with one throws when it runs. Vite's default build
 * target does not rewrite either. Use lib/notAfter (`matchesNotAfter`,
 * `replaceNotAfter`) or match the preceding character and put it back.
 *
 * Tests are not scanned: they run in Node and never reach a bundle. The
 * built bundles are checked too, by scripts/check-no-lookbehind.mjs (make
 * e2e-prebuild, the iOS release).
 */
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const SRC = dirname(fileURLToPath(import.meta.url))

function sources(dir: string): string[] {
  const out: string[] = []
  for (const name of readdirSync(dir)) {
    const p = join(dir, name)
    if (statSync(p).isDirectory()) out.push(...sources(p))
    else if (/\.(ts|tsx|js|mjs)$/.test(name) && !/\.test\.(ts|tsx)$/.test(name)) out.push(p)
  }
  return out
}

describe('regex lookbehind', () => {
  it('is in no UI source: iOS before 16.4 cannot parse it', () => {
    const found: string[] = []
    for (const p of sources(SRC)) {
      readFileSync(p, 'utf8').split('\n').forEach((line, i) => {
        if (/\(\?<[=!]/.test(line)) found.push(`${relative(SRC, p).split('\\').join('/')}:${i + 1}`)
      })
    }
    expect(found, `regex lookbehind (?<= or (?<! in ${found.join(', ')}: Safari and iPhones before iOS 16.4 cannot parse it, and the whole chunk fails to load there; use lib/notAfter instead`).toEqual([])
  })
})
