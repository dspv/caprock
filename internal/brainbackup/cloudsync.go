package brainbackup

// Cloud sync (2nd Brain Cloud, ADR-119 as amended 2026-11-30): every
// computer of the same 2nd Brain — the same recovery key, so the same
// account — uploads its changes sealed under that key and takes in the
// others', so two computers stay one brain even when they are never on at
// the same time. It adds to ADR-118's direct sync over the user's own link
// and changes nothing in it.
//
// What moves is ADR-118's own batch (store.ExportBrainChanges, the same
// scope: no Obsidian notes, no excluded or Personal folders), and what
// comes in is taken by store.ImportBrainBatch, so the merge rules are
// ADR-118's: memories match by uid, the newer content wins by changed_at,
// entities by name, edges keep the larger weight, a delete sticks. Each
// computer is a writer of its own segments only:
//
//	brain-sync/<account>/<brain id>/<from>-<through>
//
// a segment being its brain_changes after seq from, through seq through.
// The others read every segment past the cursor they keep for that brain
// (brain_sync_peers.received, ADR-118's cursor), in order. A segment from
// 0 is a full one: the server drops that computer's older segments, which
// keeps the log short; a computer compacts when it has compactAt.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"time"

	"github.com/dspv/caprock/internal/store"
)

// Cloud sync magics (seal.go).
const (
	magicSync = "CPBS"
	magicSub  = "CPBT"
)

// compactAt is how many of its own segments make a computer upload a
// full one instead of the next increment (a var for the tests).
var compactAt = 64

const (
	// segChanges is the most changes one segment carries; segsPerRound the
	// most segments one round uploads.
	segChanges   = 5000
	segsPerRound = 8
	// MaxSub is the sealed token's largest size.
	MaxSub = 64 << 10
)

var brainID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Segment is one computer's sealed changes as the server lists it.
type Segment struct {
	Device   string `json:"device"`
	From     int64  `json:"from"`
	Through  int64  `json:"through"`
	Size     int64  `json:"size"`
	Uploaded string `json:"uploaded"`
}

// SyncListing is GET /api/brain-sync/<account>.
type SyncListing struct {
	Segments []Segment `json:"segments"`
	Sub      *struct {
		Size     int64  `json:"size"`
		Uploaded string `json:"uploaded"`
	} `json:"sub"`
}

func (c *Client) syncURL(d Derived, path string) string {
	return c.api() + "/brain-sync/" + d.Account + path
}

func segPath(device string, from, through int64) string {
	return fmt.Sprintf("/%s/%d-%d", device, from, through)
}

// SyncList is every segment of the account and whether a sealed token is kept.
func (c *Client) SyncList(ctx context.Context, d Derived, sub string) (SyncListing, error) {
	var l SyncListing
	resp, err := c.send(ctx, d, sub, http.MethodGet, c.syncURL(d, ""), false, nil)
	if err != nil {
		return l, err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&l); err != nil {
		return l, fmt.Errorf("caprock.dev answered something unreadable: %w", err)
	}
	return l, nil
}

