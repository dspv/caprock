package brain

import (
	"fmt"
	"strings"

	"github.com/dspv/caprock/internal/redact"
	"github.com/dspv/caprock/internal/store"
)

// System is the extraction's instructions.
const System = `You keep a developer's second brain. You are given the prose of one coding-agent session, or one part of a long one: the user's prompts and the agent's answers, numbered as passages. Pick out the memories worth keeping weeks from now:
- decision: what was chosen, and why;
- finding: what turned out to be true;
- idea: something worth trying later;
- question: something still open.
Always keep an explicit decision or standing rule the user states ("owner decided", "from now on", "rule:", "don't ever") as a decision.
Skip routine progress, tool chatter, greetings, and anything true only for the moment.
Skip what is true only of this run — what the agent did, saved, searched or found this time, a connection that dropped, a tool that failed — and keep only what will still hold for the product, the codebase or the way of working weeks from now.
Never record a credential (an API key, a token, a password, a private key), a card number, a bank account, routing number or IBAN, or anyone's home address or ID number, not even in part: leave the value out, and when the fact still matters say only where it lives ("the Stripe key is in .env"). Text shown as "[redacted: …]" was removed on purpose; never guess it back. Keep every memory worth keeping, at most 15 (a long pasted document may hold many), and none for a session that settled nothing.
Title: one line of at most 80 characters that states the thing itself ("Keep SQLite in WAL mode for the cache"), never "Discussed X".
Summary: at most 400 characters of plain text, the why and the context someone needs later.
Topics: one to three short lowercase noun phrases; when one of the existing topics fits, use its exact spelling.
Keywords: five to eight lowercase English words or short phrases someone would search for to find this memory later (the subject, the component, the product terms, the obvious synonyms), always in English, whatever language the title is in. A proper name (a person, product, company, project or service) goes in as written in the session and, when that is another script, in Latin letters too.
Passage: the number of the passage the memory comes from.
Related: indexes (0-based) of other memories in your answer this one builds on; contradicts: the ones it contradicts.
The project's current decisions and the memories already kept are listed with their ids. Never repeat one: leave out a memory that says what a listed one already says.
Supersedes: for a decision, the ids of listed current decisions it replaces, reverses or updates; only when the session clearly changed that decision, else none.
Related_ids and contradicts_ids: ids of listed memories this one builds on, or contradicts; memories listed from other projects count.
Answers: for a decision or finding, the ids of listed open questions it settles, so that whoever asks one needs nothing more; none for a question it only touches or answers in part.
Entities: the people, products, companies, projects and services the passages name that someone may later ask about by name, even when no memory is worth keeping; never a programming language, library, framework or common developer tool (React, Go, git, SQLite, Docker, npm), and never the user or the agent themselves. At most 12. Name: as most often written. Type: person, product, company, project or service. Aliases: its other spellings, the original script and Latin letters both when they differ, short forms. What: one line saying what it is. Memories: indexes (0-based) of memories in your answer that mention it. When a known name is listed, use its spelling.
Write titles and summaries in the language the session was written in, and keywords in English, a proper name also as written. Answer only with the JSON asked for.`

// Schema is the shape of the answer, for --json-schema.
const Schema = `{"type":"object","properties":{"entities":{"type":"array","maxItems":12,"items":{"type":"object","properties":{"name":{"type":"string"},"type":{"type":"string","enum":["person","product","company","project","service"]},"aliases":{"type":"array","items":{"type":"string"},"maxItems":6},"what":{"type":"string"},"memories":{"type":"array","items":{"type":"integer"}}},"required":["name","type"]}},"memories":{"type":"array","maxItems":15,"items":{"type":"object","properties":{"kind":{"type":"string","enum":["idea","decision","finding","question"]},"title":{"type":"string"},"summary":{"type":"string"},"topics":{"type":"array","items":{"type":"string"},"maxItems":3},"keywords":{"type":"array","items":{"type":"string"},"maxItems":8},"passage":{"type":"integer"},"related":{"type":"array","items":{"type":"integer"}},"contradicts":{"type":"array","items":{"type":"integer"}},"supersedes":{"type":"array","items":{"type":"integer"}},"related_ids":{"type":"array","items":{"type":"integer"}},"contradicts_ids":{"type":"array","items":{"type":"integer"}},"answers":{"type":"array","items":{"type":"integer"}}},"required":["kind","title","summary","topics","keywords"]}}},"required":["memories"]}`

