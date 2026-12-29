import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { machinesApi, type Machine, type MineLink } from '@/lib/machines'
import { MyComputers, mineProblems } from './MyComputers'

const box = (id: string, name: string, more: Partial<Machine> = {}) => ({ id, name, relay: 'r', added_at: 1, status: 'online', streams: 0, ...more }) as Machine
const l = (from: string, to: string, state: MineLink['state'], error?: string): MineLink => ({ from, to, from_name: from, to_name: to, state, error })

describe('My computers', () => {
  afterEach(() => { cleanup(); vi.restoreAllMocks() })

  it('links only the ticked ones, and says it is done', async () => {
    const link = vi.spyOn(machinesApi, 'linkMine').mockResolvedValue([l('pc', 'mini', 'linked'), l('mini', 'pc', 'already')])
    const changed = vi.fn()
    render(<MyComputers computers={[box('pc', 'PC'), box('mini', 'Mac mini'), box('stand', 'Work stand')]} onChanged={changed} />)
    const button = screen.getByRole<HTMLButtonElement>('button', { name: 'Link them with each other' })
    expect(button.disabled).toBe(true)
    fireEvent.click(screen.getByRole('checkbox', { name: 'PC' }))
    fireEvent.click(screen.getByRole('checkbox', { name: 'Mac mini' }))
    fireEvent.click(button)
    await waitFor(() => expect(link).toHaveBeenCalledWith(['pc', 'mini']))
    expect((await screen.findByRole('status')).textContent).toMatch(/each of them reaches every other/)
    expect(changed).toHaveBeenCalled()
  })

  it('names one reason once, however many pairs it stopped', async () => {
    const links = [l('pc', 'mini', 'failed', 'Mac mini: offline'), l('mini', 'pc', 'failed', 'Mac mini: offline'), l('pc', 'here', 'linked')]
    expect(mineProblems(links)).toEqual(['Mac mini: offline'])
    vi.spyOn(machinesApi, 'linkMine').mockResolvedValue(links)
    render(<MyComputers computers={[box('pc', 'PC', { mine: true })]} onChanged={() => {}} />)
    expect(screen.getByRole<HTMLInputElement>('checkbox', { name: 'PC' }).checked).toBe(true)
    fireEvent.click(screen.getByRole('button', { name: 'Link them with each other' }))
    expect((await screen.findByRole('alert')).textContent).toMatch(/Mac mini: offline. Press the button again/)
  })

  it('is not there with nothing linked', () => {
    render(<MyComputers computers={[]} onChanged={() => {}} />)
    expect(document.querySelector('[data-my-computers]')).toBeNull()
  })
})
