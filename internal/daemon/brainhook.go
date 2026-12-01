package daemon

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/hookd"
	"github.com/dspv/caprock/internal/store"
)

// 2nd Brain for every agent (ADR-115). Claude Code asks its SessionStart
// and UserPromptSubmit hooks (handoff.go, recall.go); Cursor its
// sessionStart (cursorPreamble). This answers the other agents whose own
// hooks can add context: Gemini CLI's SessionStart and BeforeAgent, from
// the settings file Caprock gives a Gemini session it starts
// (geminisettings.go). The answer is the same preamble and the same recall
// as Claude Code's, in the agent's own reply shape. Nothing is recorded as
// an event: these sessions are observed their own way (Gemini's
// telemetry), and a second copy of every prompt would show it twice.

// brainHookPayload is the part of an agent's hook input read here: the
// fields Gemini CLI documents for every hook (geminicli.com/docs/hooks/
// reference, read 2026-11-29), which are Claude Code's names.
type brainHookPayload struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Event     string `json:"hook_event_name"`
	Prompt    string `json:"prompt"`
	Source    string `json:"source"`
}

// brainHook serves POST /v1/hook/brain/{agent}.
type brainHook struct {
	d     *Daemon
	token string
}

func (h *brainHook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Get("Authorization")
	got, ok := strings.CutPrefix(auth, "Bearer ")
	if h.token == "" || !ok || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(got)), []byte(h.token)) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, hookd.MaxBody))
	if err != nil {
		http.Error(w, "read body", http.StatusBadRequest)
		return
	}
	var p brainHookPayload
	if json.Unmarshal(body, &p) != nil {
		http.Error(w, "bad payload", http.StatusBadRequest)
		return
	}
	reply := h.d.brainHookReply(r.Context(), r.PathValue("agent"), p)
	if len(reply) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(reply)
}

// brainHookReply is one agent hook's answer, nil for nothing to say.
func (d *Daemon) brainHookReply(ctx context.Context, agent string, p brainHookPayload) []byte {
	if agent != agents.AgentGemini || p.SessionID == "" {
		return nil
	}
	text := ""
	switch p.Event {
	case "SessionStart":
		// Gemini's sources are startup, resume and clear: a resume has its
		// conversation, /clear lost the preamble with the rest.
		if p.Source == "startup" || p.Source == "clear" || p.Source == "" {
			text = d.startContext(ctx, p.SessionID, p.Cwd)
		}
	case "BeforeAgent":
		text = d.recallText(ctx, hookd.Payload{SessionID: p.SessionID, Cwd: p.Cwd, Prompt: p.Prompt})
	}
	if text == "" {
		return nil
	}
	return additionalContextReply(p.Event, text)
}

// additionalContextReply is {"hookSpecificOutput": {hookEventName,
// additionalContext}}, the shape Claude Code and Gemini CLI both read
// (Gemini: packages/core/src/hooks/types.ts names hookEventName).
func additionalContextReply(event, text string) []byte {
	b, err := json.Marshal(map[string]any{
		"hookSpecificOutput": map[string]any{"hookEventName": event, "additionalContext": text},
	})
	if err != nil {
		return nil
	}
	return b
}

// startPreamble is the 2nd Brain preamble for a session opening in cwd, by
// the handoff's rules for it: Memory between sessions on, a folder that is
// somebody's project, not a scheduled job's session. "" otherwise.
func (d *Daemon) startPreamble(ctx context.Context, sessionID, cwd string) string {
	if d.store == nil || d.sessionPreamble() == "" || store.NotAProject(cwd) {
		return ""
	}
	if sessionID != "" {
		if auto, err := store.BrainAutomation(ctx, d.store.DB(), sessionID); err != nil || auto {
			return ""
		}
	}
	return store.BrainPreamble
}

// startContext is what a hook-driven agent other than Claude Code is given
// at session start: 2nd Brain's preamble and, in a team, its rules.
func (d *Daemon) startContext(ctx context.Context, sessionID, cwd string) string {
	return joinContext(d.startPreamble(ctx, sessionID, cwd), d.teamRules(ctx, sessionID, cwd))
}
