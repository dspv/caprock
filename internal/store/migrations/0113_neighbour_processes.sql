-- Neighbours (ADR-123, amended 2026-12-13): a local process that is not an
-- agent session — a bot or runner on this computer that already talks to
-- Caprock's loopback API — may post neighbour notes under a name it gives
-- (POST /v1/neighbours/tell {from_name}) and read what sessions left for it
-- (POST /v1/neighbours/inbox {name}). Its messages live in
-- neighbour_messages with from_session or to_session 'process:<name, lower
-- case>'; this table only remembers which names posted lately, so a session
-- can address one for 7 days after its last post, after its notes (kept 24
-- hours) are gone. See 03-contracts.md § Neighbour processes DDL.
CREATE TABLE IF NOT EXISTS neighbour_processes (
  name_key    TEXT PRIMARY KEY,  -- the name, lower case: who it is
  name        TEXT    NOT NULL,  -- the name as it last posted it
  last_posted INTEGER NOT NULL   -- unix ms of its newest post
);
