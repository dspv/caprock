package otherapps

import (
	"os"
	"path/filepath"
	"strings"
)

// Where each tool keeps its data, per OS. The table with what was seen on a
// real machine and what comes from the tool's docs is in
// .ai/28-other-apps.md; keep the two together.

// appData is the per-user application data folder: ~/Library/Application
// Support on macOS, %APPDATA% on Windows, $XDG_CONFIG_HOME on Linux.
func appData(env Env) string {
	switch env.GOOS {
	case "darwin":
		return filepath.Join(env.Home, "Library", "Application Support")
	case "windows":
		if env.AppData != "" {
			return env.AppData
		}
		return filepath.Join(env.Home, "AppData", "Roaming")
	default:
		if env.ConfigHome != "" {
			return env.ConfigHome
		}
		return filepath.Join(env.Home, ".config")
	}
}

func localAppData(env Env) string {
	if env.LocalAppData != "" {
		return env.LocalAppData
	}
	return filepath.Join(env.Home, "AppData", "Local")
}

// orcaDirs: Electron's userData for the app named "orca".
func orcaDirs(env Env) []string { return []string{filepath.Join(appData(env), "orca")} }

// OrcaDirs is where Orca keeps its data on this computer, none when its
// reading is switched off.
func OrcaDirs(env Env) []string {
	if env.Off[Orca] {
		return nil
	}
	return orcaDirs(env)
}

func antigravityDirs(env Env) []string {
	gemini := filepath.Join(env.Home, ".gemini")
	return []string{filepath.Join(gemini, "antigravity"), filepath.Join(gemini, "antigravity-cli"), filepath.Join(gemini, "antigravity-ide")}
}

func claudeAppDirs(env Env) []string {
	if env.GOOS == "linux" {
		return nil // no Claude desktop app for Linux
	}
	return []string{filepath.Join(appData(env), "Claude")}
}

func codexAppDirs(env Env) []string {
	switch env.GOOS {
	case "darwin":
		return []string{filepath.Join(appData(env), "Codex")}
	case "windows":
		return []string{filepath.Join(localAppData(env), "Codex")}
	}
	return nil
}

func t3Dirs(env Env) []string {
	return []string{filepath.Join(env.Home, ".t3"), filepath.Join(appData(env), "T3 Code (Alpha)")}
}

func conductorDirs(env Env) []string {
	if env.GOOS != "darwin" {
		return nil // macOS only
	}
	return []string{filepath.Join(appData(env), "com.conductor.app")}
}

func cmuxDirs(env Env) []string {
	if env.GOOS != "darwin" {
		return nil // macOS only
	}
	return []string{filepath.Join(appData(env), "cmux")}
}

func openCodeDirs(env Env) []string {
	return []string{filepath.Join(env.Home, ".local", "share", "opencode"), filepath.Join(localAppData(env), "opencode")}
}

func cursorDirs(env Env) []string { return []string{filepath.Join(appData(env), "Cursor")} }

// exists reports whether the path joined from parts exists. An empty first
// part means there is nothing to look at.
func exists(parts ...string) bool {
	if len(parts) == 0 || parts[0] == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(parts...))
	return err == nil
}

// anyExists reports whether any of the paths exists.
func anyExists(paths []string) bool {
	for _, p := range paths {
		if exists(p) {
			return true
		}
	}
	return false
}

// underAny reports whether dir is one of roots or inside one.
func underAny(dir string, roots []string) bool {
	if dir == "" {
		return false
	}
	d := filepath.Clean(dir)
	for _, r := range roots {
		r = filepath.Clean(r)
		if d == r || strings.HasPrefix(d, r+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// OrcaUserData is Orca's userData folders on this computer: its chats'
// scratch folders are under them (internal/orcavisual).
func OrcaUserData(env Env) []string { return orcaDirs(env) }
