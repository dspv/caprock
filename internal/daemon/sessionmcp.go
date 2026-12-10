package daemon

import (
	"context"
	"fmt"

	"github.com/dspv/caprock/internal/agents"
	"github.com/dspv/caprock/internal/store"
	"github.com/dspv/caprock/internal/subs"
)

// sessionMCP is GET /v1/sessions/{id}/mcp (#1345): `claude mcp list` in the
// session's folder on the sign-in it runs on, here. A session on another
// computer is asked there, through /v1/m/{id}/… (that daemon runs this).
func (d *Daemon) sessionMCP(ctx context.Context, sess store.Session, refresh bool) (agents.MCPList, error) {
	dir, err := d.sessionConfigDir(sess)
	if err != nil {
		return agents.MCPList{}, err
	}
	return d.mgr.MCPList(ctx, sess.Cwd, dir, refresh)
}

// sessionConfigDir is the CLAUDE_CONFIG_DIR a Claude Code session runs with:
// its subscription's directory, or "" for the user's own sign-in. A session
// on a provider key (DeepSeek, Kimi, OpenRouter) runs in the user's own
// directory too; claude.ai connectors do not load on a key, so the list may
// name connectors that session does not have.
func (d *Daemon) sessionConfigDir(sess store.Session) (string, error) {
	id := sess.Subscription
	if id == "" || id == subs.DefaultID || subs.IsProvider(id) {
		return "", nil
	}
	sub, ok := subs.Find(d.config().Subscriptions, id)
	if !ok {
		return "", fmt.Errorf("this session ran on a subscription that has been removed")
	}
	return subs.Dir(d.opt.DataDir, sub.ID), nil
}
