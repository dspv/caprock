// Package team is the laptop side of Caprock Teams (ADR-120): when, and only
// when, the user has enrolled this computer in a Caprock Teams server with
// `caprock team join`, it sends that server per-session, per-hour usage
// counters (teamapi.UsageReport) and nothing else.
//
// Without an enrolment it is inert: Enrolled reports false, the daemon does
// not start the Service, and nothing of Teams runs, shows or calls out. That
// is the owner's rule for Teams in the free product — it concerns only Teams,
// visibly — and inert_test.go holds it.
package team

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/secret"
)

// StateFile holds the enrolment in the data directory, 0600. Its presence is
// the one switch: no file, no Teams.
const StateFile = "team.json"

// LastSentFile keeps the exact bytes of the last report the server accepted,
// so `caprock team preview --last` shows what already left.
const LastSentFile = "team-last-sent.json"

// SecretItem is the per-machine secret the server issued at enrolment, kept in
// the OS secret store (else a 0600 file), never in team.json and never logged.
var SecretItem = secret.Item{
	Service: "dev.caprock.teams",
	Label:   "Caprock Teams machine secret",
	File:    "team-machine-secret",
	Noun:    "Caprock Teams machine secret",
}

// Backfill is how far back the first report reaches. Team week compares a
// week with the median of the four before it, so five weeks; the join screen
// says so before anything is sent.
const Backfill = 35 * 24 * time.Hour

// State is the enrolment. Every switch and exclusion is here, on the laptop:
// the server cannot widen what leaves (ADR-120 §1).
type State struct {
	Server    string `json:"server"`     // base URL, https (http only to loopback)
	Team      string `json:"team"`       // the team's name, as the server gave it
	MachineID string `json:"machine_id"` // random, made at enrolment, for this team only
	CAFile    string `json:"ca_file,omitempty"`
	JoinedAt  int64  `json:"joined_at"` // unix ms

	Report  bool `json:"report"`  // send usage reports
	Receive bool `json:"receive"` // take team rules (contract 1.1); memories later

	HideEmail  bool     `json:"hide_email,omitempty"`  // leave the Git email out
	HideBranch bool     `json:"hide_branch,omitempty"` // send branch names hashed
	HideDir    bool     `json:"hide_dir,omitempty"`    // send folder names hashed
	Exclude    []string `json:"exclude,omitempty"`     // repository URLs or folder paths never reported

	Cursor   int64  `json:"cursor"`              // events.id up to which turns were reported
	LastSent int64  `json:"last_sent,omitempty"` // unix ms of the last accepted report
	LastErr  string `json:"last_error,omitempty"`
}

// Hidden lists which Hide* options are on, for teamapi.Status.
func (s State) Hidden() []string {
	var out []string
	if s.HideEmail {
		out = append(out, "email")
	}
	if s.HideBranch {
		out = append(out, "branch")
	}
	if s.HideDir {
		out = append(out, "dir")
	}
	return out
}

// ErrNotEnrolled is returned when there is no team.json.
var ErrNotEnrolled = errors.New("this computer is not enrolled in a Caprock Teams server")

// Load reads the enrolment from dataDir. ErrNotEnrolled when there is none.
func Load(dataDir string) (State, error) {
	b, err := os.ReadFile(filepath.Join(dataDir, StateFile))
	if errors.Is(err, fs.ErrNotExist) {
		return State{}, ErrNotEnrolled
	}
	if err != nil {
		return State{}, err
	}
	var s State
	if err := json.Unmarshal(b, &s); err != nil {
		return State{}, fmt.Errorf("teams: %s: %w", StateFile, err)
	}
	if s.Server == "" || s.MachineID == "" {
		return State{}, ErrNotEnrolled
	}
	return s, nil
}

// Enrolled reports whether this computer has joined a Caprock Teams server.
// It only looks for the file; it never reads the network.
func Enrolled(dataDir string) bool {
	_, err := Load(dataDir)
	return err == nil
}

// Save writes the enrolment, 0600.
func Save(dataDir string, s State) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(filepath.Join(dataDir, StateFile), append(b, '\n'), 0o600)
}

// Forget removes every trace of the enrolment on this computer: the state,
// the last-sent copy, the team rules and their record, and the machine secret.
// The daemon's reporting round may be reading team.json at that moment (a
// `caprock team leave` from the CLI, or the Service the dashboard has not
// stopped yet); config.RemoveFile waits that read out on Windows, which
// otherwise refuses to delete a file another handle has open.
func Forget(ctx context.Context, dataDir string, sec secret.Store) error {
	var errs []error
	for _, f := range []string{StateFile, LastSentFile, RulesFile, GivenFile} {
		if err := config.RemoveFile(filepath.Join(dataDir, f)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	if sec != nil {
		if err := sec.Delete(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// NewMachineID makes the random id this computer is known by to one team. It
// is not the relay identity, the 2nd Brain id or a hardware id, so a team
// server cannot link this computer to anything else it might see.
func NewMachineID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// excluded reports whether a session in repo (URL) or dir (path) is one the
// user excluded. A path excludes the folders under it.
func (s State) excluded(repo, dir string) bool {
	for _, e := range s.Exclude {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		if repo != "" && strings.EqualFold(strings.TrimSuffix(e, ".git"), strings.TrimSuffix(repo, ".git")) {
			return true
		}
		if dir != "" && underDir(dir, e) {
			return true
		}
	}
	return false
}

func underDir(dir, root string) bool {
	d := filepath.Clean(dir)
	r := filepath.Clean(root)
	if d == r {
		return true
	}
	return strings.HasPrefix(d, r+string(filepath.Separator))
}

// ExcludedHere reports whether the user excluded repo (a web URL) or dir
// from the team on this computer.
func ExcludedHere(s State, repo, dir string) bool { return s.excluded(repo, dir) }
