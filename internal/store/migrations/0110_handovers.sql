-- Hand-overs (ADR-127): one agent session asks to give another session a
-- task on the user's behalf. A row waits until the user decides it on a
-- paired phone, which signs the approval with an Ed25519 key that never
-- leaves the phone; only then is the task typed into the receiving session
-- (one Caprock started, rule 7) as the user's own input. A plain
-- tell_session message stays a colleague's note; only a row approved here
-- carries the user's authority, and verify_assignment answers from it.
-- See 03-contracts.md § Hand-overs DDL.
CREATE TABLE IF NOT EXISTS handovers (
  id           INTEGER PRIMARY KEY AUTOINCREMENT, -- never reused: the number the receiver verifies
  ts           INTEGER NOT NULL,                  -- unix ms, when it was asked
  from_session TEXT    NOT NULL,                  -- the session that asked
  to_session   TEXT    NOT NULL,                  -- the session to be given the task
  task         TEXT    NOT NULL,                  -- at most 4 KiB, typed in as asked
  why          TEXT    NOT NULL DEFAULT '',       -- the asker's reason, at most 500 bytes
  owner_prompt TEXT    NOT NULL DEFAULT '',       -- the newest prompt typed into from_session when asked
  status       TEXT    NOT NULL DEFAULT 'pending', -- pending, approved, declined, expired, failed
  decided_at   INTEGER NOT NULL DEFAULT 0,        -- unix ms
  decided_by   TEXT    NOT NULL DEFAULT '',       -- approving device id, 'trust', or who declined
  signature    TEXT    NOT NULL DEFAULT '',       -- base64url Ed25519 over handover.Message
  trust_until  INTEGER NOT NULL DEFAULT 0,        -- unix ms: from_session -> to_session trusted until then
  trusted_by   INTEGER NOT NULL DEFAULT 0,        -- for decided_by 'trust': the signed row that granted it
  delivered_at INTEGER NOT NULL DEFAULT 0,        -- unix ms, typed in or queued
  note         TEXT    NOT NULL DEFAULT ''        -- how it was delivered, or why it failed
);
CREATE INDEX IF NOT EXISTS idx_handovers_status ON handovers(status, ts);
CREATE INDEX IF NOT EXISTS idx_handovers_pair ON handovers(from_session, to_session, trust_until);

-- The phones whose key approves hand-overs: enrolled on the phone's first
-- Approve, through the network or the relay channel only (never loopback),
-- and pinned: a later approval from that device must be signed by this key.
CREATE TABLE IF NOT EXISTS handover_approvers (
  device_id   TEXT    PRIMARY KEY,   -- pairing.Device.ID
  public_key  TEXT    NOT NULL,      -- base64url Ed25519 public key (32 bytes)
  enrolled_at INTEGER NOT NULL       -- unix ms
);
