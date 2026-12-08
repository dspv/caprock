-- Hand-overs approved on the computer, and standing rules (ADR-127, amended
-- 2026-12-08: the owner found approving every one on the phone
-- inconvenient). A standing rule delivers every later hand-over that
-- matches it at once, with no card: from a session in repository from_repo
-- whose name is from_name (any name when '') to a session in repository
-- to_repo whose name is to_name (any name when ''). Sessions come and go,
-- so a rule names them by repository (a worktree counts as the repository
-- that owns it) and name, never by id. A rule is made only by a human
-- approval of a hand-over — on the computer's dashboard or a paired phone,
-- never an MCP tool — and removed in Settings.
-- See 03-contracts.md § Hand-overs DDL.
CREATE TABLE IF NOT EXISTS handover_rules (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  created_at    INTEGER NOT NULL,              -- unix ms
  from_repo     TEXT    NOT NULL,              -- the sender's repository root (a worktree counts as its repository)
  from_name     TEXT    NOT NULL DEFAULT '',   -- the sender's name as the card showed it, matched ignoring case; '' any session there
  to_repo       TEXT    NOT NULL,              -- the receiver's repository root
  to_name       TEXT    NOT NULL DEFAULT '',   -- the receiver's name, likewise; '' any session there
  created_via   TEXT    NOT NULL,              -- 'computer' or 'phone'
  created_by    TEXT    NOT NULL DEFAULT '',   -- the approving phone's device id, or 'computer'
  from_handover INTEGER NOT NULL DEFAULT 0,    -- the hand-over whose approval made it
  uses          INTEGER NOT NULL DEFAULT 0,    -- hand-overs it delivered
  last_used_at  INTEGER NOT NULL DEFAULT 0     -- unix ms
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_handover_rules_key ON handover_rules(from_repo, from_name, to_repo, to_name);

-- For decided_by 'rule': the rule that delivered it (kept when the rule is
-- removed later: it was the user's rule when it was used).
ALTER TABLE handovers ADD COLUMN rule_id INTEGER NOT NULL DEFAULT 0;
