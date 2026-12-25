/**
 * ⌥⌘← ⌥⌘→ walk every tab of the strip in the order it shows them, round the
 * end (owner, 2026-12-01, translated: "why does Cmd+Option+Arrow switching
 * work crookedly? Open terminals don't take part, it only moves between
 * sessions"). They stepped the projects then, so a shell beside an agent was
 * never reached. Pressed as each OS spells them (rule 12): ⌥⌘ arrows on
 * macOS, Alt+Shift arrows on Windows and Linux, with the page told it runs
 * there.
 */
import { expect, shellIds, stopAgent, test } from './fixtures'

const PLATFORMS = [
  { platform: 'MacIntel', mods: 'Meta+Alt' },
  { platform: 'Win32', mods: 'Alt+Shift' },
  { platform: 'Linux x86_64', mods: 'Alt+Shift' },
]

for (const { platform, mods } of PLATFORMS) {
  test(`${mods} arrows visit a session, a shell and another project's session in strip order on ${platform}`, async ({ app, page }) => {
    await page.addInitScript((p) => { Object.defineProperty(Navigator.prototype, 'platform', { get: () => p, configurable: true }) }, platform)
    await app.open()
    const shellsBefore = new Set(await shellIds(app.stand.daemonURL))
    try {
      // alpha's session, a shell in alpha's folder beside it, then beta's
      // session — another project. The old project step went beta → alpha
      // and never reached the shell.
      // Opened from their rows, never waiting on "fake-claude ready": an
      // earlier spec's redraw may have scrolled it away.
      const openRow = async (name: 'alpha' | 'beta') => {
        const s = app.session(name)
        await app.row(s.name).first().click()
        await expect(app.tabs.getByRole('tab', { name: new RegExp(`^${s.name}`), selected: true })).toBeVisible()
      }
      await openRow('alpha')
      await app.tabs.getByRole('button', { name: 'New', exact: true }).click()
      await page.getByRole('menuitem', { name: /New terminal/ }).click()
      await expect(app.tabs.getByRole('tab', { name: /Shell/, selected: true })).toBeVisible()
      await openRow('beta')

      const tabs = app.tabs.getByRole('tab')
      await expect(tabs).toHaveCount(3)
      // Each tab marked by its place, on its own element (as tab-drag.spec.ts).
      await tabs.evaluateAll((els) => els.forEach((e, i) => e.setAttribute('data-e2e-tab', String(i))))
      // By accessible name: an idle shell's tab is its icon alone, no text
      // (owner, 2026-12-09), but its name says "Shell 1 · <project>".
      const names = await tabs.evaluateAll((els) => els.map((e) => e.getAttribute('aria-label') ?? e.textContent ?? ''))
      expect(names[0]).toMatch(/e2e alpha/)
      expect(names[1]).toMatch(/Shell/)
      expect(names[2]).toMatch(/e2e beta/)
      const front = () => app.tabs.locator('[role="tab"][aria-selected="true"]').getAttribute('data-e2e-tab')
      await expect.poll(front).toBe('2')

      const press = (key: 'ArrowRight' | 'ArrowLeft') => page.keyboard.press(`${mods}+${key}`)
      // Forward: round the end to alpha, then the shell, then beta again.
      for (const want of ['0', '1', '2']) {
        await press('ArrowRight')
        await expect.poll(front, { message: `→ brings tab ${want} to the front` }).toBe(want)
      }
      // Back: the shell, alpha, and round the end to beta.
      for (const want of ['1', '0', '2']) {
        await press('ArrowLeft')
        await expect.poll(front, { message: `← brings tab ${want} to the front` }).toBe(want)
      }
    } finally {
      // The shell is this test's: stopped, so the next spec's strip is its own.
      for (const id of await shellIds(app.stand.daemonURL)) if (!shellsBefore.has(id)) await stopAgent(app.stand.daemonURL, id)
    }
  })
}
