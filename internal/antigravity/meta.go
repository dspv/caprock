package antigravity

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dspv/caprock/internal/diskio"
)

// maxIndex bounds one index file read.
const maxIndex = 32 << 20

// meta is what a home's own index files say about its conversations:
//
//   - history.jsonl: a line per prompt, {workspace, conversationId?};
//   - cache/last_conversations.json: {folder: conversation id};
//   - cache/conversation_metadata.json: conversations.<id>.summary with
//     ProjectID, WorkspaceURIs and Title;
//   - cache/projects.json: {folder: project id}, or the reverse;
//   - conversations/<id>.meta: {cwd}, written by the CLI's server mode.
//
// A conversation two of them place in different folders has none here: the
// wrong project would be worse than no project.
type meta struct {
	stamp  string
	folder map[string]string
	title  map[string]string
}

func metaFiles(home string) []string {
	return []string{
		filepath.Join(home, "history.jsonl"),
		filepath.Join(home, "cache", "last_conversations.json"),
		filepath.Join(home, "cache", "conversation_metadata.json"),
		filepath.Join(home, "cache", "projects.json"),
	}
}

func metaStamp(home string) string {
	var b strings.Builder
	for _, p := range metaFiles(home) {
		if fi, err := os.Stat(p); err == nil {
			fmt.Fprint(&b, fi.ModTime().UnixNano(), " ", fi.Size())
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func readMeta(home, stamp string) *meta {
	m := &meta{stamp: stamp, folder: map[string]string{}, title: map[string]string{}}
	clash := map[string]bool{}
	place := func(id, dir string) {
		if id == "" || !absolute(dir) || clash[id] {
			return
		}
		dir = tidy(dir)
		if old, ok := m.folder[id]; ok && old != dir {
			delete(m.folder, id)
			clash[id] = true
			return
		}
		m.folder[id] = dir
	}
	files := metaFiles(home)
	if f, err := diskio.Open("transcripts antigravity", files[0]); err == nil {
		// A conversation can visit several folders; the one it began in is
		// its own, as for every other agent.
		first := map[string]string{}
		_ = lines(f, func(line []byte) {
			var h struct {
				Workspace string `json:"workspace"`
				ID        string `json:"conversationId"`
			}
			if json.Unmarshal(line, &h) == nil && h.ID != "" && first[h.ID] == "" && absolute(h.Workspace) {
				first[h.ID] = h.Workspace
			}
		})
		_ = f.Close()
		for id, dir := range first {
			place(id, dir)
		}
	}
	var last map[string]any
	readJSON(files[1], &last)
	prompted := maps.Clone(m.folder)
	for dir, id := range last {
		if s, ok := id.(string); ok && prompted[s] == "" {
			place(s, dir)
		}
	}
	projects := map[string]string{}
	var pairs map[string]any
	readJSON(files[3], &pairs)
	for k, v := range pairs {
		s, ok := v.(string)
		switch {
		case !ok:
		case absolute(k):
			projects[s] = k
		case absolute(s):
			projects[k] = s
		}
	}
	var md struct {
		Conversations map[string]struct {
			Summary struct {
				ProjectID     string
				WorkspaceURIs []string
				Title         string
			} `json:"summary"`
		} `json:"conversations"`
	}
	readJSON(files[2], &md)
	for id, c := range md.Conversations {
		if t := strings.TrimSpace(c.Summary.Title); t != "" {
			m.title[id] = clip(t, 200)
		}
		if m.folder[id] != "" || clash[id] {
			continue
		}
		// One folder open is where it ran; of several, none is said to be.
		if len(c.Summary.WorkspaceURIs) == 1 {
			place(id, fileURI(c.Summary.WorkspaceURIs[0]))
		}
		if m.folder[id] == "" {
			place(id, projects[c.Summary.ProjectID])
		}
	}
	return m
}

// serverFolder is the folder the CLI's server mode wrote for one
// conversation.
func serverFolder(home, id string) string {
	var c struct {
		Cwd string `json:"cwd"`
	}
	readJSON(filepath.Join(home, "conversations", id+".meta"), &c)
	if !absolute(c.Cwd) {
		return ""
	}
	return tidy(c.Cwd)
}

func readJSON(path string, v any) {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxIndex {
		return
	}
	if b, err := os.ReadFile(path); err == nil { //nolint:gosec // Antigravity's own index file
		_ = json.Unmarshal(b, v)
	}
}

var drive = regexp.MustCompile(`^[A-Za-z]:[/\\]`)

// absolute reports a full path in either system's spelling.
func absolute(p string) bool {
	return len(p) <= 4096 && (strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\\`) || drive.MatchString(p))
}

func tidy(p string) string {
	t := strings.TrimRight(p, `/\`)
	if t == "" || len(t) == 2 && t[1] == ':' {
		return p
	}
	return t
}

// fileURI is the path of a file:// address, "" for any other.
func fileURI(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "file" {
		return ""
	}
	p := u.Path
	if u.Host != "" && u.Host != "localhost" {
		return `\\` + u.Host + strings.ReplaceAll(p, "/", `\`)
	}
	if len(p) > 3 && p[0] == '/' && drive.MatchString(p[1:]) {
		return strings.ReplaceAll(p[1:], "/", `\`)
	}
	return p
}
