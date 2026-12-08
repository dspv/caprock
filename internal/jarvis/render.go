package jarvis

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// Message is one message of the thread as the screen draws it: its words in
// the person's language, its buttons and its sources. The screen knows what
// each action id does (an existing path: the permission answer, the queue,
// the task approvals, the stop signal, the command line's route); the words
// on them are the daemon's.
type Message struct {
	ID        int64  `json:"id"`
	At        int64  `json:"at"`
	UpdatedAt int64  `json:"updated_at"`
	Role      string `json:"role"`
	Kind      string `json:"kind"`
	// Status is "" for a plain message, else open, snoozed or resolved.
	Status      string `json:"status,omitempty"`
	SnoozeUntil int64  `json:"snooze_until,omitempty"`
	// Label is a small word above the text ("Permission", "Done").
	Label string `json:"label,omitempty"`
	Text  string `json:"text"`
	// Detail is a second, smaller block: a command, a question, a plan.
	Detail string `json:"detail,omitempty"`
	// DetailCode: Detail is a command or a path, shown as code.
	DetailCode bool     `json:"detail_code,omitempty"`
	Lines      []Line   `json:"lines,omitempty"`
	Actions    []Action `json:"actions,omitempty"`
	Sources    []Source `json:"sources,omitempty"`
	// Note says how a waiting item ended, or when it comes back.
	Note string `json:"note,omitempty"`
	// Need is the item's facts, for the actions (session, approval, url).
	Need *Need `json:"need,omitempty"`
	// Reply: a reply box under it (a question with no options, or one with
	// an Other row); ReplyHint its placeholder.
	Reply     bool   `json:"reply,omitempty"`
	ReplyHint string `json:"reply_hint,omitempty"`
}

// Line is one category line of the brief, or one finished turn of a done
// message.
type Line struct {
	Kind    string   `json:"kind"`
	Label   string   `json:"label,omitempty"`
	Text    string   `json:"text"`
	Actions []Action `json:"actions,omitempty"`
	Sources []Source `json:"sources,omitempty"`
	Need    *Need    `json:"need,omitempty"`
}

// Action is one button.
type Action struct {
	// ID: allow, deny, option, reply, continue, approve, reject, stop, open,
	// open_url, hand_off, not_now, cost, overview.
	ID    string `json:"id"`
	Label string `json:"label"`
	// Primary is the one to press; Danger asks for care; Star marks the
	// agent's recommended option.
	Primary bool `json:"primary,omitempty"`
	Danger  bool `json:"danger,omitempty"`
	Star    bool `json:"star,omitempty"`
	// Option is the dialog's option index (id option); SessionID and URL
	// what open and open_url open.
	Option    *int   `json:"option,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	URL       string `json:"url,omitempty"`
}

// Source is a small link to where a fact came from: a session, a run on
// GitHub, a screen of Caprock.
type Source struct {
	Label     string `json:"label"`
	SessionID string `json:"session_id,omitempty"`
	URL       string `json:"url,omitempty"`
	// Route is a screen: cost, tasks, overview.
	Route string `json:"route,omitempty"`
}

// Said is a user message's data: what routing the screen did for it.
type Said struct {
	// Outcome: queued, started, error, hint; "" for plain text, which the
	// reply answers.
	Outcome   string `json:"outcome,omitempty"`
	Project   string `json:"project,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	Title     string `json:"title,omitempty"`
	// Of is how many live agents the project had (queued to the newest).
	Of   int    `json:"of,omitempty"`
	Note string `json:"note,omitempty"`
}

// Render is m in v's words; loc is the person's time zone (a snooze's time).
func Render(m store.JarvisMessage, v Voice, loc *time.Location) Message {
	out := Message{ID: m.ID, At: m.At, UpdatedAt: m.UpdatedAt, Role: m.Role, Kind: m.Kind, Status: m.Status, SnoozeUntil: m.SnoozeUntil}
	switch m.Kind {
	case KindSaid:
		out.Text = m.Text
	case KindReply:
		renderReply(&out, m, v)
	case KindBrief:
		renderBrief(&out, m, v)
	case KindNeed:
		renderNeed(&out, m, v, loc)
	case KindDone:
		renderDone(&out, m, v)
	default:
		out.Text = m.Text
	}
	return out
}

