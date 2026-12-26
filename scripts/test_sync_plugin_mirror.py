"""Tests for scripts/sync-plugin-mirror.py (run: make test-scripts). No network: the tree it writes, never the push."""

import importlib.util
import json
import os
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
spec = importlib.util.spec_from_file_location("sync_plugin_mirror", os.path.join(HERE, "sync-plugin-mirror.py"))
mod = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)


def read(*path):
    with open(os.path.join(*path), encoding="utf-8") as f:
        return f.read()


class Mirror(unittest.TestCase):
    def setUp(self):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        self.out = d.name

    def test_is_the_plugin_at_the_root_under_the_mirrors_name(self):
        version = mod.write(self.out)
        ours = json.loads(read(ROOT, "plugins", "caprock", ".claude-plugin", "plugin.json"))
        theirs = json.loads(read(self.out, ".claude-plugin", "plugin.json"))
        self.assertEqual(version, ours["version"])
        self.assertEqual(theirs, {**ours, "repository": mod.MIRROR})
        market = json.loads(read(self.out, ".claude-plugin", "marketplace.json"))
        self.assertEqual([p["source"] for p in market["plugins"]], ["./"])
        self.assertIn("marketplace add dspv/caprock-plugin", read(self.out, "README.md"))
        for name in ("caprock-mcp", "caprock-mcp.cmd"):
            self.assertEqual(read(self.out, "scripts", name), read(ROOT, "plugins", "caprock", "scripts", name))
        if os.name != "nt":
            self.assertTrue(os.access(os.path.join(self.out, "scripts", "caprock-mcp"), os.X_OK))

    def test_drops_what_the_plugin_no_longer_has_and_keeps_git(self):
        os.makedirs(os.path.join(self.out, ".git"))
        os.makedirs(os.path.join(self.out, "old"))
        for path in (".git/HEAD", "old/file", "gone.md"):
            with open(os.path.join(self.out, path), "w", encoding="utf-8") as f:
                f.write("x")
        mod.write(self.out)
        self.assertTrue(os.path.exists(os.path.join(self.out, ".git", "HEAD")))
        self.assertFalse(os.path.exists(os.path.join(self.out, "old")))
        self.assertFalse(os.path.exists(os.path.join(self.out, "gone.md")))


if __name__ == "__main__":
    unittest.main()
