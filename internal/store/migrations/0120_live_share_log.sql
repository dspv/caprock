-- Who did what on a session shared live by a link (ADR-132): joined, was
-- given a right, suggested, wrote, answered, drove, was removed. Kept on this
-- computer only, and never changed after it is written. An input is logged
-- before it is applied: one that cannot be logged is refused. text is what a
-- person wrote, past redaction and clipped. Rows go 90 days after ts.
-- See 03-contracts.md § Live link log DDL.
CREATE TABLE IF NOT EXISTS live_share_log (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  ts          INTEGER NOT NULL,           -- unix ms
  share_id    TEXT    NOT NULL,
  session_id  TEXT    NOT NULL,
  actor       TEXT    NOT NULL,           -- a viewer's name; '' is the owner
  member      TEXT    NOT NULL DEFAULT '', -- the team server's id for the actor; '' for a typed name
  action      TEXT    NOT NULL,
  target      TEXT    NOT NULL DEFAULT '', -- the person it was done to
  text        TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_live_share_log_session ON live_share_log(session_id, id);
CREATE INDEX IF NOT EXISTS idx_live_share_log_ts ON live_share_log(ts);
