import { describe, expect, it } from 'vitest'
import type { ChatMessage } from './chat'
import { foldSteps, mcpServer, runningCount, stepsSummary } from './toolGroups'

let id = 0
const call = (tool: string, extra: Partial<ChatMessage> = {}): ChatMessage => ({ id: ++id, kind: 'tool', ts: '', text: tool, tool, result: 'ok', ...extra })
const say = (text: string): ChatMessage => ({ id: ++id, kind: 'assistant', ts: '', text })

describe('foldSteps', () => {
  it('makes each run of two or more calls one row, a lone call stays itself', () => {
    const a = say('Checking ZenCreator.')
    const c1 = call('ToolSearch'), c2 = call('Bash'), c3 = call('Read')
    const b = say('Balance is fine.')
    const c4 = call('Read')
    const rows = foldSteps([a, c1, c2, c3, b, c4])
    expect(rows.map((r) => r.kind)).toEqual(['message', 'steps', 'message', 'message'])
    expect(rows[1]).toEqual({ kind: 'steps', id: c1.id, calls: [c1, c2, c3] })
    expect(rows[3]).toEqual({ kind: 'message', m: c4 })
    expect(foldSteps([])).toEqual([])
  })
})

describe('stepsSummary', () => {
  it('says what the calls did, in the order they first came, in plain words', () => {
    const calls = [
      call('ToolSearch'), call('Bash'), call('Read'), call('mcp__claude_ai_Zencreator__zencreator_get_tool_schema'),
      call('mcp__claude_ai_Zencreator__zencreator_get_me'), call('Read'), call('Bash'), call('WebFetch'), call('Edit'), call('Frobnicate'),
    ]
    expect(stepsSummary(calls)).toBe('searched, ran 2 commands, read 2 files, used Zencreator 2 times, opened a web page, edited a file, used Frobnicate')
    expect(stepsSummary([call('Read'), call('mcp__github__get_issue')])).toBe('read a file, used github once')
  })

  it('names an MCP server as a person knows it', () => {
    expect(mcpServer('mcp__claude_ai_Zencreator__zencreator_run_and_wait')).toBe('Zencreator')
    expect(mcpServer('mcp__caprock__search_memories')).toBe('caprock')
  })

  it('counts calls still running, not one that was interrupted', () => {
    expect(runningCount([call('Bash', { result: undefined }), call('Read', { result: undefined, interrupted: true }), call('Read')])).toBe(1)
  })
})
