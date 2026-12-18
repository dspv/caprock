package mcpreg

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"
)

// json5ToJSON rewrites JSON5 as JSON, for reading one entry of OpenClaw's
// config: comments and trailing commas go, single-quoted strings and bare
// keys get double quotes, and a value JSON has no spelling for (a hex number,
// Infinity) becomes null. Text that is not JSON5 comes out as something
// json.Unmarshal refuses.
func json5ToJSON(b []byte) []byte {
	b = bytes.TrimPrefix(b, []byte("\ufeff"))
	var out bytes.Buffer
	comma := false // one is owed, unless a bracket closes first
	put := func(s string) {
		if comma {
			out.WriteByte(',')
			comma = false
		}
		out.WriteString(s)
	}
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			for i < len(b) && b[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			end := bytes.Index(b[i+2:], []byte("*/"))
			if end < 0 {
				return out.Bytes()
			}
			i += end + 4
		case strings.IndexByte(" \t\r\n\v\f", c) >= 0:
			i++
		case c == ',':
			if comma {
				out.WriteByte(',') // two in a row: not JSON5, left for Unmarshal
			}
			comma = true
			i++
		case c == '}' || c == ']':
			comma = false
			out.WriteByte(c)
			i++
		case c == '{' || c == '[' || c == ':':
			put(string(c))
			i++
		case c == '"' || c == '\'':
			s, n := json5String(b[i:])
			if n == 0 {
				return out.Bytes()
			}
			q, _ := json.Marshal(s)
			put(string(q))
			i += n
		default:
			j := i
			for j < len(b) && strings.IndexByte(" \t\r\n\v\f,:{}[]\"'/", b[j]) < 0 {
				j++
			}
			if j == i { // a stray slash
				return out.Bytes()
			}
			word := string(b[i:j])
			k := j
			for k < len(b) && strings.IndexByte(" \t\r\n", b[k]) >= 0 {
				k++
			}
			switch {
			case k < len(b) && b[k] == ':':
				q, _ := json.Marshal(word)
				put(string(q))
			case json.Valid([]byte(word)):
				put(word)
			default:
				put("null")
			}
			i = j
		}
	}
	return out.Bytes()
}

// json5String reads the quoted string b starts with, and how many bytes it
// took; 0 when it never ends.
func json5String(b []byte) (string, int) {
	quote := b[0]
	var sb strings.Builder
	for i := 1; i < len(b); i++ {
		switch c := b[i]; {
		case c == quote:
			return sb.String(), i + 1
		case c == '\\' && i+1 < len(b):
			i++
			switch b[i] {
			case 'n':
				sb.WriteByte('\n')
			case 't':
				sb.WriteByte('\t')
			case 'r':
				sb.WriteByte('\r')
			case 'b':
				sb.WriteByte('\b')
			case 'f':
				sb.WriteByte('\f')
			case '\r': // a line continued
				if i+1 < len(b) && b[i+1] == '\n' {
					i++
				}
			case '\n':
			case 'u', 'x':
				n := 4
				if b[i] == 'x' {
					n = 2
				}
				if i+n < len(b) {
					if v, err := strconv.ParseUint(string(b[i+1:i+1+n]), 16, 32); err == nil {
						sb.WriteString(string(rune(v)))
						i += n
						continue
					}
				}
				sb.WriteRune(utf8.RuneError)
			default:
				sb.WriteByte(b[i])
			}
		default:
			sb.WriteByte(c)
		}
	}
	return "", 0
}
