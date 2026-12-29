-- Sessions across the user's own computers (ADR-123 and ADR-127, amended
-- 2026-12-30): tell_session and hand_over reach a live session on another
-- computer of *My computers*. A message or hand-over names such a side
-- 'far:<computer>:<session id>', <computer> being that computer's relay key;
-- this table keeps what it was called when last heard of, since its row is
-- in the other computer's database. Forgotten 7 days after it was last seen.
-- See 03-contracts.md § Far sessions DDL.
CREATE TABLE IF NOT EXISTS far_sessions (
  id            TEXT PRIMARY KEY,           -- 'far:<computer>:<session id>'
  computer      TEXT    NOT NULL,           -- the other computer's id
  computer_name TEXT    NOT NULL,           -- what this computer calls it
  session_id    TEXT    NOT NULL,           -- the session's id there
  name          TEXT    NOT NULL,           -- its name there, when last seen
  repository    TEXT    NOT NULL DEFAULT '',-- its checkout's folder name
  checkout      TEXT    NOT NULL DEFAULT '',-- its checkout's path there
  agent         TEXT    NOT NULL DEFAULT '',-- 'Claude Code', 'Codex', …
  subscription  TEXT    NOT NULL DEFAULT '',-- the sign-in's label there
  seen_at       INTEGER NOT NULL            -- unix ms
);
-- far_id is the hand-over's number on the other computer; approved_how is,
-- on the receiving computer, how the user approved it on the asking one.
ALTER TABLE handovers ADD COLUMN far_id       INTEGER NOT NULL DEFAULT 0;
ALTER TABLE handovers ADD COLUMN approved_how TEXT    NOT NULL DEFAULT '';
