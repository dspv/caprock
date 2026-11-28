-- 2nd Brain remembers names (ADR-112) — verbatim from .ai/03-contracts.md
-- § 2nd Brain entities DDL (migration 0099).
--
-- 1. brain_nodes.entity_type: what a named entity is, as the extraction
--    said — 'person', 'product', 'company', 'project' or 'service' — on a
--    person, project or topic node; '' for every other node and for a topic
--    no read named as an entity. An entity's keywords column holds its other
--    names (aliases), in any script.
ALTER TABLE brain_nodes ADD COLUMN entity_type TEXT NOT NULL DEFAULT ''
  CHECK (entity_type IN ('','person','product','company','project','service'));

-- 2. brain_edges gains the kind 'mentions': from a memory to an entity it
--    names. SQLite cannot change a CHECK in place, so the table is rebuilt
--    as 0069 did: copied aside, dropped, made again and filled back.
CREATE TABLE brain_edges_keep AS SELECT src, dst, kind, weight, created_at FROM brain_edges;
DROP TABLE brain_edges;
CREATE TABLE brain_edges (
  src         INTEGER NOT NULL REFERENCES brain_nodes(id) ON DELETE CASCADE,
  dst         INTEGER NOT NULL REFERENCES brain_nodes(id) ON DELETE CASCADE,
  kind        TEXT    NOT NULL CHECK (kind IN ('relates','follows','contradicts','part_of','supersedes','mentions')),
  weight      REAL    NOT NULL DEFAULT 1,
  created_at  INTEGER NOT NULL,
  PRIMARY KEY (src, dst, kind),
  CHECK (src != dst)
) WITHOUT ROWID;
INSERT INTO brain_edges (src, dst, kind, weight, created_at)
  SELECT src, dst, kind, weight, created_at FROM brain_edges_keep;
DROP TABLE brain_edges_keep;
CREATE INDEX IF NOT EXISTS idx_brain_edges_dst ON brain_edges(dst);
CREATE INDEX IF NOT EXISTS idx_brain_edges_supersedes ON brain_edges(dst) WHERE kind = 'supersedes';
