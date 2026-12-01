/**
 * The status strip's load group (owner, 2026-11-30, translated, two
 * screenshots of the bottom bar): "agent cpu — ram 889 MB" sat at the left
 * while every load figure was at the right, and the right side — *This Mac
 * 13.3/16 GB ▬ agents 3.3 GB • caprock 1.8 GB · 2.9 GB · 2 orphans ⏻ awake* —
 * "doesn't separate visually at all". It is now one group of segments behind
 * short hairlines: this computer | the agent in front | Caprock (memory, then
 * the disk said as disk) with the orphans as a chip | the service marks.
 *
 * From a wide window to a narrow one the strip stays one line and nothing
 * runs past the window or under the left side: the narrower window drops
 * the least telling words first (§ Status strip in .ai/04-ui.md).
 *
 * The figures are the page's own: the stand's `resources` and `footprint`
 * frames are held back at the socket and the three reads are stubbed, so
 * every width shows the same numbers. With CAPROCK_SHOTS_DIR set it
 * photographs the strip at each width, light and dark, with 0 and 2 orphans.
 */
import path from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

const GB = 2 ** 30
const MB = 2 ** 20
const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })
const shotsDir = process.env.CAPROCK_SHOTS_DIR ? path.resolve(process.env.CAPROCK_SHOTS_DIR) : ''

/** The owner's screenshot: memory tight from the OS's warning, the agent in front at 889 MB. */
function resources(front: string, tight: boolean) {
  return {
    at: Date.now(),
    sessions: [{ session_id: front, pid: 4242, cpu_pct: 38.4, mem_bytes: 889 * MB, procs: 6, warm: true, hot: false,
      top: [{ pid: 4242, name: 'claude', cpu_pct: 30, mem_bytes: 700 * MB }] }],
    caprock: {
      daemon: { pid: 1, name: 'caprock', cpu_pct: 1.2, mem_bytes: 400 * MB },
      hosts: { count: 4, mem_bytes: 40 * MB, cpu_pct: 0, orphans: 0, reapable: 0, list: [] },
    },
    thresholds: { cpu_pct: 100, mem_bytes: 4 * GB, after_s: 60, interval_s: 5 },
    memory: {
      label: 'Mac', total: 16 * GB, used: 13.3 * GB, level: tight ? 'tight' : 'normal', pressure: tight ? 'warn' : 'normal',
      agents: 3.3 * GB, agent_count: 3, caprock: 1.8 * GB, other: 8.2 * GB,
    },
  }
}

function footprint(orphans: number) {
  const list = Array.from({ length: orphans }, (_, i) => ({
    pid: 48120 + i, started_at: Date.now() - 86_400_000, kind: 'claude', label: 'claude', cmd: 'claude -p "summarise"',
    exe: '/usr/local/bin/claude', mem_bytes: 120 * MB, why: 'A claude whose session ended, still running with no terminal.',
  }))
  return {
    at: Date.now(), daemon_running: true, data_dir: '/tmp/stand', exe: '/tmp/stand/caprock',
    memory: {
      daemon: { pid: 1, name: 'caprock', cpu_pct: 1.2, mem_bytes: 1.4 * GB },
      hosts: { count: 4, mem_bytes: 0.4 * GB, cpu_pct: 0, orphans: 0, reapable: 0 },
      other_daemons_mem_bytes: 0, total_mem_bytes: 1.8 * GB, total_cpu_pct: 1.2,
    },
    disk: { total_bytes: 2.9 * GB, database_bytes: 2.6 * GB, wal_bytes: 0, pastes_bytes: 0.1 * GB, logs_bytes: 0.1 * GB,
      binaries_bytes: 0.1 * GB, other_bytes: 0, volume_free_bytes: 200 * GB, volume_total_bytes: 500 * GB },
    duplicates: { daemons: [], apps: [], other_install_holders: { count: 0, orphans: 0, exes: [] } },
    orphans: { scanned: true, at: Date.now(), count: orphans, by_kind: orphans ? { claude: orphans } : {}, mem_bytes: orphans * 120 * MB, list },
    verdicts: [{ level: 'ok', code: 'ok', text: 'Nothing here looks wrong.' }],
  }
}

/** Holds back the stand's own load frames, and answers the three reads with the figures above. */
async function stubLoad(page: Page, front: string, orphans: number, tight: boolean) {
  await page.routeWebSocket(/\/v1\/live/, (ws) => {
    const server = ws.connectToServer()
    server.onMessage((m) => {
      if (typeof m === 'string') {
        try {
          const t = (JSON.parse(m) as { type?: string }).type
          if (t === 'resources' || t === 'footprint') return
        } catch { /* not a frame: pass it on */ }
      }
      ws.send(m)
    })
    ws.onMessage((m) => server.send(m))
  })
  await page.route(/\/v1\/resources(\?.*)?$/, (r) => r.fulfill(json(resources(front, tight))))
  await page.route(/\/v1\/footprint(\?.*)?$/, (r) => r.fulfill(json(footprint(orphans))))
  await page.route(/\/v1\/keepawake$/, (r) => r.fulfill(json({ mode: 'working', holding: true, working: 1, available: true })))
}

