package serverorder

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/peers"
)

// File is the orders' file in the data directory, mode 0600.
const File = "server-orders.json"

// Order is one ready server ordered from this computer.
type Order struct {
	ID   string `json:"id"`
	Size string `json:"size"`
	// Period is "month" or "year", as the buyer chose; absent on an order
	// kept before yearly existed, which was monthly (PeriodOr).
	Period string `json:"period,omitempty"`
	// PayURL is the order's Stripe payment link, to open again until it is paid.
	PayURL string `json:"pay_url,omitempty"`
	// CreatedAt and ExpiresAt are unix milliseconds; ExpiresAt is the key's.
	CreatedAt int64 `json:"created_at"`
	ExpiresAt int64 `json:"expires_at"`
	// Key reopens the order's key after a restart, until the server joins
	// or the key expires; then it is dropped.
	Key *peers.KeptJoinKey `json:"key,omitempty"`
	// Machine is the computer that joined with the key, as GET /v1/machines
	// lists it.
	Machine string `json:"machine,omitempty"`
	// KeyLost says the key stopped waiting without a join (withdrawn, burned
	// by wrong tries, or not reopened): the server cannot join with it.
	KeyLost bool `json:"key_lost,omitempty"`
	// Remote is what caprock.dev said last, and ReadAt when (unix ms).
	Remote Remote `json:"remote"`
	ReadAt int64  `json:"read_at,omitempty"`
}

// Store keeps the orders in File.
type Store struct {
	path string
	mu   sync.Mutex
	// mem holds the orders when there is no file (tests).
	mem []Order
}

// Open is the store in dir ("" keeps nothing on disk: tests).
func Open(dir string) *Store {
	if dir == "" {
		return &Store{}
	}
	return &Store{path: filepath.Join(dir, File)}
}

type fileShape struct {
	Orders []Order `json:"orders"`
}

func (s *Store) read() ([]Order, error) {
	if s.path == "" {
		return nil, nil
	}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f fileShape
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	return f.Orders, nil
}

func (s *Store) write(orders []Order) error {
	if s.path == "" {
		return nil
	}
	if len(orders) == 0 {
		err := os.Remove(s.path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	sort.SliceStable(orders, func(i, j int) bool { return orders[i].CreatedAt > orders[j].CreatedAt })
	b, err := json.MarshalIndent(fileShape{Orders: orders}, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(s.path, append(b, '\n'), 0o600)
}

// List is every order, newest first.
func (s *Store) List() ([]Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		return append([]Order(nil), s.mem...), nil
	}
	return s.read()
}

// Update changes the orders under the store's lock and writes them back.
func (s *Store) Update(fn func([]Order) []Order) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		s.mem = fn(append([]Order(nil), s.mem...))
		return nil
	}
	cur, err := s.read()
	if err != nil {
		return err
	}
	return s.write(fn(cur))
}
