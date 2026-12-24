package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// start_teammate (ADR-131): a session in a project with a Team starts a
// teammate for that teammate's part. The daemon decides whether it may
// (POST /v1/team/start): only an agent on this project's team, never the
// caller's own, in the caller's folder and permission mode, one level deep
// (a teammate cannot start another) and a few at once. Caprock starts the
// teammate, so it is a session Caprock owns like any other; nothing is typed
// into a process it did not start (rule 7), and nothing leaves the computer.

// teammateTaskMax mirrors projteam.TaskMax, checked again by the daemon.
const teammateTaskMax = 8 << 10

func (t *tools) teamTools() []Tool {
	return []Tool{
		{
			Name:  "start_teammate",
			Title: "Start a teammate for its part",
			Description: "Start a teammate from this project's Team — the agents the user put on the project's page in Caprock, each responsible for a part — and give it its part of the work. " +
				"Use it when your start context or task lists a team and part of the work is a teammate's: you do your part, the teammate does its own. " +
				"agent is the teammate's agent as the team lists it (claude, codex, opencode, gemini, grok, hermes, cursor); it must be on this project's team and not your own. " +
				"Caprock starts it in this folder, in your permission mode, named for its part, with the team and your session id so it reports back to you with tell_session; its messages reach you at your next step, and inbox reads them. " +
				"Each teammate once: to give a running teammate more, use tell_session with its session id. A teammate cannot start another, and a few run at once at most. " +
				"The answer is the new session's id and name.",
			Schema: obj(map[string]any{
				"agent": str("The teammate's agent id, as the team lists it: claude, codex, opencode, gemini, grok, hermes or cursor."),
				"task":  str(fmt.Sprintf("Its part, at most %d KB, self-contained: what to do, where in this folder, and what done looks like. It does not see your conversation.", teammateTaskMax>>10)),
			}, "agent", "task"),
			Writes: true,
			Call:   t.startTeammate,
		},
	}
}

func (t *tools) startTeammate(ctx context.Context, args json.RawMessage) (any, error) {
	var a struct {
		Agent string `json:"agent"`
		Task  string `json:"task"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	id, err := t.self(ctx)
	if err != nil {
		return nil, err
	}
	a.Agent, a.Task = strings.ToLower(strings.TrimSpace(a.Agent)), strings.TrimSpace(a.Task)
	if a.Agent == "" || a.Task == "" {
		return nil, errors.New("agent and task are required")
	}
	if len(a.Task) > teammateTaskMax {
		return nil, fmt.Errorf("task is over %d KB: say less, or point at a file", teammateTaskMax>>10)
	}
	if id == "" {
		return nil, errNoSelf
	}
	var out map[string]any
	if err := t.c.post(ctx, "/v1/team/start", map[string]string{"from": id, "agent": a.Agent, "task": a.Task}, &out); err != nil {
		return nil, err
	}
	res := map[string]any{}
	for _, k := range []string{"session_id", "agent", "name"} {
		if v, ok := out[k]; ok {
			res[k] = v
		}
	}
	res["note"] = "Started in this folder with its part and the team. It reports back to you with tell_session; give it more with tell_session to its session id."
	return res, nil
}
