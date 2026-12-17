package carry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// A secret access key made at run time, never a literal.
var fakeAWSSecret = strings.Repeat("wJalr", 8)

func cloudLaptop(t *testing.T, goos string) Env {
	t.Helper()
	home := t.TempDir()
	put(t, filepath.Join(home, ".aws", "config"), "[default]\nregion = eu-west-1\n\n[profile prod]\nsso_session = corp\nsso_account_id = 1\n\n[profile ci]\nregion = us-east-1\n\n[sso-session corp]\nsso_start_url = https://corp.awsapps.com/start\n")
	put(t, filepath.Join(home, ".aws", "credentials"), "[default]\naws_access_key_id = "+fakeAWS+"\naws_secret_access_key = "+fakeAWSSecret+"\n[prod]\naws_session_token = cached\n")
	put(t, filepath.Join(home, ".config", "hcloud", "cli.toml"), "active_context = \"work\"\n\n[[contexts]]\n  name = \"work\"\n  token = \""+strings.Repeat("t", 64)+"\"\n\n[[contexts]]\n  name = \"home\"\n  token = \"x\"\n")
	wd := Env{GOOS: goos, Home: home, Getenv: func(string) string { return "" }}.WranglerDir()
	put(t, filepath.Join(wd, "config", "default.toml"), "oauth_token = \"x\"\n")
	if err := os.MkdirAll(filepath.Join(home, ".config", "gcloud"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".azure"), 0o700); err != nil {
		t.Fatal(err)
	}
	return Env{GOOS: goos, Home: home, Run: (&fakeRun{}).run}
}

func TestCloudOfferNamesProfilesOnly(t *testing.T) {
	e := cloudLaptop(t, "darwin")
	o := e.Offer()
	if len(o.Cloud) != 3 {
		t.Fatalf("cloud %+v", o.Cloud)
	}
	aws, hc, wr := o.Cloud[0], o.Cloud[1], o.Cloud[2]
	if aws.Provider != WhatAWS || !slices.Equal(aws.Profiles, []string{"ci", "default", "prod"}) || !slices.Equal(aws.SSO, []string{"prod"}) || !strings.Contains(aws.Note, "aws sso login") {
		t.Fatalf("aws %+v", aws)
	}
	if hc.Provider != WhatHcloud || !slices.Equal(hc.Profiles, []string{"home", "work"}) {
		t.Fatalf("hcloud %+v", hc)
	}
	if wr.Provider != WhatWrangler || !slices.Equal(wr.Profiles, []string{"default"}) {
		t.Fatalf("wrangler %+v", wr)
	}
	if len(o.SignInThere) != 2 || o.SignInThere[0].Command != "gcloud auth login" || o.SignInThere[1].Command != "az login" {
		t.Fatalf("sign in there %+v", o.SignInThere)
	}
	if b := fmt.Sprintf("%+v", o); strings.Contains(b, fakeAWS) || strings.Contains(b, fakeAWSSecret) {
		t.Fatal("the offer holds a value")
	}
}

