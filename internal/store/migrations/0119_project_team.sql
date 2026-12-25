-- A project's Team (ADR-131): which agent is responsible for what in one
-- project, so every session started there knows its own part and its
-- teammates', and one task given to the team starts its lead, which starts
-- a teammate for that teammate's part (start_teammate). Not Caprock Teams
-- (ADR-120, internal/team): that is people; this is agents on one computer.
-- See 03-contracts.md § Project team DDL.
CREATE TABLE IF NOT EXISTS project_team (
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  pos        INTEGER NOT NULL,                       -- 0-based row order on the card
  agent      TEXT    NOT NULL,                       -- a spawnable agent id: claude, codex, …; one row per agent
  role       TEXT    NOT NULL DEFAULT '',            -- what it is responsible for, in the user's words, at most 300 bytes
  lead       INTEGER NOT NULL DEFAULT 0 CHECK (lead IN (0,1)), -- exactly one row per team is 1
  PRIMARY KEY (project_id, pos)
);

-- The sessions Caprock started for a team: the lead a task started, and each
-- teammate a session started with start_teammate. A teammate may not start
-- another (one level), and the daemon counts the live ones against a cap.
CREATE TABLE IF NOT EXISTS project_team_sessions (
  session_id TEXT    PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  agent      TEXT    NOT NULL,
  role       TEXT    NOT NULL DEFAULT '',
  kind       TEXT    NOT NULL CHECK (kind IN ('lead','teammate')),
  started_by TEXT    NOT NULL DEFAULT '',             -- the session that asked for a teammate; '' for a lead
  started_at INTEGER NOT NULL                         -- unix ms
);
CREATE INDEX IF NOT EXISTS idx_project_team_sessions_project ON project_team_sessions(project_id, started_at);
