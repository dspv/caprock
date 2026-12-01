-- Conflicting decisions in 2nd Brain (ADR-063, amended 2026-12-01) —
-- verbatim from .ai/03-contracts.md § 2nd Brain conflicts DDL (migration
-- 0104).
--
-- 1. brain_conflicts: two current decisions of one project that cannot both
--    hold, as the conflict check classed them. a is the lower node id and b
--    the higher, so a pair has one row whatever order it was found in, and
--    the unique index keeps it that way: a pair dismissed once is never
--    raised again while both memories exist. state is open until the user
--    keeps one (resolved, kept the memory kept) or says it is no conflict
--    (dismissed, with an optional note). run_id is the brain_runs row of the
--    check that found it (0 when none). Deleting either memory deletes the
--    row.
CREATE TABLE IF NOT EXISTS brain_conflicts (
  id         INTEGER PRIMARY KEY,
  a          INTEGER NOT NULL REFERENCES brain_nodes(id) ON DELETE CASCADE,
  b          INTEGER NOT NULL REFERENCES brain_nodes(id) ON DELETE CASCADE,
  reason     TEXT    NOT NULL DEFAULT '',
  state      TEXT    NOT NULL DEFAULT 'open' CHECK (state IN ('open','resolved','dismissed')),
  kept       INTEGER NOT NULL DEFAULT 0,
  note       TEXT    NOT NULL DEFAULT '',
  run_id     INTEGER NOT NULL DEFAULT 0,
  found_at   INTEGER NOT NULL,
  closed_at  INTEGER NOT NULL DEFAULT 0,
  CHECK (a < b)
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_brain_conflicts_pair ON brain_conflicts(a, b);
CREATE INDEX IF NOT EXISTS idx_brain_conflicts_b ON brain_conflicts(b);
CREATE INDEX IF NOT EXISTS idx_brain_conflicts_open ON brain_conflicts(found_at) WHERE state = 'open';

-- 2. The check compares the decisions kept from now on: the newest memory
--    id at this migration is where it starts. A fresh database has none.
INSERT OR IGNORE INTO meta (k, v)
  SELECT 'brain_conflicts_from', COALESCE(MAX(id), 0) FROM brain_nodes
  WHERE kind IN ('idea','decision','finding','question');