/** The strip's geometry: one line, nothing past the window, the load group clear of the left side. */
async function stripFits(page: Page) {
  return page.evaluate(() => {
    const strip = document.querySelector('[data-status-strip]') as HTMLElement
    const group = strip.querySelector('[data-strip-load]') as HTMLElement
    const left = strip.firstElementChild as HTMLElement
    const s = strip.getBoundingClientRect(), g = group.getBoundingClientRect(), l = left.getBoundingClientRect()
    const segs = [...group.querySelectorAll<HTMLElement>(':scope > [data-strip-seg]')]
      .filter((e) => e.getClientRects().length > 0)
      .map((e) => { const r = e.getBoundingClientRect(); return { text: e.innerText, top: r.top, bottom: r.bottom, h: r.height, left: r.left, right: r.right } })
    return {
      vw: window.innerWidth,
      pageScroll: document.documentElement.scrollWidth,
      strip: { h: s.height, left: s.left, right: s.right, scroll: strip.scrollWidth, client: strip.clientWidth },
      group: { left: g.left, right: g.right, h: g.height },
      leftRight: l.right,
      segs,
      text: group.innerText.replace(/\s+/g, ' ').trim(),
    }
  })
}

test.describe('the status strip load group', () => {
  // Sharp photographs of an 11.5px strip.
  test.use({ deviceScaleFactor: 2 })

  for (const orphans of [0, 2]) {
    test(`stays one tidy line from wide to narrow, ${orphans} orphans`, async ({ app, page }) => {
      test.setTimeout(120_000)
      const alpha = app.session('alpha')
      await stubLoad(page, alpha.id, orphans, orphans > 0)
      await page.setViewportSize({ width: 1440, height: 800 })
      await app.open()
      // The tab in front is all the strip needs; the terminal's own output is
      // not waited for (on CI the fake claude's first line could miss the
      // poll's window under the socket proxy above, 2026-11-30).
      await app.row(alpha.name).first().click()
      await expect(app.tabs.getByRole('tab', { name: new RegExp(`^${alpha.name}`), selected: true })).toBeVisible()
      const strip = page.locator('[data-status-strip]')
      const group = strip.locator('[data-strip-load]')
      await expect(group.locator('[data-session-load]')).toBeVisible()
      await expect(group.locator('[data-caprock-load]')).toBeVisible()

      // In the load group, in order: this computer, the agent, Caprock, the service marks.
      const order = await group.evaluate((g) => [...g.querySelectorAll(':scope > [data-strip-seg]')].map((e) =>
        e.querySelector('[data-memory-bar]') ? 'machine' : e.querySelector('[data-session-load]') ? 'agent' : e.querySelector('[data-caprock-load]') ? 'caprock' : e.hasAttribute('data-strip-version') ? 'version' : 'service'))
      // The version is a segment of its own after the service marks (owner,
      // 2026-12-01: "awake and the version should be split the same way").
      expect(order).toEqual(['machine', 'agent', 'caprock', 'service', 'version'])
      // Every label says what its number is.
      const wide = await stripFits(page)
      expect(wide.text).toContain('This Mac 13.3/16 GB')
      expect(wide.text).toMatch(/agent cpu \S+% ram 889 MB/)
      expect(wide.text).toContain('caprock 1.8 GB disk 2.9 GB')
      if (orphans) {
        expect(wide.text).toContain('all agents 3.3 GB')
        await expect(group.locator('[data-orphan-figure]')).toHaveText('2 orphans')
      } else {
        await expect(group.locator('[data-orphan-figure]')).toHaveCount(0)
      }

      for (const width of [1440, 1280, 1180, 1050, 900, 800, 700]) {
        await page.setViewportSize({ width, height: 800 })
        await page.waitForTimeout(120)
        const f = await stripFits(page)
        const at = `${width}px, ${orphans} orphans: ${f.text}`
        expect(f.strip.h, at).toBeLessThanOrEqual(27)
        expect(f.pageScroll, at).toBeLessThanOrEqual(f.vw)
        expect(f.group.right, at).toBeLessThanOrEqual(f.strip.right + 0.5)
        expect(f.group.left, at).toBeGreaterThanOrEqual(f.leftRight - 0.5)
        expect(f.group.h, at).toBeLessThanOrEqual(22)
        for (const s of f.segs) expect(s.h, `${at} · segment ${s.text}`).toBeLessThanOrEqual(22)
        // Whatever goes, the machine's and the agent's figures stay.
        expect(f.text, at).toContain('13.3/16 GB')
        expect(f.text, at).toContain('889 MB')
        if (orphans) expect(f.text, at).toContain('2 orphans')
        if (width >= 1250) expect(f.text, at).toContain('disk 2.9 GB')
      }

      if (shotsDir) {
        for (const scheme of ['light', 'dark'] as const) {
          await page.evaluate((m) => { localStorage.setItem('caprock-theme-mode', m); localStorage.setItem('caprock-theme', m === 'light' ? 'light' : 'dark') }, scheme === 'light' ? 'light' : 'dark-pastel')
          await page.reload()
          await expect(group.locator('[data-session-load]')).toBeVisible()
          await expect(page.locator('html')).toHaveAttribute('data-theme', scheme)
          for (const width of [1440, 1050, 800]) {
            await page.setViewportSize({ width, height: 800 })
            await page.waitForTimeout(150)
            await strip.screenshot({ path: path.join(shotsDir, `strip-${scheme}-${width}-orphans${orphans}.png`) })
            // The load group alone, close up.
            await group.screenshot({ path: path.join(shotsDir, `group-${scheme}-${width}-orphans${orphans}.png`) })
          }
        }
      }
    })
  }
})
