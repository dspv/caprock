package serverorder

import (
	"fmt"
	"sort"
	"time"
)

// Which ready server fits this computer's load (owner, 2026-11-29,
// translated: "estimate their load and costs and recommend: give a choice of
// two, one cheaper and the one we recommend"), and whether this computer is
// overloaded enough to suggest one at all. Pure functions over the load
// history the daemon keeps (internal/daemon/loadlog.go): one LoadBucket per
// BucketSpan, sampled every minute, BucketsKept of them.
//
// Every figure a reason names is measured (rule 6): how many agents ran at
// once, how much memory they held together, how many times memory ran
// short. The thresholds that turn those into a size or a banner are chosen,
// not measured, and are named here once.

// LoadBucket is BucketSpan of this computer's load.
type LoadBucket struct {
	// At is the bucket's start, unix ms.
	At int64 `json:"at"`
	// Minutes is how many minutes of it were sampled: none while the
	// computer slept or Caprock was not running.
	Minutes int `json:"m"`
	// Agents is the most agents running at once; AgentBytes the most memory
	// they held together (each agent's process tree, its own memory).
	Agents     int    `json:"a"`
	AgentBytes uint64 `json:"b"`
	// Total is the machine's memory.
	Total uint64 `json:"t,omitempty"`
	// Short is how many sampled minutes memory ran short (ShortMinute).
	Short int `json:"s,omitempty"`
}

const (
	// BucketSpan is one bucket; BucketsKept a week of them.
	BucketSpan  = 10 * time.Minute
	BucketsKept = int(7 * 24 * time.Hour / BucketSpan)

	// adviceMinSpan is how long ago the oldest sample must be, and
	// adviceMinMinutes how many minutes must have been sampled, before a
	// size is recommended: a day, as the owner put it, and two hours of it
	// actually watched so a computer that was asleep all day is not judged
	// by one busy minute.
	adviceMinSpan    = 24 * time.Hour
	adviceMinMinutes = 120

	// shortBucket is how many short minutes make a bucket an episode of
	// memory running short; runs of such buckets back to back are one
	// episode. Chosen: a single short minute is a build or an install,
	// two in ten minutes is a computer that stays short.
	shortBucket = 2

	// The banner (Suggest): memory ran short, at least one episode, on
	// suggestDays or more of the last suggestWindow, counted as 24-hour days
	// back from now. Chosen (owner approved 2026-11-29): one bad day is a
	// big build, three days in a week is a computer that is too small.
	suggestWindow = 7
	suggestDays   = 3

	// The 48 GB server is recommended when the agents' peak with headroom
	// is over agentRoom24 (a 24 GB server less about 4 GiB for the system,
	// Caprock and the agents' browser), or when bigAgents or more ran at
	// once. When this computer ran short shortCapEpisodes times or more in
	// the week its own memory capped the agents, so the peak is taken
	// shortHeadroomPct larger. All chosen, not measured.
	agentRoom24      = 20 << 30
	bigAgents        = 8
	shortCapEpisodes = 3
	shortHeadroomPct = 150
)

// ShortMinute is whether one minute's reading is memory running short: the
// OS says its pressure is critical, swap grew by a quarter of a gigabyte
// since the minute before, or 95% of memory is in use (Windows, which keeps
// no pressure level, says it only this way).
func ShortMinute(critical, swapGrew bool, used, total uint64) bool {
	return critical || swapGrew || (total > 0 && used*100 >= total*95)
}

// LoadStats is what the history says, as the screen states it.
type LoadStats struct {
	// Days is how many days the history covers (up to 7); Minutes how
	// many minutes of them were sampled.
	Days    int `json:"days"`
	Minutes int `json:"minutes"`
	// PeakAgents and TypicalAgents are the most agents at once and the
	// median of each bucket's most while any ran.
	PeakAgents    int    `json:"peak_agents"`
	TypicalAgents int    `json:"typical_agents"`
	PeakBytes     uint64 `json:"peak_agent_bytes"`
	Total         uint64 `json:"total,omitempty"`
	// ShortTimes is how many episodes memory ran short; ShortMinutes how
	// many minutes in all.
	ShortTimes   int `json:"short_times"`
	ShortMinutes int `json:"short_minutes"`
}

// Advice is a recommended size and why, or why none.
type Advice struct {
	Stats LoadStats `json:"stats"`
	// Recommend is a Size's ID, "" when there is too little to go on.
	Recommend string `json:"recommend,omitempty"`
	// Reason is one line in plain words; NoAdvice says why there is none.
	Reason   string `json:"reason,omitempty"`
	NoAdvice string `json:"no_advice,omitempty"`
}

