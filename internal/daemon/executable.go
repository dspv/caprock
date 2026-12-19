package daemon

import (
	"os"

	"github.com/dspv/caprock/internal/config"
)

// stableExecutable is this binary's path as a user should write it into an
// agent's MCP config (ADR-078): the running executable as config.StablePath
// gives it. "" when the path cannot be read.
func stableExecutable() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return stablePath(exe)
}

func stablePath(exe string) string { return config.StablePath(exe) }
