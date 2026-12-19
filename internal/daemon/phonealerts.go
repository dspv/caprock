package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/alerts"
	"github.com/dspv/caprock/internal/bus"
	"github.com/dspv/caprock/internal/event"
	"github.com/dspv/caprock/internal/narrate"
	"github.com/dspv/caprock/internal/relay"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/telegram"
)

// alertTick is how often pending "finished" alerts are checked. Their minute
// is a floor, not an appointment, so a few seconds late is fine.
const alertTick = 5 * time.Second

// alertSendTimeout bounds one alert's delivery.
const alertSendTimeout = 30 * time.Second

// phoneAlertState is what the settings screen shows about phone alerts: the
// last failure and the last success. In memory only — an alert is a moment,
// and the panel's test button answers the "does it work" question at once.
//
// Both describe one bot and one chat. A new token or a new chat makes them
// stale, so saving either forgets them (botChanged) and marks the setup
// untested until the next alert: the screen then says to send a test
// instead of showing a failure that was the old bot's (owner, 2026-10-22:
// the old "failed" stayed after a working token was saved).
type phoneAlertState struct {
	mu       sync.RWMutex
	lastErr  string
	lastSent int64
	untested bool
}

func (s *phoneAlertState) record(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.untested = false
	if err != nil {
		s.lastErr = err.Error()
		return
	}
	s.lastErr = ""
	s.lastSent = time.Now().UnixMilli()
}

func (s *phoneAlertState) get() (string, int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastErr, s.lastSent
}

// botChanged forgets the last outcome: it was the old bot's or chat's.
func (s *phoneAlertState) botChanged() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastErr, s.lastSent, s.untested = "", 0, true
}

// botChanged is a new bot token or chat: what the last alert and the last
// weekly report did was the old one's, so both are forgotten.
func (d *Daemon) botChanged() {
	d.phone.botChanged()
	d.forgetReportError(context.Background())
}

// isUntested reports a bot or chat saved since the last alert was tried.
func (s *phoneAlertState) isUntested() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.untested
}

// botConfigured reports whether the owner has set up a Telegram bot here,
// or chose another computer's bot to send through (ADR-047, amended
// 2026-11-27). Unlike the weekly report, alerts are free (ADR-036).
func (d *Daemon) botConfigured() bool {
	cfg := d.config()
	if strings.TrimSpace(cfg.ReportBotToken) != "" && strings.TrimSpace(cfg.ReportChatID) != "" {
		return true
	}
	return d.tg != nil && d.tg.Routing()
}

// alertEnabled is the switch for one kind, read per event so a change in
// Settings applies at once. need is what a finished turn asks
// (alerts.Alert.Need): a Done turn goes to Telegram as "Finished" while
// alert_done is on, which it is unless turned off (owner, 2026-10-21).
func (d *Daemon) alertEnabled(k alerts.Kind, need string) bool {
	if !d.botConfigured() {
		return false
	}
	cfg := d.config()
	if k == alerts.KindApproval {
		return cfg.AlertApprovalOn()
	}
	return cfg.AlertFinishedOn() && (need != narrate.NeedDone || cfg.AlertDoneOn())
}

// notifyEnabled is the desktop app's switch for one kind (WP-09), apart from
// Telegram's and read per event like it. Everything that needs you is under
// the one switch: a dialog at once, a turn that ended on a question or an
// error after its minute. A Done turn raises no OS notification at all
// (§ Needs you and Done).
func (d *Daemon) notifyEnabled(k alerts.Kind, need string) bool {
	if k == alerts.KindFinished && (need == narrate.NeedDone || need == "") {
		return false
	}
	return d.config().NotifyApprovalOn()
}

// alertLoop watches every stored event, from every agent and source, and
// sends what the rules decide. With no bot configured nothing is sent and
// nothing leaves the machine; the rules still track state, so configuring one
// mid-session starts from the truth.
//
// Telegram and the app's notify frame are two senders of one decision: the
// rules run once, a kind is decided while either sender wants it, and the
// cooldown and hourly cap count it once for both (.ai/21-app.md
// § Notifications).
func (d *Daemon) alertLoop(ctx context.Context, sub *bus.Subscriber) {
	defer sub.Unsubscribe()
	rules := alerts.New(nil)
	rules.EnabledFor = func(k alerts.Kind, need string) bool { return d.alertEnabled(k, need) || d.notifyEnabled(k, need) }
	// A turn that ended on an API error Caprock is resuming is not news;
	// the give-up is (ADR-105).
	rules.Hold = func(id string, trigger event.Event) bool {
		return trigger.Kind == event.KindThrottle && d.apiResumeCovers(ctx, id)
	}
	rules.Unattended = func(id string) bool { return d.unattended(ctx, id) }
	t := time.NewTicker(alertTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case f, ok := <-sub.C:
			if !ok {
				return
			}
			ev, isEvent := f.Data.(event.Event)
			if f.Type != bus.FrameEvent || !isEvent {
				continue
			}
			for _, a := range rules.Observe(ev, d.rec.Now()) {
				go d.deliverAlert(ctx, a)
			}
			d.observeConversation(ctx, ev)
		case m := <-d.queueDoneC:
			for _, a := range rules.QueuedDone(m.ev, m.text, d.rec.Now()) {
				go d.deliverAlert(ctx, a)
			}
		case <-t.C:
			for _, a := range rules.Due(d.rec.Now()) {
				go d.deliverAlert(ctx, a)
			}
			d.publishReminders()
		}
	}
}

