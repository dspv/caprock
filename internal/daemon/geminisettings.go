package daemon

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/hooks"
	"github.com/dspv/caprock/internal/userenv"
)

// A Gemini CLI session Caprock starts gets 2nd Brain through the one
// per-process settings file Gemini CLI reads: the system settings file,
// whose path GEMINI_CLI_SYSTEM_SETTINGS_PATH overrides
// (geminicli.com/docs/reference/configuration, read 2026-11-29). Nothing of
// the user's is edited. The file Caprock points it at is the machine's own
// system settings, copied as they are, with Caprock's two hooks and its MCP
// server added (ADR-115):
//
//   - SessionStart and BeforeAgent run `<shim> gemini`, which answers with
//     the preamble and with the memories a prompt names
//     (hookSpecificOutput.additionalContext; BeforeAgent's "is appended to
//     the prompt for this turn only").
//   - mcpServers.caprock starts `<caprock> mcp`, unless the user's settings
//     already do.
//
// Gemini CLI concatenates hook lists across its settings files and merges
// mcpServers by name, so the user's own hooks and servers still run beside
// these. The system file has the highest precedence; copying the real one
// keeps whatever an administrator set there.

// geminiSettingsDir is where the files live, under the data directory.
const geminiSettingsDir = "gemini"

// geminiHookTimeoutMs is each hook's timeout, in Gemini's milliseconds: the
// shim answers within its own budget (shim.brainBudget) whatever happens.
const geminiHookTimeoutMs = 3000

// geminiDefaultSystemSettings is where Gemini CLI reads the system settings
// file from when the variable is not set.
func geminiDefaultSystemSettings() string {
	switch runtime.GOOS {
	case "darwin":
		return "/Library/Application Support/GeminiCli/settings.json"
	case "windows":
		return `C:\ProgramData\gemini-cli\settings.json`
	default:
		return "/etc/gemini-cli/settings.json"
	}
}

// geminiSystemSettings writes the settings file for a Gemini session and
// returns its path, "" when there is nothing to give or the machine's own
// system file cannot be read (then the session starts as before: replacing
// a file Caprock cannot read would drop what it says). mcp is the caprock
// to register, "" for none.
func (d *Daemon) geminiSystemSettings(mcp string) (string, error) {
	if d.opt.DataDir == "" {
		return "", errors.New("no data directory")
	}
	base := userEnvValue("GEMINI_CLI_SYSTEM_SETTINGS_PATH")
	if base == "" {
		base = geminiDefaultSystemSettings()
	}
	root := hooks.NewObject()
	if b, err := os.ReadFile(base); err == nil { //nolint:gosec // the path Gemini CLI itself reads
		v, err := hooks.ParseOrdered(b)
		o, ok := v.(*hooks.Object)
		if err != nil || !ok {
			return "", errors.New("the machine's Gemini system settings are not a JSON object")
		}
		root = o
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err := addGeminiBrain(root, hooks.ShellCommand(hooks.ShimCommand(d.opt.DataDir))+" gemini", mcp); err != nil {
		return "", err
	}
	out, err := hooks.MarshalIndent(root)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(out)
	path := filepath.Join(d.opt.DataDir, geminiSettingsDir, "system-settings-"+hex.EncodeToString(sum[:6])+".json")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	if err := config.WriteFileAtomic(path, out, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// addGeminiBrain adds Caprock's hooks and MCP server to a Gemini settings
// object, in the shape geminicli.com/docs/hooks documents:
// {"hooks": {"BeforeAgent": [{"hooks": [{"name", "type": "command",
// "command", "timeout"}]}]}}. A key of another type than Gemini's is an
// error rather than a guess.
func addGeminiBrain(root *hooks.Object, command, mcp string) error {
	hk, ok := root.Get("hooks")
	if !ok {
		hk = hooks.NewObject()
		root.Set("hooks", hk)
	}
	ho, ok := hk.(*hooks.Object)
	if !ok {
		return errors.New("hooks is not an object")
	}
	for _, ev := range []string{"SessionStart", "BeforeAgent"} {
		h := hooks.NewObject()
		h.Set("name", "caprock-2nd-brain")
		h.Set("type", "command")
		h.Set("command", command)
		h.Set("timeout", float64(geminiHookTimeoutMs))
		group := hooks.NewObject()
		group.Set("hooks", []any{h})
		list, _ := ho.Get(ev)
		arr, ok := list.([]any)
		if list != nil && !ok {
			return errors.New("hooks." + ev + " is not a list")
		}
		ho.Set(ev, append(arr, group))
	}
	if mcp == "" {
		return nil
	}
	ms, ok := root.Get("mcpServers")
	if !ok {
		ms = hooks.NewObject()
		root.Set("mcpServers", ms)
	}
	mo, ok := ms.(*hooks.Object)
	if !ok {
		return errors.New("mcpServers is not an object")
	}
	if _, taken := mo.Get("caprock"); !taken {
		srv := hooks.NewObject()
		srv.Set("command", mcp)
		srv.Set("args", []any{"mcp"})
		mo.Set("caprock", srv)
	}
	return nil
}

// userEnvValue is key in the login shell's environment, if resolved, else
// the daemon's own.
func userEnvValue(key string) string {
	env := userenv.Cached()
	for i := len(env) - 1; i >= 0; i-- {
		if k, v, ok := strings.Cut(env[i], "="); ok && k == key {
			return v
		}
	}
	return os.Getenv(key)
}
