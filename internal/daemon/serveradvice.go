package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/dspv/caprock/internal/api"
	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/serverorder"
)

// Which ready server fits this computer, and whether to suggest one
// (GET /v1/machines/server-advice; ADR-114, amended 2026-11-29): the advice
// is serverorder.Advise over this computer's load history (loadlog.go); the
// banner's yes is serverorder.Suggest over its last week (memory short on 3
// or more of the last 7 days), and only when
//
//   - its *Not now* was not pressed in the last 14 days, nor *Remind me
//     later* in the last 3 (the prompts ReadyServerLater and
//     ReadyServerSoon, kept with the dashboard's other answers),
//   - no ready server of ours is bought or on its way (since 2026-12-07 a
//     linked computer no longer keeps it away, and the Settings switch is
//     gone: owner), and
//   - caprock.dev says ready servers are on sale (serverorder.OnSale).
//
// caprock.dev is asked that last, only at the moment the banner would
// otherwise show — every condition before it holds — and at most once a week
// (saleEvery): a plain GET with no body, no query string, no cookie and no
// identifier. The answer, "not on sale" and "did not answer" included, is
// kept in <data dir>/server-on-sale.json (SaleFile) for that week, so a
// restart does not ask again. Anything but a yes is no banner. Nothing else
// asks on its own; everything else is read on this computer and stays here.
// The rule-4 sentence for this call is pending the owner's wording.

// ReadyServerLater is the prompt *Not now* records and ReadyServerSoon the
// one *Remind me later* records (ui/src/lib/prompts.ts); suggestQuiet and
// suggestSoon how long each keeps the banner away.
const (
	ReadyServerLater = "ready-server-later"
	ReadyServerSoon  = "ready-server-soon"
	suggestQuiet     = 14 * 24 * time.Hour
	suggestSoon      = 3 * 24 * time.Hour
)

// SaleFile keeps caprock.dev's last answer on whether ready servers are on
// sale, and when it was asked, in the data directory.
const SaleFile = "server-on-sale.json"

// saleEvery is how long that answer is kept before caprock.dev may be asked
// again (owner, 2026-11-29, on once a day: "too often").
var saleEvery = 7 * 24 * time.Hour

// saleAnswer is SaleFile: the answer and when it was asked (Unix ms).
type saleAnswer struct {
	OnSale  bool  `json:"on_sale"`
	AskedAt int64 `json:"asked_at"`
}

// suggestGate is everything but the load and the sale that must hold for the
// banner: Not now not pressed within suggestQuiet nor Remind me later within
// suggestSoon, and no ready server of ours bought or on its way. A linked
// computer no longer keeps it away, nor does a switch in Settings (owner,
// 2026-12-07): a Mac short of memory three days in seven needs room whatever
// else it is linked to, and the banner's own two answers are how to quiet it.
func suggestGate(laterMs, soonMs int64, ordering int, now time.Time) bool {
	if ordering > 0 {
		return false
	}
	quiet := func(ms int64, d time.Duration) bool { return ms > 0 && now.Sub(time.UnixMilli(ms)) < d }
	return !quiet(laterMs, suggestQuiet) && !quiet(soonMs, suggestSoon)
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
	return a.advise(ctx, time.Now(), adviceHere(runtime.GOOS), a.d.load.all(), a.gateOpen)
}

// gateOpen is suggestGate over this daemon's answers and orders (an order
// still running or done, so a ready server already bought, counts).
func (a *orderAdapter) gateOpen(now time.Time) bool {
	cfg := a.d.config()
	ordering := 0
	if orders, err := a.store.List(); err == nil {
		for _, o := range orders {
			if v := orderView(o); v.Status != "expired" && v.Status != serverorder.Stopped {
				ordering++
			}
		}
	}
	return suggestGate(cfg.Prompts[ReadyServerLater], cfg.Prompts[ReadyServerSoon], ordering, now)
}

// advise is ServerAdvice over the given load and gate: the sale is asked
// only when the load and the gate both say the banner would show.
func (a *orderAdapter) advise(ctx context.Context, now time.Time, here string, buckets []serverorder.LoadBucket, gate func(time.Time) bool) api.ServerAdvice {
	out := api.ServerAdvice{Advice: serverorder.Advise(buckets, now, here)}
	ok, why := serverorder.Suggest(buckets, now)
	if !ok || !gate(now) || !a.onSale(ctx, now) {
		return out
	}
	out.Suggest, out.SuggestReason = true, why
	return out
}

// onSale is caprock.dev's answer, kept for saleEvery: in memory, and in
// SaleFile so a restart keeps it too. A failed request is kept as no.
func (a *orderAdapter) onSale(ctx context.Context, now time.Time) bool {
	a.mu.Lock()
	if !a.saleRead {
		a.saleRead = true
		if ans, ok := a.readSale(); ok {
			a.sale, a.saleAt = ans.OnSale, time.UnixMilli(ans.AskedAt)
		}
	}
	// A time ahead of now (a clock set back) is not trusted as fresh.
	if !a.saleAt.IsZero() && !a.saleAt.After(now) && now.Sub(a.saleAt) < saleEvery {
		sale := a.sale
		a.mu.Unlock()
		return sale
	}
	// Taken before asking, so two reads at once ask once.
	a.saleAt = now
	a.sale = false
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	sale := serverorder.OnSale(ctx, a.hc, a.base)
	a.mu.Lock()
	a.sale = sale
	a.mu.Unlock()
	a.writeSale(saleAnswer{OnSale: sale, AskedAt: now.UnixMilli()})
	return sale
}

func (a *orderAdapter) salePath() string {
	if a.dataDir == "" {
		return ""
	}
	return filepath.Join(a.dataDir, SaleFile)
}

func (a *orderAdapter) readSale() (saleAnswer, bool) {
	var ans saleAnswer
	path := a.salePath()
	if path == "" {
		return ans, false
	}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &ans) != nil || ans.AskedAt <= 0 {
		return saleAnswer{}, false
	}
	return ans, true
}

func (a *orderAdapter) writeSale(ans saleAnswer) {
	path := a.salePath()
	if path == "" {
		return
	}
	if raw, err := json.Marshal(ans); err == nil {
		_ = config.WriteFileAtomic(path, raw, 0o600)
	}
}
