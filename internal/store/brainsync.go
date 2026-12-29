package store

// One 2nd Brain across the user's own linked computers (ADR-118;
// 03-contracts.md § 2nd Brain across computers). Every node carries a uid
// made once; brain_changes (migration 0102, kept by triggers) is the order
// things changed in, so another computer reads "what changed after seq N"
// and a computer that was offline for a week is sent exactly what it missed.
// Nothing here talks to a network: internal/brainsync carries the batches
// through the link the user made.

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"strings"
)

// MetaBrainSyncID is this brain's own id among the user's computers.
const MetaBrainSyncID = "brain_sync_id"

// BrainSyncPage is how many changes one batch carries at most.
const BrainSyncPage = 200

// BrainSyncNode is one node as it travels between computers: no local id,
// no event, run or vault — those mean nothing on another computer.
type BrainSyncNode struct {
	UID        string   `json:"uid"`
	Origin     string   `json:"origin,omitempty"`
	Kind       string   `json:"kind"`
	Title      string   `json:"title"`
	Summary    string   `json:"summary,omitempty"`
	Keywords   []string `json:"keywords,omitempty"`
	EntityType string   `json:"entity_type,omitempty"`
	Project    string   `json:"project,omitempty"`
	SessionID  string   `json:"session_id,omitempty"`
	SourceTs   int64    `json:"source_ts,omitempty"`
	Manual     bool     `json:"manual,omitempty"`
	Pinned     bool     `json:"pinned,omitempty"`
	CreatedAt  int64    `json:"created_at"`
	UpdatedAt  int64    `json:"updated_at"`
	// ChangedAt is when its content last changed, by the clock of the
	// computer that changed it: the newer of two versions wins.
	ChangedAt int64 `json:"changed_at"`
}

// BrainSyncEdge is an edge between two nodes named by uid.
type BrainSyncEdge struct {
	From   string  `json:"from"`
	To     string  `json:"to"`
	Kind   string  `json:"kind"`
	Weight float64 `json:"weight"`
}

// BrainSyncBatch is one page of a brain's changes after a cursor.
type BrainSyncBatch struct {
	Nodes []BrainSyncNode `json:"nodes"`
	// Refs are the entities the edges name that did not change themselves:
	// matched by name on the other side, so their uid there may differ.
	Refs    []BrainSyncNode `json:"refs,omitempty"`
	Edges   []BrainSyncEdge `json:"edges,omitempty"`
	Deleted []string        `json:"deleted,omitempty"`
	// Through is the sender's brain_changes seq this batch covers up to:
	// the receiver's cursor once it is taken in.
	Through int64 `json:"through"`
	// More says changes after Through are waiting.
	More bool `json:"more,omitempty"`
}

// Empty reports whether the batch carries nothing to apply.
func (b BrainSyncBatch) Empty() bool {
	return len(b.Nodes) == 0 && len(b.Refs) == 0 && len(b.Edges) == 0 && len(b.Deleted) == 0
}

// BrainSyncScope is what never leaves this computer: the folders excluded
// from 2nd Brain (by project, as ExcludedProjects names them) and the
// folders labelled Personal (ADR-091). Imported Obsidian notes never leave
// either.
type BrainSyncScope struct {
	ExcludeProjects []string
	PersonalDirs    []string
}

// BrainSyncPeer is another computer this brain shares with.
type BrainSyncPeer struct {
	Peer       string `json:"peer"`
	Name       string `json:"name"`
	Machine    string `json:"machine,omitempty"`
	Received   int64  `json:"received"`
	ReceivedAt int64  `json:"received_at,omitempty"`
	Memories   int    `json:"memories"`
	// Device is its id in devices.json, when it reaches this computer.
	Device string `json:"device,omitempty"`
	// Vouched is the 2nd Brain id of the home that said it shares with this
	// peer too; '' when none did.
	Vouched string `json:"vouched,omitempty"`
}

