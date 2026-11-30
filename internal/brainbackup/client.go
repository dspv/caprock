package brainbackup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

// DefaultURL is where backups go. EnvURL replaces it — a preview stand or a
// test sets it, and must never reach the real site.
const (
	DefaultURL = "https://caprock.dev/api/brain-backup"
	EnvURL     = "CAPROCK_BRAIN_BACKUP_URL"
)

// MaxFile is the largest backup the server takes (caprock-web
// functions/_lib/brainbackup.ts MAX_OBJECT); checked here first, so a brain
// too big for it says so instead of uploading 25 MB to be refused.
const MaxFile = 25 << 20

// ID names one backup: the UTC second it was made, 20261129T101500Z.
var ID = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z$`)

// IDFor is the id of a backup made at t.
func IDFor(t time.Time) string { return t.UTC().Format("20060102T150405Z") }

// Remote is one backup as the server lists it.
type Remote struct {
	ID       string `json:"id"`
	Size     int64  `json:"size"`
	Uploaded string `json:"uploaded"` // RFC 3339, the server's clock
}

// Listing is GET <account>.
type Listing struct {
	Backups  []Remote `json:"backups"`
	Used     int64    `json:"used_bytes"`
	MaxBytes int64    `json:"max_bytes"`
}

// ErrNotOpen is the server's switch being off (503 not_enabled).
var ErrNotOpen = errors.New("cloud backup of 2nd Brain is not open on caprock.dev yet; nothing was sent")

// ErrNoBackup is an id the server does not have.
var ErrNoBackup = errors.New("no such backup in the cloud")

// ErrNotSubscribed is the server's 402: uploads and sync need 2nd Brain
// Cloud, and copies of an account whose subscription ended over 90 days
// ago are gone from the cloud (at least 30 days are promised).
var ErrNotSubscribed = errors.New("2nd Brain Cloud is not active for this brain, so nothing was uploaded (copies are kept at least 30 days after a subscription ends, then deleted from the cloud only); subscribe in Settings → 2nd Brain")

// SubHeader carries the subscription token (cloud.go) on uploads and sync.
// The server hashes it and checks the hash is a paid subscription; it never
// stores which account the token came with.
const SubHeader = "X-Caprock-Brain-Cloud"

// Client talks to the backup server. It sends only the account id, the
// auth token, the subscription token and ciphertext.
type Client struct {
	Base string // DefaultURL when empty (or EnvURL when set)
	HTTP *http.Client
}

func (c *Client) base() string {
	if c.Base != "" {
		return strings.TrimRight(c.Base, "/")
	}
	if v := os.Getenv(EnvURL); v != "" {
		return strings.TrimRight(v, "/")
	}
	return DefaultURL
}

// api is the site's /api, the parent of the backup URL: the subscription
// status and cloud sync live beside it.
func (c *Client) api() string {
	return strings.TrimSuffix(c.base(), "/brain-backup")
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 2 * time.Minute}
}

func (c *Client) do(ctx context.Context, d Derived, sub, method, path string, body []byte) (*http.Response, error) {
	return c.send(ctx, d, sub, method, c.base()+"/"+d.Account+path, path != "", body)
}

// send is one request: the auth token when d has one, the subscription
// token when sub is not "", and the server's refusals as errors. one says
// a 404 is a missing object rather than a missing route.
func (c *Client) send(ctx context.Context, d Derived, sub, method, url string, one bool, body []byte) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return nil, err
	}
	if d.Auth != "" {
		req.Header.Set("Authorization", "Bearer "+d.Auth)
	}
	if sub != "" {
		req.Header.Set(SubHeader, sub)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, fmt.Errorf("caprock.dev did not answer: %w", err)
	}
	if resp.StatusCode < 300 {
		return resp, nil
	}
	defer resp.Body.Close()
	var e struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&e)
	switch {
	case resp.StatusCode == http.StatusServiceUnavailable && e.Error == "not_enabled":
		return nil, ErrNotOpen
	case resp.StatusCode == http.StatusServiceUnavailable && e.Error == "try_again":
		// caprock.dev could not check the subscription just now; it deletes
		// and refuses nothing on doubt, and the next round tries again.
		return nil, errors.New("caprock.dev could not check the subscription just now; the next try is in a few minutes")
	case resp.StatusCode == http.StatusPaymentRequired:
		return nil, ErrNotSubscribed
	case resp.StatusCode == http.StatusNotFound && one:
		return nil, ErrNoBackup
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, errors.New("caprock.dev asked to wait: too many backups in a short time; the next try is later")
	case resp.StatusCode == http.StatusRequestEntityTooLarge:
		return nil, errors.New("the backup is larger than caprock.dev keeps for one account")
	}
	if e.Error == "" {
		e.Error = resp.Status
	}
	return nil, fmt.Errorf("caprock.dev refused it: %s", e.Error)
}

// List is the account's backups, newest first.
func (c *Client) List(ctx context.Context, d Derived, sub string) (Listing, error) {
	resp, err := c.do(ctx, d, sub, http.MethodGet, "", nil)
	if err != nil {
		return Listing{}, err
	}
	defer resp.Body.Close()
	var l Listing
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&l); err != nil {
		return Listing{}, fmt.Errorf("caprock.dev answered something unreadable: %w", err)
	}
	if l.Backups == nil {
		l.Backups = []Remote{}
	}
	return l, nil
}

// Put uploads one sealed backup under id.
func (c *Client) Put(ctx context.Context, d Derived, sub, id string, file []byte) error {
	if !ID.MatchString(id) {
		return fmt.Errorf("bad backup id %q", id)
	}
	if len(file) > MaxFile {
		return fmt.Errorf("the backup is %d MB, more than the %d MB caprock.dev keeps for one", len(file)>>20, MaxFile>>20)
	}
	resp, err := c.do(ctx, d, sub, http.MethodPut, "/"+id, file)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// Get downloads one sealed backup.
func (c *Client) Get(ctx context.Context, d Derived, sub, id string) ([]byte, error) {
	if !ID.MatchString(id) {
		return nil, ErrNoBackup
	}
	resp, err := c.do(ctx, d, sub, http.MethodGet, "/"+id, nil)
	if err != nil {
		return nil, err
	}
	return readFile(resp)
}

// readFile is a downloaded file, no larger than MaxFile.
func readFile(resp *http.Response) ([]byte, error) {
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxFile+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxFile {
		return nil, ErrFormat
	}
	return b, nil
}

// DeleteAll removes every backup of the account, and with them its cloud
// sync copies and its sealed subscription token.
func (c *Client) DeleteAll(ctx context.Context, d Derived) error {
	resp, err := c.do(ctx, d, "", http.MethodDelete, "", nil)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}
