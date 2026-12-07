package engine

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dspv/caprock/internal/mail/fakemail"
	store "github.com/dspv/caprock/internal/mail/mailstore"
)

func TestParseUnsubscribe(t *testing.T) {
	for _, c := range []struct {
		name, list, post string
		want             store.Unsubscribe
	}{
		{name: "none"},
		{name: "mailto then https, one-click",
			list: "<mailto:leave@list.example?subject=unsubscribe>, <https://list.example/u/42>",
			post: "List-Unsubscribe=One-Click",
			want: store.Unsubscribe{URL: "https://list.example/u/42", OneClick: true, Mailto: "leave@list.example", Subject: "unsubscribe"}},
		{name: "https only, no post header",
			list: "<https://list.example/u?id=1&t=2>",
			want: store.Unsubscribe{URL: "https://list.example/u?id=1&t=2"}},
		{name: "https wins over an earlier http",
			list: "<http://list.example/a>, <https://list.example/b>",
			post: "List-Unsubscribe=One-Click",
			want: store.Unsubscribe{URL: "https://list.example/b", OneClick: true}},
		{name: "http only is never one-click",
			list: "<http://list.example/a>", post: "List-Unsubscribe=One-Click",
			want: store.Unsubscribe{URL: "http://list.example/a"}},
		{name: "a post header without a url",
			list: "<mailto:x@list.example>", post: "List-Unsubscribe=One-Click",
			want: store.Unsubscribe{Mailto: "x@list.example"}},
		{name: "mailto body and subject unescaped, plus kept",
			list: "<mailto:a%2Bb@list.example,other@list.example?Subject=Stop%20please&body=bye+now>",
			want: store.Unsubscribe{Mailto: "a+b@list.example", Subject: "Stop please", Body: "bye+now"}},
		{name: "whitespace inside brackets ignored",
			list: "< https://list.example/\r\n\tlong/path >",
			want: store.Unsubscribe{URL: "https://list.example/long/path"}},
		{name: "garbage and other schemes skipped",
			list: "<javascript:alert(1)>, <mailto:not an address>, <ftp://x>, no brackets https://bare.example",
			want: store.Unsubscribe{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := parseUnsubscribe(c.list, c.post); got != c.want {
				t.Fatalf("got %+v\nwant %+v", got, c.want)
			}
		})
	}
}

func TestUnsubFromFoldedHeader(t *testing.T) {
	raw := "From: News <news@list.example>\r\n" +
		"List-Unsubscribe: <mailto:unsub-77@list.example?subject=unsubscribe>,\r\n" +
		"\t<https://list.example/unsubscribe/77?sig=abc>\r\n" +
		"List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n" +
		"Subject: Weekly\r\n"
	u := store.DecodeUnsubscribe(unsubFromHeader([]byte(raw)))
	if u == nil || u.URL != "https://list.example/unsubscribe/77?sig=abc" || !u.OneClick || u.Mailto != "unsub-77@list.example" {
		t.Fatalf("folded header: %+v", u)
	}
	if got := unsubFromHeader([]byte("From: a@b.example\r\nSubject: hi\r\n")); got != "" {
		t.Fatalf("no header should store empty, got %q", got)
	}
}

func TestOneClickPost(t *testing.T) {
	var got struct {
		method, ctype, body, cookie string
	}
	status := http.StatusOK
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got.method, got.ctype, got.body, got.cookie = r.Method, r.Header.Get("Content-Type"), string(b), r.Header.Get("Cookie")
		w.WriteHeader(status)
	}))
	defer srv.Close()
	prev := unsubClient
	unsubClient = srv.Client()
	unsubClient.CheckRedirect = prev.CheckRedirect
	t.Cleanup(func() { unsubClient = prev })

	if err := oneClick(context.Background(), srv.URL+"/u/1"); err != nil {
		t.Fatal(err)
	}
	if got.method != "POST" || got.ctype != "application/x-www-form-urlencoded" || got.body != "List-Unsubscribe=One-Click" || got.cookie != "" {
		t.Fatalf("request: %+v", got)
	}
	status = http.StatusFound // a redirect is received, not followed
	if err := oneClick(context.Background(), srv.URL+"/u/2"); err != nil {
		t.Fatalf("redirect: %v", err)
	}
	status = http.StatusNotFound
	if err := oneClick(context.Background(), srv.URL+"/u/3"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("404 must fail, got %v", err)
	}
	if err := oneClick(context.Background(), strings.Replace(srv.URL, "https:", "http:", 1)); err == nil {
		t.Fatal("http must be refused")
	}
}

// The real client never connects to this machine or a private network: the
// URL comes from a stranger's mail and the daemon listens on loopback.
func TestOneClickRefusesLocalAddresses(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("the local server must never be reached")
	}))
	defer srv.Close()
	if err := oneClick(context.Background(), srv.URL+"/u"); !errors.Is(err, errNotPublic) {
		t.Fatalf("want errNotPublic, got %v", err)
	}
}

