/**
 * Each project's name on the top tab strip wears a colour of its own (owner,
 * 2026-12-01, translated: "the main thing is that they don't repeat when
 * several sessions in different folders are open"). The hue hashed from a
 * project's id put two projects on one blue; now ten fixed colours are handed
 * out in order, none repeated while ten or fewer projects are open, and a
 * project keeps its colour across a reload (lib/tabcolors.ts).
 *
 * Four projects: the stand's alpha and beta, and gamma and delta made here
 * under the stand's HOME, each with a fake session this spec starts and stops.
 */
import { mkdirSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { expect, stopAgent, test } from './fixtures'
import { run } from './stand'

test('tabs in four projects wear four different colours, kept across a reload', async ({ app, page, stand }) => {
  const home = path.join(stand.dir, 'home')
  const post = (p: string, body: unknown) => fetch(`${stand.daemonURL}${p}`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
  })
  const started: string[] = []
  const projects: string[] = []
  try {
    for (const name of ['gamma', 'delta']) {
      const cwd = path.join(home, 'dev', name)
      mkdirSync(cwd, { recursive: true })
      writeFileSync(path.join(cwd, 'README.md'), `# ${name}\n`)
      run('git', ['init', '-q'], cwd, { PATH: process.env.PATH, HOME: home })
      const pr = await post('/v1/projects', { path: cwd })
      expect(pr.ok, `add project ${name}`).toBe(true)
      projects.push(((await pr.json()) as { project: { id: string } }).project.id)
      const r = await post('/v1/agents', { cwd })
      const { session_id: id } = await r.json() as { session_id: string }
      expect(r.ok, `start a session in ${name}`).toBe(true)
      started.push(id)
      await fetch(`${stand.daemonURL}/v1/sessions/${id}/name`, {
        method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: `e2e ${name}` }),
      })
    }

    await app.open()
    for (const name of ['e2e alpha', 'e2e beta', 'e2e gamma', 'e2e delta']) {
      await app.row(name).first().click()
      await expect(app.tabs.getByRole('tab', { name: new RegExp(`^${name}`), selected: true })).toBeVisible()
    }
    const tints = () => app.tabs.locator('[role="tab"] [data-tab-project]').evaluateAll((els) => els.map((e) => ({
      project: e.textContent ?? '',
      color: e.getAttribute('data-tab-color') ?? '',
      painted: getComputedStyle(e).color,
    })))
    const first = await tints()
    expect(first.map((t) => t.project)).toEqual(['alpha', 'beta', 'gamma', 'delta'])
    // Handed out in the palette's order, the first four all different.
    expect(first.map((t) => t.color)).toEqual(['amber', 'sky', 'green', 'rose'])
    expect(new Set(first.map((t) => t.painted)).size).toBe(4)

    // A reload brings the same tabs back in the same colours.
    await page.reload()
    await expect(app.tabs.locator('[role="tab"] [data-tab-project]')).toHaveCount(4)
    const again = await tints()
    expect(again.map((t) => [t.project, t.color])).toEqual(first.map((t) => [t.project, t.color]))
    expect(await page.evaluate(() => localStorage.getItem(`caprock.tabColor.${document.querySelector('[role="tab"][data-project]')?.getAttribute('data-project')}`))).toBe('amber')
  } finally {
    // Closed first, so no tab turns its ended agent into a shell (fixtures.ts).
    await page.close()
    for (const id of started) await stopAgent(stand.daemonURL, id)
    for (const id of projects) await fetch(`${stand.daemonURL}/v1/projects/${id}`, { method: 'DELETE' }).catch(() => {})
  }
})
