// Package brainbackup keeps an end-to-end encrypted copy of 2nd Brain in the
// cloud (ADR-119): off until the user turns it on, free, and readable only
// with a recovery key that is made on this computer and never leaves it.
//
// From the one recovery key three things are derived, with HKDF-SHA256 under
// distinct labels: the encryption key (XChaCha20-Poly1305), an auth token
// the server checks, and the account id the backups are filed under, which
// is a hash of the auth token. So the server needs no login, no email and no
// stored credential: a request is allowed when the token it carries hashes
// to the account it names. The server holds ciphertext, sizes and times;
// the key, the encryption key and the brain itself never reach it.
package brainbackup

import (
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// keyLen is the recovery key's random part, in bytes.
const keyLen = 32

// alphabet is Crockford's base32: no I, L, O or U, so a key written down by
// hand reads back the same.
const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// checkChars is the checksum at the end of the text form: four characters
// (20 bits) of SHA-256 over the random part, so a mistyped key is told
// apart from a key that has no backups.
const checkChars = 4

// Key is a recovery key: 32 random bytes.
type Key [keyLen]byte

// ErrBadKey is a recovery key that does not read: the wrong length, a
// character outside the alphabet, or a checksum that does not match.
var ErrBadKey = errors.New("that is not a recovery key: check it against the one you saved")

// NewKey makes a recovery key from the system's random source.
func NewKey() (Key, error) {
	var k Key
	_, err := rand.Read(k[:])
	return k, err
}

func encode(b []byte) string {
	var sb strings.Builder
	var acc uint32
	bits := 0
	for _, x := range b {
		acc = acc<<8 | uint32(x)
		bits += 8
		for bits >= 5 {
			bits -= 5
			sb.WriteByte(alphabet[(acc>>uint(bits))&31])
		}
	}
	if bits > 0 {
		sb.WriteByte(alphabet[(acc<<uint(5-bits))&31])
	}
	return sb.String()
}

func checksum(k Key) string {
	h := sha256.Sum256(append([]byte("caprock-brain-backup-check/v1:"), k[:]...))
	return encode(h[:3])[:checkChars]
}

// String is the key as the user saves it: 56 characters in groups of four,
// the last group the checksum. "CB" or any other prefix is not part of it.
func (k Key) String() string {
	s := encode(k[:]) + checksum(k)
	var groups []string
	for i := 0; i < len(s); i += 4 {
		groups = append(groups, s[i:min(i+4, len(s))])
	}
	return strings.Join(groups, "-")
}

// ParseKey reads a key the way a person types it back: any case, with or
// without the dashes, spaces or line breaks, O for 0 and I or L for 1.
func ParseKey(s string) (Key, error) {
	var k Key
	var clean strings.Builder
	for _, r := range strings.ToUpper(s) {
		switch r {
		case '-', ' ', '\t', '\n', '\r':
			continue
		case 'O':
			r = '0'
		case 'I', 'L':
			r = '1'
		}
		if !strings.ContainsRune(alphabet, r) {
			return k, ErrBadKey
		}
		clean.WriteRune(r)
	}
	text := clean.String()
	body := (keyLen*8 + 4) / 5 // 52 characters
	if len(text) != body+checkChars {
		return k, ErrBadKey
	}
	var acc uint32
	bits, n := 0, 0
	for i := 0; i < body; i++ {
		acc = acc<<5 | uint32(strings.IndexByte(alphabet, text[i]))
		bits += 5
		if bits >= 8 {
			bits -= 8
			if n < keyLen {
				k[n] = byte(acc >> uint(bits))
				n++
			}
		}
	}
	// The four bits left over at the end are zero in a key this wrote.
	if acc&((1<<uint(bits))-1) != 0 || checksum(k) != text[body:] {
		return Key{}, ErrBadKey
	}
	return k, nil
}

// Derived is what one recovery key gives.
type Derived struct {
	// Account is what the server files this key's backups under: 32 hex
	// characters of SHA-256 over the auth token (AccountFor).
	Account string
	// Auth is the bearer token the server checks against Account: 64 hex
	// characters. The server never stores it.
	Auth string
	// enc is the XChaCha20-Poly1305 key.
	enc [32]byte
}

// salt binds every derivation to this use.
const salt = "caprock-brain-backup/v1"

// Derive turns a recovery key into its account, its auth token and its
// encryption key.
func (k Key) Derive() Derived {
	auth, err := hkdf.Key(sha256.New, k[:], []byte(salt), "auth", 32)
	if err != nil {
		panic(err) // 32 bytes of SHA-256 output is always in range
	}
	enc, err := hkdf.Key(sha256.New, k[:], []byte(salt), "encrypt", 32)
	if err != nil {
		panic(err)
	}
	d := Derived{Auth: hex.EncodeToString(auth)}
	copy(d.enc[:], enc)
	d.Account = AccountFor(d.Auth)
	return d
}

// AccountFor is the account an auth token opens: the first 32 hex characters
// of SHA-256 over "caprock-brain-backup/v1:" and the token. The server
// computes the same (caprock-web functions/_lib/brainbackup.ts).
func AccountFor(auth string) string {
	h := sha256.Sum256([]byte(salt + ":" + auth))
	return hex.EncodeToString(h[:16])
}
