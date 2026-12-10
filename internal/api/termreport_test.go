package api

import "testing"

func TestTerminalReport(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"\x1b[12;40R", true},                      // cursor position
		{"\x1b[?1;2c", true},                       // primary DA
		{"\x1b[>0;276;0c", true},                   // secondary DA
		{"\x1b[0n", true},                          // status OK
		{"\x1b[?2004;2$y", true},                   // DECRQM
		{"\x1b[I", true},                           // focus in
		{"\x1b[O", true},                           // focus out
		{"\x1b]11;rgb:1e1e/1e1e/1e1e\x07", true},   // OSC colour, BEL
		{"\x1b]10;rgb:ffff/ffff/ffff\x1b\\", true}, // OSC colour, ST
		{"\x1bP>|xterm.js(5.5.0)\x1b\\", true},     // XTVERSION
		{"\x1b[12;40R\x1b]11;rgb:0/0/0\x07", true}, // two answers
		{"", false},
		{"a", false},
		{"\r", false},
		{"\x1b", false},                 // Escape
		{"\x1b[A", false},               // arrow up
		{"\x1b[Z", false},               // Shift-Tab
		{"\x1b[15~", false},             // F5
		{"\x1b[<0;10;5M", false},        // mouse
		{"\x1b[97;5u", false},           // kitty key
		{"\x1b[200~hi\x1b[201~", false}, // a paste
		{"\x1b[12;40Rx", false},         // an answer and a key
		{"\x1b]11;rgb:0/0/0", false},    // unterminated
		{"\x1b[R", false},               // bare
	}
	for _, c := range cases {
		if got := terminalReport([]byte(c.in)); got != c.want {
			t.Errorf("terminalReport(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}
