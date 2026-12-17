package carry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// The cloud CLIs whose profile files are brought (ADR-129), each its own
// item and its own tick.
const (
	WhatAWS      = "aws"
	WhatHcloud   = "hcloud"
	WhatWrangler = "wrangler"
)

// CloudProviders are the providers brought, in the order the screen lists
// them.
var CloudProviders = []string{WhatAWS, WhatHcloud, WhatWrangler}

// IsCloud reports a cloud provider's item.
func IsCloud(what string) bool {
	for _, p := range CloudProviders {
		if p == what {
			return true
		}
	}
	return false
}

// CloudLabel is a provider as a person reads it.
func CloudLabel(p string) string {
	switch p {
	case WhatAWS:
		return "AWS"
	case WhatHcloud:
		return "Hetzner Cloud"
	case WhatWrangler:
		return "Cloudflare Wrangler"
	}
	return p
}

const maxCloudFile = 1 << 20

// CloudOffer is one provider's profiles here: their names, never a value.
type CloudOffer struct {
	Provider string   `json:"provider"`
	Label    string   `json:"label"`
	Profiles []string `json:"profiles"`
	// SSO are the profiles that sign in with AWS IAM Identity Center: their
	// config goes, their sign-in does not (`aws sso login` there).
	SSO   []string `json:"sso,omitempty"`
	Files []string `json:"files"`
	Note  string   `json:"note,omitempty"`
}

// SignInThere is a cloud CLI found here whose sign-in is not brought: too
// big and bound to this computer. The screen says to sign in there.
type SignInThere struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Command string `json:"command"`
}

// Cloud is one provider's files in flight, named relative to its folder.
type Cloud struct {
	Files []File `json:"files"`
}

// cloudFile is one file a provider keeps: its name in flight and its path
// on this computer.
type cloudFile struct{ name, path string }

func (e Env) awsFiles() []cloudFile {
	cfg := strings.TrimSpace(e.getenv("AWS_CONFIG_FILE"))
	if cfg == "" || !filepath.IsAbs(cfg) {
		cfg = filepath.Join(e.Home, ".aws", "config")
	}
	cred := strings.TrimSpace(e.getenv("AWS_SHARED_CREDENTIALS_FILE"))
	if cred == "" || !filepath.IsAbs(cred) {
		cred = filepath.Join(e.Home, ".aws", "credentials")
	}
	return []cloudFile{{"config", cfg}, {"credentials", cred}}
}

func (e Env) hcloudFile() string {
	if p := strings.TrimSpace(e.getenv("HCLOUD_CONFIG")); p != "" && filepath.IsAbs(p) {
		return p
	}
	// hetznercloud/cli internal/state/config/config_unix.go, read 2026-12-17.
	return filepath.Join(e.Home, ".config", "hcloud", "cli.toml")
}

// WranglerDir is Wrangler's global folder, as its source resolves it
// (cloudflare/workers-sdk, packages/workers-utils/src/
// global-wrangler-config-path.ts and xdg-app-paths.ts, read 2026-12-17): a
// legacy ~/.wrangler when it is there, else .wrangler under
// $XDG_CONFIG_HOME, else under ~/Library/Preferences on macOS, %APPDATA%\
// xdg.config on Windows, ~/.config elsewhere. `wrangler login` keeps its
// sign-in in config/default.toml there.
func (e Env) WranglerDir() string {
	legacy := filepath.Join(e.Home, ".wrangler")
	if st, err := os.Stat(legacy); err == nil && st.IsDir() {
		return legacy
	}
	base := strings.TrimSpace(e.getenv("XDG_CONFIG_HOME"))
	if base == "" {
		switch e.GOOS {
		case "darwin":
			base = filepath.Join(e.Home, "Library", "Preferences")
		case "windows":
			app := strings.TrimSpace(e.getenv("APPDATA"))
			if app == "" {
				app = filepath.Join(e.Home, "AppData", "Roaming")
			}
			base = filepath.Join(app, "xdg.config")
		default:
			base = filepath.Join(e.Home, ".config")
		}
	}
	return filepath.Join(base, ".wrangler")
}

var tomlNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}\.toml$`)

func (e Env) wranglerFiles() []cloudFile {
	dir := filepath.Join(e.WranglerDir(), "config")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []cloudFile
	for _, ent := range ents {
		if ent.Type().IsRegular() && tomlNameRe.MatchString(ent.Name()) {
			out = append(out, cloudFile{ent.Name(), filepath.Join(dir, ent.Name())})
		}
	}
	return out
}

// cloudFiles are a provider's files: the names it may bring and where they
// are on this computer.
func (e Env) cloudFiles(p string) []cloudFile {
	switch p {
	case WhatAWS:
		return e.awsFiles()
	case WhatHcloud:
		if e.GOOS == "windows" {
			return nil
		}
		return []cloudFile{{"cli.toml", e.hcloudFile()}}
	case WhatWrangler:
		return e.wranglerFiles()
	}
	return nil
}

func readSmall(p string) ([]byte, bool) {
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxCloudFile {
		return nil, false
	}
	b, err := os.ReadFile(p)
	return b, err == nil
}

// cloudOffers are the providers with profiles here.
func (e Env) cloudOffers() []CloudOffer {
	out := []CloudOffer{}
	for _, p := range CloudProviders {
		var got []File
		for _, f := range e.cloudFiles(p) {
			if b, ok := readSmall(f.path); ok {
				got = append(got, File{Path: f.name, Data: b})
			}
		}
		if len(got) == 0 {
			continue
		}
		o := CloudOffer{Provider: p, Label: CloudLabel(p), Profiles: []string{}, Files: []string{}}
		for _, f := range got {
			o.Files = append(o.Files, f.Path)
		}
		o.Profiles, o.SSO = cloudProfiles(p, got)
		switch {
		case len(o.SSO) > 0:
			o.Note = "Sign in there with aws sso login for " + strings.Join(o.SSO, ", ") + ": the config goes, the sign-in does not."
		case p == WhatWrangler:
			o.Note = "Wrangler renews its sign-in; if it stops working on one computer, run wrangler login there."
		}
		out = append(out, o)
	}
	return out
}

// cloudProfiles names the profiles in a provider's files: AWS's [default],
// [profile x] and credentials' [x] (and which sign in with SSO), hcloud's
// contexts, Wrangler's files by name.
func cloudProfiles(p string, files []File) (names, sso []string) {
	set := map[string]bool{}
	ssoSet := map[string]bool{}
	for _, f := range files {
		switch p {
		case WhatAWS:
			cur := ""
			for _, l := range strings.Split(string(f.Data), "\n") {
				l = strings.TrimSpace(l)
				if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
					sec := strings.TrimSpace(strings.Trim(l, "[]"))
					cur = ""
					switch {
					case f.Path == "credentials":
						cur = sec
					case sec == "default":
						cur = sec
					case strings.HasPrefix(sec, "profile "):
						cur = strings.TrimSpace(strings.TrimPrefix(sec, "profile "))
					}
					if cur != "" {
						set[cur] = true
					}
					continue
				}
				k, _, ok := strings.Cut(l, "=")
				if ok && cur != "" && f.Path == "config" {
					switch strings.TrimSpace(k) {
					case "sso_start_url", "sso_session":
						ssoSet[cur] = true
					}
				}
			}
		case WhatHcloud:
			in := false
			for _, l := range strings.Split(string(f.Data), "\n") {
				l = strings.TrimSpace(l)
				if strings.HasPrefix(l, "[") {
					in = l == "[[contexts]]"
					continue
				}
				if k, v, ok := strings.Cut(l, "="); ok && in && strings.TrimSpace(k) == "name" {
					set[strings.Trim(strings.TrimSpace(v), `"'`)] = true
				}
			}
		case WhatWrangler:
			set[strings.TrimSuffix(f.Path, ".toml")] = true
		}
	}
	for n := range set {
		if n != "" {
			names = append(names, n)
		}
	}
	for n := range ssoSet {
		sso = append(sso, n)
	}
	sort.Strings(names)
	sort.Strings(sso)
	if names == nil {
		names = []string{}
	}
	return names, sso
}

