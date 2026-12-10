import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api, mcpReadError } from './api'

describe('sessionMCP', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('asks this computer, or another one through its link, refreshing on request', async () => {
    const urls: string[] = []
    vi.stubGlobal('fetch', vi.fn(async (u: string) => {
      urls.push(u)
      return new Response(JSON.stringify({ agent: 'claude', supported: true, servers: [], checked_at: 1, cached: false }), { status: 200 })
    }))
    await api.sessionMCP('s 1')
    await api.sessionMCP('s1', { refresh: true, machine: 'mac-mini' })
    expect(urls).toEqual(['/v1/sessions/s%201/mcp', '/v1/m/mac-mini/v1/sessions/s1/mcp?refresh=1'])
  })
})

describe('mcpReadError', () => {
  it('says to update an old Caprock on the other computer', () => {
    expect(mcpReadError(new ApiError(404, '404', { error: 'no such endpoint: /v1/sessions/s/mcp' }), 'Mac mini'))
      .toBe("Update Caprock on Mac mini to see this session's connectors.")
    expect(mcpReadError(new ApiError(403, '403', undefined), 'Mac mini')).toContain('Update Caprock on Mac mini')
  })

  it('keeps an unknown session, an offline computer and a failed run apart', () => {
    expect(mcpReadError(new ApiError(404, '404', { error: 'not found' }), 'Mac mini')).toBe('not found')
    expect(mcpReadError(new ApiError(503, '503', { error: 'x', status: 'offline' }), 'Mac mini')).toBe('Mac mini is offline.')
    expect(mcpReadError(new ApiError(502, '502', { error: 'claude mcp list did not finish in 20s' })))
      .toBe('claude mcp list did not finish in 20s')
  })
})
