-- Sessions from other apps (.ai/28-other-apps.md): the name another agent
-- tool gave a session Caprock holds (an Orca tab's, a Codex thread's, a T3
-- Code chat's), carried into the session's own name once, while that is
-- empty. A row records each carry, so a name the user later clears or
-- changes in Caprock is never put back; when the other app renames the
-- session and Caprock's name is still the one carried, the new name follows.
-- See 03-contracts.md § Sessions from other apps.
CREATE TABLE IF NOT EXISTS other_app_names (
  session_id TEXT    PRIMARY KEY,
  source     TEXT    NOT NULL, -- otherapps source id: 'orca', 'codex-app', 't3code', …
  name       TEXT    NOT NULL, -- what was carried ('' when Caprock had a name of its own)
  carried_at INTEGER NOT NULL  -- unix ms
);
