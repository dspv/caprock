package main

import (
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/config"
)

// What lasts is refused from a cache, with the command that installs; every
// question still runs, and an installed copy refuses nothing.
func TestCachedCopyRefusesWhatLasts(t *testing.T) {
	for _, tc := range []struct {
		args []string
		how  config.PkgInstall
		want string
	}{
		{[]string{"up"}, config.UvCache, "uv tool install caprock\n  caprock up"},
		{[]string{"service", "install"}, config.UvCache, "uv tool install caprock\n  caprock service install"},
		{[]string{"hooks", "install"}, config.PipxRun, "pipx install caprock\n  caprock hooks install"},
		{[]string{"up"}, config.Npx, "npm install -g @caprock/cli\n  caprock up"},
		{[]string{"cost"}, config.Npx, ""},
		{[]string{"cost"}, config.UvCache, ""},
		{[]string{"search"}, config.UvCache, ""},
		{[]string{"up"}, config.UvTool, ""},
		{[]string{"up"}, config.Pip, ""},
		{[]string{"up"}, config.NotPkg, ""},
	} {
		cmd, _, err := newRoot().Find(tc.args)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if err := refuseFromCache(cmd, tc.how); err != nil {
			got = err.Error()
		}
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%v from %v: %q, want %q", tc.args, tc.how, got, tc.want)
		}
	}
	// A renamed command would leave its entry behind, unguarded.
	for name := range lastingCommands {
		if c, _, err := newRoot().Find([]string{name}); err != nil || c.Name() != name {
			t.Errorf("no command %q", name)
		}
	}
}
