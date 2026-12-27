#!/usr/bin/env python3
"""Builds the wheels of PyPI's `caprock` from a release's archives.

    scripts/pypi-wheels.py vX.Y.Z ARCHIVES OUTDIR

ARCHIVES holds the release's caprock_X.Y.Z_<os>_<arch> archives and its
checksums.txt; each archive is checked against it. Nothing is compiled: a wheel
holds the very programs of the release (caprock, caprock-hook and
caprock-pty-host) as scripts, and the LICENSE. One wheel per platform, no
Python code, no dependencies, no sdist.

The page on PyPI is packaging/pypi/PYPI.md; its name, links and classifiers
are packaging/pypi/pyproject.toml. The version is the release's. The same
archives give the same bytes (fixed dates, sorted names). Used by
.github/workflows/pypi.yml.
"""
import base64
import hashlib
import io
import os
import re
import struct
import sys
import tarfile
import tomllib
import zipfile

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PAGE = os.path.join(ROOT, "packaging", "pypi")
PROGRAMS = ["caprock", "caprock-hook", "caprock-pty-host"]
# The Linux builds are static (CGO_ENABLED=0), so they run on glibc and on musl.
PLATFORMS = {
    "darwin_arm64": ["macosx_{mac}_arm64"],
    "darwin_amd64": ["macosx_{mac}_x86_64"],
    "linux_amd64": ["manylinux2014_x86_64", "manylinux_2_17_x86_64", "musllinux_1_1_x86_64"],
    "linux_arm64": ["manylinux2014_aarch64", "manylinux_2_17_aarch64", "musllinux_1_1_aarch64"],
    "windows_amd64": ["win_amd64"],
    "windows_arm64": ["win_arm64"],
}


def die(msg):
    sys.exit(f"pypi-wheels: {msg}")


def checked(archives, name):
    """The archive's bytes, once its SHA-256 is the one checksums.txt lists."""
    with open(os.path.join(archives, "checksums.txt"), encoding="utf-8") as f:
        want = {n.lstrip("*"): h for h, n in (line.split() for line in f if line.strip())}
    with open(os.path.join(archives, name), "rb") as f:
        data = f.read()
    if want.get(name) != hashlib.sha256(data).hexdigest():
        die(f"{name} is not the file checksums.txt lists")
    return data


def contents(name, data):
    """The files of an archive by base name."""
    if name.endswith(".zip"):
        with zipfile.ZipFile(io.BytesIO(data)) as z:
            return {os.path.basename(n): z.read(n) for n in z.namelist() if not n.endswith("/")}
    with tarfile.open(fileobj=io.BytesIO(data)) as t:
        return {os.path.basename(m.name): t.extractfile(m).read() for m in t if m.isfile()}


def min_macos(program):
    """The oldest macOS a Mach-O program says it runs on (LC_BUILD_VERSION),
    as a wheel tag writes it: 13_0."""
    magic, _, _, _, ncmds = struct.unpack_from("<5I", program)
    if magic != 0xFEEDFACF:
        die("not a 64-bit Mach-O program")
    at = 32
    for _ in range(ncmds):
        cmd, size = struct.unpack_from("<2I", program, at)
        if cmd == 0x32:
            minos = struct.unpack_from("<I", program, at + 12)[0]
            major, minor = minos >> 16, minos >> 8 & 0xFF
            return f"{major}_0" if major >= 11 else f"{major}_{minor}"
        at += size
    die("the program does not say which macOS it needs")


def is_static(program):
    """Whether an ELF program names no dynamic loader (no PT_INTERP)."""
    if program[:5] != b"\x7fELF\x02":
        die("not a 64-bit ELF program")
    phoff = struct.unpack_from("<Q", program, 32)[0]
    size, num = struct.unpack_from("<2H", program, 54)
    return all(struct.unpack_from("<I", program, phoff + i * size)[0] != 3 for i in range(num))


def metadata(version):
    with open(os.path.join(PAGE, "pyproject.toml"), "rb") as f:
        p = tomllib.load(f)["project"]
    with open(os.path.join(PAGE, p["readme"]), encoding="utf-8") as f:
        page = f.read()
    lines = ["Metadata-Version: 2.4", f"Name: {p['name']}", f"Version: {version}", f"Summary: {p['description']}",
             f"Author: {p['authors'][0]['name']}", f"License-Expression: {p['license']}", "License-File: LICENSE",
             f"Keywords: {','.join(p['keywords'])}", f"Requires-Python: {p['requires-python']}"]
    lines += [f"Classifier: {c}" for c in p["classifiers"]]
    lines += [f"Project-URL: {k}, {v}" for k, v in p["urls"].items()]
    lines += ["Description-Content-Type: text/markdown", "", page]
    return "\n".join(lines)


def build(version, platform, archives, out):
    windows = platform.startswith("windows")
    name = f"caprock_{version}_{platform}" + (".zip" if windows else ".tar.gz")
    files = contents(name, checked(archives, name))
    programs = [p + (".exe" if windows else "") for p in PROGRAMS]
    for p in programs + ["LICENSE"]:
        if p not in files:
            die(f"{name} has no {p}")
    tags = PLATFORMS[platform]
    if platform.startswith("darwin"):
        # The three are built by one Go; the newest need decides.
        need = max((min_macos(files[p]) for p in programs), key=lambda v: [int(n) for n in v.split("_")])
        tags = [t.format(mac=need) for t in tags]
    elif platform.startswith("linux"):
        for p in programs:
            if not is_static(files[p]):
                die(f"{name}: {p} is not static, so it needs other tags than these")
    info = f"caprock-{version}.dist-info"
    wheel = "".join(["Wheel-Version: 1.0\nGenerator: caprock pypi-wheels\nRoot-Is-Purelib: false\n"] + [f"Tag: py3-none-{t}\n" for t in tags])
    entries = {f"caprock-{version}.data/scripts/{p}": files[p] for p in programs}
    entries[f"{info}/METADATA"] = metadata(version).encode()
    entries[f"{info}/WHEEL"] = wheel.encode()
    entries[f"{info}/licenses/LICENSE"] = files["LICENSE"]
    record = "".join(f"{n},sha256={base64.urlsafe_b64encode(hashlib.sha256(b).digest()).rstrip(b'=').decode()},{len(b)}\n"
                     for n, b in sorted(entries.items()))
    path = os.path.join(out, f"caprock-{version}-py3-none-{'.'.join(tags)}.whl")
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as z:
        # dist-info last, as the format recommends.
        for n, b in sorted(entries.items(), key=lambda e: (".dist-info/" in e[0], e[0])) + [(f"{info}/RECORD", (record + f"{info}/RECORD,,\n").encode())]:
            i = zipfile.ZipInfo(n, (1980, 1, 1, 0, 0, 0))
            i.external_attr = (0o100755 if "/scripts/" in n else 0o100644) << 16
            i.create_system = 3
            i.compress_type = zipfile.ZIP_DEFLATED
            z.writestr(i, b)
    print(f"{os.path.basename(path)}  {os.path.getsize(path) / 1e6:.1f} MB")


def main():
    if len(sys.argv) != 4 or not re.fullmatch(r"v\d+\.\d+\.\d+", sys.argv[1]):
        die("usage: pypi-wheels.py vX.Y.Z ARCHIVES OUTDIR")
    version = sys.argv[1][1:]
    os.makedirs(sys.argv[3], exist_ok=True)
    for platform in PLATFORMS:
        build(version, platform, sys.argv[2], sys.argv[3])


if __name__ == "__main__":
    main()
