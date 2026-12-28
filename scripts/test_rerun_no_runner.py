"""Tests for scripts/rerun-no-runner.sh against recorded jobs-API answers.

    python3 -m unittest discover -s scripts -p 'test_*.py'   (make test-scripts)

The fixtures in testdata/rerun-no-runner/ are `gh api --paginate
repos/dspv/caprock/actions/runs/{id}/attempts/1/jobs?per_page=100`, saved on
2026-12-01:

- macos-no-runner.json: run 46745510265, only `pty spike (macos-latest)`
  cancelled with zero steps after 15 minutes waiting.
- macos-no-runner-two-jobs.json: run 46736408604, `go (macos-latest)` and
  `pty spike (macos-latest)` the same way.
- real-failure.json: run 46697422827, two macOS jobs without a runner plus
  `go test rest (windows-latest)` failed after 17 steps (and `ci verdict`).
- windows-no-runner.json: macos-no-runner.json with the cancelled job renamed
  `go test rest (windows-latest)` and labelled `windows-latest` (made with jq;
  GitHub has not starved a Windows job in the period recorded).
- release-as-run.json: release.yml's run 47212380272 (v0.214.0), saved on
  2026-12-03: `app build (macos-latest)` cancelled with zero steps after 16
  minutes queued, and `app-latest` failed after it because the .dmg was
  missing.
- release-macos-no-runner.json: release-as-run.json with `app-latest`
  skipped, as release.yml's `if` now makes it when the macOS build was
  cancelled (made with jq).
- ios-release-no-runner.json: ios-release.yml's run 52271812038 (v0.250.12),
  saved on 2026-12-28, with the fields the others have: `archive, sign,
  upload` on `xcode-27` cancelled with zero steps after 27 minutes queued.
"""

import json
import os
import pathlib
import shutil
import subprocess
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
SCRIPT = HERE / "rerun-no-runner.sh"
FIXTURES = HERE.parent / "testdata" / "rerun-no-runner"

BASH = shutil.which("bash")
JQ = shutil.which("jq")


def decide(fixture, attempt, **env):
    path = fixture if os.path.isabs(str(fixture)) else FIXTURES / fixture
    run_env = dict(os.environ)
    run_env.pop("RERUN_MAX_ATTEMPT", None)
    run_env.pop("RERUN_MIN_WAIT", None)
    run_env.update({k: str(v) for k, v in env.items()})
    p = subprocess.run([BASH, str(SCRIPT), str(path), str(attempt)],
                       capture_output=True, text=True, env=run_env, check=False)
    return p.returncode, p.stdout


