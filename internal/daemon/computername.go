package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// This computer's own name (owner, 2026-12-17: he renamed a new Mac from
// another one, then paired his phone with it, and the phone showed the host
// name). The one source of truth is the name kept here, in the data
// directory's computer-name file; with none kept it is the host name. Every
// place that says what this computer is called reads machineName(): the
// pairing link and Welcome a phone gets, the hello and code answers another
// computer gets, Talks, Telegram, 2nd Brain. It is set by PUT
// /v1/computer/name — here, or from a linked computer whose own rename of
// this one writes through the link.

// computerNameFile is the file under the data directory that keeps it.
const computerNameFile = "computer-name"

// computerNameMax bounds a name, in runes: what a computer's label holds
// (peers.cleanName).
const computerNameMax = 40

var ownName atomic.Pointer[string]

// cleanComputerName drops control characters and outer space and clips it.
func cleanComputerName(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > computerNameMax {
		s = strings.TrimSpace(string(r[:computerNameMax]))
	}
	return s
}

// loadComputerName reads the kept name, if any, at start.
func loadComputerName(dataDir string) {
	b, err := os.ReadFile(filepath.Join(dataDir, computerNameFile))
	if err != nil {
		return
	}
	if n := cleanComputerName(string(b)); n != "" {
		ownName.Store(&n)
	}
}

// saveComputerName keeps name as this computer's own, and says it from now
// on; empty goes back to the host name.
func saveComputerName(dataDir, name string) (string, error) {
	n := cleanComputerName(name)
	path := filepath.Join(dataDir, computerNameFile)
	if n == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		ownName.Store(nil)
		return machineName(), nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(n+"\n"), 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	ownName.Store(&n)
	return n, nil
}

// setComputerName is PUT /v1/computer/name: kept, then said to the next phone
// that connects through the relay.
func (d *Daemon) setComputerName(name string) (string, error) {
	n, err := saveComputerName(d.opt.DataDir, name)
	if err != nil {
		return "", err
	}
	d.mu.Lock()
	h := d.remoteHost
	d.mu.Unlock()
	if h != nil {
		h.SetName(n)
	}
	d.log.Info("this computer's name set", "component", "daemon", "name", n)
	return n, nil
}
