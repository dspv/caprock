// Package pocket brings the user's Pocket recordings (heypocket.com) into 2nd
// Brain as their titles and summaries (ADR-128, amended 2026-12-19). Off until
// the user pastes a Pocket API key in Settings → Pocket; read-only toward
// Pocket: it lists recordings and reads one's summaries, nothing else.
//
// What Pocket documents (docs.heypocketai.com/docs/api, read 2026-12-19):
//
//   - The Public API at https://public.heypocketai.com/api/v1, every call
//     with `Authorization: Bearer pk_…`, a key the user makes in the Pocket
//     app under Settings → Developer → API Keys (docs/mcp), read-only or
//     read and write.
//   - GET /public/recordings lists the key's recordings, page (from 1) and
//     limit (up to 100), answering {success, data[], pagination: {has_more,
//     page, total_pages, …}}; GET /public/recordings/{id} gives one, with
//     include_transcript and include_summarizations (both true by default).
//   - A recording's summarizations are an object keyed by summarization id
//     whose v2 holds summary {title, markdown, bulletPoints} and actionItems
//     (the shape the Webhooks page shows; the API reference leaves it open).
//   - 401 and 429 are documented errors.
//
// What was said is never asked for: every detail read sends
// include_transcript=false.
package pocket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DefaultBase is Pocket's Public API host.
const DefaultBase = "https://public.heypocketai.com"

// Paths under the base (docs.heypocketai.com/docs/api).
const (
	RecordingsPath = "/api/v1/public/recordings"
)

// PageSize is how many recordings one list call asks for: the documented
// maximum.
const PageSize = 100

// EnvURL replaces DefaultBase: tests and the e2e stand point it at a fake,
// so they never reach the real Pocket.
const EnvURL = "CAPROCK_POCKET_URL"

// ErrUnauthorized is Pocket refusing the key (401): wrong, revoked or
// expired.
var ErrUnauthorized = errors.New("the key was refused by Pocket")

// ErrForbidden is Pocket refusing the read (403): the key may not read
// recordings.
var ErrForbidden = errors.New("this key may not read recordings at Pocket")

// ErrNotFound is a recording Pocket no longer has (404).
var ErrNotFound = errors.New("no such recording at Pocket")

// RateLimited is Pocket asking to wait (429 or 503).
type RateLimited struct{ After time.Duration }

func (e *RateLimited) Error() string {
	return fmt.Sprintf("Pocket asked to wait %s before the next read", e.After.Round(time.Second))
}

// Recording is one recording as Pocket lists it or gives it. Only these
// fields are read; transcript is never asked for.
type Recording struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	State       string          `json:"state"`
	Duration    float64         `json:"duration"`
	RecordingAt string          `json:"recording_at"`
	CreatedAt   string          `json:"created_at"`
	UpdatedAt   string          `json:"updated_at"`
	Summaries   json.RawMessage `json:"summarizations"`
	// SummaryErrors are Pocket's word that a summary could not be made.
	SummaryErrors []string `json:"summarizations_errors"`
}

// Page is one answer of the list.
type Page struct {
	Data       []Recording `json:"data"`
	Pagination struct {
		HasMore    bool `json:"has_more"`
		Page       int  `json:"page"`
		TotalPages int  `json:"total_pages"`
		Total      int  `json:"total"`
	} `json:"pagination"`
}

// More reports whether another page follows.
func (p Page) More() bool {
	if p.Pagination.HasMore {
		return true
	}
	return p.Pagination.TotalPages > 0 && p.Pagination.Page < p.Pagination.TotalPages && len(p.Data) > 0
}

// Summary is what 2nd Brain keeps of a recording: a title and the summary
// Pocket wrote, with its action items.
type Summary struct {
	Title    string
	Markdown string
	Bullets  []string
	Actions  []string
}

// Empty reports a summary with no text in it.
func (s Summary) Empty() bool {
	return strings.TrimSpace(s.Markdown) == "" && len(s.Bullets) == 0
}

// Body is the summary as 2nd Brain keeps it: Pocket's markdown (else its
// bullet points), then the action items.
func (s Summary) Body() string {
	var b strings.Builder
	if md := strings.TrimSpace(s.Markdown); md != "" {
		b.WriteString(md)
	} else {
		for _, p := range s.Bullets {
			fmt.Fprintf(&b, "- %s\n", p)
		}
	}
	if len(s.Actions) > 0 {
		out := strings.TrimSpace(b.String())
		b.Reset()
		b.WriteString(out)
		b.WriteString("\n\nAction items:\n")
		for _, a := range s.Actions {
			fmt.Fprintf(&b, "- %s\n", a)
		}
	}
	return strings.TrimSpace(b.String())
}

// summarization is one entry of summarizations (the Webhooks page's shape).
type summarization struct {
	ID        string `json:"summarizationId"`
	Status    string `json:"processingStatus"`
	UpdatedAt string `json:"updatedAt"`
	CreatedAt string `json:"createdAt"`
	V2        *struct {
		Summary *struct {
			Title    string   `json:"title"`
			Markdown string   `json:"markdown"`
			Bullets  []string `json:"bulletPoints"`
		} `json:"summary"`
		ActionItems *struct {
			Items []struct {
				Title   string `json:"title"`
				DueDate string `json:"dueDate"`
				Status  string `json:"status"`
			} `json:"actionItems"`
		} `json:"actionItems"`
	} `json:"v2"`
}