// BrainSyncID is this brain's id among the user's computers, made here on
// first use (migration 0102 leaves it out to stay deterministic).
func BrainSyncID(ctx context.Context, q Querier) (string, error) {
	var id string
	err := q.QueryRowContext(ctx, `SELECT v FROM meta WHERE k = ?`, MetaBrainSyncID).Scan(&id)
	if err == nil && id != "" {
		return id, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if _, err := q.ExecContext(ctx, `INSERT OR IGNORE INTO meta (k, v) VALUES (?, lower(hex(randomblob(16))))`, MetaBrainSyncID); err != nil {
		return "", err
	}
	err = q.QueryRowContext(ctx, `SELECT v FROM meta WHERE k = ?`, MetaBrainSyncID).Scan(&id)
	return id, err
}

// BrainChangesHead is the newest seq in brain_changes; 0 when empty.
func BrainChangesHead(ctx context.Context, q Querier) (int64, error) {
	var head int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) FROM brain_changes`).Scan(&head)
	return head, err
}

// GetBrainSyncPeer is what this brain knows of peer; a zero value with
// Peer set when nothing yet.
func GetBrainSyncPeer(ctx context.Context, q Querier, peer string) (BrainSyncPeer, error) {
	p := BrainSyncPeer{Peer: peer}
	err := q.QueryRowContext(ctx, `SELECT name, machine, received, received_at, memories, device, vouched FROM brain_sync_peers WHERE peer = ?`, peer).
		Scan(&p.Name, &p.Machine, &p.Received, &p.ReceivedAt, &p.Memories, &p.Device, &p.Vouched)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	return p, err
}

// ListBrainSyncPeers is every computer this brain has taken memories from
// or been told of, the most recently heard first.
func ListBrainSyncPeers(ctx context.Context, q Querier) ([]BrainSyncPeer, error) {
	rows, err := q.QueryContext(ctx, `SELECT peer, name, machine, received, received_at, memories, device, vouched FROM brain_sync_peers ORDER BY received_at DESC, peer`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BrainSyncPeer{}
	for rows.Next() {
		var p BrainSyncPeer
		if err := rows.Scan(&p.Peer, &p.Name, &p.Machine, &p.Received, &p.ReceivedAt, &p.Memories, &p.Device, &p.Vouched); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// NoteBrainSyncPeer records a peer's name and machine id, keeping its cursor.
func NoteBrainSyncPeer(ctx context.Context, q Querier, peer, name, machine string) error {
	if peer == "" {
		return nil
	}
	_, err := q.ExecContext(ctx, `INSERT INTO brain_sync_peers (peer, name, machine) VALUES (?, ?, ?)
		ON CONFLICT (peer) DO UPDATE SET
		  name = CASE WHEN excluded.name != '' THEN excluded.name ELSE name END,
		  machine = CASE WHEN excluded.machine != '' THEN excluded.machine ELSE machine END`, peer, name, machine)
	return err
}

// NoteBrainSyncCaller records a peer that reached this computer: its name
// and its id in devices.json, its cursor and its machine id kept.
func NoteBrainSyncCaller(ctx context.Context, q Querier, peer, name, device string) error {
	if peer == "" {
		return nil
	}
	_, err := q.ExecContext(ctx, `INSERT INTO brain_sync_peers (peer, name, device) VALUES (?, ?, ?)
		ON CONFLICT (peer) DO UPDATE SET
		  name = CASE WHEN excluded.name != '' THEN excluded.name ELSE name END,
		  device = CASE WHEN excluded.device != '' THEN excluded.device ELSE device END`, peer, name, device)
	return err
}

// SetBrainSyncVouched keeps the brains home says it shares with too: those
// named are marked, and what it named before and names no longer is not.
// A peer's machine id is kept with it, so a computer linked here too is
// known to be one the home shares with.
func (s *Store) SetBrainSyncVouched(ctx context.Context, home string, peers []BrainSyncPeer) error {
	return s.WithTx(ctx, func(q Querier) error {
		if _, err := q.ExecContext(ctx, `UPDATE brain_sync_peers SET vouched = '' WHERE vouched = ?`, home); err != nil {
			return err
		}
		for _, p := range peers {
			if _, err := q.ExecContext(ctx, `INSERT INTO brain_sync_peers (peer, name, machine, vouched) VALUES (?, ?, ?, ?)
				ON CONFLICT (peer) DO UPDATE SET vouched = excluded.vouched,
				  machine = CASE WHEN machine = '' THEN excluded.machine ELSE machine END`, p.Peer, p.Name, p.Machine, home); err != nil {
				return err
			}
		}
		return nil
	})
}

// BrainSharedWith reports whether this brain already exchanged with the
// computer machines.json lists as machine.
func BrainSharedWith(ctx context.Context, q Querier, machine string) (bool, error) {
	var yes bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM brain_sync_peers WHERE machine = ? AND received_at > 0)`, machine).Scan(&yes)
	return yes, err
}

