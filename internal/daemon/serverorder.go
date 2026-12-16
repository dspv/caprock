package daemon

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/remote"
	"github.com/dspv/caprock/internal/serverorder"
	"github.com/dspv/caprock/internal/serverscript"
)

// A ready server (ADR-114): api.ServerOrders over a join desk of its own,
// whose keys live 24 hours (peers.OrderJoinTTL) and are kept, as their
// rendezvous identity and the secret's hash, in serverorder.File, so a
// server that boots while this daemon restarts still finds its key open.
//
// What leaves this computer, and only on the click that orders: the order id,
// the size and the setup script (its join key inside) to caprock.dev, which
// keeps the script sealed until the server is created and deletes it then;
// afterwards, while an order is listed, GET of that order's status. The
// rendezvous waits at this computer's own relay, as any join key's (ADR-108).
type orderAdapter struct {
	d     *Daemon
	store *serverorder.Store
	hc    *http.Client
	base  string

	once sync.Once
	desk *peers.JoinDesk

	// making serialises orders; watching says the watch loop runs.
	making   sync.Mutex
	mu       sync.Mutex
	watching bool
	// sale is caprock.dev's last answer on whether ready servers are on
	// sale, asked at saleAt, kept in dataDir's SaleFile; saleRead says the
	// file was read (serveradvice.go).
	dataDir  string
	sale     bool
	saleAt   time.Time
	saleRead bool
}

// orderPoll is how often the open order's key is looked at; orderRead how
// stale caprock.dev's last answer may be while a server is being prepared,
// and orderReadIdle once it joined or failed (to see a cancellation's date).
var (
	orderPoll     = 5 * time.Second
	orderRead     = 5 * time.Second
	orderReadIdle = 10 * time.Minute
)

func newOrderAdapter(d *Daemon) *orderAdapter {
	return &orderAdapter{
		d:       d,
		store:   serverorder.Open(d.opt.DataDir),
		hc:      &http.Client{Timeout: 15 * time.Second},
		base:    serverorder.Base(),
		dataDir: d.opt.DataDir,
	}
}

func (a *orderAdapter) mgr() *peers.JoinDesk {
	a.once.Do(func() {
		base := a.d.baseCtx
		if base == nil {
			base = context.Background()
		}
		a.desk = peers.NewJoinDesk(peers.JoinOptions{
			Relay: func() string { return a.d.RemoteState("").Relay },
			Controller: func() string {
				id := a.d.remoteIdentity()
				if id == nil {
					return ""
				}
				return remote.HostID(id.Public().(ed25519.PublicKey))
			},
			Name:      machineName(),
			Version:   a.d.opt.Version,
			Log:       a.d.log,
			Pair:      a.d.machines.Pair,
			Base:      base,
			ServerTTL: peers.OrderJoinTTL,
			Server:    a.d.machines.markServer,
		})
	})
	return a.desk
}

func (a *orderAdapter) close() {
	a.once.Do(func() {})
	if a.desk != nil {
		a.desk.Close()
	}
}

// resume reopens, at the daemon's start, the newest order's kept key while it
// is still good; any older kept key is dropped (one order waits at a time).
func (a *orderAdapter) resume() {
	orders, err := a.store.List()
	if err != nil || len(orders) == 0 {
		if err != nil {
			a.d.log.Warn("the ready server orders could not be read", "component", "peers", "err", err)
		}
		return
	}
	reopened := false
	_ = a.store.Update(func(list []serverorder.Order) []serverorder.Order {
		for i := range list {
			o := &list[i]
			if o.Key == nil {
				continue
			}
			if reopened {
				o.Key, o.KeyLost = nil, true
				continue
			}
			if _, err := a.mgr().Reopen(*o.Key); err != nil {
				o.KeyLost = !errors.Is(err, peers.ErrKeptExpired)
				o.Key = nil
				a.d.log.Info("a ready server's key was not reopened", "component", "peers", "err", err)
				continue
			}
			reopened = true
			a.d.log.Info("a ready server's key is open again", "component", "peers", "size", o.Size)
		}
		return list
	})
	if reopened {
		a.watch()
	}
}

// watch follows the open order's key until it is spent: joined, the
// computer it joined as is kept on the order; otherwise the key is dropped.
func (a *orderAdapter) watch() {
	a.mu.Lock()
	if a.watching {
		a.mu.Unlock()
		return
	}
	a.watching = true
	a.mu.Unlock()
	a.d.goBg(func() {
		defer func() {
			a.mu.Lock()
			a.watching = false
			a.mu.Unlock()
		}()
		base := a.d.baseCtx
		if base == nil {
			base = context.Background()
		}
		t := time.NewTicker(orderPoll)
		defer t.Stop()
		for {
			select {
			case <-base.Done():
				return
			case <-t.C:
				if !a.settle() {
					return
				}
			}
		}
	})
}

