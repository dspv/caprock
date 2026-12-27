package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// PkgInstall is how Python's or Node's tools put this copy of Caprock here:
// `caprock` on PyPI and `@caprock/cli` on npm hold the same three programs
// (npm refuses the bare name: too similar to another package's).
type PkgInstall int

const (
	NotPkg    PkgInstall = iota
	UvTool               // uv tool install caprock
	Pipx                 // pipx install caprock
	Pip                  // pip install caprock, in an environment
	UvCache              // uvx caprock: a cache `uv cache clean` empties
	PipxRun              // pipx run caprock: a cache pipx empties after 14 days
	NpmGlobal            // npm install -g @caprock/cli
	Npx                  // npx @caprock/cli: npm's own cache
)

// Cached reports whether the copy may be gone tomorrow. Nothing that lasts, a
// login item or a line in an agent's settings, may point at one.
func (p PkgInstall) Cached() bool { return p == UvCache || p == PipxRun || p == Npx }

// InstallCommand is the command that installs for good what a cached copy ran
// once.
func (p PkgInstall) InstallCommand() string {
	switch p {
	case PipxRun:
		return "pipx install caprock"
	case Npx:
		return "npm install -g @caprock/cli"
	}
	return "uv tool install caprock"
}

// PkgInstallOf is how exe was installed, following the links uv and pipx put
// on PATH. It looks at the environment around the program, so a folder the
// user moved with UV_TOOL_DIR, UV_CACHE_DIR or PIPX_HOME is known too.
func PkgInstallOf(exe string) PkgInstall {
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	if p, ok := npmInstallOf(exe); ok {
		return p
	}
	env := filepath.Dir(filepath.Dir(exe)) // <env>/bin/caprock, <env>\Scripts\caprock.exe
	has := func(name string) bool { _, err := os.Stat(filepath.Join(env, name)); return err == nil }
	switch up := filepath.Dir(env); {
	case has("uv-receipt.toml"):
		return UvTool
	case !has("pyvenv.cfg"):
		return NotPkg
	case filepath.Base(up) == "archive-v0", filepath.Base(up) == "environments-v2":
		return UvCache
	case has("pipx_metadata.json") && filepath.Base(up) == "venvs":
		return Pipx
	case has("pipx_metadata.json"): // <pipx's cache>/<hash>
		return PipxRun
	}
	return Pip
}

// npmInstallOf is PkgInstallOf for a program in a node_modules folder. One it
// cannot place, a project's own copy or another package manager's, is NotPkg:
// no command is better than one that updates another copy.
func npmInstallOf(exe string) (PkgInstall, bool) {
	parts := strings.Split(strings.ReplaceAll(exe, `\`, "/"), "/")
	i := slices.Index(parts, "node_modules")
	if i < 0 {
		return NotPkg, false
	}
	// <npm's cache>/_npx/<hash>/node_modules
	if i >= 2 && parts[i-2] == "_npx" {
		return Npx, true
	}
	// <prefix>/lib/node_modules; on Windows %AppData%\npm\node_modules, or
	// beside node.exe itself.
	if i >= 1 && slices.Contains([]string{"lib", "npm", "nodejs"}, parts[i-1]) && !slices.Contains(parts, ".pnpm") {
		return NpmGlobal, true
	}
	return NotPkg, true
}

// PkgInstallHere is PkgInstallOf for this process.
func PkgInstallHere() PkgInstall {
	exe, err := os.Executable()
	if err != nil {
		return NotPkg
	}
	return PkgInstallOf(exe)
}

// UpdateCommand is the command that updates such a copy, "" for one these
// tools did not install or that nothing updates in place.
func (p PkgInstall) UpdateCommand() string {
	switch p {
	case UvTool:
		return "uv tool upgrade caprock"
	case Pipx:
		return "pipx upgrade caprock"
	case Pip:
		return "pip install -U caprock"
	case NpmGlobal:
		return "npm install -g @caprock/cli@latest"
	}
	return ""
}
