"""The archives of a release, read for repacking (pypi-wheels.py,
npm-packages.py): each checked against the release's checksums.txt."""
import hashlib
import io
import os
import tarfile
import zipfile

PROGRAMS = ["caprock", "caprock-hook", "caprock-pty-host"]


class Bad(Exception):
    pass


def files(archives, version, platform):
    """The files of caprock_<version>_<platform>'s archive by base name, the
    three programs under their names there (.exe on Windows)."""
    windows = platform.startswith("windows")
    name = f"caprock_{version}_{platform}" + (".zip" if windows else ".tar.gz")
    with open(os.path.join(archives, "checksums.txt"), encoding="utf-8") as f:
        want = {n.lstrip("*"): h for h, n in (line.split() for line in f if line.strip())}
    with open(os.path.join(archives, name), "rb") as f:
        data = f.read()
    if want.get(name) != hashlib.sha256(data).hexdigest():
        raise Bad(f"{name} is not the file checksums.txt lists")
    if windows:
        with zipfile.ZipFile(io.BytesIO(data)) as z:
            out = {os.path.basename(n): z.read(n) for n in z.namelist() if not n.endswith("/")}
    else:
        with tarfile.open(fileobj=io.BytesIO(data)) as t:
            out = {os.path.basename(m.name): t.extractfile(m).read() for m in t if m.isfile()}
    for p in programs(platform) + ["LICENSE"]:
        if p not in out:
            raise Bad(f"{name} has no {p}")
    return out


def programs(platform):
    return [p + (".exe" if platform.startswith("windows") else "") for p in PROGRAMS]
