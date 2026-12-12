package store

import "context"

// BrainVersion is what 2nd Brain's counted status is kept by
// (brain.Engine.Status): it moves when a read, mark or batch is recorded
// (brain_runs), when a memory or link is added, changed or removed
// (brain_changes, kept by its triggers), when a prompt is brought memories
// (brain_injections), when a session starts (sessions), and when a session
// is handed memories (idx_sessions_handoff_brain). Each is one seek to the
// end of an index; no table is walked.
type BrainVersion [5]int64

// ReadBrainVersion reads the version.
func ReadBrainVersion(ctx context.Context, q Querier) (BrainVersion, error) {
	var v BrainVersion
	err := q.QueryRowContext(ctx, `SELECT
		COALESCE((SELECT MAX(id) FROM brain_runs), 0),
		COALESCE((SELECT MAX(seq) FROM brain_changes), 0),
		COALESCE((SELECT MAX(id) FROM brain_injections), 0),
		COALESCE((SELECT MAX(sid) FROM sessions), 0),
		COALESCE((SELECT MAX(started_at) FROM sessions WHERE handoff_brain > 0), -1)`).Scan(&v[0], &v[1], &v[2], &v[3], &v[4])
	return v, err
}
