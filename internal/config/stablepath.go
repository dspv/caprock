package config

import (
	"os"
	"path/filepath"
	"strings"
)

// StablePath is exe as it should be written down for later: itself, except
// that a Homebrew keg path (`<prefix>/Cellar/caprock/<version>/bin/<name>`),
// which the next upgrade deletes, is given as the `<prefix>/bin/<name>` link
// that survives it.
func StablePath(exe string) string {
	slash := filepath.ToSlash(exe)
	if i := strings.Index(slash, "/Cellar/caprock/"); i > 0 {
		// <version>/bin/<name>
		parts := strings.Split(slash[i+len("/Cellar/caprock/"):], "/")
		if len(parts) == 3 && parts[1] == "bin" {
			return filepath.FromSlash(slash[:i] + "/bin/" + parts[2])
		}
	}
	return exe
}

// LinkedStablePath is StablePath when that path is there, else exe: a keg that
// was never linked keeps its own path, which works until it is removed.
func LinkedStablePath(exe string) string {
	if p := StablePath(exe); p != exe {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return exe
}
