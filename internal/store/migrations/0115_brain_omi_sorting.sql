-- Omi memories sorted apart and filtered (ADR-128, amended 2026-12-16;
-- 03-contracts.md § Omi DDL). The owner, after connecting his Omi: it records
-- nearly everything, so much of it is noise, and it must not look like a
-- coding project's memory.
--
-- 1. brain_omi.skipped: why an Omi memory was read but not kept ('' when it
--    was kept, or the user deleted it in Caprock): locked, removed (deleted,
--    dismissed or rejected in Omi), outdated (Omi marks it no longer true),
--    activity (a screen-activity log), short, or duplicate. Such a row has no
--    node; a later edit in Omi decides again.
-- 2. brain_omi.norm_hash: the SHA-256 of the text folded (case, accents,
--    punctuation and spacing ignored), to find the same memory said twice.
ALTER TABLE brain_omi ADD COLUMN skipped TEXT NOT NULL DEFAULT '';
ALTER TABLE brain_omi ADD COLUMN norm_hash TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_brain_omi_norm ON brain_omi(norm_hash) WHERE norm_hash != '';

-- 3. Every Omi memory lives in its own project, "Omi", so it never reads as
--    a memory of a code project. The search document carries the project:
--    emptied here, it is written again at the next start
--    (store.backfillBrainSearch reads rows with an empty search).
UPDATE brain_nodes SET project = 'Omi', search = '' WHERE imported_from = 'omi' AND project != 'Omi';
