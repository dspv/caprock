-- Whether agents used what 2nd Brain brought them, and the names backfill
-- (ADR-111 and ADR-112, amended 2026-11-29) — verbatim from
-- .ai/03-contracts.md § 2nd Brain use and names DDL (migration 0100).
--
-- 1. brain_injections gains the verdict on each injection: used NULL until
--    the turn it went into is judged, then 1 when the agent used one of its
--    memories, else 0; used_signal how that was seen ('get_memory',
--    'search_memories' or 'quoted', '' when not used); used_ids a JSON
--    array of the memories used. The kind 'handoff' joins 'prompt': the
--    memories a new session was handed on SessionStart.
ALTER TABLE brain_injections ADD COLUMN used INTEGER;
ALTER TABLE brain_injections ADD COLUMN used_signal TEXT NOT NULL DEFAULT '';
ALTER TABLE brain_injections ADD COLUMN used_ids TEXT NOT NULL DEFAULT '[]';
CREATE INDEX IF NOT EXISTS idx_brain_injections_unjudged ON brain_injections(ts) WHERE used IS NULL;

-- 2. The names backfill reads the memories kept before entity extraction
--    (migration 0099) for the names they hold: every memory up to the
--    newest one at this migration. A fresh database has none, and nothing
--    to backfill.
INSERT OR IGNORE INTO meta (k, v)
  SELECT 'brain_names_upto', COALESCE(MAX(id), 0) FROM brain_nodes
  WHERE kind IN ('idea','decision','finding','question');
