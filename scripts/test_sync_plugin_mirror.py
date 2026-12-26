"""Tests for scripts/sync-plugin-mirror.py (run: make test-scripts). No network: the tree it writes, never the push."""

import importlib.util
import json
import os
import re
import shutil
import subprocess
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
        for name in ("README.md", "caprock-mcp"):
            theirs = os.path.join(self.out, name if name == "README.md" else os.path.join("scripts", name))
            self.assertEqual(read(theirs), read(ROOT, "scripts", "plugin-mirror", name))
        cmd = os.path.join("scripts", "caprock-mcp.cmd")
        self.assertEqual(read(self.out, cmd), read(ROOT, "plugins", "caprock", cmd))
        if os.name != "nt":
            self.assertTrue(os.access(os.path.join(self.out, "scripts", "caprock-mcp"), os.X_OK))

    def test_the_launcher_has_no_variables_or_substitutions(self):
        # The directory holds a script that starts a server for a reviewer when it has either.
        mod.write(self.out)
        text = read(self.out, "scripts", "caprock-mcp")
        self.assertNotRegex(text, r"[$`]")
        self.assertNotRegex(text, r"(?m)^\s*\w+=")

    @unittest.skipIf(os.name == "nt", "caprock-mcp.cmd is the launcher on Windows")
    def test_the_launcher_finds_caprock_by_name_then_in_the_apps_folder(self):
        mod.write(self.out)
        launcher = os.path.join(self.out, "scripts", "caprock-mcp")
        for place in ("on-path", "Library/Application Support/caprock/bin", ".config/caprock/bin"):
            with self.subTest(place), tempfile.TemporaryDirectory() as home:
                folder = os.path.join(home, place)
                os.makedirs(folder)
                exe = os.path.join(folder, "caprock")
                with open(exe, "w", encoding="utf-8") as f:
                    f.write('#!/bin/sh\necho "$0|$*"\n')
                os.chmod(exe, 0o755)
                # Only the stand-in is on PATH: a caprock installed here must not answer for it.
                env = {"HOME": home, "PATH": os.path.join(home, "on-path")}
                got = subprocess.run([shutil.which("sh"), launcher], env=env, capture_output=True, text=True, check=True)
                self.assertEqual(got.stdout.strip(), f"{exe}|mcp")

    def test_the_readme_passes_the_directorys_word_check(self):
        mod.write(self.out)
        text = read(self.out, "README.md")
        for word in ("```", "<img", "/plugin", "plugin install", "marketplace add", "claude mcp", "settings.json", ".mcp.json",
                     "CLAUDE.md", "AGENTS.md", "npm", "npx", "brew", "winget", "scoop", "curl ", "$"):
            self.assertNotIn(word.lower(), text.lower())
        self.assertIn("https://caprock.dev/install", text)
        self.assertGreaterEqual(len(re.findall(r'(?m)^- \*"[^"]+\?"\*', text)), 3, "example prompts")

    def test_is_a_gemini_extension_of_the_same_version(self):
        version = mod.write(self.out)
        ext = json.loads(read(self.out, "gemini-extension.json"))
        self.assertEqual((ext["name"], ext["version"]), ("caprock", version))
        # The name the app and `gemini mcp add` use: Gemini CLI then keeps one server, the user's own.
        self.assertEqual(list(ext["mcpServers"]), ["caprock"])
        path = ext["mcpServers"]["caprock"]["command"].replace("${extensionPath}", self.out).replace("${/}", os.sep)
        self.assertTrue(os.path.isfile(path), path)
        self.assertIn("https://caprock.dev/install", ext["description"])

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
