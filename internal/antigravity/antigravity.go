// Package antigravity reads the sessions of Google's Antigravity: its CLI
// (`agy`), its IDE and app, and the ones Orca runs.
//
// Each keeps a home folder with one folder per conversation in it,
// <home>/brain/<conversation id>/.system_generated/logs/, holding an
// append-only JSONL transcript: transcript_full.jsonl, its shortened sibling
// transcript.jsonl, or the same in chunks/. A record is one step:
// {step_index, created_at, source, type, status, content, tool_calls} and, in
// some versions, {model, input_tokens, cache_read_tokens, output_tokens}.
// Token counts are stored when a record has them and never estimated.
//
// The transcript does not name the folder the session ran in; the home's own
// index files do (meta.go).
//
// The format was read from Orca's MIT source at v1.4.329, which parses the
// same files, and not checked against a live Antigravity. Every field is
// therefore optional: an unexpected shape costs that record, never the
// session (.ai/31-antigravity.md).
package antigravity

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/diskio"
)

// Agent is the value written to sessions.agent for Antigravity sessions.
const Agent = "antigravity"

// EnvDir overrides ~/.gemini, for tests and for anyone whose Antigravity data
// lives somewhere unusual; "off" reads nothing.
const EnvDir = "CAPROCK_ANTIGRAVITY_DIR"

const (
	// maxLine bounds one record: a step can hold a whole file.
	maxLine = 32 << 20
	// maxText caps the prose kept per turn, as for every other agent.
	maxText = 16000
)

// homeNames are Antigravity's homes under ~/.gemini: the app, the CLI, the
// IDE, and the CLI's server mode.
var homeNames = []string{"antigravity", "antigravity-cli", "antigravity-ide", "antigravity-acp"}

