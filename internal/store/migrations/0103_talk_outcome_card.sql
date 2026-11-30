-- Talks: the outcome card (ADR-110 P2) — verbatim from .ai/03-contracts.md
-- § Talks DDL (migration 0103).
--
-- A card's versions and Accepts are envelopes (talk_envelopes, kinds
-- outcome and accept), so they need no table. draft_outcome is the one card
-- held with a held message, as it would leave (the guard's placeholders in
-- place of what it caught), as JSON; '' when none. Never sent until the
-- owner sends the hold.
--
-- their_caps is what the other side's Caprock said it reads, from its
-- envelopes and its answers to ours: '' not yet known, 'outcome' the
-- outcome card, 'none' nothing beyond P1's envelopes (a Caprock from before
-- the card, which is sent none). pending_outcome is an agent's card kept
-- while their_caps is not known (JSON); sent or dropped once it is.
ALTER TABLE talks ADD COLUMN draft_outcome TEXT NOT NULL DEFAULT '';
ALTER TABLE talks ADD COLUMN their_caps TEXT NOT NULL DEFAULT '';
ALTER TABLE talks ADD COLUMN pending_outcome TEXT NOT NULL DEFAULT '';
