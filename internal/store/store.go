// Package store owns the SQLite database: opening, migrating, and every query.
// Nothing else in Caprock issues SQL. Pure Go driver (modernc.org/sqlite), no CGO
// — see ADR-012.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Meta keys.
const (
	MetaSchemaVersion = "schema_version"
	// MetaTranscriptSchema records the parser version that wrote the events, so
	// a bump can trigger a one-time re-derivation of affected payloads.
	MetaTranscriptSchema = "transcript_schema_version"
	MetaPricingVersion   = "pricing_version"
	// MetaToolLinkBackfilled marks the one-time recovery of the tool→turn
	// linkage from the transcripts (ingest.BackfillToolMessageIDs). It lives in
	// the daemon rather than the store because it needs the transcript files.
	//
	// It is the marker for the ORIGINAL, path-only pass and is now only read as
	// history: a database that finished that pass still has every pathless call
	// unlinked, so it must not be taken to mean the linkage is complete.
	MetaToolLinkBackfilled = "tool_link_backfilled"
	// MetaToolLinkCursor is the resume point of the widened backfill (OQ-10):
	// the highest event id already examined. A separate key from
	// MetaToolLinkBackfilled because the narrow pass set that one to "1" on
	// databases where 53293 pathless rows were never even looked at — reusing
	// it would skip exactly the machines the widening is for. Absent ⇒ start at
	// 0; the sentinel below ⇒ finished.
	MetaToolLinkCursor = "tool_link_cursor"
	// MetaCodexDailyRebuilt marks that daily_stats' Codex rows were rebuilt
	// from events once — migrations 0022 and 0023 re-imported every Codex
	// event without taking the first import back out of daily_stats.
	MetaCodexDailyRebuilt = "codex_daily_rebuilt"
	// MetaCodexSeen remembers which Codex transcripts have been read (path,
	// modification time, size, session), so a restart reads only what changed.
	MetaCodexSeen = "codex_seen"
	// MetaCodexTextBackfilled marks that the Codex turns imported before the
	// importer read assistant prose have been given it from their transcripts
	// once (codex.Ingester.backfillText).
	MetaCodexTextBackfilled = "codex_text_backfilled"
	// MetaCodexChatBackfilled marks that the Codex transcripts read before
	// prompts and tool results were stored have been read once more for both
	// (codex.backfillChat).
	MetaCodexChatBackfilled = "codex_chat_backfilled"
	// MetaCodexSplitRepaired marks that the Codex rows earlier versions stored
	// wrongly have been repaired from the transcripts once: threads imported
	// from another agent removed, and subagent turns moved off the parent's
	// line-number keys (codex.Ingester.repairSplit).
	MetaCodexSplitRepaired = "codex_split_repaired"
	// MetaSessionModelRepaired marks that sessions.model was recomputed once
	// from each session's latest main-thread turn: earlier versions let a
	// subagent's turn overwrite it (rollup.RepairSessionModels).
	MetaSessionModelRepaired = "session_model_repaired"
	// MetaForkedTurnsRepaired marks that the assistant turns a fork's
	// transcript copied from its parent have had their usage and cost taken
	// back out once: earlier versions priced every copy again
	// (rollup.RepairForkedTurns).
	MetaForkedTurnsRepaired = "forked_turns_repaired"
	// MetaDeepseekInjectedRemoved marks that the prompts earlier versions
	// stored for DeepSeek Harness's own `user/message` records (instructions,
	// runtime context) have been deleted once, verified against the
	// transcripts (deepseek.Ingester.removeInjected).
	MetaDeepseekInjectedRemoved = "deepseek_injected_removed"
	// MetaReportWeek is the ISO week of the last weekly report that was sent,
	// as "2026-W36". It lives here rather than in memory because an in-memory
	// marker sends a second copy of the message after every restart — the bug
	// cap.Guard.firedOn has, tolerable for a cap and not for a message someone
	// receives on their phone.
	MetaReportWeek = "report_week"
	// MetaReportLastError is why the last weekly send failed, empty when it did
	// not. Stored rather than held in memory for the same reason the week is:
	// the person who configured a bot is waiting for a message, not watching a
	// settings screen, and an error that vanishes on the next restart takes the
	// only evidence of a silent failure with it. "chat not found" a week later
	// is still the answer.
	MetaReportLastError = "report_last_error"
	// MetaAliveAt is the daemon's heartbeat, unix ms as a string, written every
	// minute. Read once at start, before the first write, it is when the
	// previous run stopped — to the minute, whether it stopped cleanly or the
	// machine went down under it.
	MetaAliveAt = "daemon_alive_at"
	// MetaInterrupted is the sessions that were still running when the daemon
	// last stopped and were gone when it started again, as JSON
	// {"stopped_at": ms, "ids": [...]} (FB-038).
	MetaInterrupted = "interrupted"
	// MetaReportLastSent is when a report last went out, unix ms as a string.
	MetaReportLastSent = "report_last_sent"
	// MetaMorningDay is the local date ("2026-11-05") of the last day the
	// Morning summary went (ADR-092), written before the send so a restart
	// or a failing network never sends a second one that day.
	// MetaMorningLastSent is when one last went out, unix ms as a string —
	// where the next one's "since the last summary" starts — and
	// MetaMorningLastError why the last send failed, empty when it did not.
	MetaMorningDay       = "morning_day"
	MetaMorningLastSent  = "morning_last_sent"
	MetaMorningLastError = "morning_last_error"
	// MetaEmptyTextRepairPending is "1" while assistant turns stored before
	// parser v4 still wait to have their prose read back from the transcripts
	// (ingest.RepairEmptyAssistantText). Set when a start finds an older
	// parser version, cleared when the repair has run, so a daemon stopped
	// mid-repair runs it again.
	MetaEmptyTextRepairPending = "empty_text_repair_pending"
	// MetaCompactBackfillPending is "1" while the compaction boundaries in
	// transcripts read before parser v5 still wait to be added
	// (ingest.BackfillCompactions); cleared once that has run.
	MetaCompactBackfillPending = "compact_backfill_pending"
	// MetaPRsBackfilled is "1" once session_prs holds the pull requests of the
	// events stored before migration 0035.
	MetaPRsBackfilled = "session_prs_backfilled"
	// MetaBranchesBackfilled is "1" once session_branches holds the pushes of
	// the events stored before migration 0084.
	MetaBranchesBackfilled = "session_branches_backfilled"
	// MetaCursorParityRepaired is "1" once the editor chats Cursor's reader
	// stored before it read the billed model, the context reading and the
	// tool results were read again (cursor.Ingester's repair).
	MetaCursorParityRepaired = "cursor_parity_repaired"
	// MetaCursorParity2Repaired is "1" once the editor chats stored before
	// the reader recorded compactions, turn ends, legacy chats, MCP names,
	// fixed relative paths, modes and decisions were read again.
	MetaCursorParity2Repaired = "cursor_parity2_repaired"
	// MetaCursorContextPctRepaired is "1" once the editor chats stored
	// before the reader kept Cursor's context reading as a share of the
	// window (`context_pct`) were read again for it.
	MetaCursorContextPctRepaired = "cursor_context_pct_repaired"
	// MetaGeminiTokensRepaired is "1" once the Gemini turns stored while a
	// prompt's cached part was counted twice were recounted
	// (gemini.RepairTokens).
	MetaGeminiTokensRepaired = "gemini_tokens_repaired"
	// MetaCodexCacheWritesRepaired is "1" once the Codex turns stored while a
	// prompt's cache writes were counted twice were recounted
	// (codex.RepairCacheWrites).
	MetaCodexCacheWritesRepaired = "codex_cache_writes_repaired"
	// ToolLinkDone is the MetaToolLinkCursor value meaning "no rows left".
	// A cursor alone cannot say so: the pass ends by reading a short batch, and
	// new unlinked rows never appear behind the cursor.
	ToolLinkDone = "done"
	// metaTouchBackfilled marks migration 0012's Go-side backfill as finished.
	// It is needed because a tool call that named no path keeps touch_dir NULL
	// forever, so the rows themselves cannot say whether the pass has run.
	metaTouchBackfilled = "touch_backfilled"
	// metaInnerToolBackfilled marks migration 0038's Go-side backfill as
	// finished.
	metaInnerToolBackfilled = "inner_tool_backfilled"
)