// settle records what became of each order's key; it answers whether one is
// still open.
func (a *orderAdapter) settle() bool {
	st := a.mgr().State()
	open := false
	_ = a.store.Update(func(list []serverorder.Order) []serverorder.Order {
		for i := range list {
			o := &list[i]
			if o.Key == nil {
				continue
			}
			if st.ExpiresAt != o.ExpiresAt && st.State != peers.JoinJoined {
				// Not this order's key on the desk: replaced or withdrawn.
				o.Key, o.KeyLost = nil, true
				continue
			}
			switch st.State {
			case peers.JoinWaiting, peers.JoinJoining:
				open = true
			case peers.JoinJoined:
				if st.Machine != nil {
					o.Machine = st.Machine.ID
					a.d.log.Info("a ready server joined", "component", "peers", "machine", st.Machine.ID, "size", o.Size)
				}
				o.Key = nil
			case peers.JoinExpired:
				o.Key = nil
			default:
				o.Key, o.KeyLost = nil, true
			}
		}
		return list
	})
	return open
}

// NewServerOrder makes an order: the release to install read first, then the
// key, the script, and the registration at caprock.dev, which answers the
// payment link. A failure at any step withdraws the key.
func (a *orderAdapter) NewServerOrder(ctx context.Context, size, period string) (api.ServerOrderMade, error) {
	if _, ok := serverorder.SizeByID(size); !ok {
		return api.ServerOrderMade{}, fmt.Errorf("no ready server of size %q", size)
	}
	period = serverorder.PeriodOr(period)
	if !serverorder.ValidPeriod(period) {
		return api.ServerOrderMade{}, fmt.Errorf("no ready server paid by the %q", period)
	}
	a.making.Lock()
	defer a.making.Unlock()
	orders, err := a.store.List()
	if err != nil {
		return api.ServerOrderMade{}, err
	}
	// An order still waiting for its payment is replaced by this one; a paid
	// one that has not joined yet holds the desk.
	replaced := map[string]bool{}
	for _, o := range orders {
		if o.Key == nil || o.Machine != "" {
			continue
		}
		r, err := serverorder.Read(ctx, a.hc, a.base, o.ID)
		if err != nil {
			return api.ServerOrderMade{}, fmt.Errorf("could not check the order already open: %w", err)
		}
		if r.Status != serverorder.WaitingPayment && r.Status != serverorder.Unknown {
			return api.ServerOrderMade{}, api.ErrOrderBusy
		}
		replaced[o.ID] = true
	}
	rel, base, err := a.d.serverRelease(ctx)
	if err != nil {
		return api.ServerOrderMade{}, err
	}
	id, err := serverorder.NewID()
	if err != nil {
		return api.ServerOrderMade{}, err
	}
	k, kept, err := a.mgr().NewKept()
	if err != nil {
		return api.ServerOrderMade{}, err
	}
	script, err := serverscript.Render(serverscript.Input{
		Version: rel.Version,
		SHA256:  rel.SHA256,
		Signed:  rel.Signed,
		JoinKey: k.Key,
		Ready:   true,
		Base:    base,
	})
	if err != nil {
		a.mgr().Withdraw()
		return api.ServerOrderMade{}, err
	}
	pay, err := serverorder.Register(ctx, a.hc, a.base, id, size, period, script)
	if err != nil {
		a.mgr().Withdraw()
		return api.ServerOrderMade{}, err
	}
	now := time.Now().UnixMilli()
	err = a.store.Update(func(list []serverorder.Order) []serverorder.Order {
		out := list[:0]
		for _, o := range list {
			if !replaced[o.ID] {
				out = append(out, o)
			}
		}
		return append(out, serverorder.Order{
			ID: id, Size: size, Period: period, PayURL: pay, CreatedAt: now, ExpiresAt: k.ExpiresAt, Key: &kept,
			Remote: serverorder.Remote{Status: serverorder.WaitingPayment, Size: size, Period: period}, ReadAt: now,
		})
	})
	if err != nil {
		a.mgr().Withdraw()
		return api.ServerOrderMade{}, err
	}
	a.watch()
	a.d.log.Info("a ready server was ordered", "component", "peers", "size", size, "period", period, "version", rel.Version, "signed", rel.Signed)
	return api.ServerOrderMade{ID: id, Size: size, Period: period, PayURL: pay, ExpiresAt: k.ExpiresAt}, nil
}