func renderBrief(out *Message, m store.JarvisMessage, v Voice) {
	var b Brief
	_ = json.Unmarshal([]byte(m.Data), &b)
	if b.Hour < 12 {
		out.Text = v.T("brief.morning")
	} else {
		out.Text = v.T("brief.day")
	}
	label := v.T("brief.label.today")
	if b.Overnight {
		label = v.T("brief.label.overnight")
	}
	done := Line{Kind: "finished", Label: label}
	if b.FinishedCount == 0 {
		done.Text = v.T("brief.finished.none")
	} else {
		done.Text = v.N("brief.finished", b.FinishedCount)
		for _, r := range b.Finished {
			done.Sources = append(done.Sources, Source{Label: refName(r.Title, r.Project), SessionID: r.SessionID})
		}
		if more := b.FinishedCount - len(b.Finished); more > 0 {
			done.Sources = append(done.Sources, Source{Label: v.N("brief.finished.more", more), Route: "overview"})
		}
	}
	out.Lines = append(out.Lines, done)
	for i := range b.Broken {
		n := b.Broken[i]
		l := Line{Kind: "broke", Label: v.T("brief.label.broke"), Text: v.T("brief.broke", "branch", orDefault(n.Branch, "master"), "project", n.Project), Need: &n}
		l.Actions = append(l.Actions, Action{ID: "hand_off", Label: v.T("action.hand_off"), Primary: true})
		if n.URL != "" {
			l.Sources = append(l.Sources, Source{Label: orDefault(n.Workflow, "CI"), URL: n.URL})
		}
		out.Lines = append(out.Lines, l)
	}
	if b.SpendYest > 0 || b.SpendToday > 0 {
		out.Lines = append(out.Lines, Line{Kind: "spend", Label: v.T("brief.label.spend"),
			Text:    v.T("brief.spend", "amount", usd(b.SpendYest)),
			Sources: []Source{{Label: v.T("source.cost"), Route: "cost"}}})
	}
	if b.Waiting > 0 {
		out.Lines = append(out.Lines, Line{Kind: "waiting", Label: v.T("brief.label.waiting"), Text: v.N("brief.waiting", b.Waiting)})
	}
	if b.Older > 0 {
		out.Lines = append(out.Lines, Line{Kind: "older", Label: v.T("brief.label.older"), Text: v.N("brief.older", b.Older),
			Actions: []Action{{ID: "overview", Label: v.T("action.overview")}}})
	}
}

