package main

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/dspv/caprock/internal/userenv"
	"github.com/dspv/caprock/internal/userinstall"
)

// setupInstallCmd is `caprock setup install node|gh|codex`: Node.js or the
// GitHub CLI installed on Windows for this user only, with no administrator
// prompt (internal/userinstall, issue #1095), or OpenAI's standalone Codex on
// Linux and macOS for a computer with no npm. The checklist's Install runs it
// in a shell tab, on this computer's own click or its linked laptop's; a
// person may run it too.
func setupInstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "install node|gh|codex",
		Short: "Install Node.js or the GitHub CLI (Windows), or Codex (Linux, macOS), for this user only",
		Long: "node, gh (Windows): downloads Node.js (the newest LTS, from nodejs.org) or the GitHub CLI\n" +
			"(its latest release, from github.com), keeps it only when its SHA-256 is the one its maker\n" +
			"publishes beside it, unpacks it into %LOCALAPPDATA%\\Programs and adds its folder to your user\n" +
			"PATH (never the machine's). Terminals opened afterwards find it; one already open does not:\n" +
			"open a new one. On macOS use Homebrew, on Linux the package manager.\n\n" +
			"codex (Linux, macOS): downloads OpenAI's standalone Codex from its latest release on\n" +
			"github.com/openai/codex, keeps it only when its SHA-256 is the one the release lists,\n" +
			"unpacks it into ~/.local/share/caprock/codex and links ~/.local/bin/codex to it. No root,\n" +
			"no Node.js. On Windows install Node.js, then npm install -g @openai/codex.",
		Args:      cobra.ExactArgs(1),
		ValidArgs: []string{userinstall.Node, userinstall.GH, userinstall.Codex},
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
			if args[0] == userinstall.Codex {
				if len(res.Path) == 0 {
					fmt.Fprintln(out, "Run it as codex.")
				} else {
					fmt.Fprintf(out, "Run it as %s, or as codex once %s is on your PATH.\n", res.Link, res.Path[0])
				}
				return nil
			}
			fmt.Fprintln(out, "Terminals opened from now on find it. One opened before, like this one, does not: open a new one.")
			return nil
		},
	}
}
