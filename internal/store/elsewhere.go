package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// OtherAppName is the name another agent tool gave a session Caprock holds.
type OtherAppName struct {
	SessionID, Source, Name string
}

// CarryOtherAppNames carries each name into its session's own name, once,
// while the session has none; other_app_names remembers every carry, so a
// name the user clears or changes in Caprock is never put back. When the
// other app renames a session whose Caprock name is still the one carried,
// the new name follows. Returns how many sessions were named or renamed.
func CarryOtherAppNames(ctx context.Context, db *sql.DB, names []OtherAppName, now int64) (int, error) {
	if len(names) == 0 {
		return 0, nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	n := 0
	for _, o := range names {
		name := strings.TrimSpace(o.Name)
		if o.SessionID == "" || name == "" {
			continue
		}
		var prev string
		err := tx.QueryRowContext(ctx, `SELECT name FROM other_app_names WHERE session_id = ?`, o.SessionID).Scan(&prev)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			res, err := tx.ExecContext(ctx, `UPDATE sessions SET name = ? WHERE session_id = ? AND name = ''`, name, o.SessionID)
			if err != nil {
				return 0, err
			}
			carried := ""
			if k, _ := res.RowsAffected(); k > 0 {
				carried = name
				n++
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO other_app_names(session_id, source, name, carried_at) VALUES (?, ?, ?, ?)`,
				o.SessionID, o.Source, carried, now); err != nil {
				return 0, err
			}
		case err != nil:
			return 0, err
		case prev != "" && prev != name:
			res, err := tx.ExecContext(ctx, `UPDATE sessions SET name = ? WHERE session_id = ? AND name = ?`, name, o.SessionID, prev)
			if err != nil {
				return 0, err
			}
			if k, _ := res.RowsAffected(); k > 0 {
				n++
				if _, err := tx.ExecContext(ctx, `UPDATE other_app_names SET name = ?, source = ?, carried_at = ? WHERE session_id = ?`,
					name, o.Source, now, o.SessionID); err != nil {
					return 0, err
				}
			}
		}
	}
	return n, tx.Commit()
}

// ElsewhereRow is a session Caprock holds but did not start: what the card
// of sessions from other apps counts and lists (internal/otherapps).
type ElsewhereRow struct {
	SessionID      string
	NativeID       string
	Agent          string
	Cwd            string
	RepoPath       string
	Project        string
	Title          string
	Name           string
	Status         string
	TranscriptPath string
	LastEventAt    int64
}

// SessionsStartedElsewhere lists the sessions of the agents Caprock reads
// from their own files (Claude Code, Codex, OpenCode, Cursor, Gemini CLI)
// that Caprock did not start, newest first. Chats and imported
// conversations are not among them: those are Caprock's own or copies.
func SessionsStartedElsewhere(ctx context.Context, q Querier) ([]ElsewhereRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT session_id, native_id, agent, COALESCE(cwd, ''), COALESCE(repo_path, ''), COALESCE(project, ''),
		       title, name, status, COALESCE(transcript_path, ''), COALESCE(last_event_at, 0)
		  FROM sessions
		 WHERE owned = 0 AND chat = 0 AND agent IN ('claude', '', 'codex', 'opencode', 'cursor', 'gemini', 'antigravity')
		 ORDER BY last_event_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ElsewhereRow
	for rows.Next() {
		var r ElsewhereRow
		if err := rows.Scan(&r.SessionID, &r.NativeID, &r.Agent, &r.Cwd, &r.RepoPath, &r.Project,
			&r.Title, &r.Name, &r.Status, &r.TranscriptPath, &r.LastEventAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
