package remote

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"strings"

	"filippo.io/cpace"
	"golang.org/x/crypto/hkdf"
)

// Join codes (ADR-108, amended 2026-12-15): a short code the new computer
// shows and the user types on the computer they work on, instead of carrying
// a 112-character key the other way.
//
// A code is nine symbols of Crockford's base32 (no I, L, O or U), shown in
// three groups — K7Q-4MZ-8PX:
//
//   - the first three are the **nameplate** (15 bits): where the two meet.
//     The rendezvous identity — its relay id and the X25519 key a channel
//     pins — is derived from the nameplate alone (CodeKeys), so the computer
//     that types the code can dial the one that shows it. Anyone who knows
//     the nameplate can compute those keys, the relay included: the channel
//     they make hides nothing from it, and is not meant to.
//   - the next five are the **password** (25 bits). It is never sent, in any
//     form a guess can be checked against offline: the two computers run
//     CPace (filippo.io/cpace, a PAKE over ristretto255) with it through that
//     channel, and only a party that knew it ends with the same key. Whoever
//     runs the relay, or impersonates either side there, gets one online
//     guess per exchange, and the showing side refuses after CodeTries.
//   - the last is a check symbol over the other eight, so a typo is caught
//     on the computer it was typed on before any exchange is spent on it.
//
// The key the exchange ends in seals the one thing that crosses: an
// ordinary join key (cj1-), made by the computer that typed the code, which
// the new computer then uses exactly as `caprock join` does. Everything
// after that is the join key's own end-to-end channel.

const (
	// codeAlphabet is Crockford's base32: no I, L, O or U. Typed, I and L
	// are read as 1 and O as 0; U is refused.
	codeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	// NameplateLen and PasswordLen are the code's two parts, in symbols.
	NameplateLen = 3
	PasswordLen  = 5
	// JoinCodeLen is the whole code, check symbol included.
	JoinCodeLen = NameplateLen + PasswordLen + 1
	// codeLabel versions everything derived from a code.
	codeLabel = "caprock join code v1"
)

// JoinCode is a parsed join code.
type JoinCode struct {
	Nameplate string
	Password  string
}

// Errors reading a typed code.
var (
	ErrNotJoinCode  = errors.New("that is not a code: it is nine letters and digits, like K7Q-4MZ-8PX, shown on the new computer")
	ErrJoinCodeTypo = errors.New("that code has a typo: check it against the new computer's screen")
)

// MakeJoinCode makes a fresh code from the system's randomness.
func MakeJoinCode() (JoinCode, error) {
	b := make([]byte, NameplateLen+PasswordLen)
	if _, err := rand.Read(b); err != nil {
		return JoinCode{}, err
	}
	s := make([]byte, len(b))
	for i, v := range b {
		s[i] = codeAlphabet[v&31] // 32 symbols: uniform
	}
	return JoinCode{Nameplate: string(s[:NameplateLen]), Password: string(s[NameplateLen:])}, nil
}

// checkSymbol is the ninth symbol: five bits of a hash of the other eight.
func checkSymbol(body string) byte {
	h := sha256.Sum256([]byte(codeLabel + " check\x00" + body))
	return codeAlphabet[h[0]&31]
}

// String is the code as the new computer shows it: three groups of three.
func (c JoinCode) String() string {
	body := c.Nameplate + c.Password
	s := body + string(checkSymbol(body))
	return s[0:3] + "-" + s[3:6] + "-" + s[6:9]
}

// ParseJoinCode reads a typed code: any case, any spaces, dashes or dots
// between groups, and the letters Crockford's base32 reads as digits (O as
// 0, I and L as 1).
func ParseJoinCode(raw string) (JoinCode, error) {
	var b strings.Builder
	for _, r := range strings.ToUpper(raw) {
		switch r {
		case ' ', '-', '.', '·', '_', '\t', '\n', '\r':
			continue
		case 'O':
			r = '0'
		case 'I', 'L':
			r = '1'
		}
		if r > 0x7f || !strings.ContainsRune(codeAlphabet, r) {
			return JoinCode{}, ErrNotJoinCode
		}
		b.WriteRune(r)
	}
	s := b.String()
	if len(s) != JoinCodeLen {
		return JoinCode{}, ErrNotJoinCode
	}
	body := s[:JoinCodeLen-1]
	if checkSymbol(body) != s[JoinCodeLen-1] {
		return JoinCode{}, ErrJoinCodeTypo
	}
	return JoinCode{Nameplate: body[:NameplateLen], Password: body[NameplateLen:]}, nil
}

// CodeKeys is the rendezvous identity a nameplate names: the same on both
// computers, and on the relay, which is why it protects nothing by itself.
func CodeKeys(nameplate string) *Keys {
	seed := sha256.Sum256([]byte(codeLabel + " sign\x00" + nameplate))
	st := sha256.Sum256([]byte(codeLabel + " static\x00" + nameplate))
	static, err := ecdh.X25519().NewPrivateKey(st[:])
	if err != nil {
		// Any 32 bytes are an X25519 private key.
		panic(err)
	}
	return &Keys{Sign: ed25519.NewKeyFromSeed(seed[:]), Static: static}
}

