package brain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ReaderAPI is the reader that is no agent: an OpenAI-compatible API at an
// address the user gives, with their own key (ADR-138). Auto never picks it.
const ReaderAPI = "api"

// maxAPIAnswer bounds what is read of one answer.
const maxAPIAnswer = 8 << 20

// APIRunner asks an OpenAI-compatible API — DeepSeek, OpenRouter, a server on
// this computer — with the user's own key: one POST to
// {address}/chat/completions, no tools. A redirect is never followed, so what
// a session said goes to the host the settings name and no other.
type APIRunner struct {
	// Endpoint is the address and key now; an empty address is not set up.
	Endpoint func(ctx context.Context) (addr, key string, err error)
	// Transport replaces the default one in tests.
	Transport http.RoundTripper
	// Timeout bounds one call; three minutes by default.
	Timeout time.Duration
}

// Run makes one call.
func (a APIRunner) Run(ctx context.Context, r Request) (Result, error) {
	if a.Endpoint == nil {
		return Result{}, ErrNoReader
	}
	addr, key, err := a.Endpoint(ctx)
	if err != nil {
		return Result{}, err
	}
	if addr == "" || r.Model == "" {
		return Result{}, errors.New("your own API has no address or model yet")
	}
	host := APIHost(addr)
	system := r.System
	if !r.Plain {
		schema := Schema
		if r.Schema != "" {
			schema = r.Schema
		}
		system += "\n\nAnswer with only this JSON, nothing around it: " + schema
	}
	// No temperature, token limit or response_format: servers that speak this
	// API differ in which of them they refuse.
	body, err := json.Marshal(map[string]any{
		"model": r.Model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": r.Prompt},
		},
		"stream": false,
	})
	if err != nil {
		return Result{}, err
	}
	timeout := a.Timeout
	if timeout <= 0 {
		timeout = 3 * time.Minute
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodPost, addr+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := &http.Client{Transport: a.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		if cctx.Err() != nil && ctx.Err() == nil {
			return Result{}, fmt.Errorf("%s did not answer within %s", host, timeout)
		}
		return Result{}, fmt.Errorf("could not reach %s: %w", host, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIAnswer))
	if err != nil {
		if cctx.Err() != nil && ctx.Err() == nil {
			return Result{}, fmt.Errorf("%s did not answer within %s", host, timeout)
		}
		return Result{}, fmt.Errorf("%s: %w", host, err)
	}
	if resp.StatusCode != http.StatusOK {
		return Result{}, apiRefusal(host, resp.StatusCode, b, key)
	}
	return parseAPI(host, r, b)
}

// apiRefusal says what a status other than 200 means, with the server's own
// words after it and the key never among them.
func apiRefusal(host string, code int, body []byte, key string) error {
	why := fmt.Sprintf("answered %d", code)
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		why = fmt.Sprintf("did not accept the API key (%d)", code)
	case code == http.StatusPaymentRequired:
		why = "says the account has no balance left (402)"
	case code == http.StatusNotFound:
		why = "has no chat API or no such model at this address (404); many addresses end in /v1"
	case code == http.StatusTooManyRequests:
		why = "is at its rate limit (429)"
	case code >= 300 && code < 400:
		why = fmt.Sprintf("answered with a redirect (%d), which is not followed; give the final address", code)
	}
	var e struct {
		Error json.RawMessage `json:"error"`
	}
	said := ""
	if json.Unmarshal(body, &e) == nil && len(e.Error) > 0 {
		var o struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(e.Error, &o) == nil && o.Message != "" {
			said = o.Message
		} else {
			_ = json.Unmarshal(e.Error, &said)
		}
	}
	said = strings.Join(strings.Fields(said), " ")
	if key != "" {
		said = strings.ReplaceAll(said, key, "…")
	}
	if said == "" {
		return fmt.Errorf("%s %s", host, why)
	}
	return fmt.Errorf("%s %s: %s", host, why, clip(said, 200))
}

// parseAPI reads a chat completion: the text, and the tokens when it says
// them. A cost is never in it.
func parseAPI(host string, r Request, b []byte) (Result, error) {
	var out struct {
		Model   string `json:"model"`
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int64 `json:"prompt_tokens"`
			CompletionTokens int64 `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return Result{}, fmt.Errorf("%s did not answer as an OpenAI-compatible API does; many addresses end in /v1", host)
	}
	res := Result{Model: out.Model}
	if u := out.Usage; u != nil && u.PromptTokens+u.CompletionTokens > 0 {
		res.TokensIn, res.TokensOut, res.UsageReported = u.PromptTokens, u.CompletionTokens, true
	}
	if len(out.Choices) == 0 {
		return res, fmt.Errorf("%s returned nothing", host)
	}
	res.Text = withoutThinking(out.Choices[0].Message.Content)
	done, err := fromText(host, r, res)
	if err != nil && out.Choices[0].FinishReason == "length" {
		return res, fmt.Errorf("%s cut its answer off at its length limit", host)
	}
	return done, err
}

// withoutThinking drops the <think> block some models write before the
// answer, whose braces would be read as it.
func withoutThinking(s string) string {
	t := strings.TrimSpace(s)
	if !strings.HasPrefix(t, "<think>") {
		return s
	}
	if _, after, ok := strings.Cut(t, "</think>"); ok {
		return strings.TrimSpace(after)
	}
	return s
}

// CleanAPIURL is an API address as it is kept: https, or http for a server on
// this computer or the local network, with no login, query or trailing
// slash. "" stays "". The endpoint itself pasted whole is taken back to its
// base.
func CleanAPIURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || len(s) > 300 {
		return "", errors.New("the address is like https://api.deepseek.com or http://localhost:11434/v1")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("the address takes no login, query or #; the key goes in its own field")
	}
	if u.Scheme == "http" && !nearby(u.Hostname()) {
		return "", errors.New("http is only for a server on this computer or your local network; use https")
	}
	u.Path = strings.TrimRight(strings.TrimSuffix(strings.TrimRight(u.Path, "/"), "/chat/completions"), "/")
	u.RawPath = ""
	u.Host = strings.ToLower(u.Host)
	return u.String(), nil
}

// APIHost is an address's host and port, as the settings name it.
func APIHost(addr string) string {
	u, err := url.Parse(addr)
	if err != nil {
		return ""
	}
	return u.Host
}

// APIOrigin is what a key belongs to: the scheme and host of an address.
func APIOrigin(addr string) string {
	u, err := url.Parse(addr)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// APILocal reports whether an address is a server on this computer, where
// nothing leaves it.
func APILocal(addr string) bool {
	u, err := url.Parse(addr)
	if err != nil {
		return false
	}
	if strings.EqualFold(u.Hostname(), "localhost") {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return ip != nil && ip.IsLoopback()
}

// nearby: this computer or an address of the local network.
func nearby(host string) bool {
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
}
