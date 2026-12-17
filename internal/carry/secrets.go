package carry

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"

	"github.com/dspv/caprock/internal/redact"
)

// SecretLine is a line of a shell dotfile that looks like it holds a secret
// (ADR-129): an export of a *_TOKEN, *_KEY, *_SECRET or *PASSWORD* name with
// a value written into the file, or a value shaped like a key wherever it
// stands. It is named and masked, never shown or sent with its value: the
// line is left out of the copy unless the user includes it by its ID.
type SecretLine struct {
	// ID is the file and a short hash of the line: what the screen's
	// *include anyway* sends back. It does not change while the line does
	// not.
	ID   string `json:"id"`
	File string `json:"file"`
	// Line is its 1-based number in the file.
	Line int `json:"line"`
	// Name is the variable it sets, or what its value is shaped like.
	Name string `json:"name"`
	// Masked is the line with its value replaced: `export GH_TOKEN=••••`.
	Masked string `json:"masked"`
}

// assignRe is a shell assignment: `export NAME=…`, `typeset -x NAME=…`,
// `declare -x NAME=…`, `NAME=…`, or csh's `setenv NAME …`.
var assignRe = regexp.MustCompile(`^\s*(?:export\s+|typeset\s+(?:-[a-zA-Z]+\s+)*|declare\s+(?:-[a-zA-Z]+\s+)*|local\s+|readonly\s+)?([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)
var setenvRe = regexp.MustCompile(`^\s*setenv\s+([A-Za-z_][A-Za-z0-9_]*)\s+(.*)$`)

// secretName reports a variable whose name says it holds a secret.
func secretName(name string) bool {
	u := strings.ToUpper(name)
	for _, s := range []string{"_TOKEN", "_KEY", "_SECRET", "APIKEY", "_PAT"} {
		if strings.HasSuffix(u, s) {
			return true
		}
	}
	switch u {
	case "TOKEN", "SECRET", "APIKEY":
		return true
	}
	return strings.Contains(u, "PASSWORD") || strings.Contains(u, "PASSWD") || strings.Contains(u, "SECRET")
}

// literal reports a value written into the file, not read from elsewhere at
// run time: `$(gh auth token)`, `$OTHER`, `${OTHER}` or backquotes give
// nothing away, and an empty value holds nothing.
func literal(v string) bool {
	v = strings.TrimSpace(v)
	if i := strings.Index(v, " #"); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	v = strings.Trim(v, `"'`)
	if v == "" {
		return false
	}
	return !strings.HasPrefix(v, "$") && !strings.HasPrefix(v, "`")
}

// mask is the line up to its value, then a fixed run of dots.
const maskDots = "••••"

// ScanSecrets lists the lines of one dotfile that look like secrets. file
// is its name as the screen shows it (".zshrc"). Values never leave this
// function: each line is named and masked.
func ScanSecrets(file string, content []byte) []SecretLine {
	var out []SecretLine
	for i, line := range strings.Split(string(content), "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		name, value, masked := "", "", ""
		if m := assignRe.FindStringSubmatch(line); m != nil {
			name, value = m[1], m[2]
			masked = strings.TrimSpace(line[:len(line)-len(value)]) + maskDots
		} else if m := setenvRe.FindStringSubmatch(line); m != nil {
			name, value = m[1], m[2]
			masked = "setenv " + name + " " + maskDots
		}
		if name == "" || !secretName(name) || !literal(value) {
			// Not a secret by its name: only by a value shaped like a key.
			red, counts := redact.Text(line)
			if counts.Total() == 0 {
				continue
			}
			if name == "" {
				name = "a value shaped like " + firstKind(counts)
				masked = clip(strings.TrimSpace(red), 120)
			} else {
				masked = strings.TrimSpace(line[:len(line)-len(value)]) + maskDots
			}
		}
		out = append(out, SecretLine{ID: LineID(file, line), File: file, Line: i + 1, Name: name, Masked: clip(masked, 120)})
	}
	return out
}

// firstKind is the kind redact found, in words: "a token".
func firstKind(c redact.Counts) string {
	best := ""
	for k := range c {
		if best == "" || k < best {
			best = k
		}
	}
	if best == "" {
		return "a key"
	}
	if strings.ContainsRune("aeiou", rune(best[0])) {
		return "an " + best
	}
	return "a " + best
}

// LineID is a line's ID: its file and 12 hex digits of its SHA-256.
func LineID(file, line string) string {
	sum := sha256.Sum256([]byte(strings.TrimRight(line, "\r")))
	return file + ":" + hex.EncodeToString(sum[:6])
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// leftOutNote replaces a line left out of a copy, so the file there says
// what is missing and why, without the value.
func leftOutNote(name string) string {
	return "# [caprock] left out a line that looked like a secret (" + name + "): set it here by hand"
}

// withoutSecrets is content with every secret line not in include replaced
// by leftOutNote, and the lines left out and included.
func withoutSecrets(file string, content []byte, include map[string]bool) (out []byte, left, kept []SecretLine) {
	found := ScanSecrets(file, content)
	if len(found) == 0 {
		return content, nil, nil
	}
	byLine := map[int]SecretLine{}
	for _, s := range found {
		byLine[s.Line] = s
	}
	lines := strings.Split(string(content), "\n")
	for i := range lines {
		s, ok := byLine[i+1]
		if !ok {
			continue
		}
		if include[s.ID] {
			kept = append(kept, s)
			continue
		}
		left = append(left, s)
		lines[i] = leftOutNote(s.Name)
	}
	return []byte(strings.Join(lines, "\n")), left, kept
}
