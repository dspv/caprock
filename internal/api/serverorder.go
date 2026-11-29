package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/dspv/caprock/internal/serverorder"
)

// A ready server (ADR-114): Settings → Computers → Add a computer → Get a
// ready server. POST /v1/machines/server-order {size, period} makes an order
// here, paid monthly or yearly —
// an order id, a server key that lives 24 hours and survives restarts, the
// setup script with that key inside — registers it with caprock.dev and
// answers the Stripe payment link the screen opens. GET
// /v1/machines/server-orders lists the orders with what caprock.dev last
// said of each (read on this call, at most every few seconds); DELETE
// /v1/machines/server-orders/{id} withdraws an unpaid order's key, or takes
// a finished one off the list. Loopback only and on no device's allowlist,
// as New server's routes: an order holds a join key.

// ServerOrderRequest is POST /v1/machines/server-order's body.
type ServerOrderRequest struct {
	Size string `json:"size"`
	// Period is "month" or "year"; empty is "month".
	Period string `json:"period,omitempty"`
}

// ServerOrderMade is its answer: never the key or the script.
type ServerOrderMade struct {
	ID        string `json:"id"`
	Size      string `json:"size"`
	Period    string `json:"period"`
	PayURL    string `json:"pay_url"`
	ExpiresAt int64  `json:"expires_at"`
}

// ServerOrderView is one order as the Computers screen shows it.
type ServerOrderView struct {
	ID   string `json:"id"`
	Size string `json:"size"`
	// Period is "month" or "year": how often it is paid.
	Period string `json:"period"`
	// Status is caprock.dev's (serverorder.WaitingPayment … Stopped), or
	// "joined" once the server joined here, "expired" for an order never
	// paid whose key ran out, "key_lost" for a paid one whose key stopped
	// waiting before the server joined.
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	// StopsAt is unix seconds; Machine the computer that joined.
	StopsAt   int64  `json:"stops_at,omitempty"`
	Machine   string `json:"machine,omitempty"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
	// PayURL is the Stripe payment link, while the order waits for payment.
	PayURL string `json:"pay_url,omitempty"`
	// ReadError says caprock.dev could not be read just now; Status is the
	// last answer.
	ReadError string `json:"read_error,omitempty"`
}

// ServerOrderList is GET /v1/machines/server-orders.
type ServerOrderList struct {
	Sizes  []serverorder.Size `json:"sizes"`
	Orders []ServerOrderView  `json:"orders"`
}

// ServerOrders is the daemon's side.
type ServerOrders interface {
	NewServerOrder(ctx context.Context, size, period string) (ServerOrderMade, error)
	ServerOrders(ctx context.Context) (ServerOrderList, error)
	DropServerOrder(id string) error
}

// Errors an order tells apart.
var (
	// ErrOrderBusy: a paid order is still being prepared.
	ErrOrderBusy = errors.New("a ready server is being prepared already: wait until it joins")
	// ErrNoOrder: no such order here.
	ErrNoOrder = errors.New("no such order here")
)

// serverOrderWait bounds making an order: the release read, the key, and
// caprock.dev's answer.
const serverOrderWait = 40 * time.Second

func (s *Server) handleNewServerOrder(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("computers are linked from the machine Caprock runs on"))
		return
	}
	if s.d.Orders == nil {
		s.failCode(w, http.StatusNotImplemented, errors.New("this build cannot order a server"))
		return
	}
	var req ServerOrderRequest
	const want = `send {"size": "24" | "48", "period": "month" | "year"}`
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		s.failCode(w, http.StatusBadRequest, errors.New(want))
		return
	}
	req.Period = serverorder.PeriodOr(req.Period)
	if _, ok := serverorder.SizeByID(req.Size); !ok || !serverorder.ValidPeriod(req.Period) {
		s.failCode(w, http.StatusBadRequest, errors.New(want))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), serverOrderWait)
	defer cancel()
	out, err := s.d.Orders.NewServerOrder(ctx, req.Size, req.Period)
	if err != nil {
		code := http.StatusBadGateway
		switch {
		case errors.Is(err, serverorder.ErrNotOnSale):
			code = http.StatusServiceUnavailable
		case errors.Is(err, ErrOrderBusy):
			code = http.StatusConflict
		}
		s.failCode(w, code, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleServerOrders(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("computers are linked from the machine Caprock runs on"))
		return
	}
	if s.d.Orders == nil {
		writeJSON(w, http.StatusOK, ServerOrderList{Sizes: serverorder.Sizes, Orders: []ServerOrderView{}})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	out, err := s.d.Orders.ServerOrders(ctx)
	if err != nil {
		s.failCode(w, http.StatusInternalServerError, err)
		return
	}
	if out.Orders == nil {
		out.Orders = []ServerOrderView{}
	}
	out.Sizes = serverorder.Sizes
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDropServerOrder(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("computers are linked from the machine Caprock runs on"))
		return
	}
	if s.d.Orders == nil {
		s.failCode(w, http.StatusNotFound, ErrNoOrder)
		return
	}
	if err := s.d.Orders.DropServerOrder(r.PathValue("id")); err != nil {
		code := http.StatusConflict
		if errors.Is(err, ErrNoOrder) {
			code = http.StatusNotFound
		}
		s.failCode(w, code, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"dropped": true})
}

// ServerAdvice is GET /v1/machines/server-advice: which ready server fits
// this computer's load over the last week (serverorder.Advise: the measured
// stats, a size and its reason, or why none), and whether the dashboard may
// suggest one now (Suggest, with the measured reason). Loopback only, like
// the orders.
type ServerAdvice struct {
	serverorder.Advice
	Suggest       bool   `json:"suggest"`
	SuggestReason string `json:"suggest_reason,omitempty"`
}

// ServerAdvisor is the daemon's side of the advice.
type ServerAdvisor interface {
	ServerAdvice(ctx context.Context) ServerAdvice
}

func (s *Server) handleServerAdvice(w http.ResponseWriter, r *http.Request) {
	if !isLocal(r) {
		s.failCode(w, http.StatusForbidden, errors.New("computers are linked from the machine Caprock runs on"))
		return
	}
	adv, ok := s.d.Orders.(ServerAdvisor)
	if !ok {
		writeJSON(w, http.StatusOK, ServerAdvice{Advice: serverorder.Advice{NoAdvice: "This build does not keep the load history a recommendation needs."}})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, adv.ServerAdvice(ctx))
}