func renderNeed(out *Message, m store.JarvisMessage, v Voice, loc *time.Location) {
	var d NeedData
	_ = json.Unmarshal([]byte(m.Data), &d)
	n := d.Need
	out.Need = &n
	p := orDefault(n.Project, v.T("need.someone"))
	if n.SessionID != "" {
		out.Sources = append(out.Sources, Source{Label: refName(n.SessionTitle, n.Project), SessionID: n.SessionID})
	}
	ours := n.Controllable
	open := Action{ID: "open", Label: v.T("action.open"), SessionID: n.SessionID}
	switch n.Kind {
	case NeedPermission:
		out.Label = v.T("label.permission")
		switch n.Verb {
		case "run":
			out.Text = v.T("need.permission.run", "project", p)
			out.Detail, out.DetailCode = n.Target, true
		case "edit", "write":
			out.Text = v.T("need.permission."+n.Verb, "project", p, "target", n.Target)
		default:
			out.Text = v.T("need.permission.use", "project", p, "target", orDefault(n.Target, n.Tool))
		}
		if ours {
			out.Actions = append(out.Actions, Action{ID: "allow", Label: v.T("action.allow"), Primary: true}, Action{ID: "deny", Label: v.T("action.deny")})
		} else {
			out.Actions = append(out.Actions, open)
		}
	case NeedQuestion:
		switch n.Reason {
		case ReasonPlan:
			out.Label = v.T("label.plan")
			out.Text = v.T("need.plan", "project", p)
			out.Detail = n.Detail
			if ours {
				out.Actions = append(out.Actions, Action{ID: "allow", Label: v.T("action.approve_plan"), Primary: true}, Action{ID: "deny", Label: v.T("action.keep_planning")})
			} else {
				out.Actions = append(out.Actions, open)
			}
		case ReasonStopped:
			out.Label = v.T("label.stopped")
			out.Text = v.T("need.stopped", "project", p)
			out.Detail = n.Title
			if ours {
				out.Actions = append(out.Actions, Action{ID: "continue", Label: v.T("action.continue"), Primary: true}, open)
			} else {
				out.Actions = append(out.Actions, open)
			}
		default:
			out.Label = v.T("label.question")
			out.Text = v.T("need.question", "project", p)
			out.Detail = n.Title
			if n.Reason == ReasonAsks && n.Detail != "" {
				out.Detail = n.Detail
			}
			if ours && len(n.Options) > 0 {
				// The agent's recommended option first, starred.
				opts := append([]Option(nil), n.Options...)
				for i, o := range opts {
					if o.Recommended && i > 0 {
						copy(opts[1:i+1], opts[0:i])
						opts[0] = o
						break
					}
				}
				for i, o := range opts {
					idx := o.Index
					out.Actions = append(out.Actions, Action{ID: "option", Label: o.Label, Option: &idx, Star: o.Recommended, Primary: i == 0 && o.Recommended})
				}
				out.Reply, out.ReplyHint = n.Other, v.T("reply.other")
			} else if ours {
				out.Reply, out.ReplyHint = true, v.T("reply.hint")
			} else {
				out.Actions = append(out.Actions, open)
			}
		}
	case NeedApproval:
		out.Label = v.T("label.approval")
		out.Text = v.T("need.approval")
		out.Detail = n.Detail
		out.Actions = append(out.Actions, Action{ID: "approve", Label: v.T("action.approve"), Primary: true}, Action{ID: "reject", Label: v.T("action.reject")})
		out.Sources = append(out.Sources, Source{Label: v.T("source.tasks"), Route: "tasks"})
	case NeedLoop:
		out.Label = v.T("label.loop")
		out.Text = v.T("need.loop", "project", p, "tool", orDefault(n.Tool, "?"))
		out.Detail, out.DetailCode = n.Detail, true
		if ours {
			out.Actions = append(out.Actions, Action{ID: "stop", Label: v.T("action.stop"), Danger: true}, open)
		} else {
			out.Actions = append(out.Actions, open)
		}
	case NeedCI:
		out.Label = v.T("label.ci")
		out.Text = v.T("need.ci", "branch", orDefault(n.Branch, "master"), "project", p)
		if n.Job != "" {
			out.Detail = orDefault(n.Workflow, "CI") + " · " + n.Job
		} else {
			out.Detail = n.Workflow
		}
		out.Actions = append(out.Actions, Action{ID: "hand_off", Label: v.T("action.hand_off"), Primary: true})
		if n.URL != "" {
			out.Actions = append(out.Actions, Action{ID: "open_url", Label: v.T("action.open"), URL: n.URL})
			out.Sources = append(out.Sources, Source{Label: orDefault(n.Workflow, "CI"), URL: n.URL})
		}
	}
	if !ours && n.Kind != NeedApproval && n.Kind != NeedCI {
		out.Note = v.T("note.not_ours")
	}
	switch m.Status {
	case store.JarvisOpen:
		out.Actions = append(out.Actions, Action{ID: "not_now", Label: v.T("action.not_now")})
	case store.JarvisSnoozed:
		out.Actions, out.Reply = nil, false
		out.Note = v.T("note.snoozed", "time", time.UnixMilli(m.SnoozeUntil).In(loc).Format("15:04"))
	case store.JarvisResolved:
		out.Actions, out.Reply = nil, false
		out.Note = endedNote(d, v)
	}
}

