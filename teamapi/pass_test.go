package teamapi

import (
	"crypto/ed25519"
	"encoding/base64"
	"testing"
	"time"
)

func TestAPassIsForOneLinkOneTeamAndAFewMinutes(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	otherPub, _, _ := ed25519.GenerateKey(nil)
	b64 := base64.RawURLEncoding.EncodeToString
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	link := LinkFingerprint("host", "key")
	good := PassClaims{ID: "p1", Link: link, Member: "m1", Name: "Ana Pérez", Exp: now.Add(PassTTL).Unix()}
	sign := func(edit func(*PassClaims)) string {
		c := good
		edit(&c)
		s, err := SignPass(priv, c)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	same := sign(func(*PassClaims) {})
	if c, err := VerifyPass(b64(pub), same, link, now); err != nil || c != good {
		t.Fatalf("%+v %v", c, err)
	}
	for name, c := range map[string]struct {
		pub, pass, link string
		now             time.Time
	}{
		"another team's key":          {b64(otherPub), same, link, now},
		"no key":                      {"", same, link, now},
		"another link":                {b64(pub), same, LinkFingerprint("host", "other key"), now},
		"too old":                     {b64(pub), same, link, now.Add(PassTTL + 2*time.Minute)},
		"lives too long":              {b64(pub), sign(func(c *PassClaims) { c.Exp = now.Add(time.Hour).Unix() }), link, now},
		"nobody":                      {b64(pub), sign(func(c *PassClaims) { c.Member = "" }), link, now},
		"no name":                     {b64(pub), sign(func(c *PassClaims) { c.Name = "  " }), link, now},
		"no id":                       {b64(pub), sign(func(c *PassClaims) { c.ID = "" }), link, now},
		"changed after it was signed": {b64(pub), "x" + same, link, now},
		"not a pass":                  {b64(pub), "hello", link, now},
	} {
		if _, err := VerifyPass(c.pub, c.pass, c.link, c.now); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
