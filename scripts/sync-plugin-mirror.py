#!/usr/bin/env python3
"""Brings the plugin's mirror repository, dspv/caprock-plugin, up to this checkout.

    scripts/sync-plugin-mirror.py            # clone it, say what would change, push nothing
    scripts/sync-plugin-mirror.py --push     # and commit and push that

Claude's plugin directory reads the plugin from a repository of its own. The
mirror is plugins/caprock with five differences, all made here: its README and
its macOS and Linux launcher are the ones in scripts/plugin-mirror (what the
directory's check asks of them is in docs/RELEASING.md), its marketplace.json is
this repository's with the plugin at the root, plugin.json names the mirror as
its repository, and gemini-extension.json, with the plugin's version, makes it
an extension for Gemini CLI too. Files the plugin
no longer has are removed from the mirror.

By hand, never from release.yml: each push is a new version for the directory
to review (docs/RELEASING.md § The plugin's mirror). The sync used to be a
script outside this repository, and stopped when that was lost (2026-11-24).
"""
import json
import os
import shutil
import subprocess
import sys
import tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
MIRROR = "https://github.com/dspv/caprock-plugin"
SOURCES = ("plugins/caprock", "scripts/plugin-mirror", ".claude-plugin")


def dump(path, value):
    with open(path, "w", encoding="utf-8", newline="\n") as f:
        json.dump(value, f, indent=2, ensure_ascii=False)
        f.write("\n")


def load(*path):
    with open(os.path.join(*path), encoding="utf-8") as f:
        return json.load(f)


def write(out, root=ROOT):
    """Makes `out` the mirror's tree, its .git kept; returns the plugin's version."""
    for name in os.listdir(out):
        if name == ".git":
            continue
        path = os.path.join(out, name)
        shutil.rmtree(path) if os.path.isdir(path) else os.remove(path)
    shutil.copytree(os.path.join(root, "plugins", "caprock"), out, dirs_exist_ok=True)
    own = os.path.join(root, "scripts", "plugin-mirror")
    shutil.copyfile(os.path.join(own, "README.md"), os.path.join(out, "README.md"))
    shutil.copy(os.path.join(own, "caprock-mcp"), os.path.join(out, "scripts", "caprock-mcp"))
    plugin = load(out, ".claude-plugin", "plugin.json")
    plugin["repository"] = MIRROR
    dump(os.path.join(out, ".claude-plugin", "plugin.json"), plugin)
    market = load(root, ".claude-plugin", "marketplace.json")
    for p in market["plugins"]:
        p["source"] = "./"
    dump(os.path.join(out, ".claude-plugin", "marketplace.json"), market)
    dump(os.path.join(out, "gemini-extension.json"), {**load(own, "gemini-extension.json"), "version": plugin["version"]})
    return plugin["version"]


def git(*args, cwd):
    return subprocess.run(["git", *args], cwd=cwd, check=True, capture_output=True, text=True).stdout


def main(argv):
    if argv not in ([], ["--push"]):
        raise SystemExit(__doc__)
    if git("status", "--porcelain", "--", *SOURCES, cwd=ROOT):
        raise SystemExit("sync-plugin-mirror: the plugin has changes not committed here; commit them first")
    with tempfile.TemporaryDirectory() as tmp:
        out = os.path.join(tmp, "mirror")
        git("clone", "--quiet", MIRROR, out, cwd=tmp)
        version = write(out)
        git("add", "--all", cwd=out)
        changed = git("diff", "--cached", "--stat", cwd=out)
        if not changed:
            print(f"The mirror already is {version}.")
            return
        print(changed, end="")
        if not argv:
            print(f"Would become {version}. Nothing pushed; --push does.")
            return
        git("commit", "--quiet", "-m", f"chore: sync with dspv/caprock {version}", cwd=out)
        git("push", "--quiet", "origin", "HEAD", cwd=out)
        print(f"Pushed {version} to {MIRROR}.")


if __name__ == "__main__":
    main(sys.argv[1:])
