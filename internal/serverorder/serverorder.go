// Package serverorder is the laptop's half of a ready server (ADR-114): a
// server Caprock sells, created for the buyer and set up with the same
// script New server writes (internal/serverscript), which joins this computer
// with a key made here for that one order.
//
// On the user's click (Settings → Computers → Add a computer → Get a ready
// server) the daemon makes an order id and a server key that lives 24 hours
// (peers.OrderJoinTTL), renders the setup script with that key inside, and
// registers the order with caprock.dev (Register): the order id, the size,
// how often it is paid (monthly or yearly) and the script, nothing else. caprock.dev keeps the script sealed until the
// server is created and deletes it then. It answers the Stripe payment link
// for that order, which the screen opens. Afterwards the daemon reads the
// order's status (Read) while the Computers screen shows it: whether it is
// paid, being created, booting, running, failed or stopping on a date.
//
// The orders are kept in a 0600 file in the data directory (Store), with the
// kept form of each one's key (peers.KeptJoinKey, the secret's hash only), so
// a server that boots while this daemon restarts still finds its key open.
package serverorder

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
)

// Size is one server Caprock sells.
type Size struct {
	// ID is what an order and the payment link's reference carry: "24", "48".
	ID string `json:"id"`
	// Memory is what the screen names the size by.
	Memory string `json:"memory"`
	// PriceUSD is the monthly Stripe price, US dollars a month.
	PriceUSD int `json:"price_usd"`
	// YearUSD is the yearly Stripe price, US dollars a year.
	YearUSD int `json:"year_usd"`
}

// Sizes are the two ready servers and their prices, the one place the app
// states them: the Stripe prices of the products "Caprock Server — 24 GB"
// (prod_Vi0ETgAutCfxdn) and "Caprock Server — 48 GB" (prod_Vi0FcXDgNS1GIS).
// Monthly, $39 and $59, set by the owner on 2026-11-28; yearly, $390 and
// $590 (two months free), created in Stripe on 2026-11-29 (ADR-114;
// caprock-web docs/servers.md). A change of price in Stripe changes these in
// the same commit as the docs that state them.
var Sizes = []Size{
	{ID: "24", Memory: "24 GB", PriceUSD: 39, YearUSD: 390},
	{ID: "48", Memory: "48 GB", PriceUSD: 59, YearUSD: 590},
}

// How often a ready server is paid: the payment link caprock.dev answers.
const (
	Monthly = "month"
	Yearly  = "year"
)

// ValidPeriod says p is Monthly or Yearly.
func ValidPeriod(p string) bool { return p == Monthly || p == Yearly }

// PeriodOr is p, or Monthly for "" (an order kept before yearly existed).
func PeriodOr(p string) string {
	if p == "" {
		return Monthly
	}
	return p
}

// SizeByID is the size an id names.
func SizeByID(id string) (Size, bool) {
	for _, s := range Sizes {
		if s.ID == id {
			return s, true
		}
	}
	return Size{}, false
}

// DefaultBase is caprock.dev. BaseEnv replaces it — for a preview stand or a
// test, which must never register an order with the real site.
const (
	DefaultBase = "https://caprock.dev"
	BaseEnv     = "CAPROCK_SERVER_ORDER_URL"
)

// Base is where orders are registered and read.
func Base() string {
	if v := strings.TrimSpace(os.Getenv(BaseEnv)); v != "" {
		return strings.TrimRight(v, "/")
	}
	return DefaultBase
}

var idRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

// NewID is an order id: 128 random bits, hex. It is the only thing that
// reads the order's status at caprock.dev, so it is unguessable.
func NewID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ValidID says id is one NewID made.
func ValidID(id string) bool { return idRe.MatchString(id) }

// Reference is the payment link's client_reference_id for an order:
// "server-24-<id>", monthly or yearly alike: caprock.dev keeps the period
// with the order, so the reference never changed. Stripe takes letters, digits, "-" and "_" there, up to
// 200 characters, and silently drops anything else (so no ".").
func Reference(size, id string) string { return "server-" + size + "-" + id }

// The statuses caprock.dev answers (Remote.Status).
const (
	WaitingPayment = "waiting_payment" // registered, not paid yet
	Creating       = "creating"        // paid; the server is being created
	Booting        = "booting"         // created; not running with an address yet
	Running        = "running"         // running: the setup script is installing Caprock
	Failed         = "failed"          // Reason says why, in words for the buyer
	Stopped        = "stopped"         // the subscription ended; the server is stopped
	Unknown        = "unknown"         // caprock.dev has no such order (never paid, and expired)
)

// Remote is GET /api/server-order/<id>'s answer.
type Remote struct {
	Status string `json:"status"`
	Size   string `json:"size,omitempty"`
	// Period is "month" or "year": the subscription's own interval once
	// Stripe has said it. A site from before yearly sends none.
	Period string `json:"period,omitempty"`
	Reason string `json:"reason,omitempty"`
	// StopsAt is unix seconds: the subscription is cancelled and the server
	// stops then.
	StopsAt int64 `json:"stops_at,omitempty"`
}

