package cost

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/event"
)

func TestEmbeddedParses(t *testing.T) {
	tb, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	if tb.Version == "" || tb.Source == "" || tb.FetchedAt == "" {
		t.Fatalf("embedded table missing provenance: %+v", tb)
	}
	if _, ok := tb.Lookup("claude-opus-5"); !ok {
		t.Fatal("claude-opus-5 not found")
	}
	if tb.Schema != Schema {
		t.Fatalf("embedded table is schema %d, the reader's is %d", tb.Schema, Schema)
	}
}

// The schema field is additive: a table from before it reads as schema 1,
// and one from a newer format is refused rather than half-read (ADR-116).
func TestParseSchema(t *testing.T) {
	old, err := Parse([]byte(`{"version":"t","models":[{"id":"m","input":1,"output":1}]}`))
	if err != nil || old.Schema != 1 {
		t.Fatalf("a table with no schema: %+v, %v", old, err)
	}
	if _, err := Parse([]byte(`{"schema":1,"version":"t","models":[{"id":"m","input":1,"output":1}],"a_new_field":true}`)); err != nil {
		t.Fatalf("an unknown field must be ignored: %v", err)
	}
	if _, err := Parse([]byte(`{"schema":2,"version":"t","models":[{"id":"m","input":1,"output":1}]}`)); err == nil {
		t.Fatal("a newer schema was read as this one")
	}
}

func TestLookupPrefixAndProviderIDs(t *testing.T) {
	tb, _ := Embedded()
	cases := map[string]string{
		"claude-opus-5":                                "claude-opus-5",
		"claude-sonnet-4-5-20250929":                   "claude-sonnet-4-5",
		"us.anthropic.claude-sonnet-4-5-20250929-v1:0": "claude-sonnet-4-5",
		"claude-opus-4-5@20251101":                     "claude-opus-4-5",
		"claude-3-5-haiku-20241022":                    "claude-3-5-haiku",
		"CLAUDE-HAIKU-4-5":                             "claude-haiku-4-5",
		"anthropic.claude-opus-4-1-20250805-v1:0":      "claude-opus-4-1",
		"claude-fable-5-1":                             "claude-fable-5-1",
		"claude-fable-5":                               "claude-fable-5",
	}
	for in, want := range cases {
		row, ok := tb.Lookup(in)
		if !ok || row.ID != want {
			t.Errorf("Lookup(%q) = %q,%v; want %q", in, row.ID, ok, want)
		}
	}
	if _, ok := tb.Lookup("llama-3-70b"); ok {
		t.Error("unknown model matched")
	}
	if _, ok := tb.Lookup(""); ok {
		t.Error("empty model matched")
	}
	// "claude-opus-4" must not swallow "claude-opus-4-8".
	if row, _ := tb.Lookup("claude-opus-4-8"); row.ID != "claude-opus-4-8" {
		t.Errorf("longest prefix not preferred: %s", row.ID)
	}
}

// A gateway's free variant is priced at $0, not left unpriced (issue #787).
func TestFreeModelsPriceAtZero(t *testing.T) {
	tb, _ := Embedded()
	d := event.TokenDelta{In: 1000, Out: 1000, CacheRead: 1000, CacheWrite: 1000}
	for _, id := range []string{
		"deepseek-v4.1-flash-free",
		"opencode/deepseek-v4.1-flash-free",
		"deepseek/deepseek-chat:free",
		"Some-Model-FREE",
	} {
		usd, ok := tb.Price(id, d)
		if !ok || usd != 0 {
			t.Errorf("Price(%q) = %v,%v; want 0,true", id, usd, ok)
		}
	}
	for _, id := range []string{"freedom-1", "model-freebie", "free"} {
		if _, ok := tb.Lookup(id); ok {
			t.Errorf("Lookup(%q) matched; only a -free or :free suffix is free", id)
		}
	}
}

