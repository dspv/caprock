package config

// Subscription is a second (third, …) sign-in to Claude Code or Codex that
// Caprock keeps in a configuration directory of its own (ADR-048).
//
// The user's normal sign-in — the one `claude` or `codex` uses with no
// environment variable — is the Default subscription. It is not stored here:
// it always exists, and nothing about it is Caprock's to keep.
type Subscription struct {
	// ID names the subscription on a session (sessions.subscription) and its
	// directory, `<data dir>/profiles/<id>/`: lowercase letters and digits.
	ID string `json:"id"`
	// Label is what the user calls it ("Work Max", "Personal").
	Label string `json:"label"`
	// Agent is "claude" or "codex".
	Agent string `json:"agent"`
	// CreatedAt is when it was added, in Unix ms.
	CreatedAt int64 `json:"created_at"`
	// Plan is how this sign-in is paid for, stated by the user in Settings →
	// Plan; nil means, for Claude Code, that the main plan (PlanKind and its
	// two fields) stands for it too, and for Codex that none is stated.
	Plan *Plan `json:"plan,omitempty"`
}

// OwnPlanFor is the plan stated for the user's own sign-in to agent, or nil:
// always nil for Claude Code, whose own sign-in's plan is the main one.
func (c Config) OwnPlanFor(agent string) *Plan {
	if agent != "codex" {
		return nil
	}
	if p := c.OwnPlans[agent]; p != nil && p.Kind != "" {
		cp := *p
		return &cp
	}
	return nil
}

// Plan is how one sign-in is paid for: the same three facts as Config's
// PlanKind, PlanLabel and PlanUSDPerMonth, which stay the plan of the user's
// own sign-in and of every session no other plan is known for. Caprock never
// infers one (rule 6); the user states it.
type Plan struct {
	// Kind is "flat" (Pro, Max, Ultra, a Team Standard or Premium seat;
	// ChatGPT Plus, Pro, Business, Enterprise for Codex) or "metered" (API,
	// Bedrock).
	Kind string `json:"kind"`
	// Label is the user's own words for it ("Ultra").
	Label string `json:"label,omitempty"`
	// USDPerMonth is what one seat costs a month; 0 = not stated.
	USDPerMonth float64 `json:"usd_per_month,omitempty"`
}

// renamedPresets are the plan names Caprock's own plan picker once wrote,
// with the price it wrote beside them, and what Anthropic calls that plan now.
// At the end of October 2026 Max 5× became Max and Max 20× became Ultra, at
// the same prices (claude.com/pricing and the help centre's "What is the Ultra
// plan?", both read 2026-11-03). The picker's one "Team seat" preset at $25
// became two, Team Standard and Team Premium, on 2026-12-01; $25 is the
// Standard seat billed monthly (claude.com/pricing, read 2026-12-01).
var renamedPresets = []struct {
	old string
	usd float64
	now string
}{
	{"Max 5×", 100, "Max"},
	{"Max 20×", 200, "Ultra"},
	{"Team seat", 25, "Team Standard"},
}

// CurrentPlanLabel is label under the plan's current name when it is exactly
// what an old preset of Caprock's picker wrote — that name, flat, at that
// price — and label unchanged otherwise. A name the user typed is their own
// words and is never rewritten.
func CurrentPlanLabel(kind, label string, usd float64) string {
	if kind != "flat" {
		return label
	}
	for _, p := range renamedPresets {
		if label == p.old && usd == p.usd {
			return p.now
		}
	}
	return label
}

// renamePlanPresets moves every stored plan an old preset wrote to the plan's
// current name: the main plan and each subscription's own.
func (c *Config) renamePlanPresets() {
	c.PlanLabel = CurrentPlanLabel(c.PlanKind, c.PlanLabel, c.PlanUSDPerMonth)
	for i := range c.Subscriptions {
		if p := c.Subscriptions[i].Plan; p != nil {
			p.Label = CurrentPlanLabel(p.Kind, p.Label, p.USDPerMonth)
		}
	}
}

// OwnLabel is the name of the user's own sign-in to agent: what they renamed
// it to, or "Own sign-in".
func (c Config) OwnLabel(agent string) string {
	if l := c.OwnLabels[agent]; l != "" {
		return l
	}
	return "Own sign-in"
}

// DefaultSubscriptionFor is the subscription a new session of agent starts
// on when the request names none: an id from Subscriptions, or "" for the
// user's own sign-in — also when the chosen one has since been removed.
func (c Config) DefaultSubscriptionFor(agent string) string {
	id := c.DefaultSubscription[agent]
	if id == "" {
		return ""
	}
	for _, s := range c.Subscriptions {
		if s.ID == id && s.Agent == agent {
			return id
		}
	}
	return ""
}
