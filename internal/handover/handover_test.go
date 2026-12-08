package handover

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
)

// The known-answer vector ui/src/lib/handover.test.ts checks too: the same
// seed, the same hand-over, the same text and signature on both ends, so a
// change to either side's text fails a test before it fails an approval.
const (
	vectorSeedHex = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	vectorMessage = "caprock-handover-approve-v1\nid=17\nfrom=sess-a\nto=sess-b\ntask_sha256=" +
		"1ea326bb1d102e1c625cc62bd7bfe3cc4fa8e944dddc1abe7d250ed0cb6838ed\ntrust_minutes=60"
	vectorPublic    = "A6EHv_POEL4dcN0Y50vAmWfk1jCbpQ1fHdyGZBJVMbg"
	vectorSignature = "5iegs1lkTnYnLjuohQ3nb_A7Za16-Bhx8lkCYulkjFP3x1ATkuVMlUWJr9Vv6-WHpyf5zpyMEeEsZvVJCssBBQ"
)

func seed(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	b := make([]byte, 32)
	for i := range b {
		b[i] = byte(i)
	}
	return ed25519.NewKeyFromSeed(b)
}

func TestKnownAnswerVector(t *testing.T) {
	k := seed(t)
	msg := Message(17, "sess-a", "sess-b", "Run the tests and fix what fails.", TrustMinutes)
	pub := base64.RawURLEncoding.EncodeToString(k.Public().(ed25519.PublicKey))
	sig := base64.RawURLEncoding.EncodeToString(ed25519.Sign(k, []byte(msg)))
	if msg != vectorMessage {
		t.Fatalf("message:\n%s\nwant:\n%s", msg, vectorMessage)
	}
	if hex.EncodeToString(k.Seed()) != vectorSeedHex {
		t.Fatalf("seed %x", k.Seed())
	}
	if pub != vectorPublic || sig != vectorSignature {
		t.Errorf("vector moved: public %s, signature %s", pub, sig)
	}
	if !Verify(pub, sig, msg) {
		t.Fatal("the vector does not verify")
	}
	// A standing rule adds one last line (ui/src/lib/handover.test.ts checks
	// the same text); no rule adds none.
	if got := MessageAlways(17, "sess-a", "sess-b", "Run the tests and fix what fails.", 0, AlwaysRepository); got != vectorAlways {
		t.Errorf("message with a rule:\n%s\nwant:\n%s", got, vectorAlways)
	}
	if MessageAlways(17, "sess-a", "sess-b", "Run the tests and fix what fails.", TrustMinutes, "") != vectorMessage {
		t.Error("no rule changed the text")
	}
}

const vectorAlways = "caprock-handover-approve-v1\nid=17\nfrom=sess-a\nto=sess-b\ntask_sha256=" +
	"1ea326bb1d102e1c625cc62bd7bfe3cc4fa8e944dddc1abe7d250ed0cb6838ed\ntrust_minutes=0\nalways=repository"

// A signature holds for exactly what was shown: another number, session,
// task, trust or key fails it.
func TestVerifyRefusesAnythingElse(t *testing.T) {
	k := seed(t)
	pub := base64.RawURLEncoding.EncodeToString(k.Public().(ed25519.PublicKey))
	msg := Message(17, "sess-a", "sess-b", "Run the tests.", 0)
	sig := base64.RawURLEncoding.EncodeToString(ed25519.Sign(k, []byte(msg)))
	if !Verify(pub, sig, msg) {
		t.Fatal("the right signature does not verify")
	}
	other := ed25519.NewKeyFromSeed(make([]byte, 32))
	otherPub := base64.RawURLEncoding.EncodeToString(other.Public().(ed25519.PublicKey))
	for name, m := range map[string]string{
		"another id":   Message(18, "sess-a", "sess-b", "Run the tests.", 0),
		"another from": Message(17, "sess-x", "sess-b", "Run the tests.", 0),
		"another to":   Message(17, "sess-a", "sess-x", "Run the tests.", 0),
		"another task": Message(17, "sess-a", "sess-b", "Delete the repository.", 0),
		"a trust":      Message(17, "sess-a", "sess-b", "Run the tests.", TrustMinutes),
		"a rule":       MessageAlways(17, "sess-a", "sess-b", "Run the tests.", 0, AlwaysPair),
	} {
		if Verify(pub, sig, m) {
			t.Errorf("%s: verified", name)
		}
	}
	if Verify(otherPub, sig, msg) {
		t.Error("another key verified it")
	}
	for _, bad := range []string{"", "not base64!", base64.RawURLEncoding.EncodeToString([]byte("short"))} {
		if Verify(pub, bad, msg) || Verify(bad, sig, msg) {
			t.Errorf("%q verified", bad)
		}
	}
	// A line break in a session id cannot forge a field.
	if strings.Count(Message(1, "a\nto=b", "c", "t", 0), "\nto=") != 1 {
		t.Error("a line break in from made a second to= line")
	}
}
