-- What the daemon typed into a session's prompt that no prompt the session
-- recorded has carried yet (03-contracts.md § Queued messages, `typed`). It
-- was kept in memory only (2026-12-01), so a daemon restarted while Claude
-- Code still held a message lost it, and a phone page loaded after that drew
-- no bubble. Settled as before: a prompt (hook or transcript) that carries
-- its words deletes the row; a Stop that ended the turn it waited in, 15 s
-- later, sets unrecorded_at instead (unix ms; 0 while it waits) — the chat
-- says "Sent — not shown in the transcript" — until a newer prompt is
-- recorded; any row goes 2 hours after typed_at, or when its session ends.
-- See 03-contracts.md § Typed messages DDL.
CREATE TABLE IF NOT EXISTS typed_messages (
  id            INTEGER PRIMARY KEY AUTOINCREMENT, -- never reused: a page remembers ids it settled
  session_id    TEXT    NOT NULL,
  text          TEXT    NOT NULL,
  typed_at      INTEGER NOT NULL,           -- unix ms
  unrecorded_at INTEGER NOT NULL DEFAULT 0  -- unix ms; 0 while it waits
);
CREATE INDEX IF NOT EXISTS idx_typed_messages_session ON typed_messages(session_id, id);