func TestPriceArithmetic(t *testing.T) {
	tb, _ := Embedded()
	// Claude Opus 5: $5 in, $6.25 5m write, $10 1h write, $0.50 read, $25 out (per MTok).
	usd, ok := tb.Price("claude-opus-5", event.TokenDelta{In: 1_000_000, Out: 1_000_000, CacheRead: 1_000_000, CacheWrite: 1_000_000})
	if !ok || math.Abs(usd-(5+25+0.5+6.25)) > 1e-9 {
		t.Fatalf("got %v", usd)
	}
	// 1h split: 400k of the 1M writes at 1h rate.
	usd, _ = tb.Price("claude-opus-5", event.TokenDelta{CacheWrite: 1_000_000, CacheWrite1h: 400_000})
	if math.Abs(usd-(0.6*6.25+0.4*10)) > 1e-9 {
		t.Fatalf("1h split: got %v", usd)
	}
	if _, ok := tb.Price("unknown", event.TokenDelta{In: 10}); ok {
		t.Fatal("unknown model priced")
	}
}

func TestSavingsFormulaMatchesLegacy(t *testing.T) {
	// From caprock-legacy _savings.py: in=2, cache_write=17332, cache_read=20589.
	s := ComputeSavings(2, 20589, 17332)
	wantWith := 2 + 1.25*17332 + 0.10*20589
	wantWithout := float64(2 + 17332 + 20589)
	if math.Abs(s.BilledWith-wantWith) > 1e-9 || math.Abs(s.BilledWithout-wantWithout) > 1e-9 || math.Abs(s.Saved-(wantWithout-wantWith)) > 1e-9 {
		t.Fatalf("savings mismatch: %+v", s)
	}
	if s.HitRate <= 0.5 || s.HitRate >= 0.55 {
		t.Fatalf("hit rate %v", s.HitRate)
	}
	z := ComputeSavings(0, 0, 0)
	if z.HitRate != 0 || z.CutPct != 0 || z.Saved != 0 {
		t.Fatalf("zero case: %+v", z)
	}
}

// The meter weighs each model's cache at its own row's rates (#1113): Opus
// 5.5 and Sonnet 5.5 read at $0.20/$4 and $0.10/$2, 0.05x, not the 0.10x
// every older Claude row has.
func TestSavingsWeightsComeFromTheRow(t *testing.T) {
	tb, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		model       string
		read, write float64
	}{
		{"claude-opus-5-5", 0.05, 1.25},
		{"claude-sonnet-5-5-20261001", 0.05, 1.25},
		{"claude-opus-5", 0.10, 1.25},
		{"claude-fable-5-1", 0.025, 1.25},
		// No write surcharge on the row: a written token costs fresh input.
		{"gpt-5", 0.10, 1.0},
		// No row at all: the fallback.
		{"no-such-model", 0.10, 1.25},
		{"", 0.10, 1.25},
	} {
		r, w := tb.SavingsWeights(c.model)
		if math.Abs(r-c.read) > 1e-9 || math.Abs(w-c.write) > 1e-9 {
			t.Errorf("%s: weights %v/%v, want %v/%v", c.model, r, w, c.read, c.write)
		}
	}
	if r, w := (*Table)(nil).SavingsWeights("claude-opus-5-5"); r != 0.10 || w != 1.25 {
		t.Errorf("nil table: %v/%v, want the fallback", r, w)
	}
}

