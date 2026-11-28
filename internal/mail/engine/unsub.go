package engine

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	stdmail "net/mail"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/textproto"

	store "github.com/dspv/caprock/internal/mail/mailstore"
	"github.com/dspv/caprock/internal/mail/spam"
)

// Unsubscribe from a mailing list, the way Apple Mail and Gmail offer it
// (ADR-057). The ways come from the message's own List-Unsubscribe header;
// nothing is sent until the user clicks, and then only to the address that
// header names: an RFC 8058 one-click POST to its https URL, or the
// unsubscribe mail its mailto: asks for, sent from the user's own account.
// A plain https page is opened by the screen in the user's browser.

var unsubTarget = regexp.MustCompile(`<([^<>]*)>`)

// unsubFromHeader reads the unsubscribe facts from a raw header: the stored
// form, "" when it names none.
func unsubFromHeader(raw []byte) string {
	th, err := textproto.ReadHeader(bufio.NewReader(io.MultiReader(bytes.NewReader(raw), strings.NewReader("\r\n\r\n"))))
	if err != nil && th.Len() == 0 {
		return ""
	}
	return parseUnsubscribe(th.Get("List-Unsubscribe"), th.Get("List-Unsubscribe-Post")).Encode()
}

// parseUnsubscribe reads List-Unsubscribe (RFC 2369: a comma-separated list
// of <URI>, whitespace inside the brackets ignored, so a folded line reads
// whole) and List-Unsubscribe-Post (RFC 8058). The first https target wins
// over an http one, and the first mailto: is kept beside it.
func parseUnsubscribe(list, post string) store.Unsubscribe {
	var u store.Unsubscribe
	for _, m := range unsubTarget.FindAllStringSubmatch(list, -1) {
		raw := strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, m[1])
		low := strings.ToLower(raw)
		switch {
		case strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://"):
			p, err := url.Parse(raw)
			if err != nil || p.Host == "" || len(raw) > 2048 {
				continue
			}
			if u.URL == "" || (p.Scheme == "https" && !strings.HasPrefix(strings.ToLower(u.URL), "https://")) {
				u.URL = raw
			}
		case strings.HasPrefix(low, "mailto:") && u.Mailto == "":
			if to, subj, body, ok := parseMailto(raw); ok {
				u.Mailto, u.Subject, u.Body = to, subj, body
			}
		}
	}
	u.OneClick = strings.HasPrefix(strings.ToLower(u.URL), "https://") &&
		strings.EqualFold(strings.TrimSpace(post), "List-Unsubscribe=One-Click")
	return u
}

// parseMailto reads mailto:addr?subject=..&body=.. (RFC 6068). Only the
// first address counts, and a '+' stays a '+'.
func parseMailto(raw string) (to, subject, body string, ok bool) {
	rest := raw[len("mailto:"):]
	addrs, query, _ := strings.Cut(rest, "?")
	first, _, _ := strings.Cut(addrs, ",")
	first, err := url.PathUnescape(first)
	if err != nil {
		return "", "", "", false
	}
	a, err := stdmail.ParseAddress(first)
	if err != nil {
		return "", "", "", false
	}
	for _, kv := range strings.Split(query, "&") {
		k, v, _ := strings.Cut(kv, "=")
		v, err := url.PathUnescape(v)
		if err != nil {
			continue
		}
		switch strings.ToLower(k) {
		case "subject":
			subject = clip(v, 200)
		case "body":
			body = clip(v, 2000)
		}
	}
	return a.Address, subject, body, true
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// mayHaveUnsub reads the junk filter's header facts, stored for every
// message since that filter shipped: only a message whose header had
// List-Unsubscribe needs its header read again. "" means not known.
func mayHaveUnsub(junkHdr string) bool {
	if junkHdr == "" {
		return true
	}
	var h spam.Header
	if json.Unmarshal([]byte(junkHdr), &h) != nil {
		return false
	}
	return h.ListUnsubscribe
}

// readUnsub fetches one message's header and stores its unsubscribe facts.
// The folder must be selected.
func (w *worker) readUnsub(ctx context.Context, c *imapclient.Client, m store.Message) error {
	bufs, err := c.Fetch(imap.UIDSetNum(imap.UID(m.UID)), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{headerSection}}).Collect()
	if err != nil {
		return err
	}
	enc := ""
	for _, buf := range bufs {
		for _, sec := range buf.BodySection {
			if sec.Section != nil && sec.Section.Specifier == imap.PartSpecifierHeader {
				enc = unsubFromHeader(sec.Bytes)
			}
		}
	}
	return w.e.st.SetUnsubscribe(ctx, m.ID, enc)
}

