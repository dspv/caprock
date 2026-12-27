#!/usr/bin/env python3
"""Builds the npm packages of Caprock from a release's archives.

    scripts/npm-packages.py vX.Y.Z ARCHIVES OUTDIR

Seven folders in OUTDIR, ready for `npm publish`: @caprock/<os>-<cpu> for each
platform, with the release's own three programs, and `caprock`, a launcher
that has them as optional dependencies, so npm installs the one that fits.
Nothing is compiled or downloaded at install time. OUTDIR/order.txt lists the
folders in the order to publish them: `caprock` last, as it needs the others.

The page is packaging/pypi/PYPI.md with npm's commands (PAGE below), so the
two say the same. Used by packaging/npm/publish.sh and .github/workflows/npm.yml.
"""
import json
import os
import re
import sys
import tomllib

import release_archives

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
# The release's name for a platform, and Node's os and cpu.
PLATFORMS = {
    "darwin_arm64": ("darwin", "arm64"),
    "darwin_amd64": ("darwin", "x64"),
    "linux_arm64": ("linux", "arm64"),
    "linux_amd64": ("linux", "x64"),
    "windows_arm64": ("win32", "arm64"),
    "windows_amd64": ("win32", "x64"),
}
# PyPI's words, and npm's in their place. Each must be on the page.
PAGE = [
    ("written in Go, and it has no Python dependencies.", "written in Go. Node.js is needed only to start it."),
    ("uvx caprock cost", "npx caprock cost"),
    ("?ref=pypi", "?ref=npm"),
    ("uv tool install caprock      # or: pipx install caprock", "npm install -g caprock"),
]


def die(msg):
    sys.exit(f"npm-packages: {msg}")


def page():
    with open(os.path.join(ROOT, "packaging", "pypi", "PYPI.md"), encoding="utf-8") as f:
        s = f.read()
    for old, new in PAGE:
        if old not in s:
            die(f"the PyPI page no longer says {old!r}: correct PAGE")
        s = s.replace(old, new)
    s, n = re.subn(r"## Coming from version 0\.3 or older\?\n.*?(?=^## )", "", s, flags=re.DOTALL | re.MULTILINE)
    if n != 1:
        die("the PyPI page has no section on version 0.3 to leave out")
    for word in ("uvx", "pipx", "uv tool", "Python"):
        if word in s:
            die(f"npm's page would say {word!r}")
    return s


def write(path, data, mode=0o644):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "wb") as f:
        f.write(data if isinstance(data, bytes) else data.encode())
    os.chmod(path, mode)


def main():
    if len(sys.argv) != 4 or not re.fullmatch(r"v\d+\.\d+\.\d+", sys.argv[1]):
        die("usage: npm-packages.py vX.Y.Z ARCHIVES OUTDIR")
    version, archives, out = sys.argv[1][1:], sys.argv[2], sys.argv[3]
    if os.path.exists(out) and os.listdir(out):
        die(f"{out} is not empty")
    with open(os.path.join(ROOT, "packaging", "pypi", "pyproject.toml"), "rb") as f:
        about = tomllib.load(f)["project"]
    common = {
        "version": version,
        "license": about["license"],
        "author": about["authors"][0]["name"],
        "homepage": about["urls"]["Homepage"],
        "repository": {"type": "git", "url": "git+https://github.com/dspv/caprock.git"},
        "bugs": {"url": about["urls"]["Issues"]},
        "publishConfig": {"access": "public"},
    }
    order = []
    for platform, (os_, cpu) in PLATFORMS.items():
        try:
            files = release_archives.files(archives, version, platform)
        except release_archives.Bad as e:
            die(e)
        name = f"@caprock/{os_}-{cpu}"
        folder = f"{os_}-{cpu}"
        for p in release_archives.programs(platform):
            write(os.path.join(out, folder, "bin", p), files[p], 0o755)
        write(os.path.join(out, folder, "LICENSE"), files["LICENSE"])
        write(os.path.join(out, folder, "README.md"),
              f"# {name}\n\nThe programs of [Caprock](https://caprock.dev) for {os_} {cpu}. "
              "Install [`caprock`](https://www.npmjs.com/package/caprock), which brings the one for your computer.\n")
        write(os.path.join(out, folder, "package.json"), json.dumps(
            {"name": name, "description": f"Caprock's programs for {os_} {cpu}. Install the package caprock instead.", **common,
             "os": [os_], "cpu": [cpu], "files": ["bin"], "preferUnplugged": True}, indent=2) + "\n")
        order.append(folder)
    main_ = os.path.join(out, "caprock")
    with open(os.path.join(ROOT, "packaging", "npm", "caprock.js"), encoding="utf-8") as f:
        write(os.path.join(main_, "bin", "caprock.js"), f.read(), 0o755)
    write(os.path.join(main_, "LICENSE"), files["LICENSE"])
    write(os.path.join(main_, "README.md"), page())
    write(os.path.join(main_, "package.json"), json.dumps(
        {"name": "caprock", "description": about["description"], "keywords": about["keywords"], **common,
         "bin": {"caprock": "bin/caprock.js"}, "files": ["bin"], "engines": {"node": ">=18"},
         "optionalDependencies": {f"@caprock/{o}-{c}": version for o, c in PLATFORMS.values()}}, indent=2) + "\n")
    order.append("caprock")
    write(os.path.join(out, "order.txt"), "\n".join(order) + "\n")
    print(f"{len(order)} packages of {version} in {out}")


if __name__ == "__main__":
    main()
