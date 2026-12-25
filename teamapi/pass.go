package teamapi

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// A pass (contract 1.4) is the team server's word for who opens a live link
// (ADR-132): "this is member M of my team", signed, for one link and a few
// minutes. The computer that shares the session belongs to the same team and
// checks the signature with the key in the server's Hello. The two computers
// never send the server anything about the session.

// PassTTL is the longest a server makes a pass live and the longest a
// laptop accepts.
const PassTTL = 5 * time.Minute

// passSkew is how far two computers' clocks may differ.
const passSkew = time.Minute

const passPrefix = "caprock-live-pass-v1\n"

// PassRequest is POST /team/v1/pass, Bearer machine_secret.
type PassRequest struct {
	// Link is LinkFingerprint of the link: it names the link to the computer
	// that made it and to nobody else.
	Link string `json:"link"`
}

// PassResponse carries the signed pass.
type PassResponse struct {
	Pass string `json:"pass"`
}

// PassClaims is what a pass says.
type PassClaims struct {
	ID     string `json:"id"`     // random; a pass lets one person in once
	Link   string `json:"link"`   // PassRequest.Link
	Member string `json:"member"` // the server's stable id for the person
	Name   string `json:"name"`   // the name the team knows them by
	Exp    int64  `json:"exp"`    // unix seconds
}

// LinkFingerprint names a live link by its relay id and its key. The key is
// in it so that a pass caught by somebody relaying a link under a key of
// their own is worth nothing on the real one.
func LinkFingerprint(hostID, key string) string {
	h := sha256.Sum256([]byte(hostID + "\n" + key))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// SignPass is the server's half.
func SignPass(key ed25519.PrivateKey, c PassClaims) (string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(b)
	return body + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, []byte(passPrefix+body))), nil
}

// ErrPass is every reason a pass is not good; it does not say which.
var ErrPass = errors.New("teams: the pass is not valid for this link")

// VerifyPass is the laptop's half: pub is Hello.PassKey.
func VerifyPass(pub, pass, link string, now time.Time) (PassClaims, error) {
	key, err := base64.RawURLEncoding.DecodeString(pub)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return PassClaims{}, ErrPass
	}
	body, sig, ok := strings.Cut(pass, ".")
	raw, err := base64.RawURLEncoding.DecodeString(sig)
	if !ok || err != nil || !ed25519.Verify(key, []byte(passPrefix+body), raw) {
		return PassClaims{}, ErrPass
	}
	b, err := base64.RawURLEncoding.DecodeString(body)
	var c PassClaims
	if err != nil || json.Unmarshal(b, &c) != nil {
		return PassClaims{}, ErrPass
	}
	exp := time.Unix(c.Exp, 0)
	if c.ID == "" || c.Member == "" || strings.TrimSpace(c.Name) == "" || c.Link != link ||
		now.After(exp.Add(passSkew)) || exp.After(now.Add(PassTTL+passSkew)) {
		return PassClaims{}, ErrPass
	}
	return c, nil
}