// signInThere are the cloud CLIs here whose sign-in is not brought.
func (e Env) signInThere() []SignInThere {
	out := []SignInThere{}
	gc := strings.TrimSpace(e.getenv("CLOUDSDK_CONFIG"))
	if gc == "" {
		gc = filepath.Join(e.Home, ".config", "gcloud")
		if e.GOOS == "windows" && e.getenv("APPDATA") != "" {
			gc = filepath.Join(e.getenv("APPDATA"), "gcloud")
		}
	}
	if st, err := os.Stat(gc); err == nil && st.IsDir() {
		out = append(out, SignInThere{ID: "gcloud", Label: "Google Cloud CLI", Command: "gcloud auth login"})
	}
	az := strings.TrimSpace(e.getenv("AZURE_CONFIG_DIR"))
	if az == "" {
		az = filepath.Join(e.Home, ".azure")
	}
	if st, err := os.Stat(az); err == nil && st.IsDir() {
		out = append(out, SignInThere{ID: "az", Label: "Azure CLI", Command: "az login"})
	}
	return out
}

func (e Env) readCloud(p string) (Payload, error) {
	var files []File
	for _, f := range e.cloudFiles(p) {
		if b, ok := readSmall(f.path); ok {
			files = append(files, File{Path: f.name, Data: b, Mode: 0o600})
		}
	}
	if p == WhatAWS {
		files = awsConfigOnlyForSSO(files)
	}
	if len(files) == 0 {
		return Payload{}, ErrNothing
	}
	return Payload{What: p, Cloud: &Cloud{Files: files}}, nil
}

// awsConfigOnlyForSSO leaves the credentials of a profile that signs in
// with SSO out: only its config goes, and it signs in there with `aws sso
// login`. The credentials file goes only with a profile left in it.
func awsConfigOnlyForSSO(files []File) []File {
	_, sso := cloudProfiles(WhatAWS, files)
	if len(sso) == 0 {
		return files
	}
	drop := map[string]bool{}
	for _, s := range sso {
		drop[s] = true
	}
	var out []File
	for _, f := range files {
		if f.Path != "credentials" {
			out = append(out, f)
			continue
		}
		var keep []string
		skip, kept := false, false
		for _, l := range strings.Split(string(f.Data), "\n") {
			t := strings.TrimSpace(l)
			if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
				skip = drop[strings.TrimSpace(strings.Trim(t, "[]"))]
				if !skip {
					kept = true
				}
			}
			if !skip {
				keep = append(keep, l)
			}
		}
		if kept {
			f.Data = []byte(strings.Join(keep, "\n"))
			out = append(out, f)
		}
	}
	return out
}

// cloudDest is where a provider's file named name goes here, or "" for a
// name it does not keep.
func (e Env) cloudDest(p, name string) string {
	switch p {
	case WhatAWS:
		for _, f := range e.awsFiles() {
			if f.name == name {
				return f.path
			}
		}
	case WhatHcloud:
		if name == "cli.toml" && e.GOOS != "windows" {
			return e.hcloudFile()
		}
	case WhatWrangler:
		if tomlNameRe.MatchString(name) {
			return filepath.Join(e.WranglerDir(), "config", name)
		}
	}
	return ""
}

// applyCloud writes a provider's files here, 0600 in a 0700 folder, the
// ones there before kept as .caprock-backup.
func (e Env) applyCloud(p string, c *Cloud) (Result, error) {
	if c == nil || len(c.Files) == 0 {
		return Result{}, errors.New("no " + CloudLabel(p) + " files arrived")
	}
	var wrote []File
	for _, f := range c.Files {
		dest := e.cloudDest(p, f.Path)
		if dest == "" || len(f.Data) > maxCloudFile {
			return Result{}, fmt.Errorf("%s: %q is not a file Caprock brings", CloudLabel(p), f.Path)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return Result{}, err
		}
		if err := e.writeBacked(p, dest, f.Data, 0o600); err != nil {
			return Result{}, err
		}
		wrote = append(wrote, f)
	}
	names, sso := cloudProfiles(p, wrote)
	detail := CloudLabel(p) + ": " + plural(len(names), "profile", "profiles")
	if len(names) > 0 {
		detail += " (" + strings.Join(names, ", ") + ")"
	}
	if len(sso) > 0 {
		detail += "; sign in there with aws sso login for " + strings.Join(sso, ", ")
	}
	return Result{What: p, Detail: detail}, nil
}

// removeCopied puts back what a copy wrote here for what: the file there
// before, or none.
func (e Env) removeCopied(what string) error {
	_, err := e.manifest().undo(what)
	return err
}

// readBundle is Read for the items that copy files (ADR-129).
func (e Env) readBundle(ctx context.Context, what string, include []string) (Payload, error) {
	if what == WhatTerminal {
		return e.readTerminal(ctx, include)
	}
	return e.readCloud(what)
}
