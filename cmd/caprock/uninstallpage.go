package main

import (
	"fmt"
	"io"
)

// uninstallPageLine is the last line of `hooks uninstall` and `service
// uninstall` after a removal that did something: either command alone leaves
// parts of Caprock on the computer, and the page lists the rest. Nothing is
// asked, sent or counted (CLAUDE.md rule 4).
const uninstallPageLine = "To take Caprock off this computer fully: https://caprock.dev/uninstall/"

// sayUninstallPage prints uninstallPageLine when a person reads out. Piped or
// redirected output, a script's or the desktop app's, stays as it was.
func sayUninstallPage(out io.Writer) {
	if isTerminal(out) {
		fmt.Fprintln(out, uninstallPageLine)
	}
}
