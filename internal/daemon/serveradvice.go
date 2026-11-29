package daemon

import (
	"context"
	"runtime"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/serverorder"
)

// Which ready server fits this computer, and whether to suggest one
// (GET /v1/machines/server-advice; ADR-114, amended 2026-11-29): the advice
// is serverorder.Advise over this computer's load history (loadlog.go); the
// banner's yes is serverorder.Suggest over its last day, and only when
//
//   - Settings → Computers → *Suggest a ready server when this Mac is
//     overloaded* is on (it is unless turned off),
//   - its *Not now* was not pressed in the last 14 days (the prompt
//     ReadyServerLater, kept with the dashboard's other answers),
//   - no computer is linked here and no ready server is on its way, and
//   - caprock.dev says ready servers are on sale (serverorder.OnSale).
//
// caprock.dev is asked that last, and only when everything before it holds,
// at most once a day (saleEvery): a GET with no body, no query and no
// identifier. Everything else is read on this computer and stays here.

// ReadyServerLater is the prompt *Not now* records (ui/src/lib/prompts.ts),
// and suggestQuiet how long it keeps the banner away.
const (
	ReadyServerLater = "ready-server-later"
	suggestQuiet     = 14 * 24 * time.Hour
)

// saleEvery is how long caprock.dev's answer on whether ready servers are on
// sale is kept before it is asked again.
var saleEvery = 24 * time.Hour

// suggestGate is everything but the load and the sale that must hold for the
// banner: the switch on, Not now not pressed within suggestQuiet, no computer
// linked and no order on its way.
func suggestGate(on bool, laterMs int64, linked, ordering int, now time.Time) bool {
	if !on || linked > 0 || ordering > 0 {
		return false
	}
	return laterMs <= 0 || now.Sub(time.UnixMilli(laterMs)) >= suggestQuiet
}

// adviceHere is what the reasons call this computer.
func adviceHere(goos string) string {
	if goos == "darwin" {
		return "Mac"
	}
	return "computer"
}

// ServerAdvice answers GET /v1/machines/server-advice.
func (a *orderAdapter) ServerAdvice(ctx context.Context) api.ServerAdvice {
	now := time.Now()
	here := adviceHere(runtime.GOOS)
	buckets := a.d.load.all()
	out := api.ServerAdvice{Advice: serverorder.Advise(buckets, now, here)}
	ok, why := serverorder.Suggest(buckets, now, here)
	if !ok {
		return out
	}
	cfg := a.d.config()
	ordering := 0
	if orders, err := a.store.List(); err == nil {
		for _, o := range orders {
			if v := orderView(o); v.Status != "expired" && v.Status != serverorder.Stopped {
				ordering++
			}
		}
	}
	if !suggestGate(cfg.SuggestReadyServerOn(), cfg.Prompts[ReadyServerLater], len(a.d.machines.List()), ordering, now) {
		return out
	}
	if !a.onSale(ctx, now) {
		return out
	}
	out.Suggest, out.SuggestReason = true, why
	return out
}

// onSale is caprock.dev's answer, asked again once it is saleEvery old.
func (a *orderAdapter) onSale(ctx context.Context, now time.Time) bool {
	a.mu.Lock()
	if !a.saleAt.IsZero() && now.Sub(a.saleAt) < saleEvery {
		sale := a.sale
		a.mu.Unlock()
		return sale
	}
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	sale := serverorder.OnSale(ctx, a.hc, a.base)
	a.mu.Lock()
	a.sale, a.saleAt = sale, now
	a.mu.Unlock()
	return sale
}
