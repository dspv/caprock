// Package contexttax prices what a session pays to re-send its own context.
//
// Every tool call re-reads the whole conversation as a cache read before it
// does anything. At 382k tokens that is about $0.19 a call on Opus 5, and a
// loop of twelve pays it twelve times. That charge is the context tax, and
// until now Caprock stored every number needed to compute it and showed none
// of them.
//
// The formulas are spec/spec-context-tax.md section 5. Prices come from the
// pricing table rather than from multipliers on the input price: Fable 5.1 and
// Mythos 5.1 read cache at 0.025x, not the 0.1x the rest of the table uses.
package contexttax

import (
	"time"

	"github.com/dspv/caprock/internal/cost"
)

// TimedCall is a call with what its rates are looked up by: the model that
// issued it and when.
type TimedCall struct {
	Call
	Model string
	At    time.Time
}

// RateTable is the subset of the pricing table that prices an instant.
type RateTable interface {
	LookupAt(model string, at time.Time) (cost.Model, bool)
}

// PriceSeries keeps the calls of a series that can be priced and returns the
// rates to price them at. It is how a loop is priced, by the live alert and by
// the Week card alike, so the two can never disagree about one loop.
//
// A call with no context or no model is dropped, never priced as free. The
// series is priced at the rates of the model that ran it; a series that
// changed model mid-way is rare and the last row wins, because refusing to
// price it at all helps nobody.
func PriceSeries(calls []TimedCall, t RateTable) ([]Call, Prices) {
	var priced []Call
	var p Prices
	for _, c := range calls {
		if c.Context <= 0 || c.Model == "" {
			continue
		}
		row, ok := t.LookupAt(c.Model, c.At)
		if !ok {
			continue
		}
		p = PricesOf(row)
		priced = append(priced, c.Call)
	}
	return priced, p
}

const perMTok = 1_000_000.0

// Prices are the per-token rates a series is charged at, already divided out
// of the table's per-million figures.
type Prices struct {
	CacheRead  float64
	CacheWrite float64
	// Tiers are the rates for a larger context, lowest threshold first, from
	// a row priced by prompt length (cost.Tier). Empty for most models.
	Tiers []PriceTier
}

// PriceTier is the rates for a context larger than Above tokens.
type PriceTier struct {
	Above      int64
	CacheRead  float64
	CacheWrite float64
}

// At is the rates a call whose context is that many tokens is charged at: a
// vendor that prices by prompt length bills the whole request at its tier.
func (p Prices) At(context int64) Prices {
	out := Prices{CacheRead: p.CacheRead, CacheWrite: p.CacheWrite}
	for _, t := range p.Tiers {
		if context <= t.Above {
			break
		}
		out.CacheRead, out.CacheWrite = t.CacheRead, t.CacheWrite
	}
	return out
}

// PricesOf reads the rates for a model out of a pricing row.
//
// CacheWrite5m is the right write rate: a series writes results it re-reads
// within the same loop, which is minutes, not the hour the 1h rate is for.
func PricesOf(row cost.Model) Prices {
	p := Prices{
		CacheRead:  row.CacheRead / perMTok,
		CacheWrite: row.CacheWrite5m / perMTok,
	}
	for _, t := range row.Tiers {
		p.Tiers = append(p.Tiers, PriceTier{Above: t.AbovePromptTokens, CacheRead: t.CacheRead / perMTok, CacheWrite: t.CacheWrite5m / perMTok})
	}
	return p
}

// NextCall is what the next tool call costs at the current context, before it
// does any work. It is the meter's sharpest number: on a 968k-token session it
// reads $0.48 for a call that has not run yet.
func NextCall(contextTokens int64, p Prices) float64 {
	if contextTokens <= 0 {
		return 0
	}
	return float64(contextTokens) * p.At(contextTokens).CacheRead
}

// ColdCall is what a call costs at the current context when none of it is
// cached: the first reply of a conversation moved to another sign-in
// (ADR-090's continue-on), where the prompt cache does not follow it. Claude
// Code marks the conversation for caching, so that call writes the whole
// context to the cache: priced at the row's 5-minute cache-write rate, at the
// tier the prompt falls in. A row with no cache-write price (a vendor that
// does not sell writes) is priced at its input rate instead, which is what
// the request is then billed as. 0 for no context.
func ColdCall(contextTokens int64, row cost.Model) float64 {
	if contextTokens <= 0 {
		return 0
	}
	r := row.ForPrompt(contextTokens)
	rate := r.CacheWrite5m
	if rate <= 0 {
		rate = r.Input
	}
	return float64(contextTokens) * rate / perMTok
}

