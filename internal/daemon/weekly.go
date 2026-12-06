package daemon

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/team"
	"github.com/dspv/caprock/internal/weekly"
)

// reportHour is when a week's report is sent, local time. Monday morning, but
// see weeklyLoop: this is a "not before" rather than an appointment.
const reportHour = 9

// weeklyCheck is how often the daemon asks whether a report is due. Hourly
// rather than weekly on purpose — see weeklyLoop.
const weeklyCheck = time.Hour

// reportState is the small bit of mutable state the feature needs: the last
// failure, so a message that never arrived can be explained on screen, and the
// last success, so the panel can say when.
type reportState struct {
	mu       sync.RWMutex
	lastErr  string
	lastSent int64
	// base overrides the Telegram host. Empty in production, where Sender uses
	// the real API; set by tests so the scheduling rules below — the week
	// marker, the send hour, the paid gate — can be exercised without a test
	// suite that talks to api.telegram.org. The weekly package's own tests use
	// the same Sender.Base seam.
	base string
}

// sender builds the report's delivery client, honouring the test host override.
func (d *Daemon) sender() *weekly.Sender {
	d.report.mu.RLock()
	defer d.report.mu.RUnlock()
	base := d.report.base
	if base == "" {
		// A stand-in for api.telegram.org, so a preview daemon can be checked
		// end to end without messaging anybody's real bot.
		base = os.Getenv(EnvTelegramAPI)
	}
	return &weekly.Sender{Base: base}
}

// EnvTelegramAPI replaces the Telegram API host, for testing against a stub.
const EnvTelegramAPI = "CAPROCK_TELEGRAM_API"

// loadReportState restores what the last send did, so a failure survives a
// restart. Without this the settings panel forgets the reason a message never
// arrived the moment the daemon is restarted — which is exactly what somebody
// does when a feature seems broken.
func (d *Daemon) loadReportState(ctx context.Context) {
	lastErr, err := d.store.GetMeta(ctx, store.MetaReportLastError)
	if err != nil {
		return
	}
	sentRaw, _ := d.store.GetMeta(ctx, store.MetaReportLastSent)
	sent, _ := strconv.ParseInt(sentRaw, 10, 64)

	d.report.mu.Lock()
	d.report.lastErr = lastErr
	d.report.lastSent = sent
	d.report.mu.Unlock()
}

func (d *Daemon) reportLastError() string {
	d.report.mu.RLock()
	defer d.report.mu.RUnlock()
	return d.report.lastErr
}

// forgetReportError drops the weekly report's last failure when the bot token
// or chat it was about is replaced. "telegram: Unauthorized" from a token that
// is no longer configured says nothing about the one that is, and left on the
// panel it sat under a fresh "sent — check Telegram" (owner, 2026-10-22). The
// last success is kept: a report did arrive then.
func (d *Daemon) forgetReportError(ctx context.Context) {
	d.report.mu.Lock()
	had := d.report.lastErr != ""
	d.report.lastErr = ""
	d.report.mu.Unlock()
	if had && d.store != nil {
		if err := d.store.SetMeta(ctx, store.MetaReportLastError, ""); err != nil && d.log != nil {
			d.log.Warn("weekly report: could not clear the error", "component", "report", "err", err)
		}
	}
}

func (d *Daemon) reportLastSent() int64 {
	d.report.mu.RLock()
	defer d.report.mu.RUnlock()
	return d.report.lastSent
}

// weeklyLoop sends the report when a week has gone by, not when a timer fires.
//
// A ticker set for Monday 09:00 sends to nobody: the laptop is closed at the
// weekend, macOS does not fire missed ticks on wake, and the next tick is a
// week later. So this asks a question instead — is the ISO week of the last
// report we sent behind the current one, and is it past the send hour — and
// answers it every hour. A machine opened on Wednesday gets Monday's report on
// Wednesday, labelled with the week it covers, which is the honest outcome.
//
// The marker is in the store rather than in memory, or a restart would send a
// second copy.
// SendReportNow builds this week's report and sends it immediately.
//
// Without this the only way to find out whether a bot token and chat id are
// right is to wait for Monday. Somebody pastes two values, presses save, and
// has no way to tell a working setup from a typo until a week has passed — at
// which point nothing arrives and there is still nothing to look at, because
// the failure mode of this feature is silence.
//
// It deliberately does not touch the week marker: a test send must not make
// the real report skip its week.
func (d *Daemon) SendReportNow(ctx context.Context) error {
	cfg := d.config()
	if strings.TrimSpace(cfg.ReportBotToken) == "" || strings.TrimSpace(cfg.ReportChatID) == "" {
		return fmt.Errorf("no bot configured")
	}
	rep, err := d.buildWeekly(ctx, d.rec.Now())
	if err != nil {
		return err
	}
	msg := d.reportMessage(rep, d.rec.Now())
	if err := d.sender().Send(ctx, cfg.ReportBotToken, cfg.ReportChatID, msg); err != nil {
		// Recorded like a scheduled failure, so the panel explains it the same
		// way — the reason is as useful now as it would be on a Monday.
		d.report.mu.Lock()
		d.report.lastErr = err.Error()
		d.report.mu.Unlock()
		_ = d.store.SetMeta(ctx, store.MetaReportLastError, err.Error())
		return err
	}
	d.report.mu.Lock()
	d.report.lastErr = ""
	d.report.mu.Unlock()
	_ = d.store.SetMeta(ctx, store.MetaReportLastError, "")
	return nil
}

