package brainbackup

// 2nd Brain Cloud, the paid subscription (owner, 2026-11-29: the program is
// free, only cloud services are paid): $4 a month or $36 a year for the
// daily encrypted copies and sync between the user's computers through the
// cloud (ADR-119, amended 2026-11-30).
//
// Payment never learns which backups it pays for. This computer makes a
// random subscription token (32 bytes, hex) and keeps it in the secret
// store, apart from the recovery key. Subscribe opens Stripe's payment link
// with client_reference_id=brain-<the first 32 hex of SHA-256 over the
// token>; the site's webhook files the subscription under that hash alone.
// Uploads and sync carry the token in SubHeader; the server hashes it,
// checks the hash is paid and never stores which account it came with.
// Stripe knows the buyer's email for billing; the backup server does not.
//
// The token reaches the user's other computers sealed under the recovery
// key (cloudsync.go: the account's "sub" object), so one subscription
// covers every computer of the same 2nd Brain, and a new laptop restoring
// from the key picks it up.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/secret"
)

// CloudItem is where the subscription token is kept on this computer.
var CloudItem = secret.Item{Service: "dev.caprock.braincloud", Label: "Caprock 2nd Brain Cloud subscription", File: "brain-cloud-token", Noun: "token"}

// Token is the subscription token's form: 64 lowercase hex characters.
var Token = regexp.MustCompile(`^[0-9a-f]{64}$`)

// How often the site is asked about the subscription: twice a day while
// nothing is happening, every tick while a payment is awaited, and for at
// most WaitFor after Subscribe was clicked.
const (
	cloudCheck = 12 * time.Hour
	WaitFor    = time.Hour
)

// NewToken makes a subscription token from the system's random source.
func NewToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// SubHash is what the site files a subscription under: the first 32 hex
// characters of SHA-256 over the token's text. caprock-web
// functions/_lib/braincloud.ts computes the same.
func SubHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:16])
}

// SubRef is the payment link's client_reference_id for a token.
func SubRef(token string) string { return "brain-" + SubHash(token) }

// CloudSub is the subscription as the site reports it.
type CloudSub struct {
	Active            bool   `json:"active"`
	Status            string `json:"status"`
	Period            string `json:"period"`             // month or year
	CurrentPeriodEnd  int64  `json:"current_period_end"` // unix seconds, 0 unknown
	CancelAtPeriodEnd bool   `json:"cancel_at_period_end"`
	EndedAt           int64  `json:"ended_at"`
	// RestoreUntil is the server's real date, ended_at + 90 days; users are
	// promised RestorePromisedUntil, ended_at + 30 days (ADR-119, amended
	// 2026-11-30: promise the minimum).
	RestoreUntil         int64 `json:"restore_until"`
	RestorePromisedUntil int64 `json:"restore_promised_until"`
}

// PromiseAfterEnd is how long after a subscription ends users are promised
// their cloud copies stay restorable: at least 30 days. The server keeps
// them up to 90 (caprock-web functions/_lib/braincloud.ts).
const PromiseAfterEnd = 30 * 24 * time.Hour

// CloudAnswer is GET /api/brain-cloud/status.
type CloudAnswer struct {
	Links *struct {
		Month string `json:"month"`
		Year  string `json:"year"`
	} `json:"links"`
	ManageURL    string    `json:"manage_url"`
	Subscription *CloudSub `json:"subscription"`
}

// CloudStatus asks the site about a token's subscription; token "" asks
// only for the payment links.
func (c *Client) CloudStatus(ctx context.Context, token string) (CloudAnswer, error) {
	var a CloudAnswer
	resp, err := c.send(ctx, Derived{}, token, http.MethodGet, c.api()+"/brain-cloud/status", false, nil)
	if err != nil {
		return a, err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&a); err != nil {
		return a, fmt.Errorf("caprock.dev answered something unreadable: %w", err)
	}
	return a, nil
}

