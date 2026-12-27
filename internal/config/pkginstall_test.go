package config

import (
	"os"
	"path/filepath"
	"testing"
)

// The layouts uv 0.13 and pipx made on 2026-12-27, links on PATH included.
func TestPkgInstallOf(t *testing.T) {
	for _, tc := range []struct {
		env    string
		files  []string
		want   PkgInstall
		update string
	}{
		{"share/uv/tools/caprock", []string{"pyvenv.cfg", "uv-receipt.toml"}, UvTool, "uv tool upgrade caprock"},
		{"uv/archive-v0/8PokvbsAvsXwPlOT", []string{"pyvenv.cfg"}, UvCache, ""},
		{"Application Support/pipx/venvs/caprock", []string{"pyvenv.cfg", "pipx_metadata.json"}, Pipx, "pipx upgrade caprock"},
		{"Caches/pipx/44f4e76302bde34", []string{"pyvenv.cfg", "pipx_metadata.json"}, PipxRun, ""},
		{"project/.venv", []string{"pyvenv.cfg"}, Pip, "pip install -U caprock"},
		{"Cellar/caprock/0.250.0", nil, NotPkg, ""},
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
			got := PkgInstallOf(p)
			if got != tc.want || got.UpdateCommand() != tc.update {
				t.Errorf("%s: %v, %q; want %v, %q", tc.env, got, got.UpdateCommand(), tc.want, tc.update)
			}
		}
	}
}

func TestNpmInstallOf(t *testing.T) {
	for _, tc := range []struct {
		exe    string
		want   PkgInstall
		in     bool
		update string
	}{
		{"/opt/homebrew/lib/node_modules/@caprock/cli/node_modules/@caprock/darwin-arm64/bin/caprock", NpmGlobal, true, "npm install -g @caprock/cli@latest"},
		{"/home/a/.nvm/versions/node/v24.1.0/lib/node_modules/@caprock/linux-x64/bin/caprock", NpmGlobal, true, "npm install -g @caprock/cli@latest"},
		{`C:\Users\a\AppData\Roaming\npm\node_modules\@caprock\cli\node_modules\@caprock\win32-x64\bin\caprock.exe`, NpmGlobal, true, "npm install -g @caprock/cli@latest"},
		{"/home/a/.npm/_npx/0a1b2c/node_modules/@caprock/linux-x64/bin/caprock", Npx, true, ""},
		{`C:\Users\a\AppData\Local\npm-cache\_npx\0a1b2c\node_modules\@caprock\win32-x64\bin\caprock.exe`, Npx, true, ""},
		{"/home/a/shop/node_modules/@caprock/linux-x64/bin/caprock", NotPkg, true, ""},
		{"/home/a/.local/share/pnpm/global/5/lib/node_modules/.pnpm/x/bin/caprock", NotPkg, true, ""},
		{"/usr/local/bin/caprock", NotPkg, false, ""},
	} {
		got, in := npmInstallOf(tc.exe)
		if got != tc.want || in != tc.in || got.UpdateCommand() != tc.update {
			t.Errorf("%s: %v, %v, %q", tc.exe, got, in, got.UpdateCommand())
		}
	}
}