// Call is one priced tool call: the context it re-read, what it returned, and
// how many assistant turns still followed it in the session.
type Call struct {
	Context   int64
	Result    int64
	TurnsLeft int
}

// Tax is the first term of section 5.2 — the context this call re-read, and
// nothing else. It is the number the meter shows, kept apart from the cost of
// the result so a reader can see which half is which.
func (c Call) Tax(p Prices) float64 {
	return float64(c.Context) * p.At(c.Context).CacheRead
}

// Cost is the full section 5.2 charge for a call: the context it re-read, the
// result it wrote to cache, and that result being re-read by every turn left
// in the session.
//
// The result is charged at the tier of the call's own context: the turns that
// re-read it are at least that large.
func (c Call) Cost(p Prices) float64 {
	r := p.At(c.Context)
	return c.Tax(p) +
		float64(c.Result)*r.CacheWrite +
		float64(c.Result)*float64(c.TurnsLeft)*r.CacheRead
}

// TaxOf sums the context tax over a run of calls.
func TaxOf(calls []Call, p Prices) float64 {
	var sum float64
	for _, c := range calls {
		sum += c.Tax(p)
	}
	return sum
}

// CostOf sums the full charge over a run of calls.
func CostOf(calls []Call, p Prices) float64 {
	var sum float64
	for _, c := range calls {
		sum += c.Cost(p)
	}
	return sum
}

// Lifetime is the context tax over a range, and what share of the spend it is.
//
// Share is against the spend actually priced, so a workload with unpriced
// models reports a share of what it could price rather than a share diluted by
// what it could not. Unpriced volume is already reported separately.
type Lifetime struct {
	TaxUSD  float64 `json:"tax_usd"`
	CostUSD float64 `json:"cost_usd"`
	Share   float64 `json:"share"`
	// Unpriced is how many cache-read tokens belong to models with no pricing
	// row, so the tax above excludes them. A tax figure that silently dropped
	// them would understate itself with no way for a reader to tell.
	UnpricedTokens int64 `json:"unpriced_tokens,omitempty"`
}

// ModelTax is one model's re-read volume, the shape Lifetime sums over.
type ModelTax struct {
	Model     string
	CacheRead int64
	CostUSD   float64
}

// Table is the subset of the pricing table this package needs, so callers can
// pass the real one without this package importing the daemon.
//
// Lookup, not LookupAt: an aggregate over a range has no single instant to
// price at. Where a model's rate changed inside the range -- Sonnet 5 went
// from $0.20 to $0.30 per million cache-read tokens on 2026-08-30 -- the
// lifetime tax is charged at today's rate for that model's whole volume. The
// error is bounded by how much a rate moved and applies only to the models
// that moved; per-call figures, where an instant does exist, use LookupAt.
// For the same reason the volume is charged at the base tier of a model priced
// by prompt length (cost.Tier): a total has no prompt size, so the lifetime
// tax of a model whose long prompts bill higher is a lower bound.
type Table interface {
	Lookup(model string) (cost.Model, bool)
}

// Sum prices each model's re-read volume at that model's own cache-read rate.
//
// Per model, not blended: Fable 5.1 and Mythos 5.1 read cache at 0.025x while
// the rest of the table reads at 0.1x, so a single rate would misprice any
// mixed workload by up to four times.
func Sum(models []ModelTax, t Table) Lifetime {
	var lt Lifetime
	for _, m := range models {
		lt.CostUSD += m.CostUSD
		row, ok := t.Lookup(m.Model)
		if !ok {
			lt.UnpricedTokens += m.CacheRead
			continue
		}
		lt.TaxUSD += float64(m.CacheRead) * PricesOf(row).CacheRead
	}
	if lt.CostUSD > 0 {
		lt.Share = 100 * lt.TaxUSD / lt.CostUSD
	}
	return lt
}
