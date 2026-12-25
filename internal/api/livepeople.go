package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/liveshare"
	"github.com/dspv/caprock/internal/redact"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/teamapi"
)

// Correcting a shared session and handing it over (ADR-132, phases 2 and 3):
// the owner's routes, loopback only like the rest of live links, and
// liveshare.Hands, what a person with a right can do to a session. It goes
// through the same queue and permission code as the owner's own phone.

func (s *Server) liveBody(w http.ResponseWriter, r *http.Request, v any, want string) bool {
	if !s.liveShareGuard(w, r) {
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(v); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New("expected "+want))
		return false
	}
	return true
}

func (s *Server) liveAnswer(w http.ResponseWriter, sh liveshare.Share, err error) {
	if err != nil {
		s.liveShareErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sh)
}

// PUT /v1/live-shares/{id}/viewers/{viewer}/right {right}
func (s *Server) handleLiveRight(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Right string `json:"right"`
	}
	if !s.liveBody(w, r, &b, "{right}") {
		return
	}
	sh, err := s.d.LiveShare.SetRight(r.PathValue("id"), r.PathValue("viewer"), b.Right)
	s.liveAnswer(w, sh, err)
}

// PUT /v1/live-shares/{id}/driver {viewer}: "" takes the place back.
func (s *Server) handleLiveDriver(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Viewer string `json:"viewer"`
	}
	if !s.liveBody(w, r, &b, "{viewer}") {
		return
	}
	sh, err := s.d.LiveShare.SetDriver(r.PathValue("id"), b.Viewer)
	s.liveAnswer(w, sh, err)
}

// POST /v1/live-shares/{id}/suggestions/{suggestion} {send}
func (s *Server) handleLiveSuggestion(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Send bool `json:"send"`
	}
	if !s.liveBody(w, r, &b, "{send}") {
		return
	}
	sh, err := s.d.LiveShare.Decide(r.Context(), r.PathValue("id"), r.PathValue("suggestion"), b.Send)
	s.liveAnswer(w, sh, err)
}

// GET /v1/sessions/{id}/live-log: who did what by a live link, newest first.
func (s *Server) handleLiveLog(w http.ResponseWriter, r *http.Request) {
	if !s.liveShareGuard(w, r) {
		return
	}
	es, err := store.LiveShareLog(r.Context(), s.d.Store.DB(), r.PathValue("id"), 500)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": es})
}

var liveLinkKey = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// POST /v1/team/live-pass {link} → {url}: the link a teammate sent, with this
// team's word for who opens it. The page is always the one this computer's
// own links open, never the pasted link's: a pass is not handed to a page
// somebody else chose.
func (s *Server) handleTeamLivePass(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("a team pass is asked for from this computer"))
		return
	}
	c, ok := s.teamCtl(w)
	if !ok {
		return
	}
	if c.Joined() == "" {
		s.teamFail(w, team.ErrNotEnrolled)
		return
	}
	var b struct {
		Link string `json:"link"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&b); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New("expected {link}"))
		return
	}
	_, frag, _ := strings.Cut(strings.TrimSpace(b.Link), "#/watch?")
	q, err := url.ParseQuery(frag)
	if err != nil || !liveLinkKey.MatchString(q.Get("h")) || !liveLinkKey.MatchString(q.Get("k")) || !liveLinkKey.MatchString(q.Get("s")) || q.Get("r") == "" {
		s.failCode(w, http.StatusBadRequest, errors.New("that is not a whole live link: copy all of it"))
		return
	}
	if s.d.LiveShare == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("this build has no live links"))
		return
	}
	pass, err := c.Pass(r.Context(), teamapi.LinkFingerprint(q.Get("h"), q.Get("k")))
	if err != nil {
		s.failCode(w, http.StatusBadGateway, err)
		return
	}
	out := url.Values{}
	for _, k := range []string{"r", "h", "k", "s"} {
		out.Set(k, q.Get(k))
	}
	out.Set("p", pass)
	writeJSON(w, http.StatusOK, map[string]string{"url": s.d.LiveShare.Page() + "/#/watch?" + out.Encode()})
}

// shownWhole says a question's text reaches a viewer complete: nothing
// redacted, nothing cut, by us or by the hook that reported it.
func shownWhole(detail string) bool {
	t := strings.TrimSpace(detail)
	return t != "" && !strings.HasSuffix(t, "…") && len([]rune(t)) <= shareDetailMax && redact.String(t) == t && !reminderPart.MatchString(t)
}

// LiveLogText is a text as the live links' log keeps it.
func LiveLogText(t string) string { return shareText(t, shareDetailMax) }

// viaLive marks a prompt that came from somebody on a live link.
const viaLive = "live"

// LiveCanType implements liveshare.Hands: only a session whose terminal this
// daemon holds (rule 7), and never a shell.
func (s *Server) LiveCanType(id string) bool {
	if s.d.Agents == nil || s.d.Queue == nil || !s.d.Agents.Holds(id) {
		return false
	}
	return s.d.Shells == nil || !s.d.Shells.IsShell(id)
}

// LiveSay implements liveshare.Hands. The name goes in front of the words:
// the agent, the transcript and everybody reading it see who wrote them. It
// also means no message from a link is ever a slash command or a "!" shell
// line, which must be a prompt's first character.
func (s *Server) LiveSay(ctx context.Context, id, name, text string) (int64, error) {
	if !s.LiveCanType(id) {
		return 0, liveshare.ErrCantType
	}
	text, err := cleanMessage(fmt.Sprintf("[%s, by live link] %s", name, text))
	if err != nil {
		return 0, err
	}
	send := s.d.Queue.Send
	if q, ok := s.d.Queue.(interface {
		SendVia(ctx context.Context, id, text, via string) (SendResult, error)
	}); ok {
		send = func(ctx context.Context, id, text string) (SendResult, error) {
			return q.SendVia(ctx, id, text, viaLive)
		}
	}
	res, err := send(ctx, id, text)
	if err != nil || res.Queued == nil {
		return 0, err
	}
	return res.Queued.ID, nil
}

// LiveWithdraw implements liveshare.Hands.
func (s *Server) LiveWithdraw(ctx context.Context, id string, queued int64) error {
	if s.d.Queue == nil {
		return nil
	}
	_, err := s.d.Queue.Cancel(ctx, id, queued)
	return err
}

// LiveAnswer implements liveshare.Hands: Yes once, or No. "Don't ask again"
// is the owner's alone.
func (s *Server) LiveAnswer(_ context.Context, id, prompt string, allow bool) error {
	pm, ok := s.d.Agents.(permissioner)
	if !ok || !s.LiveCanType(id) {
		return liveshare.ErrCantType
	}
	choice := agents.PermissionDeny
	if allow {
		choice = agents.PermissionAllow
	}
	return pm.AnswerPermission(id, prompt, string(choice))
}