func TestUnsubscribeFlow(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	base := time.Now().Add(-time.Hour)
	list := "List-Unsubscribe: <mailto:leave@news.example?subject=unsubscribe&body=please%20remove>,\r\n <https://news.example/u/9>\r\n" +
		"List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n"
	_ = h.srv.Deliver("INBOX", fakemail.Msg{From: "News <news@news.example>", To: "me@fake.test", Subject: "Issue 1",
		Headers: list, Body: "one", Date: base}.Raw())
	_ = h.srv.Deliver("INBOX", fakemail.Msg{From: "News <news@news.example>", To: "me@fake.test", Subject: "Issue 2",
		Headers: list, Body: "two", Date: base.Add(time.Minute)}.Raw())
	_ = h.srv.Deliver("INBOX", fakemail.Msg{From: "Ana <ana@example.com>", To: "me@fake.test", Subject: "Lunch",
		Body: "noon?", Date: base.Add(2 * time.Minute)}.Raw())
	if err := h.e.Start(); err != nil {
		t.Fatal(err)
	}
	h.waitFor("inbox synced", func() bool { return len(h.list("inbox")) == 3 })
	var news, ana store.Message
	for _, m := range h.list("inbox") {
		switch m.Subject {
		case "Issue 2":
			news = m
		case "Lunch":
			ana = m
		}
	}
	m, err := h.e.EnsureBody(ctx, news.ID)
	if err != nil || m.Unsubscribe == nil || !m.Unsubscribe.OneClick || m.Unsubscribe.Mailto != "leave@news.example" {
		t.Fatalf("stored with the header: %v %+v", err, m.Unsubscribe)
	}
	if m, _ := h.e.EnsureBody(ctx, ana.ID); m.Unsubscribe != nil {
		t.Fatalf("a personal mail has no unsubscribe: %+v", m.Unsubscribe)
	}
	if _, err := h.e.Unsubscribe(ctx, ana.ID, UnsubOneClick, true); !errors.Is(err, ErrNoUnsubscribe) {
		t.Fatalf("no header: %v", err)
	}
	if _, err := h.e.Unsubscribe(ctx, news.ID, "bogus", true); !errors.Is(err, ErrBadAction) {
		t.Fatalf("bad way: %v", err)
	}

	// A row stored before the column (NULL) reads its header again on open.
	db, err := sql.Open("sqlite", "file:"+h.db+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE messages SET list_unsub=NULL`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if m, _ := h.st.Message(ctx, news.ID); m.UnsubKnown {
		t.Fatal("NULL should read as unknown")
	}
	if m, err := h.e.EnsureBody(ctx, news.ID); err != nil || m.Unsubscribe == nil || m.Unsubscribe.URL != "https://news.example/u/9" {
		t.Fatalf("backfill on open: %v %+v", err, m.Unsubscribe)
	}
	if _, err := h.e.EnsureBody(ctx, ana.ID); err != nil {
		t.Fatal(err)
	}
	if m, _ := h.st.Message(ctx, ana.ID); !m.UnsubKnown || m.Unsubscribe != nil {
		t.Fatalf("no List-Unsubscribe in the junk facts: settled as none, got %v %+v", m.UnsubKnown, m.Unsubscribe)
	}

	// The unsubscribe mail goes to the header's address, from this account,
	// with what it asked for; the address is not made a contact.
	res, err := h.e.Unsubscribe(ctx, news.ID, UnsubMailto, false)
	if err != nil {
		t.Fatal(err)
	}
	if h.srv.SentCount() != 1 {
		t.Fatalf("sent %d", h.srv.SentCount())
	}
	sent := string(h.srv.Sent[0])
	if !strings.Contains(sent, "To: <leave@news.example>") && !strings.Contains(sent, "To: leave@news.example") {
		t.Fatalf("recipient: %s", sent)
	}
	if !strings.Contains(sent, "Subject: unsubscribe") || !strings.Contains(sent, "please remove") {
		t.Fatalf("subject and body: %s", sent)
	}
	// Its copy in Sent comes back through sync, which notes sent recipients
	// as contacts: wait for it, so the check below sees the copy every time.
	h.waitFor("sent copy", func() bool { return len(h.list("sent")) == 1 })
	if cs, _ := h.st.SuggestContacts(ctx, "leave", 8); len(cs) != 0 {
		t.Fatalf("unsubscribe address became a contact: %+v", cs)
	}
	if res.Unsubscribe.Done == 0 || res.Unsubscribe.How != UnsubMailto || res.Sender != "news@news.example" || len(res.Inbox) != 2 {
		t.Fatalf("result: %+v", res)
	}
	if m, _ := h.st.Message(ctx, news.ID); m.Unsubscribe == nil || m.Unsubscribe.Done == 0 {
		t.Fatalf("done is remembered: %+v", m.Unsubscribe)
	}

	// Dry one-click (the sample mailboxes) sends nothing anywhere.
	if res, err := h.e.Unsubscribe(ctx, news.ID, UnsubOneClick, true); err != nil || res.Unsubscribe.How != UnsubOneClick {
		t.Fatalf("dry one-click: %v %+v", err, res)
	}
}
