-- Which cloud agent opened a pull request (ADR-136): claude, codex, copilot,
-- cursor, devin or jules; '' when nothing in GitHub's list says one did. What
-- it spent is on no computer Caprock runs on, so the pull request's cost says
-- it leaves that out. See 03-contracts.md § GitHub pull requests DDL.
ALTER TABLE github_prs ADD COLUMN cloud_agent TEXT NOT NULL DEFAULT '';
-- The periods read whole before the column are read once more, the next time
-- a screen asks for them, so the rows already kept get theirs.
DELETE FROM meta WHERE k LIKE 'prs_read:%';
