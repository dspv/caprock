package carry

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Sent is one item brought to a computer, as the laptop keeps it: what,
// for which host, the line the computer answered, when, and whether it was
// removed there since. Never a token.
type Sent struct {
	What   string `json:"what"`
	Host   string `json:"host,omitempty"`
	Detail string `json:"detail"`
	At     int64  `json:"at"`
	// Removed is when *Remove from <name>* signed it out there; an item
	// removed is never brought again by itself.
	Removed int64 `json:"removed,omitempty"`
	// Error is the last automatic try's failure, so it is not tried again
	// on every page open; a click tries again.
	Error string `json:"error,omitempty"`
}

// Ledger is carried.json in the data directory: per computer id, what was
// brought there.
type Ledger struct {
	Path string
	mu   sync.Mutex
}

func (l *Ledger) load() (map[string][]Sent, error) {
	b, err := os.ReadFile(l.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string][]Sent{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := map[string][]Sent{}
	// A broken file is started again: it only says what was brought.
	if json.Unmarshal(b, &m) != nil {
		m = map[string][]Sent{}
	}
	return m, nil
}

func (l *Ledger) save(m map[string][]Sent) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o700); err != nil {
		return err
	}
	tmp := l.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, l.Path)
}

// For is what was brought to computer id.
func (l *Ledger) For(id string) []Sent {
	l.mu.Lock()
	defer l.mu.Unlock()
	m, err := l.load()
	if err != nil || m[id] == nil {
		return []Sent{}
	}
	return m[id]
}

// Find is the entry for what and host at id, if any.
func Find(list []Sent, what, host string) (Sent, bool) {
	for _, s := range list {
		if s.What == what && s.Host == host {
			return s, true
		}
	}
	return Sent{}, false
}

// Put replaces id's entry for s.What and s.Host with s.
func (l *Ledger) Put(id string, s Sent) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	m, err := l.load()
	if err != nil {
		return err
	}
	list := m[id][:0:0]
	for _, x := range m[id] {
		if x.What != s.What || x.Host != s.Host {
			list = append(list, x)
		}
	}
	if s.At == 0 {
		s.At = time.Now().UnixMilli()
	}
	m[id] = append(list, s)
	return l.save(m)
}
