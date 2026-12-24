package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/liveshare"
	"github.com/dspv/caprock/internal/narrate"
	"github.com/dspv/caprock/internal/redact"
	"github.com/dspv/caprock/internal/store"
)

// A session shown live to other people by a link (ADR-131,
// internal/liveshare, .ai/30-share-live.md). Two halves:
//
//   - the owner's routes, loopback-only in the handler and by being on no
//     device's allowlist: a link hands a session to somebody else, which is
//     decided at the machine, never from a phone or another computer;
//   - liveshare.Source, what a viewer sees of a session. Everything these two
//     methods return leaves the machine, so each field is chosen here and
//     every word goes through shareText.

func (s *Server) liveShareGuard(w http.ResponseWriter, r *http.Request) bool {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("a session is shared from the machine it runs on"))
		return false
	}
	if s.d.LiveShare == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("this build cannot share a session live"))
		return false
	}
	return true
}

func (s *Server) handleLiveShares(w http.ResponseWriter, r *http.Request) {
	if !s.liveShareGuard(w, r) {
		return
	}
	list := s.d.LiveShare.List()
	for i := range list {
		if st, err := s.LiveState(r.Context(), list[i].SessionID, true); err == nil {
			list[i].Title = st.Title
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"shares": list})
}

func (s *Server) handleStartLiveShare(w http.ResponseWriter, r *http.Request) {
	if !s.liveShareGuard(w, r) {
		return
	}
	var req liveshare.Request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New("expected {hours, cost, history}"))
		return
	}
	sh, err := s.d.LiveShare.Create(r.Context(), r.PathValue("id"), req)
	if err != nil {
		s.liveShareErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sh)
}

func (s *Server) handleStopLiveShare(w http.ResponseWriter, r *http.Request) {
	if !s.liveShareGuard(w, r) {
		return
	}
	if err := s.d.LiveShare.End(r.PathValue("id")); err != nil {
		s.liveShareErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRemoveLiveViewer(w http.ResponseWriter, r *http.Request) {
	if !s.liveShareGuard(w, r) {
		return
	}
	sh, err := s.d.LiveShare.RemoveViewer(r.PathValue("id"), r.PathValue("viewer"))
	if err != nil {
		s.liveShareErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sh)
}

func (s *Server) liveShareErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, liveshare.ErrNoSession), errors.Is(err, liveshare.ErrNotFound):
		s.failCode(w, http.StatusNotFound, err)
	case errors.Is(err, liveshare.ErrExists), errors.Is(err, liveshare.ErrTooMany):
		s.failCode(w, http.StatusConflict, err)
	case errors.Is(err, liveshare.ErrNoTeam), errors.Is(err, liveshare.ErrNotMember), errors.Is(err, liveshare.ErrCantType),
		errors.Is(err, liveshare.ErrNoControl), errors.Is(err, ErrNotOwned), errors.Is(err, ErrQueueFull):
		s.failCode(w, http.StatusConflict, err)
	case errors.Is(err, liveshare.ErrHours), errors.Is(err, liveshare.ErrRight):
		s.failCode(w, http.StatusBadRequest, err)
	case errors.Is(err, liveshare.ErrClosed):
		s.failCode(w, http.StatusServiceUnavailable, err)
	default:
		s.fail(w, err)
	}
}

// Longest texts a viewer is sent, in runes.
const (
	shareMessageMax = event.MaxAssistantText
	shareLineMax    = 300
	shareDetailMax  = 600
)

// LiveState implements liveshare.Source.
func (s *Server) LiveState(ctx context.Context, id string, history bool) (liveshare.State, error) {
	sess, err := store.GetSession(ctx, s.d.Store.DB(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return liveshare.State{}, liveshare.ErrNoSession
		}
		return liveshare.State{}, err
	}
	sum, _, err := s.summarize(ctx, sess)
	if err != nil {
		return liveshare.State{}, err
	}
	act := sum.Activity
	st := liveshare.State{
		Project: shareText(sum.Project, shareLineMax), Agent: sum.Agent, Model: sum.ModelDisplay,
		Health: act.Health, Phrase: shareText(act.Phrase, shareLineMax),
	}
	if st.Model == "" {
		st.Model = sum.Model
	}
	// Without the earlier conversation the title is only the name the owner
	// gave: any other is taken from what was said.
	st.Title = sum.Name
	if st.Title == "" && history {
		st.Title = sum.Description
	}
	if st.Title == "" {
		st.Title = sum.Project
	}
	st.Title = shareText(st.Title, shareLineMax)
	if n := act.Need; n != nil && act.Health == narrate.HealthWaiting {
		st.Waiting = &liveshare.Waiting{Reason: n.Reason}
		// The text is a line of the last message, which is only shown when
		// the conversation before the link is.
		if history || !n.Guess {
			st.Waiting.Detail = shareText(n.Text, shareDetailMax)
		}
	}
	if pm, ok := s.d.Agents.(permissioner); ok && s.d.Agents != nil {
		if p, ok := pm.Permission(id); ok {
			if q, ok := p.(*agents.Permission); ok && q != nil {
				st.Waiting = &liveshare.Waiting{Reason: narrate.NeedPermission, Tool: shareText(q.Tool, shareLineMax), Detail: shareText(q.Detail, shareDetailMax)}
				// Nobody answers from afar one of several questions, or one
				// read off the screen: which it is would be a guess.
				if q.Queued == 0 && len(q.Waiting) == 0 && !q.FromScreen {
					st.Waiting.Prompt, st.Waiting.Whole = q.ID, shownWhole(q.Detail)
				}
			}
		}
	}
	cost := sum.Stats.CostUSD
	st.CostUSD = &cost
	return st, nil
}

