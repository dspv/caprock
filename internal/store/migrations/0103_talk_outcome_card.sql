-- Talks: the outcome card (ADR-110 P2) — verbatim from .ai/03-contracts.md
-- § Talks DDL (migration 0103).
--
-- A card's versions and Accepts are envelopes (talk_envelopes, kinds
-- outcome and accept), so they need no table. draft_outcome is the one card
-- held with a held message, as it would leave (the guard's placeholders in
-- place of what it caught), as JSON; '' when none. Never sent until the
-- owner sends the hold.
ALTER TABLE talks ADD COLUMN draft_outcome TEXT NOT NULL DEFAULT '';
