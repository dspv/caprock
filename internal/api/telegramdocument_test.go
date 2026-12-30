package api

import (
	"encoding/base64"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/pairing"
	"github.com/dspv/caprock/internal/peers"
	"github.com/dspv/caprock/internal/remote"
	"github.com/dspv/caprock/internal/telegram"
	"github.com/dspv/caprock/internal/telegram/telegramtest"
)

// mineMachines is a computer that has one other as its user's own.
type mineMachines struct {
	*fakeMachines
	id string
}

func (m mineMachines) List() []peers.Status {
	return []peers.Status{{ID: m.id, Name: "MacBook", Mine: true, Status: "online"}, {ID: "key-work", Name: "Work", Status: "online"}}
}

func docBody(name, data string) string {
	return `{"name":"` + name + `","data":"` + base64.StdEncoding.EncodeToString([]byte(data)) + `","caption":"for you"}`
}

// A file goes to the paired chat under its own name, from this machine or from
// one of the user's own computers and nobody else; what is not a file Caprock
// takes is refused before Telegram is asked.
func TestTelegramDocument(t *testing.T) {
	const token = "4242:SECRET-document-token"
	bot := telegramtest.New(token, "doc_bot")
	defer bot.Close()
	h := &tgHost{token: token}
	b := telegram.New(h, t.TempDir(), nil)
	b.Base = bot.URL()
	s, ps, _, phone := pairedPhones(t, Deps{Telegram: b, Machines: mineMachines{&fakeMachines{status: "online"}, "key-mac"}})
	keyed := func(name, key string) *pairing.Device {
		t.Helper()
		code, err := ps.NewCodeForKeyBy(key, "")
		if err != nil {
			t.Fatal(err)
		}
		d, err := ps.RedeemFrom(code, name, key)
		if err != nil {
			t.Fatalf("pairing %s: %v", name, err)
		}
		ps.Allow(d.ID)
		return d
	}
	mac, work := keyed("MacBook", "key-mac"), keyed("Work", "key-work")
	from := func(path, body string, d *pairing.Device, key string) *httptest.ResponseRecorder {
		r := fromDevice("POST", path, body, d.Token)
		if key != "" {
			remote.SetPeerKey(r.Header, key)
		}
		return serve(s, r)
	}
	const near, hub = "/v1/telegram/document", "/v1/telegram/hub/documents"
	good := docBody("report.html", "<p>hello</p>")

	if w := serve(s, local("POST", near, good)); w.Code != 409 || strings.Contains(w.Body.String(), "SECRET") {
		t.Fatalf("no chat paired: %d %s", w.Code, w.Body)
	}
	if w := from(hub, good, mac, "key-mac"); w.Code != 409 {
		t.Fatalf("no chat paired, asked from the Mac: %d %s", w.Code, w.Body)
	}
	_ = h.SaveChat("777")
	for what, body := range map[string]string{
		"a program": docBody("setup.exe", "MZ"), "no ending": docBody("report", "x"), "only an ending": docBody(".pdf", "x"),
		"no file": docBody("a.pdf", ""), "bad base64": `{"name":"a.pdf","data":"not base64!"}`, "nothing": `{}`,
		"too large": docBody("a.pdf", strings.Repeat("x", maxPhoto+1)),
	} {
		if w := serve(s, local("POST", near, body)); w.Code != 400 {
			t.Errorf("%s: %d %s", what, w.Code, w.Body)
		}
	}
	for _, c := range []struct {
		who, path string
		dev       *pairing.Device
		key       string
	}{
		{"a phone", near, phone, ""}, {"a phone", hub, phone, ""}, {"the Mac", near, mac, "key-mac"}, {"a computer not ticked as the user's own", hub, work, "key-work"},
	} {
		if w := from(c.path, good, c.dev, c.key); w.Code != 403 {
			t.Errorf("%s at %s: %d %s", c.who, c.path, w.Code, w.Body)
		}
	}
	if w := serve(s, local("POST", hub, good)); w.Code != 403 {
		t.Errorf("this machine at its own hub: %d", w.Code)
	}
	if n := len(bot.Sent()); n != 0 {
		t.Fatalf("a refused request reached Telegram: %d calls", n)
	}

	if w := serve(s, local("POST", near, docBody(`C:\\tmp\\Größe \u0000ελ.PDF`, "%PDF"))); w.Code != 200 {
		t.Fatalf("from here: %d %s", w.Code, w.Body)
	}
	if w := from(hub, good, mac, "key-mac"); w.Code != 200 {
		t.Fatalf("from the Mac: %d %s", w.Code, w.Body)
	}
	got := bot.Sent()
	if len(got) != 2 {
		t.Fatalf("sent = %+v", got)
	}
	if g := got[0]; g.Method != "sendDocument" || g.ChatID != "777" || g.FileName != "Größe ελ.PDF" || g.Text != "for you" || string(g.Document) != "%PDF" {
		t.Errorf("from here = %+v", g)
	}
	if g := got[1]; g.FileName != "report.html" || g.Text != "🖥 MacBook\nfor you" || string(g.Document) != "<p>hello</p>" {
		t.Errorf("from the Mac = %+v", g)
	}
}
