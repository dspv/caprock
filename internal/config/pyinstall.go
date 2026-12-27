package config

import (
	"os"
	"path/filepath"
)

// PyInstall is how Python's tools put this copy of Caprock here: PyPI's
// `caprock` holds the same three programs (packaging/pypi).
type PyInstall int

const (
	NotPy   PyInstall = iota
	UvTool            // uv tool install caprock
	Pipx              // pipx install caprock
	Pip               // pip install caprock, in an environment
	UvCache           // uvx caprock: a cache `uv cache clean` empties
	PipxRun           // pipx run caprock: a cache pipx empties after 14 days
)

// Cached reports whether the copy may be gone tomorrow. Nothing that lasts, a
// login item or a line in an agent's settings, may point at one.
func (p PyInstall) Cached() bool { return p == UvCache || p == PipxRun }

// InstallCommand is the command that installs for good what a cached copy ran
// once.
func (p PyInstall) InstallCommand() string {
	if p == PipxRun {
		return "pipx install caprock"
	}
	return "uv tool install caprock"
}

// PyInstallOf is how exe was installed, following the links uv and pipx put
// on PATH. It looks at the environment around the program, so a folder the
// user moved with UV_TOOL_DIR, UV_CACHE_DIR or PIPX_HOME is known too.
func PyInstallOf(exe string) PyInstall {
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	env := filepath.Dir(filepath.Dir(exe)) // <env>/bin/caprock, <env>\Scripts\caprock.exe
	has := func(name string) bool { _, err := os.Stat(filepath.Join(env, name)); return err == nil }
	switch up := filepath.Dir(env); {
	case has("uv-receipt.toml"):
		return UvTool
	case !has("pyvenv.cfg"):
		return NotPy
	case filepath.Base(up) == "archive-v0", filepath.Base(up) == "environments-v2":
		return UvCache
	case has("pipx_metadata.json") && filepath.Base(up) == "venvs":
		return Pipx
	case has("pipx_metadata.json"): // <pipx's cache>/<hash>
		return PipxRun
	}
	return Pip
}

// PyInstallHere is PyInstallOf for this process.
func PyInstallHere() PyInstall {
	exe, err := os.Executable()
	if err != nil {
		return NotPy
	}
	return PyInstallOf(exe)
}

// UpdateCommand is the command that updates such a copy, "" for one Python's
// tools did not install or that nothing updates in place.
func (p PyInstall) UpdateCommand() string {
	switch p {
	case UvTool:
		return "uv tool upgrade caprock"
	case Pipx:
		return "pipx upgrade caprock"
	case Pip:
		return "pip install -U caprock"
	}
	return ""
}
