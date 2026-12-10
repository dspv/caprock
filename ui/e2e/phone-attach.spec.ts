/**
 * Attaching from a phone: the Attach button offers Photos and Files, each
 * opens its own picker, and what is picked reaches the daemon (owner,
 * 2026-11-06: "I can't attach anything on the phone"). The phone's New
 * chat screen, a chat, and a session's chat on the Full dashboard; with a
 * mouse the one picker opens straight away.
 *
 * CAPROCK_E2E_SHOTS=<dir> also saves a screenshot of each menu there.
 */
import { existsSync, mkdirSync, readdirSync } from 'node:fs'
import path from 'node:path'
import { devices, type Browser, type Page } from '@playwright/test'
import { expect, stopAgent, test } from './fixtures'

// A 1x1 PNG.
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64')
const SHOTS = process.env.CAPROCK_E2E_SHOTS

async function phone(browser: Browser): Promise<{ page: Page; close: () => Promise<void> }> {
  const ctx = await browser.newContext({ ...devices['Pixel 7'], viewport: { width: 390, height: 844 }, screen: { width: 390, height: 844 } })
  const page = await ctx.newPage()
  await page.addInitScript(() => { try { localStorage.setItem('caprock.phone.installHint', '1') } catch { /* no storage */ } })
  return { page, close: () => ctx.close() }
}

async function shot(page: Page, name: string): Promise<void> {
  const file = SHOTS ? path.join(SHOTS, `${name}.png`) : test.info().outputPath(`${name}.png`)
  if (SHOTS) mkdirSync(SHOTS, { recursive: true })
  await page.screenshot({ path: file })
}

/** The phone chat's +: Photos and Files beside Keys (none before a session) and the dictation language. */
async function plusPick(page: Page, which: 'Photos' | 'Files', file: { name: string; mimeType: string; buffer: Buffer }, name: string, keys = true): Promise<string> {
  await page.getByTestId('composer-plus').click()
  const menu = page.getByRole('menu', { name: 'More' })
  await expect(menu.getByRole('menuitem', { name: /Photos/ })).toBeVisible()
  await expect(menu.getByRole('menuitem', { name: /Files/ })).toBeVisible()
  await expect(menu.getByRole('menuitem', { name: /^Keys/ })).toHaveCount(keys ? 1 : 0)
  if (which === 'Photos') await shot(page, name)
  const chooser = page.waitForEvent('filechooser')
  await menu.getByRole('menuitem', { name: new RegExp(which) }).click()
  const fc = await chooser
  expect(fc.isMultiple()).toBe(true)
  const accept = (await fc.element().getAttribute('accept')) ?? ''
  await fc.setFiles(file)
  await expect(menu).toBeHidden()
  return accept
}

const photo = { name: 'IMG_0001.png', mimeType: 'image/png', buffer: PNG }
const notes = { name: 'meeting-notes.md', mimeType: 'text/markdown', buffer: Buffer.from('# Notes\n') }

test('on a phone, Attach offers Photos and Files, and both reach the daemon', async ({ app, browser, stand }) => {
  test.setTimeout(120_000)
  const s = app.session('alpha')
  const r = await fetch(`${stand.daemonURL}/v1/agents`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ chat: true }) })
  const chat = await r.json() as { session_id: string }
  expect(r.ok, JSON.stringify(chat)).toBe(true)
  const pasteDir = path.join(stand.dir, 'data', 'paste')

  const { page, close } = await phone(browser)
  page.setDefaultTimeout(8000)
  try {
    // The phone's New chat screen, a chat on the phone, then a session's
    // chat on the Full dashboard: the pick, from the field's +, is saved by
    // the daemon and shows as a chip over the field.
    for (const [where, hash] of [['new-chat', '#/chats/new'], ['chat', `#/chats/${chat.session_id}`], ['full-dashboard', `#/session/${s.id}?tab=chat`]] as const) {
      await page.goto(`${stand.pageURL}/${hash}`)
      await expect(page.getByTestId('composer-plus')).toBeVisible({ timeout: 15_000 })
      expect(await plusPick(page, 'Photos', photo, `${where}-menu`, where !== 'new-chat')).toBe('image/*')
      await expect(page.getByText('Image 1').filter({ visible: true }).first()).toBeVisible()
      const filesAccept = await plusPick(page, 'Files', notes, `${where}-files`, where !== 'new-chat')
      expect(filesAccept.split(',')).toEqual(expect.arrayContaining(['.pdf', '.md']))
      expect(filesAccept).not.toContain('image/')
      await expect(page.getByText('meeting-notes.md').filter({ visible: true }).first()).toBeVisible()
      await shot(page, `${where}-attached`)
    }
    // Every page saved both picks: three photos and three notes on the daemon.
    expect(existsSync(pasteDir), `${pasteDir} exists`).toBe(true)
    const saved = readdirSync(pasteDir, { recursive: true }).map(String)
    expect(saved.filter((f) => f.endsWith('.png')).length, saved.join(', ')).toBeGreaterThanOrEqual(3)
    expect(saved.filter((f) => f.endsWith('meeting-notes.md')).length, saved.join(', ')).toBeGreaterThanOrEqual(3)
  } finally {
    await close()
    // The chat is this test's (rule 7): left live, it was in every later spec's lists.
    await stopAgent(stand.daemonURL, chat.session_id)
  }
})

test('with a mouse, Attach opens the one picker that takes everything', async ({ browser, stand }) => {
  const r = await fetch(`${stand.daemonURL}/v1/agents`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ chat: true }) })
  const chat = await r.json() as { session_id: string }
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 } })
  const page = await ctx.newPage()
  try {
    await page.goto(`${stand.pageURL}/#/chats/${chat.session_id}`)
    const attach = page.getByRole('button', { name: 'Attach a photo or file' }).last()
    await expect(attach).toBeVisible({ timeout: 15_000 })
    const chooser = page.waitForEvent('filechooser')
    await attach.click()
    const fc = await chooser
    expect(await fc.element().getAttribute('accept')).toMatch(/^image\/\*,\.png,/)
    await expect(page.getByRole('menu', { name: 'Attach from' })).toHaveCount(0)
    await fc.setFiles(photo)
    await expect(page.getByText('Image 1').filter({ visible: true }).first()).toBeVisible()
  } finally {
    await ctx.close()
    await stopAgent(stand.daemonURL, chat.session_id)
  }
})