func TestWranglerDir(t *testing.T) {
	home := t.TempDir()
	env := func(goos, xdg string) Env {
		return Env{GOOS: goos, Home: home, Getenv: func(k string) string {
			if k == "XDG_CONFIG_HOME" {
				return xdg
			}
			return ""
		}}
	}
	if got := env("darwin", "").WranglerDir(); got != filepath.Join(home, "Library", "Preferences", ".wrangler") {
		t.Fatal(got)
	}
	if got := env("linux", "").WranglerDir(); got != filepath.Join(home, ".config", ".wrangler") {
		t.Fatal(got)
	}
	if got := env("linux", "/x").WranglerDir(); got != filepath.Join("/x", ".wrangler") {
		t.Fatal(got)
	}
	if err := os.MkdirAll(filepath.Join(home, ".wrangler"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := env("darwin", "").WranglerDir(); got != filepath.Join(home, ".wrangler") {
		t.Fatalf("legacy: %s", got)
	}
}

// An SSO profile's credentials stay behind: its config goes, it signs in
// there. Files land 0600 in a 0700 folder; one there before is kept.
func TestCloudReadApplyRemove(t *testing.T) {
	lap := cloudLaptop(t, "linux")
	p, err := lap.Read(context.Background(), WhatAWS, "")
	if err != nil {
		t.Fatal(err)
	}
	var creds string
	for _, f := range p.Cloud.Files {
		if f.Path == "credentials" {
			creds = string(f.Data)
		}
	}
	if strings.Contains(creds, "[prod]") || strings.Contains(creds, "cached") || !strings.Contains(creds, fakeAWSSecret) {
		t.Fatalf("credentials %q", creds)
	}

	there := Env{GOOS: "linux", Home: t.TempDir(), Manifest: filepath.Join(t.TempDir(), "carried-here.json")}
	put(t, filepath.Join(there.Home, ".aws", "config"), "[default]\nregion = old\n")
	r, err := there.Apply(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Detail, "3 profiles (ci, default, prod)") || !strings.Contains(r.Detail, "aws sso login for prod") || strings.Contains(r.Detail, fakeAWSSecret) {
		t.Fatalf("detail %q", r.Detail)
	}
	for _, n := range []string{"config", "credentials"} {
		st, err := os.Stat(filepath.Join(there.Home, ".aws", n))
		// Windows has no POSIX permission bits: there only the file's presence counts.
		if err != nil || (runtime.GOOS != "windows" && st.Mode().Perm() != 0o600) {
			t.Fatalf("%s: %v %v", n, err, st)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(there.Home, ".aws", "config"+BackupSuffix)); string(b) != "[default]\nregion = old\n" {
		t.Fatalf("backup %q", b)
	}
	// Again: unchanged, the backup still the one from before.
	if _, err := there.Apply(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(there.Home, ".aws", "config"+BackupSuffix)); string(b) != "[default]\nregion = old\n" {
		t.Fatalf("backup replaced %q", b)
	}
	if err := there.Remove(context.Background(), WhatAWS, ""); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(there.Home, ".aws", "config")); string(b) != "[default]\nregion = old\n" {
		t.Fatalf("config not put back %q", b)
	}
	if _, err := os.Stat(filepath.Join(there.Home, ".aws", "credentials")); !os.IsNotExist(err) {
		t.Fatal("credentials stayed after Remove")
	}

	// hcloud and Wrangler, each to its own place there.
	for _, what := range []string{WhatHcloud, WhatWrangler} {
		p, err := lap.Read(context.Background(), what, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := there.Apply(context.Background(), p); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{filepath.Join(there.Home, ".config", "hcloud", "cli.toml"), filepath.Join(there.Home, ".config", ".wrangler", "config", "default.toml")} {
		if st, err := os.Stat(f); err != nil || (runtime.GOOS != "windows" && st.Mode().Perm() != 0o600) {
			t.Fatalf("%s: %v", f, err)
		}
	}
}

func TestCloudApplyRefusesOtherFiles(t *testing.T) {
	there := Env{GOOS: "linux", Home: t.TempDir()}
	for _, p := range []Payload{
		{What: WhatAWS, Cloud: &Cloud{Files: []File{{Path: "../.ssh/authorized_keys", Data: []byte("x")}}}},
		{What: WhatHcloud, Cloud: &Cloud{Files: []File{{Path: "other.toml", Data: []byte("x")}}}},
		{What: WhatWrangler, Cloud: &Cloud{Files: []File{{Path: "../x.toml", Data: []byte("x")}}}},
		{What: WhatAWS},
	} {
		if _, err := there.Apply(context.Background(), p); err == nil {
			t.Errorf("%s %+v: applied", p.What, p.Cloud)
		}
	}
	if ents, _ := os.ReadDir(there.Home); len(ents) != 0 {
		t.Fatalf("wrote %v", ents)
	}
}

func TestCloudNothingToBring(t *testing.T) {
	e := Env{GOOS: "linux", Home: t.TempDir()}
	if _, err := e.Read(context.Background(), WhatAWS, ""); !errors.Is(err, ErrNothing) {
		t.Fatal(err)
	}
	if o := e.Offer(); len(o.Cloud) != 0 || o.Terminal != nil {
		t.Fatalf("%+v", o)
	}
}