// shareKinds are the events a viewer is shown something of. A tool's result
// (tool.post) is not one of them: files, environments and query answers are
// where secrets are, in shapes redaction cannot know.
var shareKinds = []string{string(event.KindTurnUser), string(event.KindTurnAssistant), string(event.KindToolPre)}

// LiveMessages implements liveshare.Source. A stretch of nothing but turns a
// viewer is not shown is read past, so a page that says there is more always
// holds the message to ask from.
func (s *Server) LiveMessages(ctx context.Context, id string, before int64, n int) ([]liveshare.Message, bool, error) {
	f := store.EventFilter{MainOnly: true, Kinds: shareKinds}
	for {
		evs, err := store.EventsBeforeFiltered(ctx, s.d.Store.DB(), id, before, n+1, f)
		if err != nil {
			return nil, false, err
		}
		more := len(evs) > n
		if more {
			evs = evs[len(evs)-n:]
		}
		out := make([]liveshare.Message, 0, len(evs))
		for _, ev := range evs {
			if msg, ok := shareMessage(ev); ok {
				out = append(out, msg)
			}
		}
		if len(out) > 0 || !more {
			return out, more, nil
		}
		before = evs[0].ID
	}
}

// harnessTurn matches a user turn Claude Code wrote for itself, not the user
// (ui/src/lib/chat.ts HARNESS): reminders, a command's output, a background
// task's notice. They hold whatever a command printed, so a viewer never
// gets one.
var (
	harnessTurn  = regexp.MustCompile(`^\s*<(task-notification|system-reminder|local-command-[a-z]+|command-[a-z]+|bash-[a-z]+)>`)
	reminderPart = regexp.MustCompile(`(?s)<system-reminder>.*?(</system-reminder>|$)`)
)

func shareMessage(ev event.Event) (liveshare.Message, bool) {
	msg := liveshare.Message{ID: ev.ID, At: ev.Ts}
	var p struct {
		Prompt    string `json:"prompt"`
		Text      string `json:"text"`
		ToolInput struct {
			Questions []struct {
				Question string `json:"question"`
			} `json:"questions"`
		} `json:"tool_input"`
	}
	_ = json.Unmarshal(ev.Payload, &p)
	switch ev.Kind {
	case event.KindTurnUser:
		text := p.Prompt
		if text == "" {
			text = p.Text
		}
		if harnessTurn.MatchString(text) {
			return msg, false
		}
		msg.Kind, msg.Text = "user", shareText(text, shareMessageMax)
	case event.KindTurnAssistant:
		msg.Kind, msg.Text = "assistant", shareText(p.Text, shareMessageMax)
	case event.KindToolPre:
		line := narrate.Phrase(ev.Tool, ev.Payload)
		if qs := p.ToolInput.Questions; ev.Tool == "AskUserQuestion" && len(qs) > 0 {
			line = "asks: " + qs[0].Question
		}
		msg.Kind, msg.Text = "tool", shareText(line, shareLineMax)
	default:
		return msg, false
	}
	return msg, msg.Text != ""
}

// shareHome is the home folder as paths spell it, replaced by "~" in what a
// viewer reads: it names the person's account.
var shareHome = func() []string {
	h, err := os.UserHomeDir()
	if err != nil || len(h) < 4 {
		return nil
	}
	out := []string{h}
	if fwd := filepath.ToSlash(h); fwd != h {
		out = append(out, fwd)
	}
	return out
}()

// shareText is one text as it may leave the machine for a viewer: without
// what redaction knows for a secret, without the reminders Claude Code writes
// into a prompt, without the home folder's path, clipped.
// Redaction runs on the whole text first, so a key is never cut into two
// halves it does not recognise.
func shareText(t string, limit int) string {
	t = redact.String(reminderPart.ReplaceAllString(t, ""))
	for _, h := range shareHome {
		t = strings.ReplaceAll(t, h, "~")
	}
	t = strings.TrimSpace(t)
	if r := []rune(t); len(r) > limit {
		t = string(r[:limit]) + "…"
	}
	return t
}
