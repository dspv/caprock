-- 2nd Brain written into Obsidian (ADR-117) — verbatim from
-- .ai/03-contracts.md § 2nd Brain copies DDL (migration 0101).
--
-- One row per folder the user asked Caprock to keep a copy of 2nd Brain in:
-- the folder (an imported vault's, or one picked), the one subfolder of it
-- Caprock owns, whether the copy is kept up to date, whether memories from
-- folders labelled Personal go too, and how the last write went. The files
-- themselves carry their own marker; nothing here lists them.
CREATE TABLE IF NOT EXISTS brain_exports (
  id          INTEGER PRIMARY KEY,
  dir         TEXT    NOT NULL UNIQUE,                       -- absolute, cleaned
  subfolder   TEXT    NOT NULL DEFAULT 'Caprock 2nd Brain',  -- one folder name inside dir
  enabled     INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0,1)),
  personal    INTEGER NOT NULL DEFAULT 0 CHECK (personal IN (0,1)),
  written_at  INTEGER NOT NULL DEFAULT 0,                    -- unix ms; 0 before the first
  memories    INTEGER NOT NULL DEFAULT 0,                    -- memory files in the copy after it
  kept        TEXT    NOT NULL DEFAULT '[]',                 -- JSON [{path, why}] left alone by it
  error       TEXT    NOT NULL DEFAULT '',                   -- why it failed; '' when it did not
  created_at  INTEGER NOT NULL
);