// within is the buckets from since on, oldest first.
func within(buckets []LoadBucket, since int64) []LoadBucket {
	out := make([]LoadBucket, 0, len(buckets))
	for _, b := range buckets {
		if b.At >= since && b.Minutes > 0 {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

// Stats sums the buckets since a moment.
func Stats(buckets []LoadBucket, since, now time.Time) LoadStats {
	in := within(buckets, since.UnixMilli())
	var s LoadStats
	var busy []int
	prevShort := int64(-1)
	for _, b := range in {
		s.Minutes += b.Minutes
		s.PeakAgents = max(s.PeakAgents, b.Agents)
		s.PeakBytes = max(s.PeakBytes, b.AgentBytes)
		s.Total = max(s.Total, b.Total)
		s.ShortMinutes += b.Short
		if b.Agents > 0 {
			busy = append(busy, b.Agents)
		}
		if b.Short >= shortBucket {
			if prevShort < 0 || b.At-prevShort > BucketSpan.Milliseconds() {
				s.ShortTimes++
			}
			prevShort = b.At
		}
	}
	if len(busy) > 0 {
		sort.Ints(busy)
		s.TypicalAgents = busy[len(busy)/2]
	}
	if len(in) > 0 {
		span := now.Sub(time.UnixMilli(in[0].At))
		s.Days = min(7, max(1, int((span+12*time.Hour)/(24*time.Hour))))
	}
	return s
}

// Advise recommends a size from the last week of buckets.
// here names the computer in the reason: "Mac", "computer".
func Advise(buckets []LoadBucket, now time.Time, here string) Advice {
	s := Stats(buckets, now.Add(-7*24*time.Hour), now)
	a := Advice{Stats: s}
	in := within(buckets, now.Add(-7*24*time.Hour).UnixMilli())
	if len(in) == 0 || now.Sub(time.UnixMilli(in[0].At)) < adviceMinSpan || s.Minutes < adviceMinMinutes {
		a.NoAdvice = fmt.Sprintf("Caprock has watched this %s's load for %s; it recommends a size after a day of it.", here, watched(in, s, now))
		return a
	}
	need := s.PeakBytes
	if s.ShortTimes >= shortCapEpisodes {
		need = need * shortHeadroomPct / 100
	}
	big := need > agentRoom24 || s.PeakAgents >= bigAgents
	a.Recommend = "24"
	if big {
		a.Recommend = "48"
	}
	a.Reason = reason(s, big, here)
	return a
}

// watched is how long there is history for, in words: "40 minutes", "5 hours".
func watched(in []LoadBucket, s LoadStats, now time.Time) string {
	if len(in) == 0 {
		return "no time yet"
	}
	span := now.Sub(time.UnixMilli(in[0].At))
	if span < time.Hour {
		m := max(1, s.Minutes)
		return plural(m, "minute")
	}
	return plural(int(span/time.Hour), "hour")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// times is "once", "twice", "5 times".
func times(n int) string {
	switch n {
	case 1:
		return "once"
	case 2:
		return "twice"
	}
	return fmt.Sprintf("%d times", n)
}

// period is "this week", or "in the last 3 days".
func period(days int) string {
	switch {
	case days >= 7:
		return "this week"
	case days <= 1:
		return "in the last day"
	}
	return fmt.Sprintf("in the last %d days", days)
}

// GB is memory in binary units, as Activity Monitor and the memory popover
// show it: "9.1 GB", "14 GB".
func GB(b uint64) string {
	g := float64(b) / (1 << 30)
	if g >= 10 {
		return fmt.Sprintf("%.0f GB", g)
	}
	return fmt.Sprintf("%.1f GB", g)
}

// agentsAtOnce is "You usually run 6–8 agents at once", "You ran up to 3
// agents at once".
func agentsAtOnce(s LoadStats) string {
	if s.TypicalAgents > 0 && s.TypicalAgents < s.PeakAgents {
		return fmt.Sprintf("You usually run %d–%d agents at once", s.TypicalAgents, s.PeakAgents)
	}
	if s.PeakAgents == 1 {
		return "You ran one agent at a time"
	}
	return fmt.Sprintf("You ran up to %d agents at once", s.PeakAgents)
}

func reason(s LoadStats, big bool, here string) string {
	when := period(s.Days)
	if s.PeakAgents == 0 {
		return fmt.Sprintf("No agent ran here %s: the smaller server is plenty to start with.", when)
	}
	line := fmt.Sprintf("%s, they held up to %s together", agentsAtOnce(s), GB(s.PeakBytes))
	if s.ShortTimes > 0 {
		line += fmt.Sprintf(", and this %s ran short of memory %s %s", here, times(s.ShortTimes), when)
	} else {
		line += " " + when
	}
	if big {
		return line + ": more than a 24 GB server leaves them."
	}
	return line + ": 24 GB holds that with room to spare."
}

// Suggest says whether this computer was overloaded enough in the last week
// to suggest a ready server, and the measured reason in words: "Memory ran
// short on 4 of the last 7 days."
func Suggest(buckets []LoadBucket, now time.Time) (bool, string) {
	n := ShortDays(buckets, now)
	if n < suggestDays {
		return false, ""
	}
	return true, fmt.Sprintf("Memory ran short on %d of the last %d days.", n, suggestWindow)
}

// ShortDays is on how many of the last suggestWindow days, each the 24 hours
// ending a whole number of days before now, memory ran short at least once:
// a bucket with shortBucket or more short minutes.
func ShortDays(buckets []LoadBucket, now time.Time) int {
	day := (24 * time.Hour).Milliseconds()
	end := now.UnixMilli()
	seen := map[int64]bool{}
	for _, b := range within(buckets, now.Add(-suggestWindow*24*time.Hour).UnixMilli()) {
		if b.Short < shortBucket || b.At > end {
			continue
		}
		seen[(end-b.At)/day] = true
	}
	return len(seen)
}