var slotName = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Dir is ~/.gemini, or the override; "" when nothing is to be read.
func Dir() string {
	if d := strings.TrimSpace(os.Getenv(EnvDir)); d != "" {
		if d == "off" {
			return ""
		}
		return d
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(h, ".gemini")
}

// Homes lists the homes that hold conversations: Antigravity's own under
// gemini, and the one Orca gives each of its Antigravity chats, in
// <orca>/agy-sessions/<id> or, when Orca is on another drive, in
// <gemini>/sessions/<id>.
func Homes(gemini string, orca []string) []string {
	var out []string
	add := func(home string) {
		if fi, err := os.Stat(filepath.Join(home, "brain")); err == nil && fi.IsDir() {
			out = append(out, home)
		}
	}
	slots := func(parent string) {
		entries, _ := os.ReadDir(parent)
		for _, e := range entries {
			if slotName.MatchString(e.Name()) {
				add(filepath.Join(parent, e.Name()))
			}
		}
	}
	if gemini != "" {
		for _, n := range homeNames {
			add(filepath.Join(gemini, n))
		}
		slots(filepath.Join(gemini, "sessions"))
	}
	for _, dir := range orca {
		slots(filepath.Join(dir, "agy-sessions"))
	}
	return out
}

// Transcript is one conversation found on disk, before parsing.
type Transcript struct {
	ID, Home string
	// Files is the transcript in reading order: one file, or its chunks.
	Files    []string
	Modified time.Time
	Size     int64
}

// List returns the conversations of the homes, newest first. Orca can copy a
// conversation from Antigravity's own home into a chat's, so an id found
// twice is one conversation: the copy written last.
func List(homes []string) []Transcript {
	byID := map[string]Transcript{}
	for _, home := range homes {
		entries, _ := os.ReadDir(filepath.Join(home, "brain"))
		for _, e := range entries {
			if !e.IsDir() || len(e.Name()) > 512 {
				continue
			}
			tr, ok := find(home, e.Name())
			if !ok {
				continue
			}
			if old, dup := byID[tr.ID]; !dup || tr.Modified.After(old.Modified) {
				byID[tr.ID] = tr
			}
		}
	}
	out := make([]Transcript, 0, len(byID))
	for _, tr := range byID {
		out = append(out, tr)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Modified.Equal(out[j].Modified) {
			return out[i].Modified.After(out[j].Modified)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func find(home, id string) (Transcript, bool) {
	logs := filepath.Join(home, "brain", id, ".system_generated", "logs")
	tr := Transcript{ID: id, Home: home}
	take := func(path string, fi fs.FileInfo) {
		tr.Files = append(tr.Files, path)
		tr.Size += fi.Size()
		if fi.ModTime().After(tr.Modified) {
			tr.Modified = fi.ModTime()
		}
	}
	for _, name := range []string{"transcript_full.jsonl", "transcript.jsonl"} {
		p := filepath.Join(logs, name)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			take(p, fi)
			return tr, true
		}
	}
	for _, kind := range []string{"transcript_full", "transcript"} {
		dir := filepath.Join(logs, "chunks", kind)
		entries, _ := os.ReadDir(dir)
		sort.Slice(entries, func(i, j int) bool { return naturalLess(entries[i].Name(), entries[j].Name()) })
		for _, e := range entries {
			if !strings.HasSuffix(strings.ToLower(e.Name()), ".jsonl") {
				continue
			}
			if fi, err := e.Info(); err == nil && fi.Mode().IsRegular() {
				take(filepath.Join(dir, e.Name()), fi)
			}
		}
		if len(tr.Files) > 0 {
			return tr, true
		}
	}
	return tr, false
}

var digits = regexp.MustCompile(`\d+|\D+`)

// naturalLess orders chunk_2 before chunk_10.
func naturalLess(a, b string) bool {
	as, bs := digits.FindAllString(a, -1), digits.FindAllString(b, -1)
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] == bs[i] {
			continue
		}
		x, errX := strconv.ParseUint(as[i], 10, 64)
		y, errY := strconv.ParseUint(bs[i], 10, 64)
		if errX == nil && errY == nil && x != y {
			return x < y
		}
		return as[i] < bs[i]
	}
	return len(as) < len(bs)
}

// Session is one conversation, parsed.
type Session struct {
	ID    string
	Model string
	Turns []Turn
	Users []UserMsg
	// Subagent: another conversation started this one. Its opening is a
	// message from the system, not a person.
	Subagent bool
}

// Turn is one reply, or one step of work, of the model.
type Turn struct {
	At    time.Time
	Key   string
	Model string
	// Tokens as the record gives them; Counted is false when it gave none.
	In, Out, CacheRead int64
	Counted            bool
	Text               string
	Tools              []ToolCall
}

// ToolCall is one tool invocation, under the name and the input fields
// Claude Code gives the same work, so every screen reads it the same way.
type ToolCall struct {
	Key, Name string
	Input     map[string]any
}

// UserMsg is one prompt.
type UserMsg struct {
	At        time.Time
	Key, Text string
}

type record struct {
	Step      *int64 `json:"step_index"`
	CreatedAt string `json:"created_at"`
	Source    string `json:"source"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Content   string `json:"content"`
	Model     string `json:"model"`
	In        *int64 `json:"input_tokens"`
	CacheRead *int64 `json:"cache_read_tokens"`
	Out       *int64 `json:"output_tokens"`
	ToolCalls []struct {
		Name string         `json:"name"`
		Args map[string]any `json:"args"`
	} `json:"tool_calls"`
}

// Parse reads a conversation. A record that does not parse is skipped.
func Parse(tr Transcript) (*Session, error) {
	s := &Session{ID: tr.ID}
	n := 0
	var last time.Time
	for _, path := range tr.Files {
		f, err := diskio.Open("transcripts antigravity", path)
		if err != nil {
			return nil, err
		}
		err = lines(f, func(line []byte) {
			var r record
			if json.Unmarshal(line, &r) != nil {
				return
			}
			if t, err := time.Parse(time.RFC3339, r.CreatedAt); err == nil {
				last = t
			}
			at := last
			if at.IsZero() {
				at = tr.Modified
			}
			s.take(r, at, n)
			n++
		})
		_ = f.Close()
		if err != nil {
			return nil, err
		}
	}
	return s, nil
}

// lines calls fn with each line. A line longer than maxLine is passed over,
// and a last one still being written is no JSON yet, so fn skips it until the
// next read.
func lines(r io.Reader, fn func([]byte)) error {
	br := bufio.NewReaderSize(r, 64*1024)
	var buf []byte
	tooLong := false
	for {
		part, err := br.ReadSlice('\n')
		if !tooLong {
			buf = append(buf, part...)
			tooLong = len(buf) > maxLine
		}
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			if !tooLong && len(buf) > 1 {
				fn(buf)
			}
			return nil
		case err != nil:
			return err
		}
		if !tooLong && len(buf) > 1 {
			fn(buf)
		}
		buf, tooLong = buf[:0], false
	}
}

const systemMessage = "<SYSTEM_MESSAGE>"

func (s *Session) take(r record, at time.Time, line int) {
	step := int64(line)
	if r.Step != nil {
		step = *r.Step
	}
	// The step and when it was made: a conversation taken back to an earlier
	// step and continued reuses the numbers, and those are new steps.
	key := strconv.FormatInt(step, 10) + ":" + r.CreatedAt
	switch {
	case (r.Source == "USER_EXPLICIT" || r.Source == "USER") && (r.Type == "USER_INPUT" || r.Type == "REQUEST"):
		if text := prompt(r.Content); text != "" {
			s.Users = append(s.Users, UserMsg{At: at, Key: "agy:user:" + key, Text: clip(text, maxText)})
		}
	case r.Source == "SYSTEM" && r.Type == "SYSTEM_MESSAGE" && step == 0 && len(s.Users) == 0 && len(s.Turns) == 0:
		s.Subagent = strings.Contains(r.Content, systemMessage)
	case r.Type == "PLANNER_RESPONSE" && (r.Source == "MODEL" || r.Source == ""):
		if r.Status == "RUNNING" {
			return // written again when it is done
		}
		t := Turn{At: at, Key: "agy:turn:" + key, Model: r.Model, Text: clip(strings.TrimSpace(r.Content), maxText)}
		for i, n := range []*int64{r.In, r.CacheRead, r.Out} {
			if n != nil && *n > 0 {
				*[]*int64{&t.In, &t.CacheRead, &t.Out}[i] = *n
				t.Counted = true
			}
		}
		for i, c := range r.ToolCalls {
			if c.Name == "" {
				continue
			}
			name, input := tool(c.Name, c.Args)
			t.Tools = append(t.Tools, ToolCall{Key: "agy:tool:" + key + ":" + strconv.Itoa(i), Name: name, Input: input})
		}
		if t.Text == "" && !t.Counted && len(t.Tools) == 0 {
			return
		}
		if t.Model != "" {
			s.Model = t.Model
		}
		s.Turns = append(s.Turns, t)
	}
}

// prompt is what the person typed in a user record: the text between
// USER_REQUEST tags when there are any, without the context Orca puts before
// it. "" for a message the system wrote as the user.
func prompt(content string) string {
	text := content
	if _, rest, ok := strings.Cut(content, "<USER_REQUEST>"); ok {
		text = rest
		if i := strings.LastIndex(rest, "</USER_REQUEST>"); i >= 0 {
			text = rest[:i]
		}
	} else if strings.Contains(firstLine(content), systemMessage) {
		return ""
	}
	text = strings.TrimSpace(text)
	for _, tag := range []string{"orca_context", "orca-first-run"} {
		if rest, ok := strings.CutPrefix(text, "<"+tag+">"); ok {
			if _, after, ok := strings.Cut(rest, "</"+tag+">"); ok {
				text = strings.TrimSpace(after)
			}
		}
	}
	return text
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

// toolNames gives Antigravity's tools the names Claude Code has for the same
// work; a tool not listed keeps its own.
var toolNames = map[string]string{
	"run_command":                "Bash",
	"view_file":                  "Read",
	"read_file":                  "Read",
	"write_to_file":              "Write",
	"write_file":                 "Write",
	"replace_file_content":       "Edit",
	"multi_replace_file_content": "Edit",
	"edit_file":                  "Edit",
	"multi_edit":                 "Edit",
	"grep_search":                "Grep",
	"find_by_name":               "Glob",
	"list_dir":                   "Glob",
	"search_web":                 "WebSearch",
	"read_url_content":           "WebFetch",
}

// inputNames are the input fields the screens read, and where Antigravity
// keeps each.
var inputNames = map[string][]string{
	"command":   {"CommandLine"},
	"file_path": {"AbsolutePath", "TargetFile", "Path", "path"},
	"pattern":   {"Query", "Pattern"},
	"path":      {"SearchPath", "SearchDirectory", "DirectoryPath"},
	"query":     {"query"},
	"url":       {"Url"},
}

var toolFields = map[string][]string{
	"Bash": {"command"}, "Read": {"file_path"}, "Write": {"file_path"}, "Edit": {"file_path"},
	"Grep": {"pattern", "path"}, "Glob": {"pattern", "path"}, "WebSearch": {"query"}, "WebFetch": {"url"},
}

func tool(name string, args map[string]any) (string, map[string]any) {
	in := make(map[string]any, len(args)+2)
	for k, v := range args {
		// Antigravity writes a string argument as JSON inside the string.
		if s, ok := v.(string); ok && len(s) > 1 && s[0] == '"' {
			var inner string
			if json.Unmarshal([]byte(s), &inner) == nil {
				v = inner
			}
		}
		in[k] = v
	}
	as, ok := toolNames[name]
	if !ok {
		return name, in
	}
	for _, field := range toolFields[as] {
		if _, have := in[field]; have {
			continue
		}
		for _, from := range inputNames[field] {
			if v, ok := in[from].(string); ok && v != "" {
				in[field] = v
				break
			}
		}
	}
	return as, in
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
