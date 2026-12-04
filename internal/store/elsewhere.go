package store

import "context"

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
		 WHERE owned = 0 AND chat = 0 AND agent IN ('claude', '', 'codex', 'opencode', 'cursor', 'gemini')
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
