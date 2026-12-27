#!/usr/bin/env bash
# Installs `caprock` from a folder of wheels into a new environment and runs
# it: pypi-try.sh DIST VERSION. pip alone chooses the wheel, so a wrong
# platform tag fails here. Used by .github/workflows/pypi.yml.
set -euo pipefail
dist=$1 version=$2
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
python3 -m venv "$tmp/v" 2>/dev/null || python -m venv "$tmp/v"
bin="$tmp/v/bin"
[ -d "$bin" ] || bin="$tmp/v/Scripts"
"$bin/python" -m pip install -q --disable-pip-version-check --no-index --find-links "$dist" "caprock==$version"
"$bin/caprock" version | tee "$tmp/out"
grep -qF "caprock $version " "$tmp/out"
# The hook takes an event on stdin and never fails (exit 0), daemon or not.
export CAPROCK_DATA_DIR="$tmp/data"
echo '{}' | "$bin/caprock-hook"
# A holder with nothing to hold ends by itself; what matters is that it starts.
"$bin/caprock-pty-host" </dev/null >/dev/null 2>"$tmp/err" || [ $? -lt 126 ] || { cat "$tmp/err"; exit 1; }
"$bin/caprock" cost --since 1d
echo "ok"
