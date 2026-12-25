package team

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/dspv/caprock/teamapi"
)

// Who somebody on a live link is (ADR-132, contract 1.4): the viewer's
// computer asks the team server for a pass, the owner's checks it with the
// key of the server it joined itself. Neither says anything of the session.

// ErrNoPasses is a team server older than contract 1.4.
var ErrNoPasses = errors.New("your team's server does not confirm people for live links yet; ask your team's admin to update it")

// ErrUnnamed is a team whose admin has not said whose computer this is, so
// its server has nobody to confirm.
type ErrUnnamed struct{ Machine string }

func (e ErrUnnamed) Error() string {
	return "your team's admin has not said whose computer this is yet: ask them to open Machines on your team's server and put your name beside machine " + e.Machine
}

// passKeyFor is how long the server's key is used before it is read again.
const passKeyFor = 10 * time.Minute

type passKeys struct {
	mu     sync.Mutex
	server string
	key    string
	at     time.Time
}

func (c *Controller) client(ctx context.Context) (*Client, State, error) {
	st, err := Load(c.DataDir)
	if err != nil {
		return nil, State{}, err
	}
	sec, err := c.Secret.Get(ctx)
	if err != nil {
		return nil, State{}, err
	}
	mk := c.NewClient
	if mk == nil {
		mk = NewClient
	}
	cl, err := mk(st.Server, st.CAFile, sec)
	return cl, st, err
}

// Joined names the membership this computer has now, "" for none. It is the
// random id made at joining, so leaving and joining again is another one.
func (c *Controller) Joined() string {
	st, err := Load(c.DataDir)
	if err != nil {
		return ""
	}
	return st.MachineID
}

// Pass asks the team server to say who this computer's user is, for one link.
func (c *Controller) Pass(ctx context.Context, link string) (string, error) {
	cl, st, err := c.client(ctx)
	if err != nil {
		return "", err
	}
	h, err := cl.Hello(ctx)
	if err != nil {
		return "", err
	}
	if !Speaks(h, teamapi.FeaturePasses) {
		return "", ErrNoPasses
	}
	var r teamapi.PassResponse
	if err := cl.do(ctx, "POST", teamapi.PathPass, teamapi.PassRequest{Link: link}, &r); err != nil {
		var se *ServerError
		if errors.As(err, &se) && se.Body.Code == teamapi.CodeUnnamed {
			return "", ErrUnnamed{Machine: st.MachineID[:min(8, len(st.MachineID))]} // as the server's Machines page prints it
		}
		return "", err
	}
	return r.Pass, nil
}

// CheckPass says who a pass names, when this computer's own team signed it
// for this link.
func (c *Controller) CheckPass(ctx context.Context, pass, link string) (teamapi.PassClaims, error) {
	cl, st, err := c.client(ctx)
	if err != nil {
		return teamapi.PassClaims{}, err
	}
	c.keys.mu.Lock()
	defer c.keys.mu.Unlock()
	if c.keys.server != st.Server || c.keys.key == "" || time.Since(c.keys.at) > passKeyFor {
		h, err := cl.Hello(ctx)
		if err != nil {
			return teamapi.PassClaims{}, err
		}
		if !Speaks(h, teamapi.FeaturePasses) || h.PassKey == "" {
			return teamapi.PassClaims{}, ErrNoPasses
		}
		c.keys.server, c.keys.key, c.keys.at = st.Server, h.PassKey, time.Now()
	}
	return teamapi.VerifyPass(c.keys.key, pass, link, time.Now())
}
