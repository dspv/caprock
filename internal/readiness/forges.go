package readiness

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// What a computer holds for git and its forges, read from files the way
// GHSignedIn reads the GitHub CLI's (ADR-099: presence only, never a token's
// content): the global Git identity, the GitHub CLI's signed-in user, the
// GitLab CLI's signed-in hosts, and an SSH key. The laptop reads its own to
// say what it can bring to a linked computer (internal/carry), and that
// computer reads its own for its checklist's rows.

// GitIdentity is the global Git name and email: user.name and user.email in
// $XDG_CONFIG_HOME/git/config (else ~/.config/git/config), then ~/.gitconfig,
// the later file winning as Git reads them (git-config(1), FILES). Includes
// are not followed: an identity only an include sets reads as none, and the
// row offers to set one.
func GitIdentity(home string, getenv func(string) string) (name, email string) {
	var files []string
	if x := getenv("XDG_CONFIG_HOME"); x != "" {
		files = append(files, filepath.Join(x, "git", "config"))
	} else if home != "" {
		files = append(files, filepath.Join(home, ".config", "git", "config"))
	}
	if home != "" {
		files = append(files, filepath.Join(home, ".gitconfig"))
	}
	for _, f := range files {
		n, e := gitUser(f)
		if n != "" {
			name = n
		}
		if e != "" {
			email = e
		}
	}
	return name, email
}

// gitUser reads name and email from the [user] section of one Git config
// file.
func gitUser(path string) (name, email string) {
	f, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer func() { _ = f.Close() }()
	in := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || l[0] == '#' || l[0] == ';' {
			continue
		}
		if l[0] == '[' {
			sec := strings.ToLower(strings.TrimSpace(strings.Trim(l, "[]")))
			in = sec == "user"
			continue
		}
		if !in {
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
			v = v[1 : len(v)-1]
		}
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "name":
			name = v
		case "email":
			email = v
		}
	}
	return name, email
}

// GHUser is the GitHub CLI's signed-in user for github.com, from hosts.yml's
// `user:` under `github.com:`; "" when it names none.
func GHUser(hostsPath string) string {
	for _, h := range yamlHosts(hostsPath, false) {
		if h.Host == "github.com" {
			return h.User
		}
	}
	return ""
}

// ForgeHost is a host a forge's CLI is signed in to, and as whom.
type ForgeHost struct {
	Host string `json:"host"`
	User string `json:"user,omitempty"`
}

// GLabConfigs are the GitLab CLI's config.yml candidates, first found wins:
// $GLAB_CONFIG_DIR, else $XDG_CONFIG_HOME/glab-cli, else the system's config
// folder (~/Library/Application Support/glab-cli on macOS, %AppData%\glab-cli
// on Windows), then the legacy ~/.config/glab-cli (glab's README, read
// 2026-11-29).
func GLabConfigs(goos, home string, getenv func(string) string) []string {
	if d := getenv("GLAB_CONFIG_DIR"); d != "" {
		return []string{filepath.Join(d, "config.yml")}
	}
	var out []string
	if d := getenv("XDG_CONFIG_HOME"); d != "" {
		out = append(out, filepath.Join(d, "glab-cli", "config.yml"))
	}
	switch goos {
	case "darwin":
		if home != "" {
			out = append(out, filepath.Join(home, "Library", "Application Support", "glab-cli", "config.yml"))
		}
	case "windows":
		if d := getenv("AppData"); d != "" {
			out = append(out, filepath.Join(d, "glab-cli", "config.yml"))
		}
	}
	if home != "" {
		out = append(out, filepath.Join(home, ".config", "glab-cli", "config.yml"))
	}
	return out
}

// GLabHosts are the hosts the GitLab CLI is signed in to: GITLAB_TOKEN in
// the environment (for GITLAB_HOST, else gitlab.com), and every host in
// every config.yml found that holds a token or names a user (a token kept in
// the keyring leaves only the user). Only whether a token line has a value
// is looked at.
func GLabHosts(paths []string, getenv func(string) string) []ForgeHost {
	var out []ForgeHost
	seen := map[string]bool{}
	if getenv("GITLAB_TOKEN") != "" {
		h := hostOnly(getenv("GITLAB_HOST"))
		if h == "" {
			h = "gitlab.com"
		}
		out = append(out, ForgeHost{Host: h})
		seen[h] = true
	}
	// Every config there, not the first found: a Mac can hold glab's
	// ~/Library/Application Support/glab-cli (an older glab's, or one made
	// by its first run) beside the ~/.config/glab-cli that `glab auth login`
	// wrote, and reading only the first left a sign-in brought there open on
	// the checklist under its own ✓ line (the owner's M5, 2026-12-17).
	for _, p := range paths {
		if !regularFile(p) {
			continue
		}
		for _, h := range yamlHosts(p, true) {
			if !seen[h.Host] {
				seen[h.Host] = true
				out = append(out, h)
			}
		}
	}
	return out
}

// hostOnly is a GITLAB_HOST value as a host: no scheme, no path.
func hostOnly(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "https://"), "http://")
	v, _, _ = strings.Cut(v, "/")
	return v
}

// yamlHosts reads the `hosts:` map of a gh hosts.yml or glab config.yml:
// gh's hosts are at the top level, glab's under `hosts:` (nested). A host
// counts when it holds a token with a value or a user; for gh (not nested),
// whose token is usually in the keyring, every host counts. The token's
// value is never kept.
func yamlHosts(path string, nested bool) []ForgeHost {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	var out []ForgeHost
	inHosts := !nested
	hostIndent := -1
	var cur *ForgeHost
	token := false
	flush := func() {
		if cur != nil && (cur.User != "" || token || !nested) {
			out = append(out, *cur)
		}
		cur, token = nil, false
	}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		raw := strings.TrimRight(sc.Text(), " \t\r")
		t := strings.TrimLeft(raw, " \t")
		if t == "" || t[0] == '#' {
			continue
		}
		indent := len(raw) - len(t)
		if nested && indent == 0 {
			flush()
			inHosts = t == "hosts:"
			hostIndent = -1
			continue
		}
		if !inHosts {
			continue
		}
		k, v, ok := strings.Cut(t, ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if hostIndent < 0 && v == "" {
			hostIndent = indent
		}
		if indent == hostIndent && v == "" {
			flush()
			cur = &ForgeHost{Host: strings.Trim(k, `"'`)}
			continue
		}
		if cur == nil || indent <= hostIndent {
			continue
		}
		switch k {
		case "user":
			cur.User = strings.Trim(v, `"'`)
		case "token":
			token = v != "" && v != `""` && v != "''" && v != "null" && v != "~"
		}
	}
	flush()
	return out
}

// SSHKeyPath is the key the checklist's SSH key row makes and registers:
// ~/.ssh/id_ed25519, the name ssh tries first for an Ed25519 key.
func SSHKeyPath(home string) string {
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".ssh", "id_ed25519")
}