func TestSavingsForOneModelAndAMix(t *testing.T) {
	tb, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-6 }

	// A 5.5 session: 1M cache reads at 0.05x, not 0.10x.
	s := tb.SavingsFor(1000, 1_000_000, 10_000, []CacheUse{{Model: "claude-opus-5-5", CacheRead: 1_000_000, CacheWrite: 10_000}})
	if want := 1000 + 1.25*10_000 + 0.05*1_000_000; !near(s.BilledWith, want) {
		t.Fatalf("opus 5.5 billed_with %v, want %v", s.BilledWith, want)
	}
	if want := float64(1000 + 1_000_000 + 10_000); !near(s.BilledWithout, want) || !near(s.Saved, s.BilledWithout-s.BilledWith) {
		t.Fatalf("opus 5.5: %+v", s)
	}
	if old := ComputeSavings(1000, 1_000_000, 10_000); s.Saved <= old.Saved {
		t.Fatalf("opus 5.5 saved %v, not more than the fixed 0.10 weight's %v", s.Saved, old.Saved)
	}

	// A range of two models: each at its own rate, summed.
	mix := tb.SavingsFor(500, 3_000_000, 30_000, []CacheUse{
		{Model: "claude-sonnet-5-5", CacheRead: 2_000_000, CacheWrite: 20_000},
		{Model: "claude-haiku-4-5", CacheRead: 1_000_000, CacheWrite: 10_000},
	})
	if want := 500 + 0.05*2_000_000 + 1.25*20_000 + 0.10*1_000_000 + 1.25*10_000; !near(mix.BilledWith, want) {
		t.Fatalf("mix billed_with %v, want %v", mix.BilledWith, want)
	}
	if want := 3_000_000.0 / 3_030_500; !near(mix.HitRate, want) {
		t.Fatalf("mix hit rate %v", mix.HitRate)
	}

	// What no entry names is weighed at the fallback, and an entry past
	// the totals is cut to fit them.
	part := tb.SavingsFor(0, 2_000_000, 0, []CacheUse{{Model: "claude-opus-5-5", CacheRead: 1_000_000}})
	if want := 0.05*1_000_000 + 0.10*1_000_000; !near(part.BilledWith, want) {
		t.Fatalf("partly named billed_with %v, want %v", part.BilledWith, want)
	}
	over := tb.SavingsFor(0, 1_000, 0, []CacheUse{{Model: "claude-opus-5-5", CacheRead: 5_000}})
	if want := 0.05 * 1_000; !near(over.BilledWith, want) {
		t.Fatalf("over-named billed_with %v, want %v", over.BilledWith, want)
	}

	// No model known, or no table: exactly the legacy formula.
	legacy := ComputeSavings(2, 20589, 17332)
	for name, got := range map[string]Savings{
		"no models":   tb.SavingsFor(2, 20589, 17332, nil),
		"nil table":   (*Table)(nil).SavingsFor(2, 20589, 17332, []CacheUse{{Model: "claude-opus-5-5", CacheRead: 20589}}),
		"unknown row": tb.SavingsFor(2, 20589, 17332, []CacheUse{{Model: "no-such-model", CacheRead: 20589, CacheWrite: 17332}}),
	} {
		if got != legacy {
			t.Errorf("%s: %+v, want the legacy %+v", name, got, legacy)
		}
	}
}

func TestLoadOverride(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "pricing.json")
	tb, err := Load(p) // absent → embedded
	if err != nil || tb.UserOverride {
		t.Fatalf("absent override: %v %v", tb.UserOverride, err)
	}
	_ = os.WriteFile(p, []byte(`{"version":"me.1","models":[{"id":"claude-opus-5","input":1,"output":1}]}`), 0o600)
	tb, err = Load(p)
	if err != nil || !tb.UserOverride || tb.Version != "me.1" {
		t.Fatalf("override: %+v %v", tb, err)
	}
	_ = os.WriteFile(p, []byte(`{"version":"broken"`), 0o600)
	if _, err := Load(p); err == nil {
		t.Fatal("broken override must error, not fall back silently")
	}
}

// The same model reported by two routes must price the same.
//
// OpenRouter says "minimax/minimax-m3"; a direct MiniMax API says "MiniMax-M3".
// Before the vendor prefix was stripped, the owner's own database held four
// spellings of MiniMax and 38 turns nobody could cost — usage that had been
// paid for and could not appear in a total.
func TestGatewayPrefixesPriceTheSame(t *testing.T) {
	tab, err := Load("../../pricing/pricing.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range [][]string{
		{"minimax-m3", "MiniMax-M3", "minimax/minimax-m3"},
		{"deepseek-v4-pro", "deepseek/deepseek-v4-pro"},
	} {
		var want Model
		for i, id := range group {
			got, ok := tab.Lookup(id)
			if !ok {
				t.Errorf("%q has no price", id)
				continue
			}
			if i == 0 {
				want = got
				continue
			}
			if got.ID != want.ID {
				t.Errorf("%q priced as %q, but %q priced as %q — same model, two rows",
					id, got.ID, group[0], want.ID)
			}
		}
	}
}