// deliverAlert hands one decision to each sender switched on for its kind:
// the notify frame first, since it stays on the machine and is quick.
func (d *Daemon) deliverAlert(ctx context.Context, a alerts.Alert) {
	need := a.Need()
	if d.notifyEnabled(a.Kind, need) {
		d.publishNotify(ctx, a)
	}
	if d.alertEnabled(a.Kind, need) && !d.telegramHandles(a.SessionID) {
		d.sendAlert(ctx, a)
	}
}

// telegramHandles reports whether Telegram hears nothing from the rules about
// a session: it is muted there, or the owner talks to it from there and the
// conversation sends its questions and replies itself (ADR-047), or a
// forward asked for this turn's answer there (ADR-081).
func (d *Daemon) telegramHandles(id string) bool {
	if d.tg == nil {
		return false
	}
	return d.tg.Muted(id) || (d.tg.Active() && (d.tg.Conversing(id) || d.tg.Replying(id)))
}

// publishNotify puts the alert on /v1/live as a notify frame, numbered and
// replayed like any frame. An approval in an owned session carries the
// waiting prompt's id, so an answer from the notification is refused once
// that prompt is gone (ADR-035).
func (d *Daemon) publishNotify(ctx context.Context, a alerts.Alert) {
	det := d.alertDetails(ctx, a)
	n := alerts.Notify(a, det, d.waitingPrompt(a))
	d.bus.Publish(bus.Frame{Type: bus.FrameNotify, Data: n})
	d.reminders.Add(n, d.rec.Now())
	d.log.Info("notify frame published", "component", "alerts", "kind", n.Kind, "session_id", a.SessionID, "prompt", n.PromptID != "")
}

// publishReminders says once more what nobody has answered (alerts.Reminders):
// to the app only, while its switch is on, and outside the hourly cap, since
// each repeats a notification that cap let through.
func (d *Daemon) publishReminders() {
	for _, n := range d.reminders.Due(d.rec.Now(), d.promptWaits) {
		if !d.notifyEnabled(alerts.KindApproval, "") {
			continue
		}
		d.bus.Publish(bus.Frame{Type: bus.FrameNotify, Data: n})
		d.log.Info("notify reminder published", "component", "alerts", "session_id", n.SessionID)
	}
}

// promptWaits reports whether an owned session still waits on that prompt and
// no other.
func (d *Daemon) promptWaits(sessionID, promptID string) bool {
	return d.mgr != nil && answerablePrompt(d.mgr.PendingPermission(sessionID)) == promptID
}

// waitingPrompt is the id of the prompt an owned session waits on, for an
// approval alert; "" otherwise. The hook sets the prompt before the event is
// stored, so it is there when the alert is decided. With more than one
// outstanding it is "" too: which dialog the terminal shows is unknown, so the
// notification offers no answer at all (ADR-035, amended 2026-10-09).
func (d *Daemon) waitingPrompt(a alerts.Alert) string {
	if a.Kind != alerts.KindApproval || d.mgr == nil {
		return ""
	}
	return answerablePrompt(d.mgr.PendingPermission(a.SessionID))
}

// answerablePrompt is the id a notification may answer: the prompt's, when it
// is the only one outstanding.
func answerablePrompt(p *agents.Permission, ok bool) string {
	if !ok || p == nil || p.Queued > 0 {
		return ""
	}
	return p.ID
}

// sendAlert renders one alert and delivers it. Failures are logged and kept
// for the settings screen; an alert is never retried, because a late
// "waiting for approval" is worse than none.
func (d *Daemon) sendAlert(ctx context.Context, a alerts.Alert) {
	if d.tg != nil {
		d.sendToTelegram(ctx, a, false)
		return
	}
	ctx, cancel := context.WithTimeout(ctx, alertSendTimeout)
	defer cancel()
	msg := alerts.Message(a, d.alertDetails(ctx, a))
	cfg := d.config()
	err := d.sender().SendFormatted(ctx, cfg.ReportBotToken, cfg.ReportChatID, msg, alerts.ParseMode)
	d.recordAlert(a, err)
}

func (d *Daemon) recordAlert(a alerts.Alert, err error) {
	d.phone.record(err)
	if err != nil {
		d.log.Warn("phone alert: send failed", "component", "alerts", "kind", a.Kind, "session_id", a.SessionID, "err", err)
		return
	}
	d.log.Info("phone alert sent", "component", "alerts", "kind", a.Kind, "session_id", a.SessionID)
}

