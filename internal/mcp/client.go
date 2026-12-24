package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dspv/caprock/internal/config"
)

// ErrNotRunning is every tool's answer while no daemon is up: the agent
// should tell the user, not retry.
var ErrNotRunning = errors.New("caprock is not running on this computer: start it with `caprock up`, or open the Caprock app, then ask again")

// Client reads the local daemon's API. GET is offered for every path; the
// one write is post, which reaches only the neighbours' two routes, the
// hand-over request and a project team's start_teammate (postPaths, ADR-123,
// ADR-127, ADR-131): a tool cannot reach any other endpoint that changes
// anything, whatever its arguments say.
type Client struct {
	// Base returns the daemon's origin ("http://127.0.0.1:22776"). Read on
	// every call, so a daemon started or restarted after the agent is found.
	Base func() (string, error)
	HTTP *http.Client
}

// RuntimeBase is the daemon's origin from <data_dir>/runtime.json: always
// the loopback address, whatever else the daemon listens on.
func RuntimeBase(dataDir func() (string, error)) func() (string, error) {
	return func() (string, error) {
		dir, err := dataDir()
		if err != nil {
			return "", ErrNotRunning
		}
		rt, err := config.ReadRuntime(dir)
		if err != nil || rt.Port <= 0 {
			return "", ErrNotRunning
		}
		return fmt.Sprintf("http://127.0.0.1:%d", rt.Port), nil
	}
}

// maxBody bounds a daemon answer read into memory.
const maxBody = 32 << 20

// postPaths are the only routes post reaches: a message to another live
// session, reading one's own (ADR-123), asking the user to approve a
// hand-over (ADR-127), which delivers nothing until the user approves it
// on their computer or phone, and starting a teammate from the project's
// Team the user set up (ADR-131): the daemon starts only an agent on that
// team, in the caller's folder, one level deep and a few at once. None types
// into a process Caprock did not start, stops one, changes a setting,
// approves anything or sets a standing rule: /v1/handovers/{id}/approve is
// not here, and the daemon refuses an approval without a phone's signature
// or a browser's same-origin marks, which this client never sends.
var postPaths = map[string]bool{"/v1/neighbours/tell": true, "/v1/neighbours/inbox": true, "/v1/handovers": true, "/v1/team/start": true}

// post sends body as JSON to one of postPaths and reads the answer into v.
func (c *Client) post(ctx context.Context, path string, body any, v any) error {
	if !postPaths[path] {
		return fmt.Errorf("caprock mcp does not write to %s", path)
	}
	base, err := c.Base()
	if err != nil {
		return err
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.do(ctx, req, v)
}

// get reads path?q into v. A 4xx is the daemon's own message.
func (c *Client) get(ctx context.Context, path string, q url.Values, v any) error {
	base, err := c.Base()
	if err != nil {
		return err
	}
	if strings.HasPrefix(path, "/v1/brain") {
		if q == nil {
			q = url.Values{}
		}
		q.Set("agents", "1")
	}
	u := base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	return c.do(ctx, req, v)
}

// do sends req and reads a 200's JSON into v; a 4xx is the daemon's own
// message.
func (c *Client) do(ctx context.Context, req *http.Request, v any) error {
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrNotRunning
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		msg := strings.TrimSpace(string(body))
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			msg = e.Error
		}
		if resp.StatusCode == http.StatusNotFound {
			return fmt.Errorf("not found: %s", clipRunes(msg, 200))
		}
		return fmt.Errorf("caprock answered %s: %s", resp.Status, clipRunes(msg, 200))
	}
	return json.Unmarshal(body, v)
}
