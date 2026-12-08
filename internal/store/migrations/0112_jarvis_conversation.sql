-- Jarvis as one conversation (ADR-128): the thread of Jarvis V2 (0083) is
-- taken back into use, as the one thread the Mac and the phone show. A row
-- is a message: Jarvis's (role 'jarvis': the morning brief, a needs-you
-- item, a batch of finished work, a reply) or the person's (role 'user').
--
-- key names what a Jarvis message is about, so one item is one message,
-- edited in place: 'brief:<day>', 'need:<kind>:<session or task or
-- project>', 'done:<first finish ms>'. status is '' for a plain message,
-- else 'open', 'snoozed' or 'resolved' for a needs-you item; snooze_until
-- (unix ms) is when a snoozed one comes back if it still waits. data is the
-- message's facts as JSON (what the item is, its options, how it ended),
-- rendered into words when read, in the language the person chose; text is
-- what the person typed (a user row) and '' otherwise. updated_at (unix ms)
-- moves on every edit.
--
-- V2's rows (its say/reply/done/auto_answer kinds) belonged to a withdrawn
-- screen (ADR-098) and have no data: they are dropped.
-- See 03-contracts.md § Jarvis thread DDL.
DELETE FROM jarvis_thread;
ALTER TABLE jarvis_thread ADD COLUMN key TEXT NOT NULL DEFAULT '';
ALTER TABLE jarvis_thread ADD COLUMN status TEXT NOT NULL DEFAULT '';
ALTER TABLE jarvis_thread ADD COLUMN snooze_until INTEGER NOT NULL DEFAULT 0;
ALTER TABLE jarvis_thread ADD COLUMN data TEXT NOT NULL DEFAULT '';
ALTER TABLE jarvis_thread ADD COLUMN updated_at INTEGER NOT NULL DEFAULT 0;
-- The items still waiting (open or snoozed), looked up by key on every sync.
CREATE INDEX IF NOT EXISTS idx_jarvis_thread_waiting ON jarvis_thread(status, key) WHERE status IN ('open', 'snoozed');
