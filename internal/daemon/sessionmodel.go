package daemon

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/api"
)

// SetSessionModel is POST /v1/agents/{id}/model (ADR-135): an owned Claude
// Code or Codex session put on another model or effort through its own
// /model menu, for that session only (agents/modelswitch.go, codexmodel.go). A running turn is no
// obstacle, a prompt or a question on the screen is. The session's queue is
// held meanwhile, so no waiting message is typed into the menu.
func (a *agentAdapter) SetSessionModel(ctx context.Context, id, model, effort string) (api.SessionModel, error) {
	ag, ok := a.m.Get(id)
	if !ok || a.m.IsShell(id) {
		return api.SessionModel{}, modeErr(http.StatusConflict, "not_owned",
			"Caprock did not start this session, so its model changes only in its own terminal (/model).", "")
	}
	switch ag.Kind {
	case "", agents.AgentClaude:
		family := agents.ModelFamily(model)
		if model != "" && family == "" {
			return api.SessionModel{}, modeErr(http.StatusBadRequest, "model",
				"model is fable, opus, sonnet or haiku for a Claude Code session.", "")
		}
		model = family
	case agents.AgentCodex:
	default:
		return api.SessionModel{}, modeErr(http.StatusUnprocessableEntity, "unsupported",
			"Caprock changes the model of Claude Code and Codex sessions only.", "")
	}
	if q := a.d.queue; q != nil {
		defer q.lock(q.resolve(id))()
		switch w, _ := q.waiting(ctx, ag); w {
		case api.WaitingPermission, api.WaitingQuestion:
			return api.SessionModel{}, modeErr(http.StatusConflict, "prompt", "The session is asking something; answer it first.", "")
		}
	}
	// Once a key is typed the menu must be seen through, page closed or not.
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	got, err := a.m.SwitchModel(sctx, id, model, effort)
	if err != nil {
		code, status := "stuck", http.StatusUnprocessableEntity
		switch {
		case errors.Is(err, agents.ErrModeMenu):
			code, status = "prompt", http.StatusConflict
		case errors.Is(err, agents.ErrModelDraft):
			code, status = "draft", http.StatusConflict
		case errors.Is(err, agents.ErrModelMissing), errors.Is(err, agents.ErrModelEffort):
			code = "unavailable"
		case errors.Is(err, agents.ErrModelOld):
			code = "old"
		}
		return api.SessionModel{}, modeErr(status, code, err.Error(), "")
	}
	a.d.log.Info("switched an owned session's model", "component", "daemon", "session_id", id, "model", got.Label, "effort", got.Effort)
	return api.SessionModel{SessionID: id, Model: got.Label, Effort: got.Effort}, nil
}
