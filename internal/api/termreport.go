package api

// A terminal answers some of what the program in it asks on its own, with no
// key pressed: where the cursor is (CSI 6 n → CSI row;col R), what it is (DA,
// XTVERSION), its colours (OSC 10/11), a mode's state (DECRQM), whether the
// window has focus (CSI I / CSI O). Those answers reach the daemon as input,
// and input claimed the PTY for the terminal that sent it. Codex asks where
// the cursor is after each resize, so with the desktop and a phone on one
// session every terminal answered every repaint, each answer claimed the PTY
// for its own size, and the size went back and forth without end, both
// screens flickering (user report, 0.224.0). An input frame made only of such
// answers is typed as before and claims nothing.

// terminalReport reports whether b is one or more terminal answers and
// nothing else: no key a person could have pressed.
func terminalReport(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for len(b) > 0 {
		n := reportLen(b)
		if n == 0 {
			return false
		}
		b = b[n:]
	}
	return true
}

// reportLen is the length of the terminal answer b starts with, 0 when it
// does not start with one.
func reportLen(b []byte) int {
	if len(b) < 3 || b[0] != 0x1b {
		return 0
	}
	switch b[1] {
	case '[':
		return csiReportLen(b)
	case ']', 'P':
		// OSC (colours) and DCS (XTVERSION, DECRQSS) answers: up to BEL
		// (OSC only) or ST.
		for i := 2; i < len(b); i++ {
			switch {
			case b[i] == 0x07 && b[1] == ']':
				return i + 1
			case b[i] == 0x1b:
				if i+1 < len(b) && b[i+1] == '\\' {
					return i + 2
				}
				return 0
			}
		}
	}
	return 0
}

// csiReportLen is the length of a CSI answer at the start of b: parameters
// (digits, ';', '?', '>', '=') then an optional '$' and a final byte that only
// an answer ends with — never an arrow, a function key, Shift-Tab, a mouse
// event or a key in the kitty keyboard protocol. A modified F3 (CSI 1;5 R)
// reads as a cursor report; it types as before and only does not claim.
func csiReportLen(b []byte) int {
	i := 2
	for i < len(b) && (b[i] >= '0' && b[i] <= '9' || b[i] == ';' || b[i] == '?' || b[i] == '>' || b[i] == '=') {
		i++
	}
	if i < len(b) && b[i] == '$' {
		i++
	}
	if i >= len(b) {
		return 0
	}
	switch b[i] {
	case 'R', 'c', 'n', 'y', 't':
		if i == 2 {
			// A bare CSI R/c/n/y/t carries nothing an answer would.
			return 0
		}
		return i + 1
	case 'I', 'O':
		// Focus in and out: nothing between, as a terminal sends them.
		if i == 2 {
			return 3
		}
	}
	return 0
}