// sendToTelegram queues an alert through the bridge, at Telegram's pace,
// with its buttons, and remembers which session it is about so a reply or a
// button finds it. conversing sends the reply whole (ADR-047). A message that
// cannot go out within alertSendTimeout is dropped, not sent late.
func (d *Daemon) sendToTelegram(ctx context.Context, a alerts.Alert, conversing bool) {
	det := d.alertDetails(ctx, a)
	cfg := d.config()
	if a.Kind == alerts.KindFinished && d.tg.Active() {
		det.LongReply, det.Code = true, cfg.TelegramCodeOn()
		if conversing && det.Reply == "" {
			det.Reply = d.finalReply(ctx, a)
		}
	}
	prompt := d.waitingPrompt(a)
	d.tg.Deliver(telegram.Out{
		Text:      alerts.Message(a, det),
		ParseMode: alerts.ParseMode,
		Markup:    d.alertMarkup(a, det.Link, prompt),
		Expires:   time.Now().Add(alertSendTimeout), // the outbox runs on the wall clock
	}, telegram.Ref{SessionID: a.SessionID, PromptID: prompt, Kind: "alert"}, func(err error) { d.recordAlert(a, err) })
}

// runSlack widens a run's end past its Stop: the transcript writes the last
// turn with its own clock, a moment either side of the hook's.
const runSlack = 2 * time.Second

// alertDetails gathers what an alert says about its session. A failed read
// leaves a field empty rather than holding the alert back.
func (d *Daemon) alertDetails(ctx context.Context, a alerts.Alert) alerts.Details {
	det := alerts.Details{Agent: relay.AgentName("")}
	det.Home, _ = os.UserHomeDir()
	q := d.store.DB()
	s, err := store.GetSession(ctx, q, a.SessionID)
	if err == nil {
		det = d.sessionDetails(ctx, s)
	}
	det.Link = d.sessionLink(a.SessionID)
	if a.Kind != alerts.KindFinished {
		return det
	}
	if err == nil && a.Trigger.Kind == event.KindThrottle {
		det.AutoResumes = d.apiResumeTries(s)
	}
	end := a.Trigger.Ts
	if end.IsZero() {
		end = d.rec.Now()
	}
	if run, err := store.LastRun(ctx, q, a.SessionID, end.Add(runSlack).UnixMilli()); err == nil {
		det.CostUSD, det.Tools, det.Files = run.CostUSD, run.ToolCalls, run.Files
		if run.PromptAt > 0 {
			det.Run = end.Sub(time.UnixMilli(run.PromptAt))
		} else if s.StartedAt > 0 {
			det.Run = end.Sub(time.UnixMilli(s.StartedAt))
		}
	}
	if d.config().AlertReplyOn() {
		det.Reply = d.finalReply(ctx, a)
	}
	return det
}

// finalReply is the agent's last reply: what the Stop hook carries, or the
// newest main-thread prose stored when the hook does not (older Claude Code,
// a failed turn).
func (d *Daemon) finalReply(ctx context.Context, a alerts.Alert) string {
	var p struct {
		LastAssistantMessage string `json:"last_assistant_message"`
	}
	if json.Unmarshal(a.Trigger.Payload, &p) == nil && strings.TrimSpace(p.LastAssistantMessage) != "" {
		return p.LastAssistantMessage
	}
	if a.Trigger.Kind == event.KindThrottle {
		return "" // the turn failed; its last prose is not its reply
	}
	notes, err := store.SessionNotes(ctx, d.store.DB(), a.SessionID, 1)
	if err != nil || len(notes) == 0 {
		return ""
	}
	return notes[0].Text
}

// sessionLink is the session's page on the dashboard at the address a phone
// can reach — the LAN or Tailscale one — or "" when phone access is off and
// the only address is loopback, which would open nothing on a phone.
func (d *Daemon) sessionLink(id string) string {
	base := d.phoneURL()
	if base == "" {
		return ""
	}
	if id == "" {
		return base + "/"
	}
	return base + "/#/session/" + url.PathEscape(id)
}

func (d *Daemon) phoneURL() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.lanURL
}

// SendAlertCheck sends a test alert now, so whoever set up the bot sees what
// an alert looks like without waiting for a session to need them.
func (d *Daemon) SendAlertCheck(ctx context.Context) error {
	if !d.botConfigured() {
		return fmt.Errorf("no bot configured")
	}
	var err error
	if d.tg != nil {
		err = d.tg.SendNow(ctx, telegram.Out{Text: alerts.CheckMessage(d.sessionLink("")), ParseMode: alerts.ParseMode})
	} else {
		cfg := d.config()
		err = d.sender().SendFormatted(ctx, cfg.ReportBotToken, cfg.ReportChatID, alerts.CheckMessage(d.sessionLink("")), alerts.ParseMode)
	}
	d.phone.record(err)
	return err
}
