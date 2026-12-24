-- Hand-overs tell the session that asked what became of them (ADR-127,
-- amended 2026-12-24). The owner (translated): the sending session had only
-- "pending" from hand_over and could not tell whether the hand-over was
-- approved, delivered or taken on. The row now records each step after the
-- decision, so hand_over_status and the card can show it and the asker is
-- told of each one through the neighbours' delivery path (a note from
-- Caprock at its next step, or typed in at its prompt).
-- See 03-contracts.md § Hand-overs DDL.
ALTER TABLE handovers ADD COLUMN delivered_via TEXT    NOT NULL DEFAULT ''; -- 'typed', 'hook' or 'queued' ('' before 0118, or not delivered)
ALTER TABLE handovers ADD COLUMN taken_at      INTEGER NOT NULL DEFAULT 0;  -- unix ms: the receiver's first step on it
ALTER TABLE handovers ADD COLUMN taken_via     TEXT    NOT NULL DEFAULT ''; -- 'step' (its next step after it got it) or 'verify' (it called verify_assignment)
ALTER TABLE handovers ADD COLUMN finished_at   INTEGER NOT NULL DEFAULT 0;  -- unix ms: the receiver's turn on it ended, or the session did
ALTER TABLE handovers ADD COLUMN finished_via  TEXT    NOT NULL DEFAULT ''; -- 'turn' or 'ended'
ALTER TABLE handovers ADD COLUMN outcome       TEXT    NOT NULL DEFAULT ''; -- the receiver's last line when its turn ended, at most 300 bytes