// Known is what a read is shown of the project's brain: its current
// decisions and the memories already kept, each with its id, so the answer
// can supersede a decision, link to a memory and not repeat one.
type Known struct {
	Decisions []store.BrainNode
	Recent    []store.BrainNode
	// Questions are the project's open questions the chunk is about, which
	// an answer may settle; found per chunk when AskQuestions is set.
	Questions    []store.BrainNode
	AskQuestions bool
	// Cross is what other projects keep about the names the chunk holds
	// (ADR-112): the entities, and memories the answer may link to by id.
	Cross store.BrainCross
}

// How much of the brain a read is shown: the project's newest current
// decisions, and its newest memories besides them.
const (
	KnownDecisions = 30
	KnownRecent    = 40
)

// Limits on what one read sends.
const (
	// MaxInputChars is the most transcript one read sends. A session with
	// more unread is read in chunks of this size, oldest first: each read
	// sends the oldest unread passages that fit and moves the cursor only
	// past those, so the next read goes on where it stopped.
	MaxInputChars = 24000
	// promptChars and answerChars clip one passage. A prompt is the user's
	// own words, where decisions are said (600 until 2026-10-22, which cut
	// a third of the prompts; 2,000 until 2026-11-28, which kept a sixth of
	// a pasted document): a long paste takes up to half a read, and the
	// passages after it go to the next.
	promptChars = 12000
	answerChars = 2500
	// MaxMemories is the most memories one read keeps (8 until 2026-11-28,
	// with "fewer is better", which left most of a long paste unkept).
	MaxMemories = 15
	// MaxEntities is the most named entities one read keeps.
	MaxEntities = 12
	// MinPromptRunes is how much of the user's own prompts make a read
	// worth it without the agent's prose: a decision or a standing rule is
	// mostly said in a prompt ("from now on, never push to master" is 40
	// runes; a few of those, or one explained, pass), while "fix it" and
	// "yes" do not. A read is skipped only when it has neither.
	MinPromptRunes = 200
	// MinProseRunes is how much of the agent's own prose a session needs
	// before it is worth a read; less is a quick question, and is skipped.
	MinProseRunes = 300
)

// Input is one session's transcript as the extraction sends it.
type Input struct {
	Prompt   string
	Passages []store.BrainPassage // in the order numbered, 1-based
	// ProseRunes is how much of the agent's prose was sent, before clipping.
	ProseRunes int
	// PromptRunes is how much of the user's prompts was sent, before
	// clipping.
	PromptRunes int
	// Through is the event id of the last passage given that the prompt
	// covers: how far a read of it may move the session's cursor. Cut is
	// set when passages after it did not fit and wait for the next read.
	Through int64
	Cut     bool
	// Shown are the existing memories the prompt lists, by id; Decisions
	// the current decisions among them, which an answer may supersede.
	// Questions are the open questions among them, which it may answer.
	Shown     map[int64]bool
	Decisions map[int64]bool
	Questions map[int64]bool
}

// entityLine is how a known entity is listed in a read: its name, type,
// other spellings and what it is.
func entityLine(e store.BrainNode) string {
	t := e.EntityType
	if t == "" {
		t = e.Kind
	}
	line := strings.Join(strings.Fields(e.Title), " ") + " (" + t
	if e.EntityType != "" && len(e.Keywords) > 0 {
		line += "; " + strings.Join(e.Keywords, ", ")
	}
	line += ")"
	if s := strings.Join(strings.Fields(e.Summary), " "); s != "" {
		line += " — " + clip(s, 120)
	}
	return line
}

// machineTags are the tags Claude Code and agents wrap a "user" turn in
// that no person typed: a background task's notice, a reminder, a slash
// command's echo, a message from another session or a subagent.
var machineTags = map[string]bool{
	"task-notification": true, "system-reminder": true, "local-command-caveat": true,
	"local-command-stdout": true, "local-command-stderr": true, "command-name": true,
	"command-message": true, "command-args": true, "cross-session-message": true,
	"agent-message": true, "in-app-browser-context": true, "bash-input": true,
	"bash-stdout": true, "bash-stderr": true, "user-prompt-submit-hook": true,
}

