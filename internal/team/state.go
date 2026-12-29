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
	"encoding/base64"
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
	// Person (contract 1.3) is the random code one developer's computers
	// share, so a server counts them as one person: made at the first join,
	// copied to the others with `--same-as`. No name or email is in it.
	Person string `json:"person,omitempty"`

	Report  bool `json:"report"`  // send usage reports
	Receive bool `json:"receive"` // take team rules (contract 1.1) and memories (1.6)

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
// the last-sent copy, the team rules and their record, the team memories and
// what was proposed, and the machine secret.
// The daemon's reporting round may be reading team.json at that moment (a
// `caprock team leave` from the CLI, or the Service the dashboard has not
// stopped yet); config.RemoveFile waits that read out on Windows, which
// otherwise refuses to delete a file another handle has open.
func Forget(ctx context.Context, dataDir string, sec secret.Store) error {
	var errs []error
	for _, f := range []string{StateFile, LastSentFile, RulesFile, GivenFile, MemoriesFile, ProposalsFile} {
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

// personCodeLen is the length of a person code: 16 random bytes in
// base64url without padding.
const personCodeLen = 22

// NewPersonCode makes the random code that tells a team server several
// computers belong to one developer (contract 1.3). It is made from nothing
// about the person: no name, no email, no hardware id.
func NewPersonCode() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// CheckPersonCode accepts only a code NewPersonCode could have made: 22
// base64url characters that decode to 16 bytes.
func CheckPersonCode(code string) error {
	b, err := base64.RawURLEncoding.Strict().DecodeString(code)
	if len(code) != personCodeLen || err != nil || len(b) != 16 {
		return fmt.Errorf("teams: %q is not a person code (22 letters, digits, - or _, as `caprock team status` shows it on your other computer)", code)
	}
	return nil
}

// ParseJoinLink splits a join link, https://teams.example.com/#<token>, or
// the link for another of one's computers, …/#<token>&person=<code>, into
// the server address, the token and the person code. Either may be empty.
func ParseJoinLink(raw string) (base, token, person string, err error) {
	base, frag, ok := strings.Cut(raw, "#")
	if !ok {
		return raw, "", "", nil
	}
	for i, part := range strings.Split(frag, "&") {
		switch {
		case strings.HasPrefix(part, "person="):
			person = strings.TrimPrefix(part, "person=")
			if err := CheckPersonCode(person); err != nil {
				return "", "", "", err
			}
		case i == 0:
			token = part
		case part == "":
		default:
			return "", "", "", fmt.Errorf("teams: the join link carries %q, which this version does not know", part)
		}
	}
	return base, token, person, nil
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
