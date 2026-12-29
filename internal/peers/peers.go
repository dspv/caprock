// Package peers keeps the other computers this machine reaches, and the
// channel to each (ADR-067).
//
// Each computer is a Caprock daemon with access from anywhere on (ADR-058).
// This machine pairs with it the way a phone does — the target's owner shows
// a code there, this machine redeems it through the relay — and keeps the
// device token it is given in machines.json, mode 0600, beside remote.json and
// devices.json. From then on every request this machine makes for that
// computer goes through one end-to-end encrypted channel (remote.Client) and
// arrives there as that paired device, with the role its owner gave it.
//
// The direction matters. Pairing gives this machine access to the target and
// nothing back: the target lists this machine among its devices and can
// revoke it at any time, and access is not transitive — a phone paired with
// this machine never reaches the target through it.
//
// Nothing here starts, signals or types into a process (rule 7). It carries
// requests to the target's daemon, and the target decides, with its own
// gate, what a device in this role may do there.
package peers

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/dspv/caprock/internal/config"
)

// File holds the computers this machine reaches: their relay, id, pinned key
// and this machine's device token on each. Bearer tokens, so its own file at
// 0600 — never config.json, which is edited by hand and pasted into support
// threads.
const File = "machines.json"

// PeopleFile holds the people this machine is linked with for Talks
// (ADR-110), in the same shape and at the same mode as File: another
// person's Caprock is reached exactly as a computer is, through its relay,
// with a narrower token (pairing.KindPerson) on each side.
const PeopleFile = "people.json"

// Machine is one computer this machine has paired with.
type Machine struct {
	// ID is the computer's relay id: its Ed25519 public key, base64url. Also
	// how the rest of Caprock names it.
	ID string `json:"id"`
	// Key is its X25519 static key, base64url, which every handshake pins.
	Key string `json:"key"`
	// Relay is where it waits, from its pairing link.
	Relay string `json:"relay"`
	// Name is what the user calls it; from the link, renamable here.
	Name string `json:"name"`
	// Token is this machine's device token on it. Never listed, never sent
	// anywhere but inside the channel to that computer.
	Token string `json:"token"`
	// DeviceID is how the computer lists this machine among its devices.
	DeviceID string `json:"device_id"`
	// AddedAt is unix milliseconds, this machine's clock.
	AddedAt int64 `json:"added_at"`
	// SetupDone are the setup steps that need the computer's own screen and
	// that the user marked done there from here (*Done there*, issue
	// #1088): SetupChromeExtension, SetupSiteSignIns. Nothing checks them.
	SetupDone []string `json:"setup_done,omitempty"`
	// LetStart is a person's *Let them start talks with my agent* (ADR-110),
	// set on at accept; people.json only.
	LetStart bool `json:"let_start,omitempty"`
	// Server lists it under Settings → Servers rather than Computers: set
	// when it joined with a server's key (New server, a ready server), or
	// by the user's *Move to Servers* (ADR-108 amended 2026-12-16).
	Server bool `json:"server,omitempty"`
	// Mine: one of the user's own computers, which reach each other (ADR-067,
	// amended 2026-12-29). Set on the user's tick, here or on another of them.
	Mine bool `json:"mine,omitempty"`
	// ByHand: the user chose *Only install Caprock, change nothing else*
	// (ADR-133), so nothing is installed or brought there by itself; every
	// step on its page waits for a click.
	ByHand bool `json:"by_hand,omitempty"`
	// FarName is what the computer called itself at the last check (GET
	// /v1/pair/me's `computer`, 2026-12-17). When that changes — it was
	// renamed there, or from another computer linked with it — Name follows,
	// so every computer and phone says the one name the computer keeps.
	FarName string `json:"far_name,omitempty"`
	// Kind is what the computer paired this one as, from the last check
	// (Status.Kind), kept so a restart does not forget it: unknown, 2nd
	// Brain shared nothing with it until a screen asked (2026-12-29).
	Kind string `json:"kind,omitempty"`
	// BrainShare is whether 2nd Brain's memories go to this computer:
	// BrainShareOn or BrainShareOff once the user chose, BrainShareNew for
	// one linked and not chosen yet, which gets nothing (ADR-118, amended
	// 2026-12-29). Empty is a link from before the
	// choice, which gets nothing either until it is made.
	BrainShare string `json:"brain_share,omitempty"`
}

// Machine.BrainShare's values.
const (
	BrainShareOn  = "on"
	BrainShareOff = "off"
	BrainShareNew = "new"
)

// The setup steps only the computer's own screen can do, which the laptop
// keeps as marked done (Machine.SetupDone).
const (
	SetupChromeExtension = "chrome_extension"
	SetupSiteSignIns     = "site_sign_ins"
)

// Read loads the list. A missing file is no computers; a corrupt one is an
// error the caller logs and treats as none — the safe reading of "I cannot
// tell which computers I may reach" costs a re-pair and risks nothing.
func Read(dir string) ([]Machine, error) { return ReadFile(dir, File) }

// ReadFile is Read for a list kept in file: File or PeopleFile.
func ReadFile(dir, file string) ([]Machine, error) {
	b, err := os.ReadFile(filepath.Join(dir, file))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ms []Machine
	if err := json.Unmarshal(b, &ms); err != nil {
		return nil, err
	}
	out := ms[:0]
	for _, m := range ms {
		if m.ID != "" && m.Key != "" && m.Relay != "" && m.Token != "" {
			out = append(out, m)
		}
	}
	return out, nil
}

// Write saves the list, 0600, atomically. On Windows the mode is not
// enforced; the file lives in the user's own profile, as devices.json does.
func Write(dir string, ms []Machine) error { return WriteFile(dir, File, ms) }

// WriteFile is Write for a list kept in file: File or PeopleFile.
func WriteFile(dir, file string, ms []Machine) error {
	if ms == nil {
		ms = []Machine{}
	}
	b, err := json.MarshalIndent(ms, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(filepath.Join(dir, file), b, 0o600)
}

// cleanName keeps a computer's label short and printable. It comes from a
// pairing link or a request body: shown, never interpreted.
func cleanName(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40])
	}
	return s
}
