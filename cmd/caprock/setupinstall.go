package main

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/dspv/caprock/internal/userenv"
	"github.com/dspv/caprock/internal/userinstall"
)

// setupInstallCmd is `caprock setup install node|gh`: Node.js or the GitHub
// CLI installed on Windows for this user only, with no administrator prompt
// (internal/userinstall, issue #1095). The checklist's Install runs it in a
// shell tab, on this computer's own click or its linked laptop's; a person
// may run it too.
func setupInstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "install node|gh",
		Short: "Install Node.js or the GitHub CLI for this user only (Windows), with no administrator prompt",
		Long: "Downloads Node.js (the newest LTS, from nodejs.org) or the GitHub CLI (its latest release,\n" +
			"from github.com), keeps it only when its SHA-256 is the one its maker publishes beside it,\n" +
			"unpacks it into %LOCALAPPDATA%\\Programs and adds its folder to your user PATH (never the\n" +
			"machine's). Terminals opened afterwards find it; one already open does not: open a new one.\n" +
			"On macOS use Homebrew, on Linux the package manager.",
		Args:      cobra.ExactArgs(1),
		ValidArgs: []string{userinstall.Node, userinstall.GH},
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			res, err := userinstall.Install(cmd.Context(), args[0], userinstall.Options{
				GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
				Say:     func(s string) { fmt.Fprintln(out, "  "+s) },
				AddPath: userenv.AddUserPath,
			})
			if err != nil {
				return fmt.Errorf("%s was not installed: %w", userinstall.Label(args[0]), err)
			}
			fmt.Fprintf(out, "Installed %s %s for this user in %s.\n", userinstall.Label(args[0]), res.Source.Version, res.Dir)
			fmt.Fprintln(out, "Terminals opened from now on find it. One opened before, like this one, does not: open a new one.")
			return nil
		},
	}
}
