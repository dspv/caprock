package config

import (
	"os"
	"path/filepath"
	"strings"
)

// StablePath is exe as it should be written down for later: itself, except
// that a Homebrew keg path (`<prefix>/Cellar/caprock/<version>/bin/<name>`),
// which the next upgrade deletes, is given as the `<prefix>/bin/<name>` link
// that survives it, and a Nix store path (`/nix/store/<hash>-…/bin/<name>`),
// which an update leaves behind and a garbage collection deletes, as the
// profile link to the same file, when there is one.
func StablePath(exe string) string {
	slash := filepath.ToSlash(exe)
	if strings.HasPrefix(slash, "/nix/store/") {
		return profileLink(exe, nixProfiles())
	}
	if i := strings.Index(slash, "/Cellar/caprock/"); i > 0 {
		// <version>/bin/<name>
		parts := strings.Split(slash[i+len("/Cellar/caprock/"):], "/")
		if len(parts) == 3 && parts[1] == "bin" {
			return filepath.FromSlash(slash[:i] + "/bin/" + parts[2])
		}
	}
	return exe
}

// nixProfiles are the profiles a Nix package can be installed into: the user's
// own (its two places), home-manager's on NixOS, the system's, and the default
// one of a multi-user install.
func nixProfiles() []string {
	var ps []string
	if home, err := os.UserHomeDir(); err == nil {
		state := os.Getenv("XDG_STATE_HOME")
		if state == "" {
			state = filepath.Join(home, ".local", "state")
		}
		ps = append(ps, filepath.Join(home, ".nix-profile"), filepath.Join(state, "nix", "profile"))
		ps = append(ps, filepath.Join("/etc/profiles/per-user", filepath.Base(home)))
	}
	return append(ps, "/run/current-system/sw", "/nix/var/nix/profiles/default")
}

// profileLink is the first `<profile>/bin/<name>` that leads to exe, else exe:
// a copy started with `nix run` is in no profile, and a profile that holds
// another version must not be taken for this one.
func profileLink(exe string, profiles []string) string {
	want, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return exe
	}
	for _, p := range profiles {
		link := filepath.Join(p, "bin", filepath.Base(exe))
		if got, err := filepath.EvalSymlinks(link); err == nil && got == want {
			return link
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
