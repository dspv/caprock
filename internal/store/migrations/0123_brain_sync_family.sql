-- Which computers' brains are one (ADR-118, amended 2026-12-29) — verbatim
-- from .ai/03-contracts.md § 2nd Brain across computers DDL.
--
-- device: the peer's id in devices.json when it reaches this computer, kept
-- apart from machine, its id in machines.json when this computer reaches it:
-- two computers that link each other have both. '' until it calls again.
-- vouched: the 2nd Brain id of this computer's home, when the home said it
-- shares its brain with this peer too; '' otherwise.
ALTER TABLE brain_sync_peers ADD COLUMN device TEXT NOT NULL DEFAULT '';
ALTER TABLE brain_sync_peers ADD COLUMN vouched TEXT NOT NULL DEFAULT '';