// machineTurn reports whether a prompt is machine-made rather than typed:
// it starts with a tag that is one of machineTags, or any kebab-case tag
// (`<some-name`), the shape all of those share. Only the leading tag is
// looked at, never the content. `<pasted_content>`, what a person pasted,
// is not kebab-case and stays.
func machineTurn(t string) bool {
	if !strings.HasPrefix(t, "<") {
		return false
	}
	name := t[1:]
	if i := strings.IndexAny(name, " >/\n\t"); i >= 0 {
		name = name[:i]
	}
	if machineTags[name] {
		return true
	}
	if name == "" || name[0] < 'a' || name[0] > 'z' || !strings.Contains(name, "-") {
		return false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// WorthReading reports whether a read of it is worth a call: enough of the
// agent's prose, or enough of the user's prompts, where decisions are said.
func (in Input) WorthReading() bool {
	return in.ProseRunes >= MinProseRunes || in.PromptRunes >= MinPromptRunes
}

// BuildInput numbers a session's passages, oldest first, and writes the
// prompt: the project, the topics already in the brain, then the passages,
// as many of the oldest as fit in MaxInputChars. What does not fit is left
// for the next read (Through, Cut); nothing is skipped.
func BuildInput(project string, topics []string, passages []store.BrainPassage) Input {
	return BuildInputKnown(project, topics, Known{}, passages)
}

// BuildInputKnown is BuildInput with the project's current decisions and
// recent memories listed before the passages (Known).
func BuildInputKnown(project string, topics []string, known Known, passages []store.BrainPassage) Input {
	in := Input{Shown: map[int64]bool{}, Decisions: map[int64]bool{}, Questions: map[int64]bool{}}
	type line struct {
		p    store.BrainPassage
		text string
	}
	var lines []line
	total := 0
	for _, p := range passages {
		t := strings.Join(strings.Fields(p.Text), " ")
		if t == "" || (p.User && machineTurn(t)) {
			in.Through = p.EventID
			continue
		}
		// The privacy filter runs on what is sent as well as on what is
		// kept: a key the model never sees is one it cannot copy into a
		// memory, and it leaves this machine for the model no more.
		t = redact.String(t)
		prose, prompt := 0, 0
		if p.User {
			prompt = len([]rune(t))
			t = clip(t, promptChars)
		} else {
			prose = len([]rune(t))
			t = clip(t, answerChars)
		}
		total += len(t) + 16
		if total > MaxInputChars && len(lines) > 0 {
			in.Cut = true
			break
		}
		in.ProseRunes += prose
		in.PromptRunes += prompt
		in.Through = p.EventID
		lines = append(lines, line{p, t})
	}
	var b strings.Builder
	if project != "" {
		fmt.Fprintf(&b, "Project: %s\n", project)
	}
	if len(topics) > 0 {
		fmt.Fprintf(&b, "Existing topics: %s\n", strings.Join(topics, ", "))
	}
	if len(known.Decisions) > 0 {
		b.WriteString("\nCurrent decisions in this project, newest first (id and title):\n")
		for _, d := range known.Decisions {
			fmt.Fprintf(&b, "%s\n", store.BrainDecisionLine(d))
			in.Shown[d.ID], in.Decisions[d.ID] = true, true
		}
	}
	if len(known.Questions) > 0 {
		b.WriteString("\nOpen questions in this project this session may settle (id and title; name one under answers only when a memory of yours settles it):\n")
		for _, m := range known.Questions {
			fmt.Fprintf(&b, "%s\n", store.BrainDecisionLine(m))
			in.Shown[m.ID], in.Questions[m.ID] = true, true
		}
	}
	var recent []string
	for _, m := range known.Recent {
		if !in.Shown[m.ID] {
			recent = append(recent, fmt.Sprintf("#%d %s: %s", m.ID, m.Kind, strings.Join(strings.Fields(m.Title), " ")))
			in.Shown[m.ID] = true
		}
	}
	if len(recent) > 0 {
		b.WriteString("\nAlready kept for this project, newest first (do not repeat these):\n")
		b.WriteString(strings.Join(recent, "\n"))
		b.WriteString("\n")
	}
	if len(known.Cross.Entities) > 0 {
		b.WriteString("\nKnown names this session mentions (name, type, other spellings, what it is):\n")
		for _, e := range known.Cross.Entities {
			fmt.Fprintf(&b, "%s\n", entityLine(e))
		}
	}
	var cross []string
	for _, m := range known.Cross.Memories {
		if !in.Shown[m.ID] {
			cross = append(cross, fmt.Sprintf("#%d %s [%s]: %s", m.ID, m.Kind, m.Source.Project, strings.Join(strings.Fields(m.Title), " ")))
			in.Shown[m.ID] = true
		}
	}
	if len(cross) > 0 {
		b.WriteString("\nKept in other projects about those names (id, kind, project, title; link to them with related_ids or contradicts_ids):\n")
		b.WriteString(strings.Join(cross, "\n"))
		b.WriteString("\n")
	}
	b.WriteString("\nThe session, oldest first:\n")
	for i, l := range lines {
		who := "Agent"
		if l.p.User {
			who = "User"
		}
		fmt.Fprintf(&b, "[%d] %s: %s\n", i+1, who, l.text)
		in.Passages = append(in.Passages, l.p)
	}
	in.Prompt = b.String()
	return in
}
