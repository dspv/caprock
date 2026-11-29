-- One 2nd Brain across the user's own linked computers (ADR-118) — verbatim
-- from .ai/03-contracts.md § 2nd Brain across computers DDL (migration 0102).
--
-- 1. brain_nodes.uid: a node's id on every computer, made here once (32 hex
--    characters) and carried with it; a memory from another computer keeps
--    the uid it was made with there. origin is the 2nd Brain id of the
--    computer a memory came from, '' for this one.
ALTER TABLE brain_nodes ADD COLUMN uid TEXT NOT NULL DEFAULT '';
ALTER TABLE brain_nodes ADD COLUMN origin TEXT NOT NULL DEFAULT '';
UPDATE brain_nodes SET uid = lower(hex(randomblob(16))) WHERE uid = '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_brain_nodes_uid ON brain_nodes(uid) WHERE uid != '';

-- 2. This brain's own id, told to the computers it shares with, is made on
-- first use by store.BrainSyncID, not here: a migration stays deterministic
-- (two databases built from the same rows must compare equal).

-- 3. brain_changes: what changed, in order — one row per live node (its
--    newest change) and one per deleted memory (deleted = 1, with its uid).
--    seq is the cursor another computer reads after; at is when the node's
--    content last changed (unix ms; a copy from another computer keeps that
--    computer's), which decides between two versions; src is the 2nd Brain
--    id of the computer the change was copied from, '' when made here, so it
--    is never sent back where it came from. Kept by the triggers below.
CREATE TABLE IF NOT EXISTS brain_changes (
  seq      INTEGER PRIMARY KEY AUTOINCREMENT,
  node_id  INTEGER NOT NULL,
  uid      TEXT    NOT NULL DEFAULT '',
  deleted  INTEGER NOT NULL DEFAULT 0 CHECK (deleted IN (0,1)),
  at       INTEGER NOT NULL DEFAULT 0,
  src      TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_brain_changes_node ON brain_changes(node_id);
CREATE INDEX IF NOT EXISTS idx_brain_changes_gone ON brain_changes(uid) WHERE deleted = 1;
INSERT INTO brain_changes (node_id, at) SELECT id, updated_at FROM brain_nodes ORDER BY id;

CREATE TRIGGER IF NOT EXISTS brain_changes_insert AFTER INSERT ON brain_nodes BEGIN
  UPDATE brain_nodes SET uid = lower(hex(randomblob(16))) WHERE id = NEW.id AND uid = '';
  DELETE FROM brain_changes WHERE node_id = NEW.id AND deleted = 0;
  INSERT INTO brain_changes (node_id, at) VALUES (NEW.id, CAST((julianday('now') - 2440587.5) * 86400000 AS INTEGER));
END;

CREATE TRIGGER IF NOT EXISTS brain_changes_update
AFTER UPDATE OF kind, title, summary, pinned, keywords, entity_type, project ON brain_nodes BEGIN
  DELETE FROM brain_changes WHERE node_id = NEW.id AND deleted = 0;
  INSERT INTO brain_changes (node_id, at) VALUES (NEW.id, CAST((julianday('now') - 2440587.5) * 86400000 AS INTEGER));
END;

CREATE TRIGGER IF NOT EXISTS brain_changes_delete AFTER DELETE ON brain_nodes BEGIN
  DELETE FROM brain_changes WHERE node_id = OLD.id AND deleted = 0;
  INSERT INTO brain_changes (node_id, uid, deleted, at)
    SELECT OLD.id, OLD.uid, 1, CAST((julianday('now') - 2440587.5) * 86400000 AS INTEGER)
    WHERE OLD.uid != '' AND OLD.kind IN ('idea','decision','finding','question');
END;

-- A new edge re-sends both of its nodes; their content's time stays.
CREATE TRIGGER IF NOT EXISTS brain_changes_edge AFTER INSERT ON brain_edges BEGIN
  INSERT INTO brain_changes (node_id, at)
    VALUES (NEW.src, COALESCE((SELECT MAX(at) FROM brain_changes WHERE node_id = NEW.src AND deleted = 0), 0));
  DELETE FROM brain_changes WHERE node_id = NEW.src AND deleted = 0
    AND seq < (SELECT MAX(seq) FROM brain_changes WHERE node_id = NEW.src);
  INSERT INTO brain_changes (node_id, at)
    VALUES (NEW.dst, COALESCE((SELECT MAX(at) FROM brain_changes WHERE node_id = NEW.dst AND deleted = 0), 0));
  DELETE FROM brain_changes WHERE node_id = NEW.dst AND deleted = 0
    AND seq < (SELECT MAX(seq) FROM brain_changes WHERE node_id = NEW.dst);
END;

-- 4. brain_sync_peers: each other computer this brain shares with, by its
--    2nd Brain id. received is the newest of that computer's brain_changes
--    seq this brain has taken in — the cursor its next send starts after,
--    so what was not taken is sent again; machine is its id in
--    machines.json or devices.json; memories counts what came from it.
CREATE TABLE IF NOT EXISTS brain_sync_peers (
  peer         TEXT    PRIMARY KEY,
  name         TEXT    NOT NULL DEFAULT '',
  machine      TEXT    NOT NULL DEFAULT '',
  received     INTEGER NOT NULL DEFAULT 0,
  received_at  INTEGER NOT NULL DEFAULT 0,
  memories     INTEGER NOT NULL DEFAULT 0
);
