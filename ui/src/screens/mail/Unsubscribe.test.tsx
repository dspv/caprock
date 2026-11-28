import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, expect, it, vi } from 'vitest'
import { api, type Message, type Unsubscribe } from './mailApi'
import { UnsubBar, unsubOf, unsubWay } from './Unsubscribe'
import * as nudges from '@/lib/nudges'

beforeEach(() => vi.restoreAllMocks())

const msg = (id: number, unsubscribe?: Unsubscribe): Message => ({
  id, account_id: 1, folder_id: 1, uid: id, message_id: '', in_reply_to: '', references: '', thread_key: 't',
  subject: 'Weekly', from_name: 'News Weekly', from_addr: 'news@list.example', to: [], cc: [], reply_to: '',
  date: 1_700_000_000, size: 1, seen: true, flagged: false, answered: false, has_attach: false, snippet: '',
  structure: { parts: [] }, body_state: 1, unsubscribe,
})
const press = (key: string) => act(() => { fireEvent.keyDown(window, { key }) })

it('picks the way and the newest message that has one', () => {
  expect(unsubWay(msg(1, { url: 'https://l.example/u', one_click: true, mailto: 'x@l.example' }))).toBe('one_click')
  expect(unsubWay(msg(1, { url: 'https://l.example/u', mailto: 'x@l.example' }))).toBe('mailto')
  expect(unsubWay(msg(1, { url: 'https://l.example/u' }))).toBe('page')
  expect(unsubWay(msg(1))).toBeNull()
  expect(unsubOf([msg(1, { url: 'https://a.example' }), msg(2, { url: 'https://b.example' }), msg(3)])!.id).toBe(2)
  expect(unsubOf([msg(1)])).toBeNull()
})

it('one-click asks inline first, then posts and offers to archive the sender', async () => {
  const call = vi.spyOn(api, 'unsubscribe').mockResolvedValue({ unsubscribe: {}, sender: 'news@list.example', inbox: [4, 5, 6] })
  const archive = vi.fn()
  render(<UnsubBar m={msg(9, { url: 'https://list.example/u/1', one_click: true })} from="me@example.com" onArchive={archive} />)
  expect(screen.getByText(/Mailing list from/)).toBeTruthy()
  fireEvent.click(screen.getByRole('button', { name: /Unsubscribe/ }))
  expect(screen.getByText('list.example')).toBeTruthy() // the host it will reach, named before anything is sent
  expect(call).not.toHaveBeenCalled()
  press('Enter')
  await screen.findByText('Unsubscribed from News Weekly.')
  expect(call).toHaveBeenCalledWith(9, 'one_click')
  fireEvent.click(screen.getByText('Archive all 3 from this sender'))
  expect(archive).toHaveBeenCalledWith([4, 5, 6])
})

it('mailto shows the whole message and its recipient, Esc sends nothing', async () => {
  const call = vi.spyOn(api, 'unsubscribe').mockResolvedValue({ unsubscribe: {}, sender: 'news@list.example', inbox: [] })
  const { rerender } = render(<UnsubBar m={msg(9, { mailto: 'leave@list.example', subject: 'remove me' })} from="me@example.com" kick={0} onArchive={vi.fn()} />)
  rerender(<UnsubBar m={msg(9, { mailto: 'leave@list.example', subject: 'remove me' })} from="me@example.com" kick={1} onArchive={vi.fn()} />)
  expect(screen.getByText('leave@list.example')).toBeTruthy()
  expect(screen.getByText('remove me')).toBeTruthy()
  expect(screen.getByText('me@example.com')).toBeTruthy()
  press('Escape')
  expect(screen.queryByText('leave@list.example')).toBeNull()
  expect(call).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('button', { name: /Unsubscribe/ }))
  fireEvent.click(screen.getByRole('button', { name: /Send/ }))
  await screen.findByText('Unsubscribe mail sent to leave@list.example.')
  expect(call).toHaveBeenCalledWith(9, 'mailto')
})

it('a page-only list opens in the browser and says so', async () => {
  const open = vi.spyOn(nudges, 'openExternal').mockImplementation(() => {})
  const call = vi.spyOn(api, 'unsubscribe').mockResolvedValue({ unsubscribe: {}, sender: 'news@list.example', inbox: [] })
  render(<UnsubBar m={msg(9, { url: 'https://list.example/prefs' })} from="me@example.com" onArchive={vi.fn()} />)
  fireEvent.click(screen.getByRole('button', { name: /Unsubscribe/ }))
  expect(open).toHaveBeenCalledWith('https://list.example/prefs')
  await screen.findByText('Opened the sender’s page — finish unsubscribing there.')
  expect(call).toHaveBeenCalledWith(9, 'page')
})

it('shows a failure and keeps the page as a way out', async () => {
  vi.spyOn(api, 'unsubscribe').mockRejectedValue(new Error('list.example answered 500'))
  render(<UnsubBar m={msg(9, { url: 'https://list.example/u', one_click: true })} from="me@example.com" onArchive={vi.fn()} />)
  fireEvent.click(screen.getByRole('button', { name: /Unsubscribe/ }))
  fireEvent.click(screen.getAllByRole('button', { name: /Unsubscribe/ }).at(-1)!)
  await waitFor(() => expect(screen.getByText('Could not unsubscribe: list.example answered 500')).toBeTruthy())
  expect(screen.getByText('Open their page')).toBeTruthy()
})
