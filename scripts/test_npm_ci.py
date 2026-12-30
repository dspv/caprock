"""Tests for ios-app/scripts/npm-ci.sh, with a stand-in npm that fails as often as told.

    python3 -m unittest discover -s scripts -p 'test_*.py'   (make test-scripts)
"""

import os
import pathlib
import shutil
import subprocess
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parent.parent / "ios-app" / "scripts" / "npm-ci.sh"

NPM = """#!/bin/sh
echo "$*" >>"$CALLS"
[ "$(wc -l <"$CALLS")" -gt "$FAILS" ]
"""


@unittest.skipIf(os.name == "nt" or not shutil.which("bash"), "the script runs on macOS and Linux")
class NpmCi(unittest.TestCase):
    def run_it(self, fails):
        with tempfile.TemporaryDirectory() as d:
            npm = pathlib.Path(d, "npm")
            npm.write_text(NPM)
            npm.chmod(0o755)
            calls = pathlib.Path(d, "calls")
            env = {**os.environ, "PATH": f"{d}{os.pathsep}{os.environ['PATH']}", "CALLS": str(calls), "FAILS": str(fails), "NPM_CI_WAITS": "0 0"}
            r = subprocess.run(["bash", str(SCRIPT), "--ignore-scripts"], cwd=d, env=env, capture_output=True, text=True)
            return r, calls.read_text().splitlines()

    def test_once_when_it_works(self):
        r, calls = self.run_it(0)
        self.assertEqual((r.returncode, len(calls)), (0, 1), r.stderr)
        self.assertTrue(calls[0].startswith("ci ") and calls[0].endswith("--ignore-scripts"), calls)

    def test_again_after_a_lost_network(self):
        r, calls = self.run_it(2)
        self.assertEqual((r.returncode, len(calls)), (0, 3), r.stderr)

    def test_a_real_failure_still_fails(self):
        r, calls = self.run_it(99)
        self.assertEqual((r.returncode, len(calls)), (1, 3), r.stderr)
        self.assertIn("failed 3 times", r.stderr)


if __name__ == "__main__":
    unittest.main()