// JournalSizeLimit is the size, in bytes, the WAL is truncated to after a
// checkpoint (PRAGMA journal_size_limit). See Open.
const JournalSizeLimit = 64 << 20

// maxOpenConns bounds the pool. Loopback traffic is one dashboard plus the
// ingest path, so this is about removing a queue rather than scaling out; a
// small number keeps file descriptors and memory predictable.
const maxOpenConns = 8

// Store wraps the database handle.
type Store struct {
	db        *sql.DB
	log       *slog.Logger
	path      string
	onUpgrade func() (done func())
	moving    atomic.Bool // events_legacy holds rows (move.go)
}

// Open opens (creating if needed) the SQLite database at path and applies pending
// migrations. Use ":memory:" for tests.
// memSeq names in-memory databases uniquely; see the ":memory:" branch in Open.
var memSeq atomic.Int64

func Open(ctx context.Context, path string, log *slog.Logger, opts ...Option) (*Store, error) {
	if log == nil {
		log = slog.Default()
	}
	var dsn string
	if path == ":memory:" {
		// A bare ":memory:" gives every pooled connection its own empty
		// database, so a second connection sees no tables — which surfaces as
		// "no such table" the moment anything runs concurrently, and reads
		// exactly like a product bug. cache=shared fixes that, but a shared
		// *unnamed* database is shared process-wide, so parallel tests would
		// see each other's rows. A unique name per Open gives each caller one
		// database that its own pool shares and nobody else can reach.
		dsn = fmt.Sprintf("file:memdb%d?mode=memory&cache=shared&_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)",
			memSeq.Add(1))
	} else {
		// A database a newer Caprock migrated is refused before this open
		// sets a pragma, runs a migration or a backfill (ADR-082). It is read
		// through a separate read-only connection because the DSN below
		// writes on its own: journal_mode(WAL) rewrites the header of a
		// database that is not in WAL yet.
		if err := CheckSchema(ctx, path); err != nil {
			var newer *SchemaTooNewError
			if errors.As(err, &newer) {
				return nil, err
			}
			// Anything else (not a database, a lock) is the open's below to
			// report, as it was before the check existed.
			log.Debug("schema check before open failed", "component", "store", "err", err)
		}
		// _pragma is modernc's DSN syntax. WAL lets the UI read while ingest writes;
		// busy_timeout avoids SQLITE_BUSY under the (rare) concurrent writer.
		// cache_size is negative to mean kibibytes rather than pages: 4 MiB,
		// against SQLite's 2 MiB default.
		//
		// The default is sized for a small database, and this one is not: the
		// owner's is 600 MB after three months, and the aggregates behind
		// /v1/history scan the whole events table. With 2 MiB of page cache
		// every scan re-reads from disk — the same query measured 0.02s in the
		// sqlite3 CLI and 0.55s through this connection, and the difference was
		// pages, not SQL.
		//
		// It was 64 MiB, chosen before mmap_size (below) covered the whole
		// file; since then reads come through the map and the page cache holds
		// little but written pages. But the same figure is also how much a
		// sort or GROUP BY may hold in memory before it spills, per
		// connection, and the pool has eight: in memory SQLite allocates
		// itself, outside Go's heap, which it did not hand back. After a day
		// the owner's daemon had a 440 MB footprint with 12 MB of Go heap in
		// use (2026-10-10). 16 MiB kept every measured endpoint as fast and
		// capped the pool at a quarter of that.
		//
		// It is 4 MiB since 2026-11-24. Startup's jobs (repairs, backfills,
		// the all-history parts scan) fill every connection's cache in the
		// first 30 s, and SQLite's allocator keeps what it freed up to that
		// high-water mark: on a stand at the owner's scale (1.18M events,
		// 2.8 GB, four tabs open, agents working) the daemon settled at 518
		// MB of footprint, 366 MB of it SQLite's. At 4 MiB the same stand
		// settled at 276 MB (100 MB SQLite), every timed endpoint as fast
		// warm and cold, CPU 10.2% → 10.7% of a core (2026-11-24,
		// .ai/10-infrastructure.md § Profiling the daemon).
		//
		// The size is a ceiling, not an allocation: SQLite grows into it only
		// as pages are touched, so a small database still costs a small process.
		//
		// The page cache is not enough on its own, because it does not survive
		// a write. Under WAL a connection that sees another one has committed
		// throws its whole page cache away at the start of its next read, and
		// ingest commits several times a second while anyone is working — so
		// on a live machine every dashboard read started cold, and each of the
		// pool's connections paid that separately. mmap_size is what makes a
		// cold start cheap: mapped pages are read straight out of the OS page
		// cache, which survives commits and is shared by every connection. It
		// used to be 256 MiB against a 1 GB database, so three quarters of
		// every scan still went through read() into a freshly emptied cache:
		// /v1/stats/summary?range=today measured 587ms on a connection's first
		// read after a commit and 39ms with the whole file mapped (2026-10-04,
		// the owner's 1 GB database). 2147418112 is the driver's
		// SQLITE_MAX_MMAP_SIZE; asking for more is clamped to it. It reserves
		// address space, not memory: mapped pages are the OS's clean file
		// cache, and SQLite maps no more than the file's size.
		//
		// _txlock=immediate makes every transaction BEGIN IMMEDIATE, which
		// takes the write lock up front and waits for it under busy_timeout.
		// A plain BEGIN starts as a reader, and a reader that later writes
		// cannot wait: SQLite fails the upgrade at once with SQLITE_BUSY
		// rather than risk a deadlock, or with SQLITE_BUSY_SNAPSHOT (517) when
		// another writer committed since it began. The recorder's transaction
		// reads before it writes (TurnPaidElsewhere, then the insert), so with
		// the tailer, the hook path and the rollup jobs all writing it lost
		// that race ~400 times an hour on the owner's machine, and busy_timeout
		// never got a chance to help. Every transaction in the daemon writes,
		// so none of them pays for taking the lock early.
		//
		// journal_size_limit is what the WAL file is cut back to after a
		// checkpoint. Without one the -wal file keeps the size of the largest
		// transaction it ever held: a backfill or a prune that wrote a few
		// hundred megabytes left a WAL that size on disk for good. 64 MiB is
		// far above what ordinary ingest needs between checkpoints, so it
		// costs nothing until a big transaction, and then it gives the space
		// back.
		//
		// auto_vacuum(INCREMENTAL) comes first, before anything writes the
		// file: on a new database it takes effect with the first table, so
		// the file can give free pages back to the disk a few at a time
		// (vacuum.go). On an existing one it changes nothing until the one
		// VACUUM the daemon runs while idle (daemon/compact.go).
		dsn = "file:" + path + "?_txlock=immediate&_pragma=auto_vacuum(INCREMENTAL)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_pragma=cache_size(-4096)&_pragma=mmap_size(2147418112)&_pragma=journal_size_limit(" + strconv.Itoa(JournalSizeLimit) + ")"
	}
	// Every statement is timed, and one slower than SlowQuery is logged with
	// its caller (slowlog.go).
	db := openTimed(dsn, log)
	// SQLite allows one writer but any number of concurrent readers under WAL,
	// which is why WAL is on. Capping the pool at one connection threw that
	// away: every dashboard read queued behind ingest, so an endpoint whose
	// queries take 150ms was answering in 400-780ms, varying with how busy the
	// tailer happened to be.
	//
	// Reads now get their own connections. Writes still serialize, because the
	// recorder is the single write path and busy_timeout covers the rest.
	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxOpenConns)
	// Idle connections are kept, not reaped.
	//
	// Each connection carries its own SQLite page cache, and a fresh one is
	// cold: the same aggregate measured 378ms on a connection's first use and
	// 26ms on its second, against a 600 MB database. Retiring idle connections
	// after five minutes meant the dashboard paid that first-use cost again
	// and again — the main screen polls /v1/history from three components at
	// once, so three cold connections turned a 40ms answer into a second.
	//
	// There is no remote server to hold connections open against and no
	// credential to expire; the pool is bounded at maxOpenConns, so keeping
	// them costs a fixed handful of file descriptors and the page cache we
	// wanted anyway.
	db.SetConnMaxIdleTime(0)
	s := &Store{db: db, log: log, path: path}
	for _, o := range opts {
		o(s)
	}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		var newer *SchemaTooNewError
		if errors.As(err, &newer) && path != ":memory:" {
			newer.Path = path
		}
		return nil, err
	}
	if err := s.checkMove(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("events left to move: %w", err)
	}
	// The database holds prompts and responses in cleartext. Tighten it (and
	// the WAL/shm siblings SQLite just created) to 0600 — on POSIX the default
	// umask leaves a fresh database 0644, readable by every other account on
	// the machine, while config.json beside it has always been 0600. Done
	// after migrate so the files exist; done on every open so a database
	// created before this, and siblings SQLite recreates, are fixed too.
	if err := secureDBFiles(path); err != nil {
		// A filesystem that refuses chmod (a share, a container volume) must
		// not stop the daemon from opening its own database — but the user
		// should know their history is readable.
		s.log.Warn("could not restrict database file permissions; other local accounts may be able to read your session history",
			"component", "store", "path", path, "err", err)
	}
	// Repository grouping needs the filesystem to resolve a root, which SQL
	// cannot do, so migration 0011's backfill lives here. It is idempotent and
	// touches only rows the migration left NULL, so a normal open does one
	// cheap query and stops.
	if err := s.backfillRepo(ctx); err != nil {
		// A failed backfill leaves old labels in place — degraded, not broken —
		// and must never stop the daemon from opening its own database.
		s.log.Warn("repository backfill incomplete; some projects keep their old labels",
			"component", "store", "err", err)
	}
	// Migration 0056's search column is Unicode-folded in Go (brainsearch.go).
	if err := s.backfillBrainSearch(ctx); err != nil {
		s.log.Warn("Second Brain search backfill incomplete; older memories may not be found by search",
			"component", "store", "err", err)
	}
	if !s.Moving() {
		s.backfillEvents(ctx)
	}
	// Migration 0070's fields are filled in the background
	// (Store.FillToolFields); Open only marks what is pending.
	if err := s.markToolFieldsPending(ctx); err != nil {
		s.log.Warn("could not mark older tool calls for tool_fields; the Tools screen may show them as not recorded until the next start",
			"component", "store", "err", err)
	}
	return s, nil
}