// Summary picks the newest finished summary of the recording, or a zero one
// when it has none yet. summarizations may be an object keyed by id, a list
// of the same entries, or null.
func (r Recording) Summary() Summary {
	raw := r.Summaries
	if len(raw) == 0 || string(raw) == "null" {
		return Summary{}
	}
	var list []summarization
	var byID map[string]summarization
	if json.Unmarshal(raw, &byID) == nil {
		for _, s := range byID {
			list = append(list, s)
		}
	} else if json.Unmarshal(raw, &list) != nil {
		return Summary{}
	}
	// Newest first; ties by id so the pick never depends on map order.
	sort.SliceStable(list, func(i, j int) bool {
		a, b := stamp(list[i]), stamp(list[j])
		if a != b {
			return a > b
		}
		return list[i].ID < list[j].ID
	})
	for _, s := range list {
		st := strings.ToLower(s.Status)
		if st != "" && st != "completed" && st != "complete" && st != "done" && st != "success" {
			continue
		}
		if s.V2 == nil || s.V2.Summary == nil {
			continue
		}
		out := Summary{Title: strings.TrimSpace(s.V2.Summary.Title), Markdown: s.V2.Summary.Markdown}
		for _, b := range s.V2.Summary.Bullets {
			if b = strings.TrimSpace(b); b != "" {
				out.Bullets = append(out.Bullets, b)
			}
		}
		if s.V2.ActionItems != nil {
			for _, a := range s.V2.ActionItems.Items {
				t := strings.TrimSpace(a.Title)
				if t == "" || strings.EqualFold(a.Status, "CANCELLED") {
					continue
				}
				if a.DueDate != "" {
					t += " (due " + a.DueDate + ")"
				}
				if strings.EqualFold(a.Status, "COMPLETED") {
					t += " (done)"
				}
				out.Actions = append(out.Actions, t)
			}
		}
		if out.Empty() {
			continue
		}
		return out
	}
	return Summary{}
}

func stamp(s summarization) int64 {
	if t := parseTime(s.UpdatedAt); t > 0 {
		return t
	}
	return parseTime(s.CreatedAt)
}

// At is when the recording was made, in unix ms: recording_at (the device's
// clock), else when it reached Pocket, else 0.
func (r Recording) At() int64 {
	if t := parseTime(r.RecordingAt); t > 0 {
		return t
	}
	return parseTime(r.CreatedAt)
}

func parseTime(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999", "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

// Client calls Pocket's Public API.
type Client struct {
	Base string       // EnvURL, else DefaultBase, when ""
	HTTP *http.Client // a 30-second client when nil
}

func (c *Client) base() string {
	b := c.Base
	if b == "" {
		b = os.Getenv(EnvURL)
	}
	if b == "" {
		return DefaultBase
	}
	return strings.TrimRight(b, "/")
}

// Host is the host Caprock calls, for the screen.
func (c *Client) Host() string {
	if u, err := url.Parse(c.base()); err == nil && u.Host != "" {
		return u.Host
	}
	return c.base()
}

func (c *Client) http() *http.Client {
	if c.HTTP == nil {
		return &http.Client{Timeout: 30 * time.Second}
	}
	return c.HTTP
}

// List asks for one page of the key's recordings. Only the key, the page and
// its size are sent.
func (c *Client) List(ctx context.Context, key string, page, limit int) (Page, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > PageSize {
		limit = PageSize
	}
	q := url.Values{"page": {strconv.Itoa(page)}, "limit": {strconv.Itoa(limit)}}
	var p Page
	err := c.get(ctx, key, RecordingsPath+"?"+q.Encode(), &p)
	return p, err
}

// Recording reads one recording's summaries, never its transcript.
func (c *Client) Recording(ctx context.Context, key, id string) (Recording, error) {
	q := url.Values{"include_transcript": {"false"}, "include_summarizations": {"true"}}
	var out struct {
		Data Recording `json:"data"`
	}
	err := c.get(ctx, key, RecordingsPath+"/"+url.PathEscape(id)+"?"+q.Encode(), &out)
	return out.Data, err
}

func (c *Client) get(ctx context.Context, key, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base()+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http().Do(req)
	if err != nil {
		return fmt.Errorf("could not reach Pocket: %w", redactKey(err, key))
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return ErrUnauthorized
	case http.StatusForbidden:
		return ErrForbidden
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return &RateLimited{After: retryAfter(resp.Header.Get("Retry-After"))}
	default:
		return fmt.Errorf("the answer from Pocket was %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	var env struct {
		Success *bool  `json:"success"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(data, &env) == nil && env.Success != nil && !*env.Success {
		msg := strings.TrimSpace(env.Error)
		if msg == "" {
			msg = "the read failed"
		}
		return fmt.Errorf("from Pocket: %s", clip(msg, 200))
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("the answer from Pocket was not what its API documents: %w", err)
	}
	return nil
}

// redactKey keeps the key out of an error that quotes the request.
func redactKey(err error, key string) error {
	if key == "" || !strings.Contains(err.Error(), key) {
		return err
	}
	return errors.New(strings.ReplaceAll(err.Error(), key, "pk_…"))
}

func retryAfter(h string) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(h)); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(h); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return time.Minute
}

func clip(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}
