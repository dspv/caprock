package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/narrate"
	"github.com/dspv/caprock/internal/store"
)

// A question dialog (AskUserQuestion) answered from its card in the
// session's chat (ADR-096, re-homed from Jarvis V2's card onto the chat on
// 2026-12-07; .ai/03-contracts.md § Answer a question).

// questionAnswerer is the optional half of AgentController that presses an
// option in an owned session's question dialog (agents.AnswerQuestion).
type questionAnswerer interface {
	AnswerQuestion(sessionID string, input json.RawMessage, option int, text string) error
}

// Why an answer was refused. Nothing was typed in any of them.
var (
	// errAnswerNotStarted: Caprock did not start the session, or does not
	// hold its terminal (rule 7). 403.
	errAnswerNotStarted = errors.New("caprock did not start this session, so it cannot answer it")
	// errAnswerGone: the session is not showing that question now. 409.
	errAnswerGone = errors.New("that question is no longer on the screen")
	// errAnswerNotAnswerable: the question has to be answered in the
	// terminal (several questions, a multi-select, not Claude Code). 422.
	errAnswerNotAnswerable = errors.New("this question has to be answered in the terminal")
)

// answerQuestion answers the question dialog session id is waiting on:
// option (0-based) when text is empty, else text typed on its Other row.
// Only a Claude Code session Caprock started and holds, only while the
// session waits on that dialog and it is on its screen; otherwise nothing is
// typed and the error says why.
func (s *Server) answerQuestion(ctx context.Context, id string, option int, text string) error {
	qa, ok := s.d.Agents.(questionAnswerer)
	if s.d.Agents == nil || !ok {
		return errAnswerNotStarted
	}
	db := s.d.Store.DB()
	sess, err := store.GetSession(ctx, db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return errAnswerNotStarted
	}
	if err != nil {
		return err
	}
	if !sess.Owned || !s.d.Agents.Holds(id) {
		return errAnswerNotStarted
	}
	gen, err := store.ReadEventsGen(ctx, db, id)
	if err != nil {
		return err
	}
	sum, last, err := s.summarizeAt(ctx, sess, s.recent.entry(id, gen))
	if err != nil {
		return err
	}
	act := sum.Activity
	prompt, has := lastPrompt(last)
	if act.Health != narrate.HealthWaiting || act.Need == nil || act.Need.Reason != narrate.NeedQuestion || !has || prompt.Tool != "AskUserQuestion" {
		return errAnswerGone
	}
	input := toolInputOf(prompt.Payload)
	if d, ok := agents.ParseQuestion(input); !ok || !d.Answerable() ||
		firstNonEmpty(sess.Agent, agents.AgentClaude) != agents.AgentClaude {
		return errAnswerNotAnswerable
	}
	err = qa.AnswerQuestion(id, input, option, text)
	switch {
	case errors.Is(err, agents.ErrNotOwned):
		return errAnswerNotStarted
	case errors.Is(err, agents.ErrQuestionGone):
		return errAnswerGone
	case errors.Is(err, agents.ErrQuestionNotAnswerable):
		return errAnswerNotAnswerable
	}
	return err
}

// handleAnswerQuestion is POST /v1/agents/{id}/answer {"option": <0-based>}
// or {"text": "…"}: it presses the option in the question dialog the session
// waits on, or types the text on its Other row, as a permission button
// answers a permission prompt (ADR-035). 204 once the keys are typed; 400
// for a body naming neither or both; 403 for a session Caprock did not start; 409
// when that dialog is no longer on the screen (or the option is not one it
// has); 422 for a dialog a tap cannot answer. Nothing is typed on an error.
func (s *Server) handleAnswerQuestion(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Option *int   `json:"option"`
		Text   string `json:"text"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&body); err != nil ||
		(body.Option == nil) == (body.Text == "") || (body.Option != nil && *body.Option < 0) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": `body must be {"option": <0-based>} or {"text": "…"}`})
		return
	}
	opt := 0
	if body.Option != nil {
		opt = *body.Option
	}
	err := s.answerQuestion(r.Context(), r.PathValue("id"), opt, body.Text)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, errAnswerNotStarted):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
	case errors.Is(err, errAnswerGone):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, errAnswerNotAnswerable):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
	default:
		// "no such option" from the key table, or a write that failed.
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	}
}
