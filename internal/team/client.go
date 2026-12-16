package team

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/gitremote"
	"github.com/dspv/caprock/internal/hidewin"
	"github.com/dspv/caprock/teamapi"
)

// gitRunner is the real Git: gitremote for the web URL (credentials
// stripped), `git config user.email` for the email.
type gitRunner struct{}

// RealGit reads repositories with the git on PATH.
func RealGit() Git { return gitRunner{} }

func (gitRunner) Remote(ctx context.Context, root string) string {
	r, ok := gitremote.Lookup(ctx, root)
	if !ok {
		return ""
	}
	return r.URL
}

func (gitRunner) Email(ctx context.Context, root string) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var out bytes.Buffer
	cmd := hidewin.CommandContext(ctx, "git", "-C", root, "config", "user.email")
	cmd.Stdout = &out
	if cmd.Run() != nil {
		return ""
	}
	return strings.TrimSpace(out.String())
}

func (gitRunner) Commits(ctx context.Context, root, email string, from, to time.Time) []Commit {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var out bytes.Buffer
	cmd := hidewin.CommandContext(ctx, "git", "-C", root, "log", "--all", "--no-merges",
		"--author="+email, "--since="+from.UTC().Format(time.RFC3339), "--until="+to.UTC().Format(time.RFC3339),
		"--format=%H %ct")
	cmd.Stdout = &out
	if cmd.Run() != nil {
		return nil
	}
	var cs []Commit
	for _, line := range strings.Split(out.String(), "\n") {
		sha, ts, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok || len(sha) < 40 {
			continue
		}
		sec, err := strconv.ParseInt(ts, 10, 64)
		if err != nil {
			continue
		}
		at := time.Unix(sec, 0)
		if at.Before(from) || !at.Before(to) {
			continue
		}
		cs = append(cs, Commit{SHA: sha, At: at})
	}
	return cs
}

// ErrPlainHTTP marks the refusal of an http address beyond this computer.
var ErrPlainHTTP = errors.New("plain http is allowed only to this computer (localhost)")

// CheckServerURL accepts https, and http only to a loopback address (a server
// on the same box, tests). It returns the URL without a trailing slash.
func CheckServerURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("teams: %q is not a server address (expected https://teams.example.com)", raw)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("teams: the server address takes no user, query or fragment")
	}
	switch u.Scheme {
	case "https":
	case "http":
		host := u.Hostname()
		ip := net.ParseIP(host)
		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return "", fmt.Errorf("teams: %w; use https for %s", ErrPlainHTTP, host)
		}
	default:
		return "", fmt.Errorf("teams: the server address must start with https://")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// Client talks to one Caprock Teams server. It sends only teamapi types.
type Client struct {
	Base   string
	Secret string // the machine secret; empty before enrolment
	HTTP   *http.Client
}

// NewClient builds a client for base, trusting caFile's certificates in
// addition to the system's when it is set.
func NewClient(base, caFile, secret string) (*Client, error) {
	base, err := CheckServerURL(base)
	if err != nil {
		return nil, err
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyFromEnvironment
	if caFile != "" {
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("teams: CA file: %w", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("teams: CA file %s holds no PEM certificate", caFile)
		}
		tr.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	return &Client{Base: base, Secret: secret, HTTP: &http.Client{Transport: tr, Timeout: time.Minute}}, nil
}

// ServerError is a non-2xx answer.
type ServerError struct {
	Status int
	Body   teamapi.Error
}

func (e *ServerError) Error() string {
	if e.Body.Message != "" {
		return fmt.Sprintf("teams server: %s (%d %s)", e.Body.Message, e.Status, e.Body.Code)
	}
	return fmt.Sprintf("teams server answered %d", e.Status)
}

// IsRevoked reports whether err says this machine's secret is no longer valid.
func IsRevoked(err error) bool {
	var se *ServerError
	return errors.As(err, &se) && (se.Body.Code == teamapi.CodeRevoked || se.Status == http.StatusUnauthorized)
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// A transport error may carry the URL; it carries no secret (the
		// secret is a header), so it can be shown as it is.
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		se := &ServerError{Status: resp.StatusCode}
		_ = json.Unmarshal(raw, &se.Body)
		return se
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("teams server: unreadable answer to %s: %w", path, err)
	}
	return nil
}

// Hello asks the server who it is and what it speaks.
func (c *Client) Hello(ctx context.Context) (teamapi.Hello, error) {
	var h teamapi.Hello
	err := c.do(ctx, http.MethodGet, teamapi.PathHello, nil, &h)
	return h, err
}

// Enrol trades the team token for this machine's secret.
func (c *Client) Enrol(ctx context.Context, req teamapi.EnrolRequest) (teamapi.EnrolResponse, error) {
	var r teamapi.EnrolResponse
	err := c.do(ctx, http.MethodPost, teamapi.PathEnrol, req, &r)
	return r, err
}

// Report sends one page of buckets.
func (c *Client) Report(ctx context.Context, rep teamapi.UsageReport) (teamapi.ReportResponse, error) {
	var r teamapi.ReportResponse
	err := c.do(ctx, http.MethodPost, teamapi.PathReport, rep, &r)
	return r, err
}

// Leave asks the server to delete this machine's rows.
func (c *Client) Leave(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, teamapi.PathLeave, teamapi.LeaveRequest{Reason: "user"}, nil)
}

// Speaks reports whether h serves contract major 1 and the feature f.
func Speaks(h teamapi.Hello, f string) bool {
	major := false
	for _, m := range h.Majors {
		if m == teamapi.Major {
			major = true
		}
	}
	if !major {
		return false
	}
	for _, x := range h.Features {
		if x == f {
			return true
		}
	}
	return false
}