// Every model observed in a real database must be priceable, or a total is not
// a total. These ids are taken from the owner's machine.
func TestModelsSeenInTheWildArePriced(t *testing.T) {
	tab, err := Load("../../pricing/pricing.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{
		"claude-opus-5", "claude-opus-5-5", "claude-opus-4-8", "claude-sonnet-5", "claude-fable-5",
		"claude-haiku-4-5-20251001", "claude-opus-5[1m]",
		"deepseek-v4-pro", "minimax/minimax-m3", "minimax-m3", "MiniMax-M3", "MiniMax-M2.7",
	} {
		if _, ok := tab.Lookup(id); !ok {
			t.Errorf("%q is used on a real machine and has no price", id)
		}
	}
}

// Claude Code on DeepSeek runs deepseek-flash; however the transcript spells
// it, the turn is priced at that row and never falls through to another.
func TestDeepSeekFlashIsPriced(t *testing.T) {
	tab, err := Load("../../pricing/pricing.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"deepseek-flash", "deepseek-flash[1m]", "DeepSeek-Flash", "deepseek/deepseek-flash"} {
		p, ok := tab.Lookup(id)
		if !ok || p.ID != "deepseek-flash" {
			t.Errorf("%q: priced as %q, %v", id, p.ID, ok)
		}
	}
	usd, ok := tab.Price("deepseek-flash", event.TokenDelta{In: 1_000_000, Out: 1_000_000, CacheRead: 1_000_000})
	if !ok || usd < 0.7529 || usd > 0.7531 { // 0.15 + 0.60 + 0.003, off-peak list price
		t.Errorf("1M each of input, output and cache read: $%v", usd)
	}
}

// A price change is not retroactive, and this is the test that says so.
//
// Sonnet 5 was the first case — an introductory $2/$10 that was to revert to
// $3/$15 — until the rise was cancelled. The rule outlives the example: a
// superseded price keeps its own row and prices the turns that ran under it.
func TestPriceUsesTheRowInForceWhenTheTurnRan(t *testing.T) {
	tbl, err := Parse([]byte(`{"version":"t","models":[
		{"id":"m","input":2,"output":10,"until":"2026-08-30"},
		{"id":"m","input":3,"output":15}]}`))
	if err != nil {
		t.Fatal(err)
	}

	// One million input tokens, so the USD figure is the per-MTok price itself.
	d := event.TokenDelta{In: 1_000_000}

	for _, tc := range []struct {
		name string
		at   time.Time
		want float64
	}{
		{"during the introductory price", time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC), 2.0},
		{"the last day it applied", time.Date(2026, 8, 30, 23, 59, 59, 0, time.UTC), 2.0},
		{"the day it lapsed", time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC), 3.0},
		{"well after", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), 3.0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tbl.PriceAt("m", d, tc.at)
			if !ok {
				t.Fatal("m not priced")
			}
			if got != tc.want {
				t.Errorf("1M input tokens at %s: got $%.2f, want $%.2f", tc.at.Format("2006-01-02"), got, tc.want)
			}
		})
	}

	// No timestamp means "now", which must never resolve to a lapsed price.
	got, ok := tbl.Price("m", d)
	if !ok {
		t.Fatal("m not priced without a timestamp")
	}
	if got != 3.0 {
		t.Errorf("undated lookup got $%.2f, want the current $3.00", got)
	}
}

// Opus 5.5 must not fall through to Opus 5 by prefix, and Sonnet 5 stays at
// $2/$10 after the cancelled rise.
func TestOpus55AndSonnet5Prices(t *testing.T) {
	tbl, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		model string
		d     event.TokenDelta
		want  float64
	}{
		{"claude-opus-5-5", event.TokenDelta{In: 1_000_000}, 4},
		{"claude-opus-5-5", event.TokenDelta{CacheRead: 1_000_000}, 0.2},
		{"claude-opus-5-5", event.TokenDelta{Out: 1_000_000}, 20},
		{"claude-opus-5", event.TokenDelta{In: 1_000_000}, 5},
		{"claude-sonnet-5", event.TokenDelta{In: 1_000_000, Out: 1_000_000}, 12},
		{"claude-sonnet-5-5", event.TokenDelta{In: 1_000_000, Out: 1_000_000}, 12},
	} {
		got, ok := tbl.PriceAt(tc.model, tc.d, at)
		if !ok || math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%s %+v: got %v (ok %v), want %v", tc.model, tc.d, got, ok, tc.want)
		}
	}
}

