package config

import (
	"os"
	"path/filepath"
	"testing"
)

// The layouts uv 0.13 and pipx made on 2026-12-27, links on PATH included.
func TestPyInstallOf(t *testing.T) {
	for _, tc := range []struct {
		env    string
		files  []string
		want   PyInstall
		update string
	}{
		{"share/uv/tools/caprock", []string{"pyvenv.cfg", "uv-receipt.toml"}, UvTool, "uv tool upgrade caprock"},
		{"uv/archive-v0/8PokvbsAvsXwPlOT", []string{"pyvenv.cfg"}, UvCache, ""},
		{"Application Support/pipx/venvs/caprock", []string{"pyvenv.cfg", "pipx_metadata.json"}, Pipx, "pipx upgrade caprock"},
		{"Caches/pipx/44f4e76302bde34", []string{"pyvenv.cfg", "pipx_metadata.json"}, PipxRun, ""},
		{"project/.venv", []string{"pyvenv.cfg"}, Pip, "pip install -U caprock"},
		{"Cellar/caprock/0.250.0", nil, NotPy, ""},
	} {
		root := t.TempDir()
		env := filepath.Join(root, filepath.FromSlash(tc.env))
		exe := filepath.Join(env, "bin", "caprock")
		if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, f := range append(tc.files, filepath.Join("bin", "caprock")) {
			if err := os.WriteFile(filepath.Join(env, f), nil, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		asked := []string{exe}
		link := filepath.Join(root, "caprock")
		if os.Symlink(exe, link) == nil { // Windows may not allow one
			asked = append(asked, link)
		}
		for _, p := range asked {
			got := PyInstallOf(p)
			if got != tc.want || got.UpdateCommand() != tc.update {
				t.Errorf("%s: %v, %q; want %v, %q", tc.env, got, got.UpdateCommand(), tc.want, tc.update)
			}
		}
	}
}