// ServerOrders lists the orders, each with caprock.dev's answer refreshed when
// it is stale. An unpaid order whose key ran out is dropped from the list.
func (a *orderAdapter) ServerOrders(ctx context.Context) (api.ServerOrderList, error) {
	orders, err := a.store.List()
	if err != nil {
		return api.ServerOrderList{}, err
	}
	now := time.Now()
	fresh := map[string]serverorder.Remote{}
	failed := map[string]string{}
	for _, o := range orders {
		if !stale(o, now) {
			continue
		}
		r, err := serverorder.Read(ctx, a.hc, a.base, o.ID)
		if err != nil {
			failed[o.ID] = err.Error()
			continue
		}
		fresh[o.ID] = r
	}
	if len(fresh) > 0 || len(orders) > 0 {
		_ = a.store.Update(func(list []serverorder.Order) []serverorder.Order {
			out := list[:0]
			for _, o := range list {
				if r, ok := fresh[o.ID]; ok {
					o.Remote, o.ReadAt = r, now.UnixMilli()
				}
				if o.Key == nil && o.Machine == "" && unpaid(o.Remote.Status) && now.UnixMilli() > o.ExpiresAt {
					continue // never paid, and its key is gone: nothing to show
				}
				out = append(out, o)
			}
			orders = append([]serverorder.Order(nil), out...)
			return out
		})
	}
	views := make([]api.ServerOrderView, 0, len(orders))
	for _, o := range orders {
		v := orderView(o)
		v.ReadError = failed[o.ID]
		views = append(views, v)
	}
	return api.ServerOrderList{Orders: views}, nil
}

// DropServerOrder withdraws an unpaid order, or takes a finished one off the
// list. A paid order still being prepared stays: its server will join.
func (a *orderAdapter) DropServerOrder(id string) error {
	orders, err := a.store.List()
	if err != nil {
		return err
	}
	var found *serverorder.Order
	for i := range orders {
		if orders[i].ID == id {
			found = &orders[i]
		}
	}
	if found == nil {
		return api.ErrNoOrder
	}
	switch orderView(*found).Status {
	case serverorder.Creating, serverorder.Booting, serverorder.Running:
		return errors.New("this server is paid for and being prepared: it joins here when it is ready")
	}
	if found.Key != nil && a.mgr().State().ExpiresAt == found.ExpiresAt {
		a.mgr().Withdraw()
	}
	return a.store.Update(func(list []serverorder.Order) []serverorder.Order {
		out := list[:0]
		for _, o := range list {
			if o.ID != id {
				out = append(out, o)
			}
		}
		return out
	})
}

func unpaid(status string) bool {
	return status == serverorder.WaitingPayment || status == serverorder.Unknown || status == ""
}

// stale says caprock.dev should be asked about o again.
func stale(o serverorder.Order, now time.Time) bool {
	if o.Remote.Status == serverorder.Stopped {
		return false
	}
	if o.Key == nil && o.Machine == "" && unpaid(o.Remote.Status) {
		return false
	}
	every := orderRead
	if o.Machine != "" || o.Remote.Status == serverorder.Failed {
		every = orderReadIdle
	}
	return now.Sub(time.UnixMilli(o.ReadAt)) >= every
}

// orderPeriod is how often the order is paid: what the subscription says
// once caprock.dev has read it, else what was chosen here, else monthly.
func orderPeriod(o serverorder.Order) string {
	if serverorder.ValidPeriod(o.Remote.Period) {
		return o.Remote.Period
	}
	return serverorder.PeriodOr(o.Period)
}

// orderView is an order as the screen shows it: caprock.dev's status, unless
// this computer knows better — the server joined, or the key is gone.
func orderView(o serverorder.Order) api.ServerOrderView {
	v := api.ServerOrderView{
		ID: o.ID, Size: o.Size, Period: orderPeriod(o), Status: o.Remote.Status, Reason: o.Remote.Reason, StopsAt: o.Remote.StopsAt,
		Machine: o.Machine, CreatedAt: o.CreatedAt, ExpiresAt: o.ExpiresAt,
	}
	switch {
	case o.Remote.Status == serverorder.Stopped || o.Remote.Status == serverorder.Failed:
	case o.Machine != "":
		v.Status = "joined"
	case o.Key == nil && unpaid(o.Remote.Status):
		v.Status = "expired"
	case o.Key == nil || o.KeyLost:
		v.Status = "key_lost"
	case o.Remote.Status == serverorder.Unknown || o.Remote.Status == "":
		// Registered a moment ago; the site's store has not caught up.
		v.Status = serverorder.WaitingPayment
	}
	if v.Status == serverorder.WaitingPayment {
		v.PayURL = o.PayURL
	}
	return v
}
