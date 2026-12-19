-- Omi conversations and to-dos (ADR-128, amended 2026-12-18; 03-contracts.md
-- § Omi conversations DDL). Read only while the user has them switched on in
-- Settings → Omi.
--
-- 1. brain_omi_conversations: one row per Omi conversation ever read, by
--    Omi's own id. node_id is the memory it became (imported_from =
--    'omi_conversation', its title and the start of its summary), NULL when
--    it was skipped as noise (skipped says why) or the user deleted it in
--    Caprock (skipped ''), which stays deleted. overview is Omi's whole
--    summary, kept only while there is a memory. The transcript is never
--    stored: it is read from Omi when someone opens it.
CREATE TABLE IF NOT EXISTS brain_omi_conversations (
  conv_id       TEXT    PRIMARY KEY,
  node_id       INTEGER REFERENCES brain_nodes(id) ON DELETE SET NULL,
  title         TEXT    NOT NULL DEFAULT '',
  overview      TEXT    NOT NULL DEFAULT '',
  category      TEXT    NOT NULL DEFAULT '',
  started_at    INTEGER NOT NULL DEFAULT 0,  -- unix ms, Omi's time
  finished_at   INTEGER NOT NULL DEFAULT 0,
  content_hash  TEXT    NOT NULL DEFAULT '', -- SHA-256 of title and summary as Omi gave them
  norm_hash     TEXT    NOT NULL DEFAULT '', -- the same, folded: finds one said twice
  skipped       TEXT    NOT NULL DEFAULT '',
  imported_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_brain_omi_conv_node ON brain_omi_conversations(node_id) WHERE node_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_brain_omi_conv_norm ON brain_omi_conversations(norm_hash) WHERE norm_hash != '';

-- 2. omi_tasks: Omi's to-dos ("action items") as Omi has them now. They are
--    not memories and no agent reads them. issue_* is the GitHub issue the
--    user made from one, with their click.
CREATE TABLE IF NOT EXISTS omi_tasks (
  id            INTEGER PRIMARY KEY,
  omi_id        TEXT    NOT NULL UNIQUE,
  description   TEXT    NOT NULL,
  completed     INTEGER NOT NULL DEFAULT 0,
  created_at    INTEGER NOT NULL DEFAULT 0,  -- unix ms, Omi's time
  due_at        INTEGER NOT NULL DEFAULT 0,
  completed_at  INTEGER NOT NULL DEFAULT 0,
  norm_hash     TEXT    NOT NULL DEFAULT '',
  seen_at       INTEGER NOT NULL DEFAULT 0,  -- the full read that last listed it
  issue_repo    TEXT    NOT NULL DEFAULT '',
  issue_number  INTEGER NOT NULL DEFAULT 0,
  issue_url     TEXT    NOT NULL DEFAULT ''
);
