package remote_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/dspv/caprock/internal/remote"
)

func TestAJoinCodeIsNineCrockfordSymbolsInThreeGroups(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		c, err := remote.MakeJoinCode()
		if err != nil {
			t.Fatal(err)
		}
		s := c.String()
		if len(s) != 11 || s[3] != '-' || s[7] != '-' {
			t.Fatalf("code %q is not three groups of three", s)
		}
		if strings.ContainsAny(s, "ILOU") {
			t.Fatalf("code %q holds an ambiguous letter", s)
		}
		if len(c.Nameplate) != remote.NameplateLen || len(c.Password) != remote.PasswordLen {
			t.Fatalf("code parts %+v", c)
		}
		back, err := remote.ParseJoinCode(s)
		if err != nil || back != c {
			t.Fatalf("parse(%q) = %+v, %v; want %+v", s, back, err, c)
		}
		seen[s] = true
	}
	if len(seen) < 199 {
		t.Fatalf("200 codes, %d different", len(seen))
	}
}

func TestATypedCodeIsReadLeniently(t *testing.T) {
	c := remote.JoinCode{Nameplate: "K7Q", Password: "4MZ81"}
	s := c.String()
	plain := strings.ReplaceAll(s, "-", "")
	for _, typed := range []string{
		s,
		strings.ToLower(s),
		plain,
		"  " + s[:3] + " " + s[4:7] + " · " + s[8:] + "\n",
		// O for 0, I and L for 1, as Crockford reads them.
		strings.ReplaceAll(strings.ReplaceAll(s, "1", "l"), "0", "O"),
	} {
		got, err := remote.ParseJoinCode(typed)
		if err != nil || got != c {
			t.Errorf("parse(%q) = %+v, %v", typed, got, err)
		}
	}
	for _, bad := range []string{"", "K7Q-4MZ", "K7Q-4MZ-81X-Y", "cj1-AAAA", "K7Q-4MZ-8U1", "Κ7Q-4MZ-81X"} {
		if _, err := remote.ParseJoinCode(bad); !errors.Is(err, remote.ErrNotJoinCode) && !errors.Is(err, remote.ErrJoinCodeTypo) {
			t.Errorf("parse(%q) = %v, want refused", bad, err)
		}
	}
}

func TestTheCheckSymbolCatchesATypo(t *testing.T) {
	c := remote.JoinCode{Nameplate: "ABC", Password: "DEFGH"}
	s := []byte(strings.ReplaceAll(c.String(), "-", ""))
	caught, total := 0, 0
	for i := range 8 {
		for _, r := range "0123456789ABCDEFGHJKMNPQRSTVWXYZ" {
			if byte(r) == s[i] {
				continue
			}
			typo := append([]byte(nil), s...)
			typo[i] = byte(r)
			total++
			if _, err := remote.ParseJoinCode(string(typo)); errors.Is(err, remote.ErrJoinCodeTypo) {
				caught++
			}
		}
	}
	// Five bits of check: about 31 typos in 32 are caught.
	if caught*100 < total*90 {
		t.Fatalf("the check caught %d of %d single-symbol typos", caught, total)
	}
}

func TestANameplateNamesOneRendezvousAndNothingMore(t *testing.T) {
	a := remote.JoinCode{Nameplate: "K7Q", Password: "AAAAA"}
	b := remote.JoinCode{Nameplate: "K7Q", Password: "BBBBB"}
	other := remote.JoinCode{Nameplate: "K7R", Password: "AAAAA"}
	ta, tb, to := a.Target("wss://r.example"), b.Target("wss://r.example"), other.Target("wss://r.example")
	if ta != tb {
		t.Fatalf("one nameplate, two rendezvous: %+v %+v", ta, tb)
	}
	if ta.HostID == to.HostID || ta.Key == to.Key {
		t.Fatal("two nameplates, one rendezvous")
	}
	if k := remote.CodeKeys("K7Q"); k.HostID() != ta.HostID || k.StaticPublic() != ta.Key {
		t.Fatal("CodeKeys and Target disagree")
	}
	// The password is in neither.
	if strings.Contains(ta.HostID+ta.Key, "AAAAA") {
		t.Fatal("the target carries the password")
	}
}

func TestTheExchangeAgreesOnlyOnTheSamePassword(t *testing.T) {
	c := remote.JoinCode{Nameplate: "K7Q", Password: "4MZ81"}
	msg, st, err := remote.StartCode(c)
	if err != nil {
		t.Fatal(err)
	}
	ans, shown, err := remote.AnswerCode(c, msg)
	if err != nil {
		t.Fatal(err)
	}
	typed, err := st.Finish(ans)
	if err != nil {
		t.Fatal(err)
	}
	if typed != shown {
		t.Fatal("the same code, two keys")
	}
	if !remote.SameConfirm(typed.ConfirmShown[:], shown.ConfirmShown[:]) || remote.SameConfirm(typed.ConfirmShown[:], typed.ConfirmTyped[:]) {
		t.Fatal("confirmations are not per side")
	}
	sealed, err := remote.SealCode(typed, []byte("cj1-the-key"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("cj1-the-key")) {
		t.Fatal("sealed in clear")
	}
	if got, err := remote.OpenCode(shown, sealed); err != nil || string(got) != "cj1-the-key" {
		t.Fatalf("open = %q, %v", got, err)
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := remote.OpenCode(shown, sealed); err == nil {
		t.Fatal("a changed message opened")
	}

	// The wrong password, or the right one under another nameplate, ends in
	// another key: no confirmation matches, nothing opens.
	for _, wrong := range []remote.JoinCode{{Nameplate: "K7Q", Password: "4MZ82"}, {Nameplate: "K7R", Password: "4MZ81"}} {
		msg, st, _ := remote.StartCode(wrong)
		ans, shown, err := remote.AnswerCode(c, msg)
		if err != nil {
			t.Fatal(err)
		}
		typed, err := st.Finish(ans)
		if err != nil {
			t.Fatal(err)
		}
		if remote.SameConfirm(typed.ConfirmShown[:], shown.ConfirmShown[:]) || typed.Seal == shown.Seal {
			t.Fatalf("%+v agreed with %+v", wrong, c)
		}
		sealed, _ := remote.SealCode(typed, []byte("x"))
		if _, err := remote.OpenCode(shown, sealed); err == nil {
			t.Fatal("a message sealed under a wrong code opened")
		}
	}
	if remote.SameConfirm(nil, nil) || remote.SameConfirm(make([]byte, 31), make([]byte, 31)) {
		t.Fatal("short confirmations compare equal")
	}
}