// Errors the screen tells apart.
var (
	// ErrNotOnSale is caprock.dev not taking orders: switched off, or no
	// payment link for that size and period.
	ErrNotOnSale = errors.New("ready servers are not on sale yet")
	// ErrUnreachable is caprock.dev not answering.
	ErrUnreachable = errors.New("could not reach caprock.dev")
)

// registration is exactly what Register sends: nothing else rides along.
type registration struct {
	OrderID string `json:"order_id"`
	Size    string `json:"size"`
	Period  string `json:"period"`
	Setup   string `json:"setup"`
}

// Registered is caprock.dev's answer to a registration.
type Registered struct {
	PayURL string `json:"pay_url"`
}

// payHosts are where a payment link may point: Stripe's own pages.
var payHosts = map[string]bool{"buy.stripe.com": true, "checkout.stripe.com": true}

// CheckPayURL holds caprock.dev's payment link to Stripe's pages and to this
// order's reference, so the screen never opens anything else.
func CheckPayURL(raw, size, id string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !payHosts[u.Host] || u.User != nil {
		return fmt.Errorf("caprock.dev answered a payment link that is not Stripe's")
	}
	if u.Query().Get("client_reference_id") != Reference(size, id) {
		return fmt.Errorf("caprock.dev answered a payment link for another order")
	}
	return nil
}

// Register sends {order_id, size, period, setup} to caprock.dev and answers
// the order's Stripe payment link, monthly or yearly as period says. The
// error never carries the script.
func Register(ctx context.Context, hc *http.Client, base, id, size, period, setup string) (string, error) {
	if !ValidID(id) {
		return "", errors.New("not an order id")
	}
	if _, ok := SizeByID(size); !ok {
		return "", fmt.Errorf("no ready server of size %q", size)
	}
	if !ValidPeriod(period) {
		return "", fmt.Errorf("no ready server paid by the %q", period)
	}
	body, err := json.Marshal(registration{OrderID: id, Size: size, Period: period, Setup: setup})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/server-order", bytes.NewReader(body))
	if err != nil {
		return "", ErrUnreachable
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return "", ErrUnreachable
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	if resp.StatusCode == http.StatusServiceUnavailable {
		return "", ErrNotOnSale
	}
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("caprock.dev answered %d%s", resp.StatusCode, siteError(raw))
	}
	var r Registered
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", errors.New("caprock.dev answered something that is not an order")
	}
	if err := CheckPayURL(r.PayURL, size, id); err != nil {
		return "", err
	}
	return r.PayURL, nil
}

// Read is the order's status at caprock.dev. A 404 is Unknown, not an error.
func Read(ctx context.Context, hc *http.Client, base, id string) (Remote, error) {
	if !ValidID(id) {
		return Remote{}, errors.New("not an order id")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/server-order/"+id, nil)
	if err != nil {
		return Remote{}, ErrUnreachable
	}
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return Remote{}, ErrUnreachable
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	if resp.StatusCode == http.StatusNotFound {
		return Remote{Status: Unknown}, nil
	}
	if resp.StatusCode/100 != 2 {
		return Remote{}, fmt.Errorf("caprock.dev answered %d%s", resp.StatusCode, siteError(raw))
	}
	var r Remote
	if err := json.Unmarshal(raw, &r); err != nil || r.Status == "" {
		return Remote{}, errors.New("caprock.dev answered something that is not an order's status")
	}
	switch r.Status {
	case WaitingPayment, Creating, Booting, Running, Failed, Stopped, Unknown:
	default:
		r.Status = Unknown
	}
	if r.Period != "" && !ValidPeriod(r.Period) {
		r.Period = ""
	}
	if len(r.Reason) > 300 {
		r.Reason = r.Reason[:300]
	}
	return r, nil
}

// siteError is the site's {"error": "..."} as ": ...", short, or "".
func siteError(raw []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &e) != nil || e.Error == "" {
		return ""
	}
	if len(e.Error) > 120 {
		e.Error = e.Error[:120]
	}
	return ": " + e.Error
}

// OnSale asks caprock.dev whether ready servers are on sale: a plain GET of
// /api/server-order — no body, no query string, no cookie, no identifier.
// Only {"on_sale": true} with a 200 is a yes; any other answer — a site that
// does not answer this, switched off, unreachable — is no, so a banner
// offering a ready server never shows while they are not on sale. Asked only
// when the banner would otherwise show (internal/daemon/serveradvice.go), at
// most once a week.
func OnSale(ctx context.Context, hc *http.Client, base string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/server-order", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var r struct {
		OnSale bool `json:"on_sale"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
	return json.Unmarshal(raw, &r) == nil && r.OnSale
}
