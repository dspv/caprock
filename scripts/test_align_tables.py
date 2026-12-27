"""Tests for align-tables.py: a bar inside a cell stays, and no text is ever dropped."""

import importlib.util
import io
import os
import sys
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from unittest import mock

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("align_tables", os.path.join(HERE, "align-tables.py"))
mod = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)


class AlignTables(unittest.TestCase):
    def run_on(self, text: str, *flags: str) -> tuple[int, str, str]:
        """Exit code, the file afterwards, and what was printed."""
        with tempfile.TemporaryDirectory() as d:
            path = os.path.join(d, "a.md")
            with open(path, "w", encoding="utf-8") as f:
                f.write(text)
            out = io.StringIO()
            with mock.patch.object(sys, "argv", ["align-tables.py", *flags, path]), redirect_stdout(out), redirect_stderr(out):
                code = mod.main()
            with open(path, encoding="utf-8") as f:
                return code, f.read(), out.getvalue()

    def test_escaped_bar_stays_in_its_cell(self):
        code, got, _ = self.run_on("| System | Command |\n| --- | --- |\n| Linux | `curl x \\| sh` |\n")
        self.assertEqual(code, 0)
        self.assertEqual(got, "| System | Command        |\n| ------ | -------------- |\n| Linux  | `curl x \\| sh` |\n")
        self.assertEqual(self.run_on(got, "--check")[0], 0)

    def test_short_row_is_padded(self):
        _, got, _ = self.run_on("| A | B |\n| --- | --- |\n| one |\n")
        self.assertEqual(got, "| A   | B |\n| --- | - |\n| one |   |\n")

    def test_extra_cells_are_an_error_and_the_file_is_kept(self):
        text = "| A | B |\n| --- | --- |\n| 1 | `x | sh` |\n"
        for flags in ([], ["--check"]):
            code, got, said = self.run_on(text, *flags)
            self.assertEqual(code, 1)
            self.assertEqual(got, text)
            self.assertIn("more cells than the header", said)


if __name__ == "__main__":
    unittest.main()
