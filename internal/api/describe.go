package api

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/dspv/caprock/internal/store"
)

// A session's description is what tells one card from the next (FB-035). An
// ended card used to carry the project, a short id and the last narrated state
// — "ended" or "waiting for you" on nearly every one — so a list of them was a
// list of identical rows.
//
// A name the user gave the session (renamed from its tab or sidebar row) comes
// first. Then the agent's own name for the session: Claude Code's ai-title is
// the name its /resume picker shows, so it is the name the user already knows
// the session by. Without one, the first prompt that says something.
const (
	descriptionMaxRunes = 120
	// minPromptRunes drops the prompts that name nothing: "so", "say ok",
	// "check". A session that opened with one of those usually said what it
	// was about in the next.
	minPromptRunes = 12
	promptsScanned = 8
)

// DescriptionSource says where a description came from.
const (
	DescriptionName   = "name"
	DescriptionTitle  = "title"
	DescriptionPrompt = "prompt"
)

// Describe is a session's name as Now shows it, for a caller outside the API:
// the phone alerts name a session the way its card does.
func Describe(ctx context.Context, q store.Querier, sess store.Session) string {
	text, _ := describe(ctx, q, sess)
	return text
}

func describe(ctx context.Context, q store.Querier, sess store.Session) (text, source string) {
	return describeWith(sess, func() (string, error) {
		prompts, err := store.FirstPrompts(ctx, q, sess.SessionID, promptsScanned)
		return promptLine(sess.Prompt, prompts), err
	})
}

// describeWith is describe with the line its first prompts give (promptLine)
// worked out by the caller, and only when no name or title decides it: the
// sessions list keeps that line per session (recentcache.go).
func describeWith(sess store.Session, fromPrompts func() (string, error)) (text, source string) {
	// A name the user gave it outranks everything the agent said.
	if n := clipLine(sess.Name); n != "" {
		return n, DescriptionName
	}
	if t := clipLine(sess.Title); t != "" {
		return t, DescriptionTitle
	}
	if line, err := fromPrompts(); err == nil && line != "" {
		return line, DescriptionPrompt
	}
	return "", ""
}

// promptLine is the first prompt that says something, as one line; "" when
// none does. own is the prompt stored on the session itself: an agent whose
// prompts are not events (Codex) has its first one there.
//
// It looks for file paths in whole prompts, which run to tens of kilobytes,
// so a list of sessions must not work it out again on every request.
func promptLine(own string, prompts []string) string {
	line := func(p string) string {
		// A dropped file's path is its name (filenames.go): before the
		// clip, so the name and the words survive it. A prompt that is only
		// dropped files names nothing, as a bare path never did.
		if onlyFilePaths(p) {
			return ""
		}
		if q := pathsAsNames(p); substantivePrompt(q) {
			return clipLine(q)
		}
		return ""
	}
	if l := line(own); l != "" {
		return l
	}
	for _, p := range prompts {
		if l := line(p); l != "" {
			return l
		}
	}
	return ""
}

// substantivePrompt rejects what Claude Code records as a prompt without the
// user having said anything: the wrappers it puts around slash commands,
// notifications and reminders (all start with a tag), a bare pasted path, and
// one-word nudges.
func substantivePrompt(p string) bool {
	p = strings.TrimSpace(p)
	if p == "" || strings.HasPrefix(p, "<") || strings.HasPrefix(p, "[Image") {
		return false
	}
	if !strings.ContainsAny(p, " \t\n") && (strings.HasPrefix(p, "/") || strings.HasPrefix(p, "~") || strings.HasPrefix(p, `"/`)) {
		return false
	}
	return utf8.RuneCountInString(p) >= minPromptRunes
}

// clipLine is the first non-empty line, whitespace collapsed, cut on a rune
// boundary with an ellipsis.
func clipLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) <= descriptionMaxRunes {
			return line
		}
		r := []rune(line)
		return strings.TrimSpace(string(r[:descriptionMaxRunes-1])) + "…"
	}
	return ""
}
