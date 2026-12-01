-- Conflicting decisions, second step (ADR-063, amended 2026-12-01, third):
-- a new rule replacing both, and old decisions checked when they are used —
-- verbatim from .ai/03-contracts.md § 2nd Brain conflict checks DDL
-- (migration 0107).
--
-- 1. brain_conflict_checks: every pair of decisions a conflict check has
--    classed, whatever the answer, so a pair is not asked about twice. a is
--    the lower node id and b the higher; a_updated and b_updated are each
--    memory's updated_at when it was checked: a pair is checked again only
--    when one of the two has changed since. Deleting either memory deletes
--    the row.
CREATE TABLE IF NOT EXISTS brain_conflict_checks (
  a          INTEGER NOT NULL REFERENCES brain_nodes(id) ON DELETE CASCADE,
  b          INTEGER NOT NULL REFERENCES brain_nodes(id) ON DELETE CASCADE,
  a_updated  INTEGER NOT NULL,
  b_updated  INTEGER NOT NULL,
  checked_at INTEGER NOT NULL,
  PRIMARY KEY (a, b),
  CHECK (a < b)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_brain_conflict_checks_b ON brain_conflict_checks(b);

-- 2. brain_conflicts.used_at: the conflict's place in line, unix ms. The
--    screen shows at most two open conflicts at a time, the lowest used_at
--    first: when the use that queued the old decision happened, or, for a
--    conflict found by the check after the reads, when it was found.
ALTER TABLE brain_conflicts ADD COLUMN used_at INTEGER NOT NULL DEFAULT 0;
UPDATE brain_conflicts SET used_at = found_at WHERE used_at = 0;
CREATE INDEX IF NOT EXISTS idx_brain_conflicts_turn ON brain_conflicts(used_at) WHERE state = 'open';