// Target is where the computer that types the code dials, at relay.
func (c JoinCode) Target(relay string) Target {
	k := CodeKeys(c.Nameplate)
	return Target{Relay: relay, HostID: k.HostID(), Key: k.StaticPublic()}
}

// The exchange. The computer that typed the code starts (A, cpace.Start);
// the one that shows it answers (B, cpace.Exchange). The context binds both
// roles, the version and the nameplate.
const (
	codeIDTyped = "caprock: the computer that typed the code"
	codeIDShown = "caprock: the computer that shows the code"
)

func codeContext(nameplate string) *cpace.ContextInfo {
	return cpace.NewContextInfo(codeIDTyped, codeIDShown, []byte(codeLabel+"\x00"+nameplate))
}

// CodeSecrets are what one exchange ends in, the same on both sides only
// when both knew the password: a confirmation each side shows the other,
// and the key the join key is sealed under.
type CodeSecrets struct {
	ConfirmShown [32]byte // the showing side proves itself with this
	ConfirmTyped [32]byte // the typing side proves itself with this
	Seal         [32]byte // AES-256-GCM key for the one sealed message
}

func codeSecrets(key []byte) (CodeSecrets, error) {
	var s CodeSecrets
	for _, part := range []struct {
		info string
		out  []byte
	}{
		{"confirm shown", s.ConfirmShown[:]},
		{"confirm typed", s.ConfirmTyped[:]},
		{"seal", s.Seal[:]},
	} {
		if _, err := io.ReadFull(hkdf.Expand(sha256.New, key, []byte(codeLabel+" "+part.info)), part.out); err != nil {
			return CodeSecrets{}, err
		}
	}
	return s, nil
}

// CodeStart is the typing side's first message, and the state its answer
// is finished with.
type CodeStart struct{ st *cpace.State }

// StartCode begins an exchange for code c: msg goes to the showing side.
func StartCode(c JoinCode) (msg []byte, s *CodeStart, err error) {
	msg, st, err := cpace.Start(c.Password, codeContext(c.Nameplate))
	if err != nil {
		return nil, nil, err
	}
	return msg, &CodeStart{st: st}, nil
}

// Finish takes the showing side's answer.
func (s *CodeStart) Finish(answer []byte) (CodeSecrets, error) {
	key, err := s.st.Finish(answer)
	if err != nil {
		return CodeSecrets{}, err
	}
	return codeSecrets(key)
}

// AnswerCode is the showing side's half: the answer to send back and what
// the exchange ends in.
func AnswerCode(c JoinCode, msg []byte) (answer []byte, s CodeSecrets, err error) {
	answer, key, err := cpace.Exchange(c.Password, codeContext(c.Nameplate), msg)
	if err != nil {
		return nil, CodeSecrets{}, err
	}
	s, err = codeSecrets(key)
	return answer, s, err
}

// SameConfirm compares two confirmations in constant time.
func SameConfirm(a, b []byte) bool {
	return len(a) == 32 && len(b) == 32 && hmac.Equal(a, b)
}

// SealCode seals plain under the exchange's key: a random nonce, then
// AES-256-GCM. The join key the typing side hands over (version 1's one
// message); SealCodeFor seals the others.
func SealCode(s CodeSecrets, plain []byte) ([]byte, error) { return SealCodeFor(s, "", plain) }

// OpenCode opens what SealCode sealed; any change to it fails.
func OpenCode(s CodeSecrets, sealed []byte) ([]byte, error) { return OpenCodeFor(s, "", sealed) }

// The purposes of the messages a symmetric exchange seals (ADR-108 amended
// 2026-12-16): each is bound to its own, so one cannot be replayed as
// another — a standing as a key, or one side's standing as the other's.
const (
	CodePurposeShownStanding = "standing of the computer that shows the code"
	CodePurposeTypedStanding = "standing of the computer that typed the code"
	CodePurposeGive          = "key from the computer that shows the code"
	CodePurposeNotice        = "notice from the computer that typed the code"
)

// SealCodeFor seals plain under the exchange's key for purpose, which the
// opening side must name too: a random nonce, then AES-256-GCM with the
// purpose as additional data. A few messages per exchange, each with its
// own random nonce.
func SealCodeFor(s CodeSecrets, purpose string, plain []byte) ([]byte, error) {
	g, err := codeAEAD(s)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return g.Seal(nonce, nonce, plain, codeAD(purpose)), nil
}

// OpenCodeFor opens what SealCodeFor sealed for purpose; any change to it,
// or another purpose, fails.
func OpenCodeFor(s CodeSecrets, purpose string, sealed []byte) ([]byte, error) {
	g, err := codeAEAD(s)
	if err != nil {
		return nil, err
	}
	if len(sealed) < g.NonceSize() {
		return nil, errors.New("not a sealed message")
	}
	return g.Open(nil, sealed[:g.NonceSize()], sealed[g.NonceSize():], codeAD(purpose))
}

func codeAD(purpose string) []byte {
	if purpose == "" {
		return []byte(codeLabel)
	}
	return []byte(codeLabel + " " + purpose)
}

func codeAEAD(s CodeSecrets) (cipher.AEAD, error) {
	b, err := aes.NewCipher(s.Seal[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}
