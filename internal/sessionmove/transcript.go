package sessionmove

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// TranscriptLimit caps a conversation as it is on disk.
const TranscriptLimit = 1 << 30

// Rewrite is what changes in a transcript that moved: the session's id, and
// the folders its lines say they were written in.
type Rewrite struct {
	FromID, ToID string
	// FromTop is the checkout there, ToTop the one here; a folder under one
	// becomes the same folder under the other. Any other folder becomes To.
	FromTop, ToTop string
	To             string
}

// PackTranscript writes src, gzipped, to out, up to its last whole line, and
// says how many bytes of src that was.
func PackTranscript(src, out string) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer func() { _ = in.Close() }()
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	zw, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
	r := bufio.NewReaderSize(in, 1<<20)
	var n int64
	for {
		line, rerr := r.ReadBytes('\n')
		if rerr == nil {
			if n += int64(len(line)); n > TranscriptLimit {
				err = Refusal{Msg: fmt.Sprintf("this conversation is over %d MB: too long to move", TranscriptLimit>>20)}
				break
			}
			if _, err = zw.Write(line); err != nil {
				break
			}
			continue
		}
		if !errors.Is(rerr, io.EOF) {
			err = rerr
		} else if json.Valid(line) {
			// A last line without its newline, but whole.
			n += int64(len(line))
			_, err = zw.Write(append(line, '\n'))
		}
		break
	}
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return n, err
}

// UnpackTranscript writes the gzipped transcript at src to out as rw says,
// beside it first and renamed into place, never over a file. Before it is in
// place, where the reader of transcripts finds it, seen is given the message
// ids of the replies in it: the turns another computer paid for.
//
// Only a line's own fields change — sessionId, session_id and cwd at its top
// level. What was said, and every tool's input and output, stays as it was
// byte for byte: Claude's reasoning is valid only in an unedited history.
func UnpackTranscript(src, out string, rw Rewrite, seen func(msgs []string) error) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	zr, err := gzip.NewReader(in)
	if err != nil {
		return fmt.Errorf("the conversation did not unpack: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(out), ".caprock-move-*.jsonl.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	w := bufio.NewWriterSize(tmp, 1<<20)
	r := bufio.NewReaderSize(io.LimitReader(zr, TranscriptLimit+1), 1<<20)
	had := map[string]bool{}
	var msgs []string
	var n int64
	for {
		line, rerr := r.ReadBytes('\n')
		if n += int64(len(line)); n > TranscriptLimit {
			err = errors.New("the conversation is larger than a move takes")
			break
		}
		if len(line) > 0 {
			next, keep := rewriteLine(line, rw)
			if keep {
				if _, err = w.Write(next); err != nil {
					break
				}
			}
			if id := replyID(line); id != "" && !had[id] {
				had[id] = true
				msgs = append(msgs, id)
			}
		}
		if rerr != nil {
			if !errors.Is(rerr, io.EOF) {
				err = fmt.Errorf("the conversation did not unpack: %w", rerr)
			}
			break
		}
	}
	if err == nil {
		err = w.Flush()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if _, serr := os.Stat(out); serr == nil {
		return fmt.Errorf("%s already exists", out)
	}
	if seen != nil {
		if err := seen(msgs); err != nil {
			return err
		}
	}
	return os.Rename(tmp.Name(), out)
}

// UsedSince reports whether the conversation went on after its first n bytes:
// something was asked or answered. Claude Code adds lines of its own to an
// idle one, which are not that.
func UsedSince(path string, n int64) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Seek(n, io.SeekStart); err != nil {
		return false
	}
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		used := false
		topStrings(line, func(key string, start, end int) {
			if v := string(line[start:end]); key == "type" && (v == `"user"` || v == `"assistant"`) {
				used = true
			}
		})
		if used {
			return true
		}
		if err != nil {
			return false
		}
	}
}

// replyID is the API message a line of the assistant's is part of.
func replyID(line []byte) string {
	if !bytes.Contains(line, []byte(`"type":"assistant"`)) {
		return ""
	}
	var l struct {
		Type    string `json:"type"`
		Message struct {
			ID string `json:"id"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &l) != nil || l.Type != "assistant" {
		return ""
	}
	return l.Message.ID
}

// rewriteLine changes a line's own sessionId, session_id and cwd. keep is
// false for a line that is only about the other computer: the worktree
// Claude Code had moved itself into there, which it would go looking for.
func rewriteLine(line []byte, rw Rewrite) (out []byte, keep bool) {
	last := 0
	keep = true
	topStrings(line, func(key string, start, end int) {
		var val string
		if json.Unmarshal(line[start:end], &val) != nil {
			return
		}
		next := val
		switch key {
		case "sessionId", "session_id":
			if val == rw.FromID {
				next = rw.ToID
			}
		case "cwd":
			next = rw.folder(val)
		case "type":
			if val == "worktree-state" {
				keep = false
			}
		}
		if next == val {
			return
		}
		out = append(append(out, line[last:start]...), jsonString(next)...)
		last = end
	})
	if last == 0 {
		return line, keep
	}
	return append(out, line[last:]...), keep
}

func (rw Rewrite) folder(p string) string {
	if p == "" {
		return p
	}
	if rest, ok := under(p, rw.FromTop); ok {
		if rest == "" {
			return rw.ToTop
		}
		return filepath.Join(rw.ToTop, filepath.FromSlash(rest))
	}
	return rw.To
}

// under is p's path inside top, slash-separated. The two are another
// computer's paths, which may be Windows's here on macOS, and the reverse.
func under(p, top string) (string, bool) {
	p, top = slashed(p), strings.TrimRight(slashed(top), "/")
	if top == "" {
		return "", false
	}
	if p == top {
		return "", true
	}
	if rest, ok := strings.CutPrefix(p, top+"/"); ok {
		return rest, true
	}
	return "", false
}

// slashed turns a Windows path's separators; a Unix path keeps a backslash,
// which is a letter of a name there.
func slashed(p string) string {
	if len(p) >= 2 && p[1] == ':' || strings.HasPrefix(p, `\\`) {
		return strings.ReplaceAll(p, `\`, "/")
	}
	return p
}

// jsonString is s as Claude Code writes one: no HTML escapes.
func jsonString(s string) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

// topStrings calls fn for each string value at the top level of the JSON
// object line holds, with the value's place in it, quotes included. A line
// that is not an object has none.
func topStrings(line []byte, fn func(key string, start, end int)) {
	depth, i := 0, 0
	key, isKey := "", false
	for i < len(line) {
		switch c := line[i]; c {
		case '{', '[':
			depth++
			isKey = depth == 1 && c == '{'
			if depth == 1 && c == '[' {
				return
			}
			i++
		case '}', ']':
			depth--
			i++
		case ',':
			if depth == 1 {
				isKey, key = true, ""
			}
			i++
		case '"':
			end := i + 1
			for end < len(line) && line[end] != '"' {
				if line[end] == '\\' {
					end++
				}
				end++
			}
			if end >= len(line) {
				return
			}
			end++
			if depth == 1 {
				if isKey {
					key, isKey = string(line[i+1:end-1]), false
				} else {
					fn(key, i, end)
				}
			}
			i = end
		default:
			i++
		}
	}
}
