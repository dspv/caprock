-- Neighbours (ADR-123): what one live agent session told another working in
-- the same checkout, through Caprock's MCP tool tell_session. Claude Code's
-- own peer messaging reaches only sessions under one config directory, and
-- each of Caprock's subscriptions is its own, so two sessions on two
-- sign-ins in one folder could not reach each other. A row is a short-lived
-- coordination note, never a 2nd Brain memory: it is delivered once, as
-- additionalContext at the recipient's next hook (or typed into a session
-- Caprock started that sits at its prompt), and deleted 24 hours after it
-- was sent or once both sessions have ended. See 03-contracts.md
-- § Neighbour messages DDL.
CREATE TABLE IF NOT EXISTS neighbour_messages (
  id            INTEGER PRIMARY KEY AUTOINCREMENT, -- never reused: a page keys rows by it
  ts            INTEGER NOT NULL,           -- unix ms, when it was sent
  checkout      TEXT    NOT NULL,           -- the sender's checkout (store.CheckoutOf)
  from_session  TEXT    NOT NULL,
  to_session    TEXT    NOT NULL,
  text          TEXT    NOT NULL,           -- at most 2 KiB
  delivered_at  INTEGER NOT NULL DEFAULT 0, -- unix ms; 0 while it waits
  delivered_via TEXT    NOT NULL DEFAULT '' -- 'hook', 'typed' or 'inbox'
);
CREATE INDEX IF NOT EXISTS idx_neighbour_messages_to ON neighbour_messages(to_session, delivered_at);
CREATE INDEX IF NOT EXISTS idx_neighbour_messages_from ON neighbour_messages(from_session);
CREATE INDEX IF NOT EXISTS idx_neighbour_messages_checkout ON neighbour_messages(checkout, ts);
