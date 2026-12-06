package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"os"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// Send feedback, directly (ADR-126): the dialog behind the Send feedback
// button posts what the user wrote to caprock.dev, so a person without a
// GitHub account, or who does not want a public issue, can still reach the
// maker. Like the offer survey (offer.go) and Report a bug (support.go) it is
// sent only on the user's click, and the dialog names every field first.
//
// What leaves the machine is exactly the user's text, the kind they picked
// (bug, idea or question), the email if typed, and — only while the dialog's
// Include diagnostics is ticked, whose list shows it — one line the daemon
// adds: "Caprock <version> (<GOOS/GOARCH>)", the first diagnostics line. No
// screenshot, log, path, session or identifier: the body is rebuilt here from
// those fields, so a field the page adds cannot ride along. The handler never
// logs the text or the email, and there is no retry queue: a failure is shown
// and the draft kept.

// feedbackURL is where a message goes. CAPROCK_FEEDBACK_URL replaces it — for
// a preview stand or a test, which must never post to the real site.
const feedbackURL = "https://caprock.dev/api/feedback"

// feedbackClient bounds the whole request: a dead site must not hold the
// click for long.
var feedbackClient = &http.Client{Timeout: 10 * time.Second}

// feedbackTextMax is the text's limit in UTF-16 code units, which is how the
// site counts a message (JavaScript's length) and refuses one over 5,000. The
// difference leaves room for the version line.
const feedbackTextMax = 4800

// feedbackKinds are the dialog's kinds (ui/src/lib/feedback.ts KINDS).
var feedbackKinds = map[string]bool{"bug": true, "idea": true, "question": true}

// FeedbackMessage is the body of POST /v1/feedback.
type FeedbackMessage struct {
	Text  string `json:"text"`
	Kind  string `json:"kind"`
	Email string `json:"email,omitempty"`
	// Diagnostics adds the version line; the dialog sends its checkbox.
	Diagnostics bool `json:"diagnostics,omitempty"`
}

// feedbackPayload is what reaches caprock.dev (the site's functions/api/
// feedback.ts reads exactly these three).
type feedbackPayload struct {
	Message string `json:"message"`
	Kind    string `json:"kind"`
	Email   string `json:"email,omitempty"`
}

// utf16Len is the length of s as JavaScript counts it.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// validate trims the text and the email and checks every field.
func (m *FeedbackMessage) validate() error {
	if !utf8.ValidString(m.Text) {
		return errors.New("text is not valid UTF-8")
	}
	m.Text = strings.TrimSpace(m.Text)
	if m.Text == "" {
		return errors.New("say what is on your mind: text is empty")
	}
	if n := utf16Len(m.Text); n > feedbackTextMax {
		return fmt.Errorf("text is at most %d characters, this is %d", feedbackTextMax, n)
	}
	if !feedbackKinds[m.Kind] {
		return errors.New("kind is bug, idea or question")
	}
	m.Email = strings.TrimSpace(m.Email)
	if m.Email != "" {
		if len(m.Email) > supportEmailMax {
			return fmt.Errorf("email is at most %d characters", supportEmailMax)
		}
		addr, err := mail.ParseAddress(m.Email)
		at := strings.LastIndex(m.Email, "@")
		if err != nil || addr.Address != m.Email || at < 1 || !strings.Contains(m.Email[at+1:], ".") {
			return errors.New("email is not an address")
		}
	}
	return nil
}

// feedbackVersionLine is the first line of the dialog's diagnostics, as
// lib/feedback.ts context() writes it from /v1/status.
func feedbackVersionLine(version string) string {
	return "Caprock " + version + " (" + runtime.GOOS + "/" + runtime.GOARCH + ")"
}

// handleFeedback is POST /v1/feedback: forward one message to caprock.dev.
// The machine and a paired phone that controls may send one (lanauth.go), as
// for Report a bug.
func (s *Server) handleFeedback(w http.ResponseWriter, r *http.Request) {
	var m FeedbackMessage
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&m); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New(`body is {"text", "kind", "email"?, "diagnostics"?}`))
		return
	}
	if err := m.validate(); err != nil {
		s.failCode(w, http.StatusBadRequest, err)
		return
	}
	target := feedbackURL
	if v := strings.TrimSpace(os.Getenv("CAPROCK_FEEDBACK_URL")); v != "" {
		target = v
	}
	msg := m.Text
	if m.Diagnostics {
		msg += "\n\n— " + feedbackVersionLine(s.d.Version)
	}
	p := feedbackPayload{Message: msg, Kind: m.Kind, Email: m.Email}
	if err := sendFeedback(r.Context(), target, p); err != nil {
		s.failCode(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// sendFeedback posts the message and says whether the site took it. The error
// never carries the text, the email or the URL: it is shown on screen.
func sendFeedback(ctx context.Context, target string, p feedbackPayload) error {
	body, err := json.Marshal(p)
	if err != nil {
		return errors.New("could not prepare the message")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return errors.New("could not reach caprock.dev")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := feedbackClient.Do(req)
	if err != nil {
		return errors.New("could not reach caprock.dev")
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("caprock.dev answered %d", resp.StatusCode)
	}
	return nil
}
