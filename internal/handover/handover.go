// Package handover holds what both ends of a phone's hand-over approval agree
// on (ADR-127; the computer's own approval, amended 2026-12-08, signs
// nothing and is checked by the request's shape in internal/api): the exact
// text a paired phone signs when the user approves one
// session handing another a task on the user's behalf, and the check of that
// signature. The phone builds the same text from the fields it showed the
// user (ui/src/lib/handover.ts), so it signs what the user read, and the
// daemon accepts an approval only when the signature verifies under the key
// that phone enrolled. The key is made on the phone and never leaves it:
// nothing on this computer — its data directory, its loopback API, an agent
// running as the same user — can make the signature.
package handover

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strconv"
	"strings"
)

// Context separates this signature from anything else such a key could
// sign. A new version of the text gets a new context.
const Context = "caprock-handover-approve-v1"

// TaskMax bounds a task, in bytes.
const TaskMax = 4 << 10

// WhyMax bounds the asker's reason, in bytes.
const WhyMax = 500

// TrustMinutes is the one trust an approval may grant: the same two
// sessions, for an hour.
const TrustMinutes = 60

// TaskHash is the hex SHA-256 of a task's UTF-8 bytes, as approved.
func TaskHash(task string) string {
	sum := sha256.Sum256([]byte(task))
	return hex.EncodeToString(sum[:])
}

// The standing rules an approval may set (amended 2026-12-08): every later
// hand-over between the same two sessions — by repository and name — or
// from any session of the sender's repository to any session of the
// receiver's, delivered at once.
const (
	AlwaysPair       = "pair"
	AlwaysRepository = "repository"
)

// ValidAlways reports whether s is "" (no rule) or one of the rules.
func ValidAlways(s string) bool {
	return s == "" || s == AlwaysPair || s == AlwaysRepository
}

// Message is the text an approval signs: the hand-over's number, both
// sessions' whole ids, the task's hash and the trust granted (0 or
// TrustMinutes), one per line. A field cannot carry a line break into
// another: session ids hold none, and the task is hashed.
func Message(id int64, from, to, task string, trustMinutes int) string {
	return MessageAlways(id, from, to, task, trustMinutes, "")
}

// MessageAlways is Message with the standing rule the approval sets: a last
// line always=<pair|repository> when always is set, and no line otherwise —
// so an approval that sets no rule signs exactly what it signed before the
// rules existed.
func MessageAlways(id int64, from, to, task string, trustMinutes int, always string) string {
	lines := []string{
		Context,
		"id=" + strconv.FormatInt(id, 10),
		"from=" + oneLine(from),
		"to=" + oneLine(to),
		"task_sha256=" + TaskHash(task),
		"trust_minutes=" + strconv.Itoa(trustMinutes),
	}
	if always != "" {
		lines = append(lines, "always="+oneLine(always))
	}
	return strings.Join(lines, "\n")
}

func oneLine(s string) string { return strings.NewReplacer("\n", " ", "\r", " ").Replace(s) }

// PublicKey decodes a base64url (unpadded) Ed25519 public key; nil when it
// is not one.
func PublicKey(b64 string) ed25519.PublicKey {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(b64), "="))
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil
	}
	return ed25519.PublicKey(b)
}

// Verify reports whether sig (base64url) is pub's (base64url) Ed25519
// signature over msg.
func Verify(pub, sig, msg string) bool {
	k := PublicKey(pub)
	if k == nil {
		return false
	}
	s, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(sig), "="))
	if err != nil || len(s) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(k, []byte(msg), s)
}
