-- Codex exec runs under the Claude Code session that started them (ADR-120)
-- — verbatim from .ai/03-contracts.md § Codex exec runs DDL (migration 0105).
--
-- codex_exec_runs: one row per `codex exec` run (a Codex session whose
-- session_meta originator is codex_exec) linked to the Claude Code session
-- that started it. session_id is the run's own session; parent the Claude
-- Code session; parent_agent the subagent whose Bash command was running
-- when the run started ('' for the main thread). linked_by says how the
-- link was made: 'process' — the run's process descends from the parent's
-- recorded pid; 'bash' — same directory (or one under the parent's) while
-- the parent had a Bash command running. prompt_hash is the first 16 hex of
-- the SHA-256 of the run's first prompt ('' when the file has none): a
-- second run with the same one is a retry. outcome is '' while it runs,
-- 'done' (completed with a final answer) or 'failed'; ended_at is the record
-- that ended it, last_at its newest record. pid and pid_start are its
-- process when linked by process (0 otherwise), so a run whose process is
-- gone without an ending reads as failed. No foreign keys: removing a
-- session deletes its rows here explicitly (store.RemoveSession), as the
-- other per-session tables do.
CREATE TABLE IF NOT EXISTS codex_exec_runs (
  session_id   TEXT    PRIMARY KEY,
  parent       TEXT    NOT NULL,
  parent_agent TEXT    NOT NULL DEFAULT '',
  linked_by    TEXT    NOT NULL CHECK (linked_by IN ('process', 'bash')),
  cwd          TEXT    NOT NULL DEFAULT '',
  prompt_hash  TEXT    NOT NULL DEFAULT '',
  started_at   INTEGER NOT NULL,
  last_at      INTEGER NOT NULL DEFAULT 0,
  ended_at     INTEGER NOT NULL DEFAULT 0,
  outcome      TEXT    NOT NULL DEFAULT '' CHECK (outcome IN ('', 'done', 'failed')),
  pid          INTEGER NOT NULL DEFAULT 0,
  pid_start    INTEGER NOT NULL DEFAULT 0,
  linked_at    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_codex_exec_runs_parent ON codex_exec_runs(parent, started_at);
