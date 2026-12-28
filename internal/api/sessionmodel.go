package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"

	"github.com/dspv/caprock/internal/agents"
)

// The model and effort of a running session, changed from Caprock (ADR-135;
// contract in 03-contracts.md § Model of a running session).

// SessionModel is the answer to POST /v1/agents/{id}/model: what the agent
// says the session runs on now.
type SessionModel struct {
	SessionID string `json:"session_id"`
	// Model is the name with its version, "Sonnet 5.6" or "GPT-6.1-Sol".
	Model string `json:"model"`
	// Effort is absent when the model takes none.
	Effort string `json:"effort,omitempty"`
}

// modelSwitcher is the optional half of AgentController that changes an
// owned session's model. Errors are *ModeError where the client can act.
type modelSwitcher interface {
	SetSessionModel(ctx context.Context, sessionID, model, effort string) (SessionModel, error)
}

// modelName is a model as a session's own menu may name it.
var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)

// handleSetSessionModel is POST /v1/agents/{id}/model {"model"?, "effort"?}.
func (s *Server) handleSetSessionModel(w http.ResponseWriter, r *http.Request) {
	if !s.requireAgents(w) {
		return
	}
	ms, ok := s.d.Agents.(modelSwitcher)
	if !ok {
		s.failCode(w, http.StatusNotImplemented, errors.New("this daemon cannot change a session's model"))
		return
	}
	var body struct {
		Model  string `json:"model"`
		Effort string `json:"effort"`
	}
	err := json.NewDecoder(io.LimitReader(r.Body, 1<<12)).Decode(&body)
	// Which models there are is the agent's: the switcher checks the name.
	if err != nil || (body.Model == "" && body.Effort == "") || (body.Model != "" && !modelName.MatchString(body.Model)) || !agents.ValidEffort(agents.AgentClaude, body.Effort) {
		http.Error(w, `body must be {"model"?: "<fable, opus, sonnet or haiku, or a Codex model id>", "effort"?: "low"|"medium"|"high"|"xhigh"|"max"}, one of them at least`, http.StatusBadRequest)
		return
	}
	v, err := ms.SetSessionModel(r.Context(), r.PathValue("id"), body.Model, body.Effort)
	if err != nil {
		var me *ModeError
		if errors.As(err, &me) {
			writeJSON(w, me.Status, map[string]string{"error": me.Msg, "code": me.Code})
			return
		}
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, v)
}