// CloudView is the subscription as Settings shows it (GET /v1/brain/backup's
// cloud).
type CloudView struct {
	Active bool   `json:"active"`
	Status string `json:"status,omitempty"`
	Period string `json:"period,omitempty"`
	// RenewsAt is the end of the paid period, unix seconds: the renewal
	// date, or the last day when CancelAtPeriodEnd.
	RenewsAt          int64 `json:"renews_at,omitempty"`
	CancelAtPeriodEnd bool  `json:"cancel_at_period_end,omitempty"`
	EndedAt           int64 `json:"ended_at,omitempty"`
	RestoreUntil      int64 `json:"restore_until,omitempty"`
	// RestorePromisedUntil is the date the app shows: ended_at + 30 days.
	RestorePromisedUntil int64  `json:"restore_promised_until,omitempty"`
	ManageURL            string `json:"manage_url,omitempty"`
	// OnSale says the site has payment links to open.
	OnSale    bool  `json:"on_sale"`
	HasToken  bool  `json:"has_token"`
	CheckedAt int64 `json:"checked_at,omitempty"` // unix ms
	// Waiting is a Subscribe clicked within the last hour and not yet paid.
	Waiting bool   `json:"waiting,omitempty"`
	Error   string `json:"error,omitempty"`
	// The last cloud sync round.
	SyncAt        int64  `json:"sync_at,omitempty"`
	SyncError     string `json:"sync_error,omitempty"`
	SyncComputers int    `json:"sync_computers,omitempty"`
}

// cloudState is what the state file keeps of the subscription: never the
// token.
type cloudState struct {
	Sub       *CloudSub `json:"sub,omitempty"`
	ManageURL string    `json:"manage_url,omitempty"`
	OnSale    bool      `json:"on_sale,omitempty"`
	CheckedAt int64     `json:"checked_at,omitempty"`
	WaitingAt int64     `json:"waiting_at,omitempty"`
	Error     string    `json:"error,omitempty"`
	// SealedFor is SubHash of the token whose sealed copy this computer put
	// in the account, and the account: put again when either changes.
	SealedFor  string `json:"sealed_for,omitempty"`
	SealedAcct string `json:"sealed_acct,omitempty"`
	AdoptAt    int64  `json:"adopt_at,omitempty"`
	// Cloud sync: this brain's changes uploaded through Pushed, as the
	// brain PushedFor; OwnSegs is how many of its segments the server had.
	Pushed    int64  `json:"pushed,omitempty"`
	PushedFor string `json:"pushed_for,omitempty"`
	OwnSegs   int    `json:"own_segs,omitempty"`
	SyncAt    int64  `json:"sync_at,omitempty"`
	SyncError string `json:"sync_error,omitempty"`
	Computers int    `json:"computers,omitempty"`
}

// billing is the subscription part alone, kept when the key and the cloud
// copies are reset.
func (c cloudState) billing() cloudState {
	return cloudState{Sub: c.Sub, ManageURL: c.ManageURL, OnSale: c.OnSale, CheckedAt: c.CheckedAt, WaitingAt: c.WaitingAt}
}

func (s *Service) token(ctx context.Context) (string, error) {
	if s.SubSecret == nil {
		return "", nil
	}
	v, err := s.SubSecret.Get(ctx)
	if err != nil {
		return "", err
	}
	v = strings.TrimSpace(v)
	if !Token.MatchString(v) {
		return "", nil
	}
	return v, nil
}

func (s *Service) cloudView(st state, hasToken bool) CloudView {
	c := st.Cloud
	v := CloudView{OnSale: c.OnSale, HasToken: hasToken, CheckedAt: c.CheckedAt, ManageURL: c.ManageURL, Error: c.Error,
		SyncAt: c.SyncAt, SyncError: c.SyncError, SyncComputers: c.Computers}
	if c.Sub != nil {
		v.Active, v.Status, v.Period = c.Sub.Active, c.Sub.Status, c.Sub.Period
		v.RenewsAt, v.CancelAtPeriodEnd = c.Sub.CurrentPeriodEnd, c.Sub.CancelAtPeriodEnd
		v.EndedAt, v.RestoreUntil, v.RestorePromisedUntil = c.Sub.EndedAt, c.Sub.RestoreUntil, c.Sub.RestorePromisedUntil
		if v.RestorePromisedUntil == 0 && v.EndedAt > 0 {
			v.RestorePromisedUntil = v.EndedAt + int64(PromiseAfterEnd/time.Second)
		}
	}
	v.Waiting = !v.Active && c.WaitingAt > 0 && s.now().Sub(time.UnixMilli(c.WaitingAt)) < WaitFor
	return v
}

// Cloud is the subscription as last heard, without asking the site.
func (s *Service) Cloud(ctx context.Context) CloudView {
	s.mu.Lock()
	st := s.load()
	s.mu.Unlock()
	tok, _ := s.token(ctx)
	return s.cloudView(st, tok != "")
}

