package team

import (
	"context"
	"strings"

	"github.com/dspv/caprock/teamapi"
)

// Whether a memory about to be proposed says otherwise than the team's own
// (issue #1194). The user's own agent reads the two, on this computer; the
// server holds no model and calls none.

// compareMost is how many team memories one comparison covers.
const compareMost = 10

// Compared classes, as Compare answers them.
const (
	Same        = "same"
	Updates     = "updates"
	Contradicts = "contradicts"
)

// Compare asks the reader whether mine repeats, updates or contradicts each
// of theirs; an answer names one by its index. why is a code for nothing
// having been compared. Set by the daemon (brain.Engine.CompareTeam).
type Compare func(ctx context.Context, memory int64, mine teamapi.Memory, theirs []teamapi.Memory) (found []CompareHit, why string)

// CompareHit is one answer of Compare.
type CompareHit struct {
	At            int
	Class, Reason string
}

// Rival is a team memory the proposed one repeats, updates or contradicts.
type Rival struct {
	Memory string `json:"memory"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Class  string `json:"class"`
	Reason string `json:"reason,omitempty"`
}

// Rivals is the answer to the form's question. Why is empty when it was
// asked, or when no team memory shares a word with this one.
type Rivals struct {
	Found []Rival `json:"found"`
	Why   string  `json:"why,omitempty"`
}

// Rivals compares the form's words with the team memories that share the
// most of them. Nothing is sent to the team's server.
func (c *Controller) Rivals(ctx context.Context, in Proposing) (Rivals, error) {
	out := Rivals{Found: []Rival{}}
	st, err := Load(c.DataDir)
	if err != nil {
		return out, err
	}
	d, err := c.draft(ctx, st, in.Memory)
	if err != nil {
		return out, err
	}
	// About every repository, it can clash with a memory about any of them.
	near := d.Current
	if in.Everywhere {
		ms, err := LoadMemories(c.DataDir)
		if err != nil {
			return out, err
		}
		near = CurrentMemories(ms.Memories)
	}
	if near = nearest(near, in.Title+" "+in.Text); len(near) == 0 || c.Compare == nil {
		return out, nil
	}
	hits, why := c.Compare(ctx, in.Memory, teamapi.Memory{Title: in.Title, Text: in.Text}, near)
	out.Why = why
	for _, h := range hits {
		if h.At < 0 || h.At >= len(near) {
			continue
		}
		m := near[h.At]
		out.Found = append(out.Found, Rival{Memory: m.ID, Title: m.Title, Text: m.Text, Class: h.Class, Reason: clip(h.Reason, teamapi.MaxConflictReason)})
	}
	return out, nil
}

// nearest are the memories sharing a telling word with words, the most first.
// Short words are left out: "the" and "and" are in all of them.
func nearest(all []teamapi.Memory, words string) []teamapi.Memory {
	var long []string
	for _, w := range fold(words) {
		if len([]rune(w)) >= 4 {
			long = append(long, w)
		}
	}
	if len(long) == 0 {
		return nil
	}
	return SearchMemories(all, strings.Join(long, " "), compareMost)
}