func (d *Daemon) weeklyLoop(ctx context.Context) {
	t := time.NewTicker(weeklyCheck)
	defer t.Stop()
	d.weeklyOnce(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d.weeklyOnce(ctx)
		}
	}
}

func (d *Daemon) weeklyOnce(ctx context.Context) {
	cfg := d.config()
	// No bot, no feature: this is the opt-in, and with nothing configured
	// there is no timer to disable and nothing that could be sent.
	if strings.TrimSpace(cfg.ReportBotToken) == "" || strings.TrimSpace(cfg.ReportChatID) == "" {
		return
	}
	// The daemon's own clock, not the wall clock, everywhere below. The send is
	// suppressed on a Monday before the send hour, so a test that reaches this
	// path through time.Now() passes or fails according to what day CI runs on
	// — which is exactly what happened: green all week, red on a Monday
	// morning, on a commit that touched only the README.
	now := d.rec.Now()

	week := isoWeek(now)
	sent, _ := d.store.GetMeta(ctx, store.MetaReportWeek)
	if sent == week {
		return // already sent for this week
	}
	// Before the send hour on Monday, there is nothing to report yet: the week
	// only just started. After it, or any later day, send.
	if now.Weekday() == time.Monday && now.Hour() < reportHour {
		return
	}

	rep, err := d.buildWeekly(ctx, now)
	if err != nil {
		d.log.Warn("weekly report: could not build", "component", "report", "err", err)
		return
	}

	// The marker is written BEFORE the send, so a failing network cannot make
	// the daemon retry every hour and eventually deliver five copies. A missed
	// week is a smaller harm than a phone buzzing all afternoon, and the error
	// is surfaced on the settings screen either way.
	if err := d.store.SetMeta(ctx, store.MetaReportWeek, week); err != nil {
		d.log.Warn("weekly report: could not record the week", "component", "report", "err", err)
		return
	}

	msg := d.reportMessage(rep, now)
	err = d.sender().Send(ctx, cfg.ReportBotToken, cfg.ReportChatID, msg)

	// Recorded in the store, not only in memory. A weekly message that stops
	// arriving is a failure nobody notices — the person who set up a bot is
	// waiting for a phone to buzz, not reading a settings screen — and an error
	// held in memory disappears at the next restart, taking the only evidence
	// with it. A week later, "chat not found" is still the answer.
	sentAt := time.Now().UnixMilli()
	d.report.mu.Lock()
	if err != nil {
		d.report.lastErr = err.Error()
		d.log.Warn("weekly report: send failed", "component", "report", "err", err)
	} else {
		d.report.lastErr = ""
		d.report.lastSent = sentAt
		d.log.Info("weekly report sent", "component", "report", "week", week)
	}
	d.report.mu.Unlock()

	lastErr := ""
	if err != nil {
		lastErr = err.Error()
	}
	if e := d.store.SetMeta(ctx, store.MetaReportLastError, lastErr); e != nil {
		d.log.Warn("weekly report: could not record the error", "component", "report", "err", e)
	}
	if err == nil {
		if e := d.store.SetMeta(ctx, store.MetaReportLastSent, strconv.FormatInt(sentAt, 10)); e != nil {
			d.log.Warn("weekly report: could not record the send", "component", "report", "err", e)
		}
	}
}

// buildWeekly reads the daily rollups the report is computed from.
//
// daily_stats is already keyed (day, project, model), which is exactly the
// grain this needs, and reading it costs a fraction of scanning events — the
// same reason History uses it.
func (d *Daemon) buildWeekly(ctx context.Context, now time.Time) (weekly.Report, error) {
	loc := d.location()
	end := startOfDay(now, loc)
	// Enough history for the week plus its baseline.
	from := end.AddDate(0, 0, -7*(weekly.BaselineWeeks+1))

	rows, err := store.Daily(ctx, d.store.DB(), from.Format("2006-01-02"))
	if err != nil {
		return weekly.Report{}, err
	}
	days := make([]weekly.Day, 0, len(rows))
	for _, r := range rows {
		days = append(days, weekly.Day{
			Day: r.Day, Project: r.Project, Model: r.Model,
			CostUSD: r.CostUSD, Tokens: r.TokensTotal,
		})
	}
	return weekly.Build(days, end), nil
}

// reportMessage is the text of one report: the figures, and, on the first
// report of a calendar month, one line about Caprock for Teams. Not on a
// computer that has joined a Teams server, which already has it.
func (d *Daemon) reportMessage(rep weekly.Report, at time.Time) string {
	msg := weekly.Message(rep, d.reportBasis())
	if weekly.CarriesTeamsLine(at) && !team.Enrolled(d.opt.DataDir) {
		msg = weekly.WithTeamsLine(msg)
	}
	return msg
}

// reportBasis is the caveat that travels with the figures, in the message
// itself rather than only on a screen the reader is not looking at (rule 6).
func (d *Daemon) reportBasis() string {
	return "At API list prices — what your tokens would cost, not a bill."
}

// isoWeek is the marker's format: "2026-W36". ISO rather than "week of the
// year" because ISO weeks start on Monday, which is when the report is for.
func isoWeek(t time.Time) string {
	y, w := t.ISOWeek()
	return fmt.Sprintf("%d-W%02d", y, w)
}