// backfillEvents fills the columns of events derived in Go. Each marks itself
// done, so it waits for a move to end (moveDone): over the newest rows alone
// it would mark the rest done unread.
func (s *Store) backfillEvents(ctx context.Context) {
	// Migration 0012's touch_dir is derived in Go: the dirname has to be cut
	// with the SAME path normalization the ingest path uses, and SQLite has
	// no `reverse` to do it with.
	if err := s.backfillTouch(ctx); err != nil {
		// Degraded means "some historical turns report as unattributed", which
		// is an honest answer, not a wrong one.
		s.log.Warn("touch backfill incomplete; some historical spend reports as unattributed",
			"component", "store", "err", err)
	}
	if err := s.backfillInnerTool(ctx); err != nil {
		s.log.Warn("inner tool backfill incomplete; some Codex edits still count as commands",
			"component", "store", "err", err)
	}
}

// backfillInnerTool fills events.inner_tool (migration 0038) for Codex `exec`
// calls stored before it existed, from the script already in their payload.
// innerTool never returns "" for an `exec` call, so a NULL row is one not yet
// read and an interrupted pass resumes by itself. The marker is what keeps a
// finished pass off every later open: finding no NULL row costs ~110 ms on the
// owner's database, because no index leads on `tool`.
func (s *Store) backfillInnerTool(ctx context.Context) error {
	if done, err := s.GetMeta(ctx, metaInnerToolBackfilled); err == nil && done == "1" {
		return nil
	}
	const batch = 5000
	for {
		rows, err := s.db.QueryContext(ctx,
			`SELECT id, `+ZPayload+` FROM events
			  WHERE kind = 'tool.pre' AND tool = 'exec' AND inner_tool IS NULL
			  LIMIT ?`, batch)
		if err != nil {
			return err
		}
		type row struct {
			id    int64
			inner string
		}
		var pending []row
		for rows.Next() {
			var r row
			var payload []byte
			if err := rows.Scan(&r.id, &payload); err != nil {
				_ = rows.Close()
				return err
			}
			r.inner = innerTool("exec", payload)
			pending = append(pending, r)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if len(pending) == 0 {
			break
		}
		err = s.WithTx(ctx, func(q Querier) error {
			for _, r := range pending {
				if _, err := q.ExecContext(ctx,
					`UPDATE events SET inner_tool = ? WHERE id = ?`, r.inner, r.id); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if len(pending) < batch {
			break
		}
	}
	return s.SetMeta(ctx, metaInnerToolBackfilled, "1")
}

// backfillTouch fills events.touch_dir for tool.pre rows written before
// per-directory attribution existed.
//
// The fact is already in the row — tool.pre has always stored
// `tool_input.file_path` — so this re-reads payloads rather than transcripts
// and needs no filesystem. It is idempotent: only rows whose touch_dir is still
// NULL are considered, and a row whose tool named no path is left NULL
// permanently (the vast majority: Bash alone is half of all tool calls).
//
// Rows are processed in id batches so a large historical database does not hold
// one transaction open over hundreds of thousands of rows.
func (s *Store) backfillTouch(ctx context.Context) error {
	done, err := s.GetMeta(ctx, metaTouchBackfilled)
	if err == nil && done == "1" {
		return nil
	}
	const batch = 5000
	var lastID int64
	for {
		rows, err := s.db.QueryContext(ctx,
			`SELECT id, `+ZPayload+` FROM events
			  WHERE kind = 'tool.pre' AND touch_dir IS NULL AND id > ?
			  ORDER BY id LIMIT ?`, lastID, batch)
		if err != nil {
			return err
		}
		type row struct {
			id  int64
			dir string
		}
		var pending []row
		var seen int
		for rows.Next() {
			var id int64
			var payload []byte
			if err := rows.Scan(&id, &payload); err != nil {
				_ = rows.Close()
				return err
			}
			seen++
			lastID = id
			if d := TouchDir(payload); d != "" {
				pending = append(pending, row{id, d})
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if len(pending) > 0 {
			err = s.WithTx(ctx, func(q Querier) error {
				for _, r := range pending {
					if _, err := q.ExecContext(ctx,
						`UPDATE events SET touch_dir = ? WHERE id = ?`, r.dir, r.id); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		if seen < batch {
			break
		}
	}
	// A row with no path stays NULL forever, so "still NULL" cannot be the
	// resume signal — without this marker every open would rescan every
	// pathless tool call (half the table) to discover there is nothing to do.
	return s.SetMeta(ctx, metaTouchBackfilled, "1")
}

// backfillRepo fills repo_root/repo_path (and re-derives project) for sessions
// written before repository grouping existed.
//
// Historical rows are the reason the resolution is stored rather than derived
// on read: their directories may already be gone, so this records the best
// answer available now — a real root while the directory exists, a stable
// path-derived label when it does not — instead of letting a label change every
// time a scratchpad is cleaned up.
func (s *Store) backfillRepo(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx,
		`SELECT session_id, COALESCE(cwd,'') FROM sessions WHERE repo_root IS NULL`)
	if err != nil {
		return err
	}
	type row struct{ id, cwd string }
	var pending []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.cwd); err != nil {
			_ = rows.Close()
			return err
		}
		pending = append(pending, r)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(pending) == 0 {
		return nil
	}
	err = s.WithTx(ctx, func(q Querier) error {
		for _, r := range pending {
			info := RepoFromCwd(r.cwd)
			if _, err := q.ExecContext(ctx,
				`UPDATE sessions SET repo_root = ?, repo_path = ?,
				 project = CASE WHEN ? != '' THEN ? ELSE project END
				 WHERE session_id = ?`,
				info.Root, info.Path, info.Repo, info.Repo, r.id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.log.Info("repository grouping backfilled", "component", "store", "sessions", len(pending))
	return nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// DB exposes the raw handle for packages that need transactions (rollup).
func (s *Store) DB() *sql.DB { return s.db }

// SchemaVersion returns the applied schema version (0 = empty database).
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	v, err := s.GetMeta(ctx, MetaSchemaVersion)
	if err != nil {
		return 0, err
	}
	if v == "" {
		return 0, nil
	}
	return strconv.Atoi(v)
}

// GetMeta reads a meta value; "" when absent.
func (s *Store) GetMeta(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT v FROM meta WHERE k = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		// A brand-new database has no meta table yet.
		if strings.Contains(err.Error(), "no such table") {
			return "", nil
		}
		return "", err
	}
	return v, nil
}

// SetMeta upserts a meta value.
func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO meta(k, v) VALUES(?, ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v`, key, value)
	return err
}

type migration struct {
	version int
	name    string
	sql     string
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		prefix, _, ok := strings.Cut(name, "_")
		if !ok {
			return nil, fmt.Errorf("migration %q: expected NNNN_name.sql", name)
		}
		v, err := strconv.Atoi(prefix)
		if err != nil {
			return nil, fmt.Errorf("migration %q: bad version prefix: %w", name, err)
		}
		b, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: name, sql: string(b)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	for i, m := range out {
		if m.version != i+1 {
			return nil, fmt.Errorf("migrations are not sequential: %s has version %d, expected %d", m.name, m.version, i+1)
		}
	}
	return out, nil
}

// migrate applies embedded migrations sequentially, gated by meta.schema_version.
// Each migration runs in its own transaction; a failure leaves the database at the
// last fully-applied version.
func (s *Store) migrate(ctx context.Context) error {
	migs, err := loadMigrations()
	if err != nil {
		return err
	}
	current, err := s.SchemaVersion(ctx)
	if err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	// The second line behind CheckSchema: a database migrated past this
	// binary between that check and this read, or an in-memory one. Before
	// this, the loop below skipped every migration and Open went on to run
	// its backfills against tables of an unknown shape.
	if latest := migs[len(migs)-1].version; current > latest {
		return &SchemaTooNewError{Database: current, Binary: latest}
	}
	if v := backupDue(migs, current); v > 0 && s.path != ":memory:" {
		if s.onUpgrade != nil {
			defer s.onUpgrade()()
		}
		s.backup(ctx, v)
	}
	for _, m := range migs {
		if m.version <= current {
			continue
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %s: %w", m.name, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO meta(k, v) VALUES(?, ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v`,
			MetaSchemaVersion, strconv.Itoa(m.version)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %s: %w", m.name, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		s.log.Info("migration applied", "component", "store", "migration", m.name)
	}
	return nil
}

// nowMs is overridable in tests.
var nowMs = func() int64 { return time.Now().UnixMilli() }