// BrainVouchedFor reports whether the home that reaches this computer as
// device said it shares with machine too.
func BrainVouchedFor(ctx context.Context, q Querier, machine, device string) (bool, error) {
	if machine == "" || device == "" {
		return false, nil
	}
	var yes bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM brain_sync_peers p JOIN brain_sync_peers h ON h.peer = p.vouched
		WHERE p.machine = ? AND h.device = ?)`, machine, device).Scan(&yes)
	return yes, err
}

type brainSyncRow struct {
	node  BrainSyncNode
	id    int64
	vault bool
	// imported is a memory imported from outside Caprock (Omi, ADR-128):
	// it stays on this computer.
	imported bool
	session  string
}

func loadSyncNode(ctx context.Context, q Querier, id int64) (brainSyncRow, error) {
	var r brainSyncRow
	var kw string
	var vault sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT id, uid, origin, kind, title, summary, keywords, entity_type, project, session_id,
		source_ts, manual, pinned, created_at, updated_at, vault_id, imported_from != '' FROM brain_nodes WHERE id = ?`, id).
		Scan(&r.id, &r.node.UID, &r.node.Origin, &r.node.Kind, &r.node.Title, &r.node.Summary, &kw, &r.node.EntityType,
			&r.node.Project, &r.node.SessionID, &r.node.SourceTs, &r.node.Manual, &r.node.Pinned, &r.node.CreatedAt, &r.node.UpdatedAt, &vault, &r.imported)
	if err != nil {
		return r, err
	}
	r.node.Keywords = ParseBrainKeywords(kw)
	r.vault = vault.Valid
	r.session = r.node.SessionID
	return r, nil
}

func isBrainMemoryKind(k string) bool {
	return k == BrainIdea || k == BrainDecision || k == BrainFinding || k == BrainQuestion
}

// syncScope answers whether a node may leave this computer.
type syncScope struct {
	BrainSyncScope
	q    Querier
	cwds map[string]string
}

func (s *syncScope) allows(ctx context.Context, r brainSyncRow) bool {
	if r.vault || r.imported || r.node.Kind == BrainNote || !IsBrainKind(r.node.Kind) {
		return false
	}
	if IsBrainEntity(r.node.Kind) {
		return r.node.Kind != BrainProject || !slices.Contains(s.ExcludeProjects, r.node.Title)
	}
	if r.node.Project != "" && slices.Contains(s.ExcludeProjects, r.node.Project) {
		return false
	}
	if r.session == "" || len(s.PersonalDirs) == 0 || r.node.Origin != "" {
		// A memory from another computer was scoped by that computer.
		return true
	}
	cwd, ok := s.cwds[r.session]
	if !ok {
		_ = s.q.QueryRowContext(ctx, `SELECT COALESCE(cwd, '') FROM sessions WHERE session_id = ?`, r.session).Scan(&cwd)
		s.cwds[r.session] = cwd
	}
	return !underDirs(cwd, s.PersonalDirs)
}

