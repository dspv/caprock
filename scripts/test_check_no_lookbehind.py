"""Tests for check-no-lookbehind.py: a built chunk with a lookbehind fails, one without passes."""

import importlib.util
import io
import os
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("check_no_lookbehind", os.path.join(HERE, "check-no-lookbehind.py"))
mod = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)


def run(*dirs: str) -> tuple[int, str]:
    out = io.StringIO()
    with redirect_stdout(out), redirect_stderr(out):
        code = mod.main(list(dirs))
    return code, out.getvalue()


class CheckNoLookbehind(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.dir = os.path.join(self.tmp.name, "assets")
        os.makedirs(self.dir)

    def tearDown(self):
        self.tmp.cleanup()

    def write(self, name: str, text: str):
        with open(os.path.join(self.dir, name), "w", encoding="utf-8") as f:
            f.write(text)

    def test_clean_bundle_passes(self):
        self.write("a.js", "var a=/(?:x)(?!y)(?<name>z)/g;")
        self.write("b.css", "a{content:'(?<='}")
        self.assertEqual(run(self.tmp.name)[0], 0)

    def test_literal_and_string_lookbehind_fail(self):
        for text in ("var a=/(?<![\\w])x/g;", 'var b=RegExp("(?<=a)b");'):
            with self.subTest(text=text):
                self.write("c.js", text)
                code, out = run(self.tmp.name)
                self.assertEqual(code, 1)
                self.assertIn("c.js", out)
                self.assertIn("16.4", out)

    def test_missing_dir_or_no_args_is_a_usage_error(self):
        self.assertEqual(run(os.path.join(self.tmp.name, "nope"))[0], 2)
        self.assertEqual(run()[0], 2)


if __name__ == "__main__":
    unittest.main()