// SyncPut uploads one sealed segment.
func (c *Client) SyncPut(ctx context.Context, d Derived, sub, device string, from, through int64, file []byte) error {
	if len(file) > MaxFile {
		return fmt.Errorf("a sync segment of %d MB is more than the %d MB caprock.dev takes", len(file)>>20, MaxFile>>20)
	}
	resp, err := c.send(ctx, d, sub, http.MethodPut, c.syncURL(d, segPath(device, from, through)), true, file)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// SyncGet downloads one sealed segment.
func (c *Client) SyncGet(ctx context.Context, d Derived, sub, device string, from, through int64) ([]byte, error) {
	resp, err := c.send(ctx, d, sub, http.MethodGet, c.syncURL(d, segPath(device, from, through)), true, nil)
	if err != nil {
		return nil, err
	}
	return readFile(resp)
}

// SubPut keeps the sealed subscription token in the account.
func (c *Client) SubPut(ctx context.Context, d Derived, sub string, file []byte) error {
	resp, err := c.send(ctx, d, sub, http.MethodPut, c.syncURL(d, "/sub"), true, file)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// SubGet is the sealed subscription token, read with the account's auth
// alone: how a second computer of the same brain adopts the subscription.
func (c *Client) SubGet(ctx context.Context, d Derived) ([]byte, error) {
	resp, err := c.send(ctx, d, "", http.MethodGet, c.syncURL(d, "/sub"), true, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, MaxSub))
}

// segment is a sync segment's plaintext.
type segment struct {
	Format  int                  `json:"format"`
	Device  string               `json:"device"`
	Name    string               `json:"name,omitempty"`
	From    int64                `json:"from"`
	Through int64                `json:"through"`
	Batch   store.BrainSyncBatch `json:"batch"`
}

func segBind(device string, from, through int64) string {
	return "sync" + segPath(device, from, through)
}

func sealSegment(d Derived, sg segment) ([]byte, error) {
	b, err := json.Marshal(sg)
	if err != nil {
		return nil, err
	}
	return sealBytes(d, magicSync, segBind(sg.Device, sg.From, sg.Through), b)
}

func openSegment(d Derived, device string, from, through int64, file []byte) (segment, error) {
	var sg segment
	plain, err := openBytes(d, magicSync, segBind(device, from, through), file)
	if err != nil {
		return sg, err
	}
	if err := json.Unmarshal(plain, &sg); err != nil || sg.Format != 1 || sg.Device != device || sg.Through != through {
		return sg, ErrFormat
	}
	return sg, nil
}

func sealSub(d Derived, token string) ([]byte, error) {
	return sealBytes(d, magicSub, "sub", []byte(token))
}

func openSub(d Derived, file []byte) (string, error) {
	b, err := openBytes(d, magicSub, "sub", file)
	if err != nil {
		return "", err
	}
	if !Token.MatchString(string(b)) {
		return "", ErrFormat
	}
	return string(b), nil
}

// SyncResult is what one cloud round did.
type SyncResult struct {
	Pulled    int `json:"pulled"`    // segments taken in
	Pushed    int `json:"pushed"`    // segments uploaded
	Added     int `json:"added"`     // memories new here
	Updated   int `json:"updated"`   // memories changed here
	Deleted   int `json:"deleted"`   // memories deleted here
	Computers int `json:"computers"` // other computers in the account
}

var errNoSync = errors.New("cloud sync needs 2nd Brain Cloud and the backup's recovery key")

func (s *Service) name() string {
	if s.Name != nil {
		return s.Name()
	}
	h, _ := os.Hostname()
	return h
}

// SyncRound is one cloud sync round: take in the other computers' new
// segments, then upload this computer's changes since the last round.
func (s *Service) SyncRound(ctx context.Context) (SyncResult, error) {
	var res SyncResult
	st := s.load()
	if !st.On || st.Pending {
		return res, errNoSync
	}
	if s.ShareOn != nil && !s.ShareOn() {
		return res, nil // ADR-118's switch: nothing moves between computers
	}
	tok, ok := s.paid(ctx)
	if !ok {
		return res, errNoSync
	}
	k, has, err := s.key(ctx)
	if err != nil || !has {
		return res, errNoSync
	}
	s.work.Lock()
	defer s.work.Unlock()
	d := k.Derive()
	res, err = s.syncRound(ctx, d, tok)
	now := s.now().UnixMilli()
	_ = s.update(func(st *state) {
		st.Cloud.SyncAt, st.Cloud.Computers = now, res.Computers
		st.Cloud.SyncError = ""
		if err != nil {
			st.Cloud.SyncError = err.Error()
		}
	})
	if errors.Is(err, ErrNotSubscribed) {
		s.lapsed()
	}
	if res.Added+res.Updated+res.Deleted > 0 && s.Changed != nil {
		s.Changed()
	}
	return res, err
}

func (s *Service) syncRound(ctx context.Context, d Derived, tok string) (SyncResult, error) {
	var res SyncResult
	db := s.Store.DB()
	self, err := store.BrainSyncID(ctx, db)
	if err != nil {
		return res, err
	}
	l, err := s.Client.SyncList(ctx, d, tok)
	if err != nil {
		return res, err
	}
	by := map[string][]Segment{}
	for _, sg := range l.Segments {
		if brainID.MatchString(sg.Device) && sg.Through > sg.From && sg.From >= 0 {
			by[sg.Device] = append(by[sg.Device], sg)
		}
	}
	devices := make([]string, 0, len(by))
	for dev := range by {
		if dev != self {
			devices = append(devices, dev)
		}
	}
	sort.Strings(devices)
	res.Computers = len(devices)
	now := s.now().UnixMilli()

	// Pull: every other computer's segments past its cursor, in order.
	for _, dev := range devices {
		segs := by[dev]
		sort.Slice(segs, func(i, j int) bool { return segs[i].Through < segs[j].Through })
		peer, err := store.GetBrainSyncPeer(ctx, db, dev)
		if err != nil {
			return res, err
		}
		received := peer.Received
		// A brain made anew under the same id starts over.
		if newest := segs[len(segs)-1].Through; newest < received {
			received = 0
		}
		for _, sg := range segs {
			if sg.Through <= received {
				continue
			}
			file, err := s.Client.SyncGet(ctx, d, tok, dev, sg.From, sg.Through)
			if err != nil {
				return res, err
			}
			seg, err := openSegment(d, dev, sg.From, sg.Through, file)
			if err != nil {
				return res, fmt.Errorf("a sync segment from another computer does not open: %w", err)
			}
			b := seg.Batch
			b.Through = sg.Through
			got, err := s.Store.ImportBrainBatch(ctx, dev, b, now)
			if err != nil {
				return res, err
			}
			_ = store.NoteBrainSyncPeer(ctx, db, dev, seg.Name, "")
			res.Pulled++
			res.Added += got.Added
			res.Updated += got.Updated
			res.Deleted += got.Deleted
			received = sg.Through
		}
	}

	// Push: this brain's changes since the last segment it uploaded.
	st := s.load()
	pushed := st.Cloud.Pushed
	if st.Cloud.PushedFor != self {
		pushed = 0
	}
	mine := len(by[self])
	head, err := store.BrainChangesHead(ctx, db)
	if err != nil {
		return res, err
	}
	full := pushed == 0 || pushed > head || mine >= compactAt || (mine == 0 && st.Cloud.OwnSegs > 0)
	from := pushed
	if full {
		from = 0
	}
	var scope store.BrainSyncScope
	if s.Scope != nil {
		scope = s.Scope()
	}
	uploaded := false
	for i := 0; i < segsPerRound && from < head; i++ {
		b := store.BrainSyncBatch{Nodes: []store.BrainSyncNode{}, Through: from}
		for n := 0; n < segChanges; n += store.BrainSyncPage {
			page, err := store.ExportBrainChanges(ctx, db, b.Through, "", store.BrainSyncPage, scope)
			if err != nil {
				return res, err
			}
			b.Nodes = append(b.Nodes, page.Nodes...)
			b.Refs = append(b.Refs, page.Refs...)
			b.Edges = append(b.Edges, page.Edges...)
			b.Deleted = append(b.Deleted, page.Deleted...)
			if page.Through <= b.Through {
				break
			}
			b.Through = page.Through
			if !page.More {
				break
			}
		}
		if b.Through <= from {
			break
		}
		if !b.Empty() || full {
			file, err := sealSegment(d, segment{Format: 1, Device: self, Name: s.name(), From: from, Through: b.Through, Batch: b})
			if err != nil {
				return res, err
			}
			if err := s.Client.SyncPut(ctx, d, tok, self, from, b.Through, file); err != nil {
				return res, err
			}
			res.Pushed++
			uploaded = true
			if from == 0 {
				mine = 0
			}
			mine++
		}
		from, full = b.Through, false
		through := b.Through
		if err := s.update(func(st *state) { st.Cloud.Pushed, st.Cloud.PushedFor, st.Cloud.OwnSegs = through, self, mine }); err != nil {
			return res, err
		}
	}
	if !uploaded && mine != st.Cloud.OwnSegs {
		_ = s.update(func(st *state) { st.Cloud.OwnSegs = mine })
	}
	return res, nil
}

// lapsed is the server's 402: the subscription is no longer paid.
func (s *Service) lapsed() {
	_ = s.update(func(st *state) {
		if st.Cloud.Sub != nil {
			st.Cloud.Sub.Active = false
		}
		st.Cloud.CheckedAt = 0 // ask the site at the next tick
	})
}

// sealToken keeps this computer's paid token in the account, sealed under
// the recovery key, so the user's other computers adopt it.
func (s *Service) sealToken(ctx context.Context) error {
	tok, ok := s.paid(ctx)
	if !ok {
		return nil
	}
	k, has, err := s.key(ctx)
	if err != nil || !has {
		return err
	}
	st := s.load()
	if !st.On || st.Pending {
		return nil
	}
	d := k.Derive()
	if st.Cloud.SealedFor == SubHash(tok) && st.Cloud.SealedAcct == d.Account {
		return nil
	}
	file, err := sealSub(d, tok)
	if err != nil {
		return err
	}
	if err := s.Client.SubPut(ctx, d, tok, file); err != nil {
		return err
	}
	return s.update(func(st *state) { st.Cloud.SealedFor, st.Cloud.SealedAcct = SubHash(tok), d.Account })
}

// adoptEvery is how often a computer without a paid subscription looks for
// one sealed in its brain's account.
const adoptEvery = 6 * time.Hour

// adopt takes the subscription another computer of the same brain sealed
// in the account, when this one has none paid.
func (s *Service) adopt(ctx context.Context, d Derived, force bool) error {
	if s.SubSecret == nil {
		return nil
	}
	if _, ok := s.paid(ctx); ok {
		return nil
	}
	st := s.load()
	if !force && st.Cloud.AdoptAt > 0 && s.now().Sub(time.UnixMilli(st.Cloud.AdoptAt)) < adoptEvery {
		return nil
	}
	if st.Cloud.WaitingAt > 0 && s.now().Sub(time.UnixMilli(st.Cloud.WaitingAt)) < WaitFor {
		return nil // this computer's own payment is under way
	}
	now := s.now().UnixMilli()
	_ = s.update(func(st *state) { st.Cloud.AdoptAt = now })
	file, err := s.Client.SubGet(ctx, d)
	if errors.Is(err, ErrNoBackup) || errors.Is(err, ErrNotSubscribed) {
		return nil
	}
	if err != nil {
		return err
	}
	tok, err := openSub(d, file)
	if err != nil {
		return err
	}
	a, err := s.Client.CloudStatus(ctx, tok)
	if err != nil {
		return err
	}
	if a.Subscription == nil || !a.Subscription.Active {
		return nil
	}
	if err := s.SubSecret.Set(ctx, tok); err != nil {
		return err
	}
	if err := s.saveAnswer(a); err != nil {
		return err
	}
	// Already in the account: not put back.
	_ = s.update(func(st *state) { st.Cloud.SealedFor, st.Cloud.SealedAcct = SubHash(tok), d.Account })
	return nil
}

// adoptDue runs adopt with this computer's own key.
func (s *Service) adoptDue(ctx context.Context) {
	st := s.load()
	if !st.On || st.Pending {
		return
	}
	k, has, err := s.key(ctx)
	if err != nil || !has {
		return
	}
	if err := s.adopt(ctx, k.Derive(), false); err != nil && ctx.Err() == nil {
		s.log().Info("brain cloud: adopt", "err", err)
	}
}

// SyncNow runs one cloud round at once, for Settings.
func (s *Service) SyncNow(ctx context.Context) (SyncResult, error) {
	res, err := s.SyncRound(ctx)
	if errors.Is(err, errNoSync) {
		if _, ok := s.paid(ctx); !ok {
			return res, ErrNotSubscribed
		}
		return res, errors.New("cloud sync needs the backup on, with its recovery key saved")
	}
	return res, err
}