// ErrNotOnSale is the site without payment links.
var ErrNotOnSale = errors.New("2nd Brain Cloud cannot be bought from caprock.dev yet; nothing was charged")

// Subscribe makes this computer's subscription token when it has none and
// returns the payment link to open for period (month or year), with the
// token's hash as client_reference_id. Nothing is charged here: the link
// opens in the browser, and Refresh learns when it was paid.
func (s *Service) Subscribe(ctx context.Context, period string) (string, error) {
	if period != "month" && period != "year" {
		return "", errors.New("period is month or year")
	}
	if s.SubSecret == nil {
		return "", errors.New("this build has no secret store")
	}
	tok, err := s.token(ctx)
	if err != nil {
		return "", err
	}
	if tok == "" {
		if tok, err = NewToken(); err != nil {
			return "", err
		}
		if err := s.SubSecret.Set(ctx, tok); err != nil {
			return "", fmt.Errorf("the subscription could not be kept on this computer: %w", err)
		}
	}
	a, err := s.Client.CloudStatus(ctx, tok)
	if err != nil {
		return "", err
	}
	if a.Subscription != nil && a.Subscription.Active {
		_ = s.saveAnswer(a)
		return "", errors.New("2nd Brain Cloud is already active on this computer")
	}
	link := ""
	if a.Links != nil {
		link = a.Links.Month
		if period == "year" {
			link = a.Links.Year
		}
	}
	u, err := url.Parse(link)
	if link == "" || err != nil || u.Scheme != "https" {
		return "", ErrNotOnSale
	}
	q := u.Query()
	q.Set("client_reference_id", SubRef(tok))
	u.RawQuery = q.Encode()
	now := s.now().UnixMilli()
	if err := s.update(func(st *state) {
		st.Cloud.OnSale, st.Cloud.ManageURL, st.Cloud.WaitingAt, st.Cloud.CheckedAt, st.Cloud.Error = true, a.ManageURL, now, now, ""
	}); err != nil {
		return "", err
	}
	return u.String(), nil
}

func (s *Service) saveAnswer(a CloudAnswer) error {
	now := s.now().UnixMilli()
	return s.update(func(st *state) {
		c := &st.Cloud
		c.Sub, c.ManageURL, c.OnSale, c.CheckedAt, c.Error = a.Subscription, a.ManageURL, a.Links != nil, now, ""
		if a.Subscription != nil && a.Subscription.Active {
			c.WaitingAt = 0
		}
	})
}

// Refresh asks the site about this computer's subscription now.
func (s *Service) Refresh(ctx context.Context) (CloudView, error) {
	tok, err := s.token(ctx)
	if err != nil {
		return s.Cloud(ctx), err
	}
	a, err := s.Client.CloudStatus(ctx, tok)
	if err != nil {
		now := s.now().UnixMilli()
		_ = s.update(func(st *state) { st.Cloud.Error, st.Cloud.CheckedAt = err.Error(), now })
		return s.Cloud(ctx), err
	}
	if err := s.saveAnswer(a); err != nil {
		return s.Cloud(ctx), err
	}
	v := s.Cloud(ctx)
	if v.Active {
		s.Kick()
	}
	return v, nil
}

// refreshDue asks the site when the last answer is old, or every tick
// while a payment is awaited; never on a computer that has no subscription
// token, which is one where nobody clicked Subscribe (or adopted one).
func (s *Service) refreshDue(ctx context.Context) {
	st := s.load()
	now := s.now()
	waiting := st.Cloud.WaitingAt > 0 && now.Sub(time.UnixMilli(st.Cloud.WaitingAt)) < WaitFor
	if !waiting && st.Cloud.CheckedAt > 0 && now.Sub(time.UnixMilli(st.Cloud.CheckedAt)) < cloudCheck {
		return
	}
	// Rule 4: nothing goes to caprock.dev before the user subscribed here.
	tok, err := s.token(ctx)
	if err != nil || tok == "" {
		return
	}
	_, _ = s.Refresh(ctx)
}

// paid is the token when the subscription is active as last heard.
func (s *Service) paid(ctx context.Context) (string, bool) {
	s.mu.Lock()
	st := s.load()
	s.mu.Unlock()
	if st.Cloud.Sub == nil || !st.Cloud.Sub.Active {
		return "", false
	}
	tok, err := s.token(ctx)
	if err != nil || tok == "" {
		return "", false
	}
	return tok, true
}
