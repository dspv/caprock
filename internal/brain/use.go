package brain

import (
	"context"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// Whether agents use what 2nd Brain brings them (ADR-111, amended
// 2026-11-29): each prompt's recall and each handoff's memories are judged
// once their turn is over (store.JudgeBrainInjections), on every pass of
// the extraction's loop — on or off, since recall and the handoff work
// without it — and counted over the last week in the status.

const (
	// UseWindow is how far back the status counts.
	UseWindow = 7 * 24 * time.Hour
	// useJudgeLimit is the most injections one pass judges.
	useJudgeLimit = 200
	// useMCPMaxAge is how long the count of sessions that called Caprock's
	// tools is kept before it is counted again: it reads a week of tool
	// calls, and the status is asked often.
	useMCPMaxAge = 10 * time.Minute
)

// Use is the last week's reach of 2nd Brain into sessions: what prompt
// recall and the handoff brought and how much of it agents used, and per
// agent kind the sessions that called any of Caprock's MCP tools.
type Use struct {
	// Since is the start of the window, unix ms.
	Since   int64              `json:"since"`
	Prompt  store.BrainUseKind `json:"prompt"`
	Handoff store.BrainUseKind `json:"handoff"`
	// Compact is what came back after a compaction: memories a session had
	// been brought before, so Brought and Used leave it out.
	Compact store.BrainUseKind `json:"compact"`
	// Brought and Used are the prompts' and the handoffs' memories together.
	Brought int `json:"brought"`
	Used    int `json:"used"`
	// MCPSessions is [{agent, sessions}], most sessions first.
	MCPSessions []store.BrainMCPAgent `json:"mcp_sessions"`
}

// JudgeUse judges the injections whose turn is over. A failure is logged;
// what was not judged is judged on a later pass.
func (e *Engine) JudgeUse(ctx context.Context) {
	if e.Store == nil || e.Store.Moving() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, err := store.JudgeBrainInjections(ctx, e.Store.DB(), e.now().UnixMilli(), useJudgeLimit); err != nil && ctx.Err() == nil {
		e.log().Warn("second brain: judging what agents used failed", "component", "brain", "err", err)
	}
}

// useStatus counts the last week's use. A failed count stays 0.
func (e *Engine) useStatus(ctx context.Context) Use {
	now := e.now()
	since := now.Add(-UseWindow).UnixMilli()
	u := Use{Since: since, MCPSessions: []store.BrainMCPAgent{}}
	db := e.Store.DB()
	u.Prompt, u.Handoff, u.Compact, _ = store.BrainUseSince(ctx, db, since)
	u.Brought = u.Prompt.Memories + u.Handoff.Memories
	u.Used = u.Prompt.MemoriesUsed + u.Handoff.MemoriesUsed
	e.mu.Lock()
	cached, at := e.mcp, e.mcpAt
	e.mu.Unlock()
	if cached != nil && now.Sub(at) < useMCPMaxAge {
		u.MCPSessions = cached
		return u
	}
	if m, err := store.BrainMCPSessionsSince(ctx, db, since); err == nil {
		u.MCPSessions = m
		e.mu.Lock()
		e.mcp, e.mcpAt = m, now
		e.mu.Unlock()
	}
	return u
}
