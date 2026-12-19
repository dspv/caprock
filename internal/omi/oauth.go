package omi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Sign in with Omi (ADR-128): OAuth 2.1, authorization code with PKCE S256,
// in the user's own browser, redirected back to the daemon on loopback
// (RFC 8252). Caprock is a public client with no secret: its client_id is
// the URL of a Client ID Metadata Document Caprock publishes, which names
// the loopback redirect; Omi fetches it when the user is asked to approve.
// Omi matches a loopback redirect on any port (backend/database/mcp_oauth.py,
// validate_redirect_uri), so the daemon's own port works as it is.

// ClientID is Caprock's Client ID Metadata Document, served by caprock.dev
// (the JSON it must hold is ClientMetadata).
const ClientID = "https://caprock.dev/oauth/omi-client.json"

// CallbackPath is where Omi sends the browser back.
const CallbackPath = "/v1/omi/oauth/callback"

// Scope is what a sign-in asks for: reading memories. Omi's consent with it
// creates the memory grant the read needs (database/mcp_oauth.py). MoreScope
// is asked for instead when the user also wants conversations and to-dos.
// Omi lets a client named by its document ask for any scope it supports
// (database/mcp_client_metadata.py, read 2026-12-18); none of these writes.
const (
	Scope     = "memories.read"
	MoreScope = "memories.read conversations.read action_items.read"
)

// Resource is the MCP endpoint the token is for (RFC 8707); sent on both
// the authorization and the token request so they match.
const Resource = DefaultBase + MCPPath

// RedirectURI is the callback address for a daemon listening on port.
func RedirectURI(port string) string {
	return "http://127.0.0.1:" + port + CallbackPath
}

// ClientMetadata is the document ClientID must serve, as
// application/json, over https, without redirects.
func ClientMetadata() map[string]any {
	return map[string]any{
		"client_id":                  ClientID,
		"client_name":                "Caprock",
		"client_uri":                 "https://caprock.dev",
		"redirect_uris":              []string{"http://127.0.0.1" + CallbackPath},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
		"scope":                      MoreScope,
	}
}

// RandomString is n random bytes, base64url without padding.
func RandomString(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported platforms
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// Challenge is the S256 PKCE challenge of a verifier (RFC 7636 §4.2).
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// AuthURL is Omi's consent page for one sign-in, asking for scope.
func (c *Client) AuthURL(state, verifier, redirect, scope string) string {
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", ClientID)
	q.Set("redirect_uri", redirect)
	q.Set("scope", scope)
	q.Set("state", state)
	q.Set("code_challenge", Challenge(verifier))
	q.Set("code_challenge_method", "S256")
	q.Set("resource", Resource)
	return c.base() + AuthorizePth + "?" + q.Encode()
}

// Token is what Omi's token endpoint answers.
type Token struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	// Expiry is unix ms.
	Expiry int64 `json:"expiry"`
	// Scope is what Omi granted, space-separated; "" when it did not say.
	Scope string `json:"-"`
}

// ErrSignInAgain means the refresh token no longer works (revoked, expired,
// reused): only a new sign-in helps.
var ErrSignInAgain = errors.New("the Omi sign-in expired or was revoked; connect Omi again")

// Exchange trades an authorization code for tokens.
func (c *Client) Exchange(ctx context.Context, code, verifier, redirect string) (Token, error) {
	v := url.Values{}
	v.Set("grant_type", "authorization_code")
	v.Set("code", code)
	v.Set("code_verifier", verifier)
	v.Set("redirect_uri", redirect)
	v.Set("resource", Resource)
	return c.token(ctx, v)
}

// Refresh gets a new access token. Omi rotates refresh tokens: the answer's
// one replaces the old, which must be kept at once.
func (c *Client) Refresh(ctx context.Context, refresh string) (Token, error) {
	v := url.Values{}
	v.Set("grant_type", "refresh_token")
	v.Set("refresh_token", refresh)
	v.Set("resource", Resource)
	t, err := c.token(ctx, v)
	if err == nil && t.Refresh == "" {
		t.Refresh = refresh
	}
	return t, err
}

func (c *Client) token(ctx context.Context, v url.Values) (Token, error) {
	v.Set("client_id", ClientID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+TokenPath, strings.NewReader(v.Encode()))
	if err != nil {
		return Token{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http().Do(req)
	if err != nil {
		return Token{}, fmt.Errorf("could not reach Omi: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var tr struct {
		Access      string `json:"access_token"`
		Refresh     string `json:"refresh_token"`
		ExpiresIn   int64  `json:"expires_in"`
		Scope       string `json:"scope"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.Unmarshal(body, &tr)
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		return Token{}, &RateLimited{After: retryAfter(resp.Header.Get("Retry-After"))}
	}
	if resp.StatusCode != http.StatusOK || tr.Access == "" {
		if tr.Error == "invalid_grant" && v.Get("grant_type") == "refresh_token" {
			return Token{}, ErrSignInAgain
		}
		msg := tr.Description
		if msg == "" {
			msg = tr.Error
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return Token{}, fmt.Errorf("the sign-in was refused by Omi: %s", clip(msg, 200))
	}
	if tr.ExpiresIn <= 0 {
		tr.ExpiresIn = 3600
	}
	return Token{Access: tr.Access, Refresh: tr.Refresh, Scope: tr.Scope,
		Expiry: time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second).UnixMilli()}, nil
}
