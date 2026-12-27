package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dspv/caprock/internal/config"
)

// lastingCommands start the service, or write this program's path where it is
// read again later: a login item, an agent's settings.
var lastingCommands = map[string]bool{
	"up": true, "service": true, "hooks": true, "setup": true, "join": true, "machines": true, "remote": true, "team": true, "module": true,
}

// refuseFromCache stops a lasting command in a copy that uvx, pipx run or
// npx put in a cache: the cache can be emptied at any time, and what points into it
// would then fail on every step of an agent. `uvx caprock cost` and the other
// questions run as they are.
func refuseFromCache(cmd *cobra.Command, how config.PkgInstall) error {
	if !how.Cached() {
		return nil
	}
	name := cmd.CommandPath()
	top := strings.Fields(name)
	if len(top) < 2 || !lastingCommands[top[1]] {
		return nil
	}
	return fmt.Errorf("this copy of Caprock runs from a cache that can be emptied at any time, so `%s` needs an installed one:\n\n  %s\n  %s", name, how.InstallCommand(), name)
}