@unittest.skipUnless(BASH and JQ, "needs bash and jq")
class RerunNoRunnerTest(unittest.TestCase):
    def assertDecision(self, out, want):
        self.assertEqual(out.splitlines()[0], "decision=" + want, out)

    def test_macos_without_a_runner_is_rerun(self):
        code, out = decide("macos-no-runner.json", 1)
        self.assertEqual(code, 0)
        self.assertDecision(out, "rerun")
        self.assertIn("pty spike (macos-latest) (cancelled, 0 steps, waited 902s)", out)
        self.assertNotIn("keep the run red", out)

    def test_two_macos_jobs_without_a_runner_are_rerun(self):
        code, out = decide("macos-no-runner-two-jobs.json", 2)
        self.assertEqual(code, 0)
        self.assertDecision(out, "rerun")
        self.assertIn("go (macos-latest)", out)
        self.assertIn("attempt 3", out)

    def test_a_real_failure_is_never_rerun(self):
        code, out = decide("real-failure.json", 1)
        self.assertEqual(code, 0)
        self.assertDecision(out, "keep")
        self.assertIn("go test rest (windows-latest) (failure, 17 steps, not macOS)", out)
        self.assertIn("stays red", out)

    def test_attempt_three_is_not_rerun(self):
        code, out = decide("macos-no-runner.json", 3)
        self.assertEqual(code, 0)
        self.assertDecision(out, "keep")
        self.assertIn("already re-run 2 times", out)

    def test_windows_without_a_runner_is_not_excused(self):
        # CLAUDE.md rule 2: a Windows job is never excused.
        code, out = decide("windows-no-runner.json", 1)
        self.assertEqual(code, 0)
        self.assertDecision(out, "keep")
        self.assertIn("go test rest (windows-latest) (cancelled, 0 steps, not macOS)", out)

    def test_a_release_whose_macos_build_got_no_runner_is_rerun(self):
        code, out = decide("release-macos-no-runner.json", 1)
        self.assertEqual(code, 0)
        self.assertDecision(out, "rerun")
        self.assertIn("app build (macos-latest) (cancelled, 0 steps, waited 988s)", out)

    def test_an_iphone_build_without_a_runner_is_rerun(self):
        # Its runner is `xcode-27`, not `macos-…`: kept red by mistake at v0.250.12.
        code, out = decide("ios-release-no-runner.json", 1)
        self.assertEqual(code, 0)
        self.assertDecision(out, "rerun")
        self.assertIn("archive, sign, upload (cancelled, 0 steps, waited 1610s)", out)

    def test_app_latest_failed_for_want_of_the_macos_app_is_rerun(self):
        # v0.214.0 and, although release.yml was to skip the job, v0.250.0.
        code, out = decide("release-as-run.json", 1)
        self.assertEqual(code, 0)
        self.assertDecision(out, "rerun")
        self.assertIn("app-latest (failure, 5 steps)", out)
        self.assertNotIn("keep the run red", out)

    def test_app_latest_failed_with_the_macos_app_built_stays_red(self):
        jobs = json.loads((FIXTURES / "release-as-run.json").read_text(encoding="utf-8"))
        for j in jobs["jobs"]:
            if j["name"].startswith("app build (macos"):
                j["conclusion"], j["steps"] = "success", [{"name": "x"}]
        with tempfile.TemporaryDirectory() as d:
            f = pathlib.Path(d) / "built.json"
            f.write_text(json.dumps(jobs), encoding="utf-8")
            code, out = decide(f, 1)
        self.assertEqual(code, 0)
        self.assertDecision(out, "keep")
        self.assertIn("app-latest (failure, 5 steps, not macOS)", out)

    def test_a_short_wait_is_someone_cancelling(self):
        code, out = decide("macos-no-runner.json", 1, RERUN_MIN_WAIT=3600)
        self.assertEqual(code, 0)
        self.assertDecision(out, "keep")
        self.assertIn("more likely cancelled by someone", out)

    def test_pages_concatenated_by_paginate(self):
        # `gh api --paginate` writes one JSON object a page, back to back.
        with tempfile.TemporaryDirectory() as d:
            both = pathlib.Path(d) / "pages.json"
            both.write_text((FIXTURES / "real-failure.json").read_text(encoding="utf-8")
                            + "\n"
                            + (FIXTURES / "macos-no-runner.json").read_text(encoding="utf-8"),
                            encoding="utf-8")
            code, out = decide(both, 1)
        self.assertEqual(code, 0)
        self.assertDecision(out, "keep")

    def test_a_green_run_has_nothing_to_rerun(self):
        with tempfile.TemporaryDirectory() as d:
            green = pathlib.Path(d) / "green.json"
            green.write_text('{"total_count":1,"jobs":[{"name":"ui","conclusion":"success",'
                             '"steps":[{"name":"x"}],"labels":["ubuntu-latest"]}]}',
                             encoding="utf-8")
            code, out = decide(green, 1)
        self.assertEqual(code, 0)
        self.assertDecision(out, "keep")
        self.assertIn("nothing to re-run", out)

    def test_the_release_commits_skipped_macos_jobs_are_not_a_missing_runner(self):
        # ci.yml's release-commit push: `changes` switches every macOS job
        # off, and the jobs API lists each as skipped with no steps and its
        # macOS label. Skipped is a pass, never "GitHub gave it no runner".
        with tempfile.TemporaryDirectory() as d:
            run = pathlib.Path(d) / "release-push.json"
            skipped = ",".join(
                '{"name":"%s","conclusion":"skipped","steps":[],"labels":["macos-latest"],'
                '"started_at":"2026-12-04T10:00:00Z","completed_at":"2026-12-04T10:00:00Z"}' % n
                for n in ("go (macos-latest)", "pty spike (macos-latest)",
                          "app (macos-latest)", "app release cache (macos universal)"))
            run.write_text('{"total_count":7,"jobs":[' + skipped
                           + ',{"name":"changes","conclusion":"success","steps":[{"name":"x"}],'
                           '"labels":["ubuntu-latest"]},'
                           '{"name":"go cache (ubuntu-latest)","conclusion":"success",'
                           '"steps":[{"name":"x"}],"labels":["ubuntu-latest"]},'
                           '{"name":"app cache (windows-latest)","conclusion":"success",'
                           '"steps":[{"name":"x"}],"labels":["windows-latest"]}]}',
                           encoding="utf-8")
            code, out = decide(run, 1)
        self.assertEqual(code, 0)
        self.assertDecision(out, "keep")
        self.assertIn("nothing to re-run", out)
        self.assertNotIn("without a runner", out)

    def test_unreadable_input_decides_nothing(self):
        with tempfile.TemporaryDirectory() as d:
            bad = pathlib.Path(d) / "bad.json"
            bad.write_text("not json", encoding="utf-8")
            code, out = decide(bad, 1)
        self.assertEqual(code, 2)
        self.assertNotIn("decision=rerun", out)

    def test_usage(self):
        code, _ = decide("macos-no-runner.json", "x")
        self.assertEqual(code, 2)


if __name__ == "__main__":
    unittest.main()
