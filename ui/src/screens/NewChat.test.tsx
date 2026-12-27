/**
 * The new chat's screen (#/chats/new): the model chosen in its bar, the
 * chat's own composer at the bottom, the first message starting the chat on
 * that model with what was attached, and Save to Inbox under +.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api, type CatalogEntry } from '@/lib/api'
import { projectsApi } from '@/lib/projects'
import { NewChatScreen } from './NewChat'
import { SONNET } from '@/test-models'

// At phone width: where New chat on the phone home leads.
vi.mock('@/lib/phone', async (orig) => ({ ...(await orig<typeof import('@/lib/phone')>()), useNarrowScreen: () => true }))

const claude: CatalogEntry = { id: 'claude', label: 'Claude Code', installed: true, ready: true, models: [], observed: true, prompt: true }

beforeEach(() => {
  vi.restoreAllMocks()
  localStorage.clear()
  sessionStorage.clear()
  location.hash = '#/chats/new'
  vi.spyOn(api, 'agentCatalog').mockResolvedValue({ agents: [claude] } as unknown as Awaited<ReturnType<typeof api.agentCatalog>>)
  vi.spyOn(projectsApi, 'list').mockResolvedValue([])
})

const field = () => screen.getByLabelText('Type to the session') as HTMLTextAreaElement
const send = () => fireEvent.click(screen.getByRole('button', { name: 'Send' }))

describe('NewChatScreen', () => {
  it('shows the model chip, an empty conversation and the composer, with no raw keys', async () => {
    render(<NewChatScreen />)
    expect(screen.getByRole('button', { name: /^Model: / })).toBeTruthy()
    expect(screen.getByText('What can I help with?')).toBeTruthy()
    expect(screen.getByLabelText('Home').getAttribute('href')).toBe('#/')
    expect(field().placeholder).toBe('Message…')
    fireEvent.click(screen.getByTestId('composer-plus'))
    const menu = screen.getByRole('menu', { name: 'More' })
    expect(menu.textContent).toContain('Photos')
    expect(menu.textContent).toContain('Save to Inbox')
    expect(menu.textContent).not.toContain('Keys')
  })

  it('starts the chat on the chosen model with the first message, and opens it', async () => {
    localStorage.setItem('caprock.quickchat', JSON.stringify({ agent: 'claude', model: SONNET.id }))
    const spawn = vi.spyOn(api, 'spawn').mockResolvedValue({ session_id: 'c1', cwd: '/data/chats/2026-12-10-101010' })
    render(<NewChatScreen />)
    fireEvent.change(field(), { target: { value: 'what is a monad' } })
    send()
    await waitFor(() => expect(spawn).toHaveBeenCalled())
    expect(spawn.mock.calls[0]![0]).toEqual({ chat: true, model: SONNET.id, prompt: 'what is a monad' })
    await waitFor(() => expect(location.hash).toBe('#/chats/c1'))
  })

  it('sends an attached file with the words, as its path', async () => {
    vi.spyOn(api, 'paste').mockResolvedValue({ path: '/data/paste/1/notes.md' })
    const spawn = vi.spyOn(api, 'spawn').mockResolvedValue({ session_id: 'c3', cwd: '/data/chats/x' })
    render(<NewChatScreen />)
    fireEvent.change(screen.getByTestId('photo-picker'), { target: { files: [new File(['# plan'], 'notes.md')] } })
    await screen.findByText('notes.md')
    fireEvent.change(field(), { target: { value: 'read this' } })
    send()
    await waitFor(() => expect(spawn).toHaveBeenCalled())
    expect(spawn.mock.calls[0]![0]).toMatchObject({ chat: true, prompt: 'read this\n\n"/data/paste/1/notes.md"' })
  })

  it('a file the daemon refuses says which and why', async () => {
    vi.spyOn(api, 'paste').mockRejectedValue(new ApiError(415, 'Unsupported Media Type', { error: 'unsupported file type: .heic2', detail: 'accepted: images (png)' }))
    render(<NewChatScreen />)
    fireEvent.change(screen.getByTestId('photo-picker'), { target: { files: [new File(['x'], 'scan.heic2')] } })
    expect((await screen.findByRole('alert')).textContent).toBe("scan.heic2 can't be attached: .heic2 isn't a supported type. Photos, PDFs, text, Markdown, office, data and source files can.")
  })

  it('a chat that does not start says why and puts the words back', async () => {
    vi.spyOn(api, 'spawn').mockRejectedValue(new ApiError(500, 'Internal Server Error', { error: 'no agent' }))
    render(<NewChatScreen />)
    fireEvent.change(field(), { target: { value: 'hello there' } })
    send()
    expect((await screen.findByRole('alert')).textContent).toBe('no agent')
    await waitFor(() => expect(field().value).toBe('hello there'))
    expect(location.hash).toBe('#/chats/new')
  })

  it('saves the words and the files to the Inbox from +', async () => {
    vi.spyOn(api, 'paste').mockResolvedValue({ path: '/data/paste/1/notes.md' })
    const add = vi.spyOn(api, 'addInbox').mockResolvedValue({ item: { id: 9, text: 'remember this', files: [], created_at: Date.now() } })
    render(<NewChatScreen />)
    fireEvent.change(screen.getByTestId('photo-picker'), { target: { files: [new File(['# plan'], 'notes.md')] } })
    await screen.findByText('notes.md')
    fireEvent.change(field(), { target: { value: 'remember this' } })
    fireEvent.click(screen.getByTestId('composer-plus'))
    fireEvent.click(screen.getByRole('menuitem', { name: /Save to Inbox/ }))
    const sheet = await screen.findByRole('dialog', { name: 'Save' })
    expect((screen.getByLabelText('What to save') as HTMLTextAreaElement).value).toBe('remember this')
    expect(sheet.textContent).toContain('notes.md')
    fireEvent.click(sheet.querySelector('button.bg-accent')!)
    await waitFor(() => expect(add).toHaveBeenCalled())
    expect(add.mock.calls[0]![0]).toEqual({ text: 'remember this', project_id: 0, files: [{ name: 'notes.md', type: '', data: btoa('# plan') }] })
    // Saved: the field lets go of it.
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Save' })).toBeNull())
    expect(field().value).toBe('')
  })
})