func TestCorrectionsAreValidated(t *testing.T) {
	if _, err := Parse([]byte(`{"version":"t","models":[{"id":"m","input":1,"output":1}],"corrections":[{"model":"m","from":"31/08"}]}`)); err == nil {
		t.Error("a correction with a malformed date was accepted")
	}
	if _, err := Parse([]byte(`{"version":"t","models":[{"id":"m","input":1,"output":1}],"corrections":[{"from":"2026-08-31"}]}`)); err == nil {
		t.Error("a correction naming no model was accepted")
	}
}

// Every other model has exactly one row, and a typo that gave one an `until`
// would silently make it unpriceable at today's date. This is cheap insurance
// on a file that is edited by hand.
func TestEveryModelHasExactlyOneCurrentPrice(t *testing.T) {
	tbl, err := Embedded()
	if err != nil {
		t.Fatalf("embedded table: %v", err)
	}
	current := map[string]int{}
	for _, m := range tbl.Models {
		if m.Until == "" {
			current[m.ID]++
			continue
		}
		if _, err := time.Parse("2006-01-02", m.Until); err != nil {
			t.Errorf("%s: until %q is not YYYY-MM-DD", m.ID, m.Until)
		}
	}
	for _, m := range tbl.Models {
		if n := current[m.ID]; n != 1 {
			t.Errorf("%s has %d current rows (exactly one row must have no `until`)", m.ID, n)
		}
	}
}

func TestFable51CacheReadsAtItsOwnRate(t *testing.T) {
	tb, _ := Embedded()

	// Fable 5.1 reads cache at 0.025x input, not the 0.1x every other row
	// follows, so the $0.25 looks like a typo of Fable 5's $1.00 and sits one
	// character away from a row that would charge four times as much.
	for _, tc := range []struct {
		model string
		want  float64
	}{
		{"claude-fable-5-1", 0.25},
		{"claude-mythos-5-1", 0.25},
		{"claude-fable-5", 1.0},
	} {
		got, ok := tb.Price(tc.model, event.TokenDelta{CacheRead: 1_000_000})
		if !ok {
			t.Errorf("%s has no price", tc.model)
			continue
		}
		if got != tc.want {
			t.Errorf("%s: 1M cache-read tokens cost $%.2f, want $%.2f", tc.model, got, tc.want)
		}
	}
}

// Sonnet 5.5's cache read dropped from 0.1x to 0.05x of its input price on
// 2026-10-07 (Anthropic's pricing page; Amazon Bedrock dates the change).
// The table keeps both rows so a turn is priced at the rate in force on its
// own day, and 2026-10-31.1 corrects the turns the old single row had
// overpriced. GPT-6.1 Terra had no row and was unpriced.
func TestSonnet55CacheReadSplitsOn7October(t *testing.T) {
	tb, err := Embedded()
	if err != nil {
		t.Fatalf("embedded table: %v", err)
	}
	for _, tc := range []struct {
		model string
		at    time.Time
		want  float64
	}{
		{"claude-sonnet-5-5", time.Date(2026, 10, 6, 23, 0, 0, 0, time.UTC), 0.2},
		{"claude-sonnet-5-5", time.Date(2026, 10, 7, 1, 0, 0, 0, time.UTC), 0.1},
		{"claude-sonnet-5-5", time.Time{}, 0.1},
		{"claude-opus-5-5", time.Date(2026, 10, 7, 1, 0, 0, 0, time.UTC), 0.2},
		{"gpt-6.1-terra", time.Time{}, 0.05},
	} {
		// 100,000 tokens, under every prompt-size tier, scaled to 1M.
		got, ok := tb.PriceAt(tc.model, event.TokenDelta{CacheRead: 100_000}, tc.at)
		got *= 10
		if !ok || math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%s at %v: 1M cache-read tokens cost $%.3f (ok %v), want $%.3f", tc.model, tc.at, got, ok, tc.want)
		}
	}
	var found bool
	for _, c := range tb.Corrections {
		if c.Model == "claude-sonnet-5-5" && c.From == "2026-10-07" {
			found = true
		}
	}
	if !found {
		t.Error("2026-10-31.1 lists no correction for claude-sonnet-5-5 from 2026-10-07")
	}
}