func underDirs(dir string, roots []string) bool {
	if dir == "" {
		return false
	}
	dir = filepath.Clean(dir)
	for _, r := range roots {
		r = filepath.Clean(r)
		if dir == r || strings.HasPrefix(dir, r+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// ExportBrainChanges is the page of this brain's changes after seq after,
// leaving out what came from except (the computer it is going to) and what
// the scope keeps here. A cursor past this brain's newest change — a
// database made anew — starts again from the beginning.
func ExportBrainChanges(ctx context.Context, q Querier, after int64, except string, limit int, scope BrainSyncScope) (BrainSyncBatch, error) {
	if limit <= 0 || limit > BrainSyncPage {
		limit = BrainSyncPage
	}
	self, err := BrainSyncID(ctx, q)
	if err != nil {
		return BrainSyncBatch{}, err
	}
	head, err := BrainChangesHead(ctx, q)
	if err != nil {
		return BrainSyncBatch{}, err
	}
	if after > head {
		after = 0
	}
	b := BrainSyncBatch{Nodes: []BrainSyncNode{}, Through: after}
	type change struct {
		seq, node, at int64
		uid, src      string
		deleted       bool
	}
	rows, err := q.QueryContext(ctx, `SELECT seq, node_id, uid, deleted, at, src FROM brain_changes WHERE seq > ? ORDER BY seq LIMIT ?`, after, limit+1)
	if err != nil {
		return b, err
	}
	var changes []change
	for rows.Next() {
		var c change
		if err := rows.Scan(&c.seq, &c.node, &c.uid, &c.deleted, &c.at, &c.src); err != nil {
			rows.Close()
			return b, err
		}
		changes = append(changes, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return b, err
	}
	if len(changes) > limit {
		changes, b.More = changes[:limit], true
	}
	sc := &syncScope{BrainSyncScope: scope, q: q, cwds: map[string]string{}}
	inBatch := map[string]bool{}
	refOf := func(r brainSyncRow) {
		if r.node.Origin == "" {
			r.node.Origin = self
		}
		if !inBatch[r.node.UID] {
			inBatch[r.node.UID] = true
			b.Refs = append(b.Refs, r.node)
		}
	}
	for _, c := range changes {
		b.Through = c.seq
		if c.src != "" && c.src == except {
			continue
		}
		if c.deleted {
			b.Deleted = append(b.Deleted, c.uid)
			continue
		}
		r, err := loadSyncNode(ctx, q, c.node)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return b, err
		}
		if r.node.UID == "" || !sc.allows(ctx, r) {
			continue
		}
		r.node.ChangedAt = c.at
		if r.node.Origin == "" {
			r.node.Origin = self
		}
		if inBatch[r.node.UID] {
			// Sent as a ref already: move it into the nodes.
			b.Refs = slices.DeleteFunc(b.Refs, func(n BrainSyncNode) bool { return n.UID == r.node.UID })
		}
		inBatch[r.node.UID] = true
		b.Nodes = append(b.Nodes, r.node)
		edges, err := q.QueryContext(ctx, `SELECT src, dst, kind, weight FROM brain_edges WHERE src = ? UNION ALL
			SELECT src, dst, kind, weight FROM brain_edges WHERE dst = ? AND src != ?`, r.id, r.id, r.id)
		if err != nil {
			return b, err
		}
		type edge struct {
			src, dst int64
			kind     string
			w        float64
		}
		var es []edge
		for edges.Next() {
			var e edge
			if err := edges.Scan(&e.src, &e.dst, &e.kind, &e.w); err != nil {
				edges.Close()
				return b, err
			}
			es = append(es, e)
		}
		edges.Close()
		if err := edges.Err(); err != nil {
			return b, err
		}
		for _, e := range es {
			other := e.dst
			if other == r.id {
				other = e.src
			}
			o, err := loadSyncNode(ctx, q, other)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return b, err
			}
			if o.node.UID == "" || !sc.allows(ctx, o) {
				continue
			}
			if IsBrainEntity(o.node.Kind) {
				refOf(o)
			}
			from, to := r.node.UID, o.node.UID
			if e.src == other {
				from, to = o.node.UID, r.node.UID
			}
			b.Edges = append(b.Edges, BrainSyncEdge{From: from, To: to, Kind: e.kind, Weight: e.w})
		}
	}
	return b, nil
}

// BrainSyncImported is what taking a batch in did.
type BrainSyncImported struct {
	Added    int `json:"added"`
	Updated  int `json:"updated"`
	Deleted  int `json:"deleted"`
	Edges    int `json:"edges"`
	Received int64
}

// ImportBrainBatch takes in a batch from the computer whose 2nd Brain id is
// from, in one transaction, and moves that computer's cursor to the
// batch's Through. Taking the same batch in twice changes nothing: memories
// are matched by uid and the newer content wins, entities by name, edges
// keep the larger weight, and a memory deleted anywhere is never brought
// back.
func (s *Store) ImportBrainBatch(ctx context.Context, from string, b BrainSyncBatch, now int64) (BrainSyncImported, error) {
	return s.importBrainBatch(ctx, from, b, now, false)
}

// ImportHomeBatch is ImportBrainBatch for a reader taking in its home's
// batch: entities are kept as the home has them (BrainEntityIndex.Mirror),
// so both draw one picture. The first time it asks that home for everything
// again, once: what earlier versions took in was linked to whatever name
// here an alias led to. Taking a memory in twice adds nothing.
func (s *Store) ImportHomeBatch(ctx context.Context, home string, b BrainSyncBatch, now int64) (BrainSyncImported, error) {
	return s.importBrainBatch(ctx, home, b, now, true)
}

// MetaBrainMirrored is the home whose names this brain has kept since its
// first batch.
const MetaBrainMirrored = "brain_mirrored_home"

func (s *Store) importBrainBatch(ctx context.Context, from string, b BrainSyncBatch, now int64, mirror bool) (BrainSyncImported, error) {
	var out BrainSyncImported
	if from == "" {
		return out, brainInvalid("a batch needs the computer it came from")
	}
	err := s.WithTx(ctx, func(q Querier) error {
		self, err := BrainSyncID(ctx, q)
		if err != nil {
			return err
		}
		if from == self {
			return brainInvalid("a brain does not take in its own changes")
		}
		before, err := BrainChangesHead(ctx, q)
		if err != nil {
			return err
		}
		ids := map[string]int64{}
		applied := map[int64]int64{} // node id → the changed_at it now holds
		var ix *BrainEntityIndex
		entity := func(n BrainSyncNode) error {
			if !IsBrainEntity(n.Kind) || NormTitle(n.Title) == "" {
				return nil
			}
			var id int64
			if mirror {
				if ix == nil {
					if ix, err = LoadBrainEntityIndex(ctx, q); err != nil {
						return err
					}
				}
				h0, _ := BrainChangesHead(ctx, q)
				id, _, err = ix.Mirror(ctx, q, n, now)
				if err != nil {
					if errors.Is(err, ErrBrainInvalid) {
						return nil
					}
					return err
				}
				if h1, _ := BrainChangesHead(ctx, q); h1 > h0 {
					applied[id] = 0
				}
			} else if n.EntityType != "" && IsBrainEntityType(n.EntityType) {
				if ix == nil {
					if ix, err = LoadBrainEntityIndex(ctx, q); err != nil {
						return err
					}
				}
				h0, _ := BrainChangesHead(ctx, q)
				id, _, err = ix.Keep(ctx, q, BrainNamedEntity{Name: n.Title, Type: n.EntityType, Aliases: n.Keywords, What: n.Summary}, 0, now)
				if err != nil {
					if errors.Is(err, ErrBrainInvalid) {
						return nil
					}
					return err
				}
				if h1, _ := BrainChangesHead(ctx, q); h1 > h0 {
					applied[id] = 0
				}
			} else {
				var created bool
				var nn BrainNode
				nn, created, err = InsertBrainNode(ctx, q, BrainNode{Kind: n.Kind, Title: n.Title, Summary: n.Summary,
					Source: BrainSource{Project: n.Project}, Manual: n.Manual}, now)
				if err != nil {
					if errors.Is(err, ErrBrainInvalid) {
						return nil
					}
					return err
				}
				id = nn.ID
				if created {
					applied[id] = 0
				}
			}
			ids[n.UID] = id
			return nil
		}
		for _, n := range b.Refs {
			if err := entity(n); err != nil {
				return err
			}
		}
		for _, n := range b.Nodes {
			if IsBrainEntity(n.Kind) {
				if err := entity(n); err != nil {
					return err
				}
				continue
			}
			if !isBrainMemoryKind(n.Kind) || n.UID == "" {
				continue
			}
			var gone int
			if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM brain_changes WHERE uid = ? AND deleted = 1`, n.UID).Scan(&gone); err != nil {
				return err
			}
			if gone > 0 {
				continue
			}
			origin := n.Origin
			if origin == "" {
				origin = from
			}
			if origin == self {
				origin = ""
			}
			var id, at int64
			err := q.QueryRowContext(ctx, `SELECT n.id, COALESCE((SELECT MAX(c.at) FROM brain_changes c WHERE c.node_id = n.id AND c.deleted = 0), 0)
				FROM brain_nodes n WHERE n.uid = ? AND n.uid != ''`, n.UID).Scan(&id, &at)
			switch {
			case errors.Is(err, sql.ErrNoRows):
				nn, _, err := InsertBrainNode(ctx, q, BrainNode{Kind: n.Kind, Title: n.Title, Summary: n.Summary,
					Source: BrainSource{SessionID: n.SessionID, Ts: n.SourceTs, Project: n.Project},
					Manual: n.Manual, Pinned: n.Pinned, Keywords: n.Keywords}, now)
				if errors.Is(err, ErrBrainInvalid) {
					continue
				}
				if err != nil {
					return err
				}
				if _, err := q.ExecContext(ctx, `UPDATE brain_nodes SET uid = ?, origin = ?, created_at = ?, updated_at = ? WHERE id = ?`,
					n.UID, origin, n.CreatedAt, n.UpdatedAt, nn.ID); err != nil {
					return err
				}
				ids[n.UID], applied[nn.ID] = nn.ID, n.ChangedAt
				out.Added++
			case err != nil:
				return err
			default:
				ids[n.UID] = id
				if n.ChangedAt <= at {
					continue
				}
				if err := updateSyncedMemory(ctx, q, id, n); err != nil {
					if errors.Is(err, ErrBrainInvalid) {
						continue
					}
					return err
				}
				applied[id] = n.ChangedAt
				out.Updated++
			}
		}
		resolve := func(uid string) int64 {
			if id, ok := ids[uid]; ok {
				return id
			}
			var id int64
			if err := q.QueryRowContext(ctx, `SELECT id FROM brain_nodes WHERE uid = ? AND uid != ''`, uid).Scan(&id); err != nil {
				return 0
			}
			ids[uid] = id
			return id
		}
		for _, e := range b.Edges {
			src, dst := resolve(e.From), resolve(e.To)
			if src == 0 || dst == 0 || src == dst || !IsBrainEdgeKind(e.Kind) {
				continue
			}
			w := min(max(e.Weight, 1), BrainEdgeWeightMax)
			res, err := q.ExecContext(ctx, `INSERT INTO brain_edges (src, dst, kind, weight, created_at) VALUES (?, ?, ?, ?, ?)
				ON CONFLICT (src, dst, kind) DO UPDATE SET weight = excluded.weight WHERE excluded.weight > brain_edges.weight`,
				src, dst, e.Kind, w, now)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				out.Edges++
			}
		}
		for _, uid := range b.Deleted {
			if uid == "" {
				continue
			}
			var id int64
			err := q.QueryRowContext(ctx, `SELECT id FROM brain_nodes WHERE uid = ? AND uid != ''`, uid).Scan(&id)
			switch {
			case err == nil:
				if err := DeleteBrainNode(ctx, q, id); err != nil && !errors.Is(err, ErrBrainNotFound) {
					return err
				}
				out.Deleted++
			case errors.Is(err, sql.ErrNoRows):
				// Never here: keep the word, so a third computer cannot bring it back.
				if _, err := q.ExecContext(ctx, `INSERT INTO brain_changes (node_id, uid, deleted, at)
					SELECT 0, ?, 1, ? WHERE NOT EXISTS (SELECT 1 FROM brain_changes WHERE uid = ? AND deleted = 1)`, uid, now, uid); err != nil {
					return err
				}
			default:
				return err
			}
		}
		// What this batch changed came from there: never sent back to it.
		// A memory keeps the time its content changed where it was changed.
		for id, at := range applied {
			if at > 0 {
				if _, err := q.ExecContext(ctx, `UPDATE brain_changes SET at = ? WHERE node_id = ? AND deleted = 0 AND seq > ?`, at, id, before); err != nil {
					return err
				}
			}
			if _, err := q.ExecContext(ctx, `UPDATE brain_changes SET src = ? WHERE node_id = ? AND deleted = 0 AND seq > ?`, from, id, before); err != nil {
				return err
			}
		}
		if _, err := q.ExecContext(ctx, `UPDATE brain_changes SET src = ? WHERE deleted = 1 AND seq > ?`, from, before); err != nil {
			return err
		}
		var had int64
		if err := q.QueryRowContext(ctx, `SELECT COALESCE((SELECT received FROM brain_sync_peers WHERE peer = ?), 0)`, from).Scan(&had); err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO brain_sync_peers (peer, received, received_at, memories) VALUES (?, ?, ?, ?)
			ON CONFLICT (peer) DO UPDATE SET received = excluded.received, received_at = excluded.received_at,
			  memories = memories + excluded.memories`, from, b.Through, now, out.Added); err != nil {
			return err
		}
		out.Received = b.Through
		if !mirror {
			return nil
		}
		var home string
		if err := q.QueryRowContext(ctx, `SELECT COALESCE((SELECT v FROM meta WHERE k = ?), '')`, MetaBrainMirrored).Scan(&home); err != nil || home == from {
			return err
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO meta (k, v) VALUES (?, ?) ON CONFLICT (k) DO UPDATE SET v = excluded.v`, MetaBrainMirrored, from); err != nil {
			return err
		}
		if had == 0 {
			return nil // nothing was taken in before
		}
		_, err = q.ExecContext(ctx, `UPDATE brain_sync_peers SET received = 0 WHERE peer = ?`, from)
		out.Received = 0
		return err
	})
	return out, err
}

// updateSyncedMemory writes another computer's newer version of a memory.
func updateSyncedMemory(ctx context.Context, q Querier, id int64, n BrainSyncNode) error {
	title, summary, kw, _ := redactBrain(n.Title, n.Summary, n.Keywords)
	title = ClipRunes(strings.Join(strings.Fields(title), " "), BrainTitleRunes)
	summary = ClipRunes(summary, BrainSummaryRunes)
	kw = CleanBrainKeywords(kw)
	norm := NormTitle(title)
	if norm == "" {
		return brainInvalid("a memory needs a title")
	}
	_, err := q.ExecContext(ctx, `UPDATE brain_nodes SET kind = ?, title = ?, norm = ?, summary = ?, search = ?, keywords = ?,
		pinned = ?, project = ?, updated_at = ? WHERE id = ?`,
		n.Kind, title, norm, summary, BrainSearchDoc(title, summary, n.Project, kw...), kw.String(), n.Pinned, n.Project, n.UpdatedAt, id)
	return err
}