// endedNote says how a waiting item ended: what was pressed in Jarvis, else
// what usually ends that kind.
func endedNote(d NeedData, v Voice) string {
	switch d.Acted {
	case "allow":
		if d.Need.Reason == ReasonPlan {
			return v.T("ended.approved")
		}
		return v.T("ended.allowed")
	case "deny":
		return v.T("ended.denied")
	case "option":
		return v.T("ended.answered", "answer", d.ActedLabel)
	case "reply":
		return v.T("ended.replied")
	case "continue":
		return v.T("ended.continued")
	case "approve":
		return v.T("ended.approved")
	case "reject":
		return v.T("ended.rejected")
	case "stop":
		return v.T("ended.stopped")
	case "hand_off":
		return v.T("ended.handed")
	}
	switch d.Need.Kind {
	case NeedLoop:
		return v.T("ended.loop")
	case NeedCI:
		return v.T("ended.ci")
	case NeedApproval:
		return v.T("ended.task")
	}
	return v.T("ended.terminal")
}

func renderDone(out *Message, m store.JarvisMessage, v Voice) {
	var d DoneData
	_ = json.Unmarshal([]byte(m.Data), &d)
	out.Label = v.T("label.done")
	if len(d.Items) == 1 {
		f := d.Items[0]
		out.Text = v.T("done.one", "title", refName(f.Title, f.Project))
		out.Detail = f.LastLine
		out.Actions = []Action{{ID: "open", Label: v.T("action.open"), SessionID: f.SessionID}}
		out.Sources = []Source{{Label: refName(f.Title, f.Project), SessionID: f.SessionID}}
		return
	}
	out.Text = v.N("done.many", len(d.Items))
	for _, f := range d.Items {
		t := refName(f.Title, f.Project)
		if f.LastLine != "" {
			t += " — " + f.LastLine
		}
		out.Lines = append(out.Lines, Line{Kind: "done", Text: t, Actions: []Action{{ID: "open", Label: v.T("action.open"), SessionID: f.SessionID}}})
	}
}

func renderReply(out *Message, m store.JarvisMessage, v Voice) {
	var s Said
	_ = json.Unmarshal([]byte(m.Data), &s)
	switch s.Outcome {
	case "queued":
		if s.Of > 1 {
			out.Text = v.T("reply.queued.of", "project", s.Project, "n", strconv.Itoa(s.Of), "title", s.Title)
		} else {
			out.Text = v.T("reply.queued", "project", s.Project)
		}
	case "started":
		out.Text = v.T("reply.started", "project", s.Project)
	case "error":
		out.Text = v.T("reply.error", "note", s.Note)
	case "hint":
		out.Text = v.T("reply.hint_project")
	default:
		out.Text = v.T("reply.free_text")
	}
	if s.SessionID != "" {
		out.Actions = []Action{{ID: "open", Label: v.T("action.open"), SessionID: s.SessionID}}
	}
}

// Strings are the screen's own words in v's language: the reply box, the
// header, the empty thread.
func Strings(v Voice) map[string]string {
	out := map[string]string{}
	for _, k := range []string{"ui.placeholder", "ui.send", "ui.overview", "ui.empty", "ui.today", "ui.yesterday", "ui.title", "ui.subtitle", "ui.sending", "ui.watch_only"} {
		out[strings.TrimPrefix(k, "ui.")] = v.T(k)
	}
	return out
}

func refName(title, project string) string {
	title = strings.TrimSpace(title)
	switch {
	case title == "":
		return project
	case project == "" || strings.EqualFold(title, project):
		return title
	}
	return title + " (" + project + ")"
}

func orDefault(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}

// usd is a dollar figure as the dashboard writes one: $12.40, $0.42.
func usd(v float64) string {
	return "$" + strconv.FormatFloat(v, 'f', 2, 64)
}
