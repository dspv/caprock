-- Prompt recall (ADR-111) — verbatim from .ai/03-contracts.md § Prompt
-- recall DDL (migration 0098).
--
-- One row per prompt that 2nd Brain added memories to: the session, when
-- (unix ms), the kind ('prompt', a UserPromptSubmit reply), the memories
-- that went (a JSON array of brain_nodes ids), the names in the prompt that
-- brought them (a JSON array of folded names), the length of the text added
-- in runes, and how long the daemon took to answer, in milliseconds. Read
-- to keep each memory and name to once per session across a daemon
-- restart, and counted by the 2nd Brain status.
CREATE TABLE IF NOT EXISTS brain_injections (
  id          INTEGER PRIMARY KEY,
  session_id  TEXT    NOT NULL,
  ts          INTEGER NOT NULL,
  kind        TEXT    NOT NULL,
  node_ids    TEXT    NOT NULL DEFAULT '[]',
  terms       TEXT    NOT NULL DEFAULT '[]',
  runes       INTEGER NOT NULL DEFAULT 0,
  ms          INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_brain_injections_session ON brain_injections(session_id, ts);
CREATE INDEX IF NOT EXISTS idx_brain_injections_ts ON brain_injections(ts);