// Ways to unsubscribe, as the screen names them.
const (
	UnsubOneClick = "one_click" // RFC 8058 POST from the daemon
	UnsubMailto   = "mailto"    // the unsubscribe mail, from the user's account
	UnsubPage     = "page"      // the screen opened the sender's page; nothing sent here
)

// ErrNoUnsubscribe is returned when the message names no such way.
var ErrNoUnsubscribe = errors.New("this message names no way to unsubscribe that way")

// UnsubResult is what an unsubscribe did, and the sender's other inbox mail
// the screen offers to archive.
type UnsubResult struct {
	Unsubscribe store.Unsubscribe `json:"unsubscribe"`
	Sender      string            `json:"sender"`
	Inbox       []int64           `json:"inbox"`
}

// Unsubscribe acts on the user's click: how is one of the Unsub* ways. With
// dry (the sample mailboxes) the one-click POST is not sent.
func (e *Engine) Unsubscribe(ctx context.Context, id int64, how string, dry bool) (UnsubResult, error) {
	var out UnsubResult
	m, err := e.EnsureBody(ctx, id)
	if err != nil && m.ID == 0 {
		return out, err
	}
	if m.Unsubscribe == nil {
		return out, ErrNoUnsubscribe
	}
	u := *m.Unsubscribe
	switch how {
	case UnsubOneClick:
		if !u.OneClick {
			return out, ErrNoUnsubscribe
		}
		if !dry {
			if err := oneClick(ctx, u.URL); err != nil {
				return out, err
			}
		}
	case UnsubMailto:
		if u.Mailto == "" {
			return out, ErrNoUnsubscribe
		}
		d := Draft{AccountID: m.AccountID, To: []store.Address{{Addr: u.Mailto}},
			Subject: u.Subject, Text: u.Body, noContact: true}
		if d.Subject == "" {
			d.Subject = "unsubscribe"
		}
		if d.Text == "" {
			d.Text = "unsubscribe"
		}
		if err := e.Send(ctx, d); err != nil {
			return out, err
		}
	case UnsubPage:
		if u.URL == "" {
			return out, ErrNoUnsubscribe
		}
	default:
		return out, ErrBadAction
	}
	if how != UnsubPage {
		u.Done, u.How = time.Now().Unix(), how
		if err := e.st.SetUnsubscribe(ctx, m.ID, u.Encode()); err != nil {
			return out, err
		}
	}
	out.Unsubscribe, out.Sender = u, m.FromAddr
	if out.Inbox, err = e.st.SenderInbox(ctx, m.AccountID, m.FromAddr, 500); err != nil {
		return out, err
	}
	e.notify("messages", m.AccountID)
	return out, nil
}

// unsubClient sends the one-click POST: no cookies, no proxy, no redirect
// followed, and never to an address on this machine or its networks — the
// URL comes from a stranger's mail, and the daemon sits on loopback.
var unsubClient = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second, Control: publicOnly}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
		ForceAttemptHTTP2:   true,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

var errNotPublic = errors.New("the unsubscribe address is not on the public internet")

// cgnat is 100.64.0.0/10, where Tailscale and carrier NAT live.
var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// publicOnly refuses a connection to any address that is not public.
func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || cgnat.Contains(ip) {
		return errNotPublic
	}
	return nil
}

// oneClick is the RFC 8058 request: a POST of List-Unsubscribe=One-Click to
// the header's https URL, nothing else in it. A 2xx answer is done; a
// redirect (which the RFC asks senders not to send) is taken as received.
func oneClick(ctx context.Context, target string) error {
	p, err := url.Parse(target)
	if err != nil || p.Scheme != "https" || p.Host == "" {
		return errors.New("one-click unsubscribe needs an https address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader("List-Unsubscribe=One-Click"))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Caprock-Mail")
	resp, err := unsubClient.Do(req)
	if err != nil {
		if errors.Is(err, errNotPublic) {
			return errNotPublic
		}
		return fmt.Errorf("could not reach %s: %w", p.Host, err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return fmt.Errorf("%s answered %s", p.Host, resp.Status)
	}
	return nil
}
