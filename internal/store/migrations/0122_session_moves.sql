-- A session continued on another of the owner's computers (ADR-137).
--
-- session_moves is on the computer it left: where it went, so the ended
-- session's row says so and opens it there. See 03-contracts.md § Session
-- moves DDL.
CREATE TABLE IF NOT EXISTS session_moves (
  session_id     TEXT    PRIMARY KEY,         -- the session that ended here
  machine        TEXT    NOT NULL DEFAULT '', -- the other computer's id, as this one links to it; '' when only it links to this one
  name           TEXT    NOT NULL DEFAULT '', -- its name when the session moved
  remote_session TEXT    NOT NULL,            -- the session's id there
  at             INTEGER NOT NULL             -- unix ms
);

-- turns_paid_away is on the computer it came to: the replies in the history
-- it brought, by API message id. They were counted where they were made, so
-- here they are kept without tokens or cost, as a fork's copied turns are
-- (migration 0029).
CREATE TABLE IF NOT EXISTS turns_paid_away (
  msg_id TEXT PRIMARY KEY
) WITHOUT ROWID;
