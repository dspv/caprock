#!/usr/bin/env bash
# try.sh DIR VERSION: installs `@caprock/cli` from the packages in DIR as npm would
# from the registry, and runs it: the launcher and this computer's platform
# package, which npm refuses when its os or cpu is another. Used by
# .github/workflows/npm.yml.
set -euo pipefail
dir=$(cd "$1" && pwd) version=$2
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/tgz" "$tmp/app"
here=$(node -p 'process.platform + "-" + process.arch')
(cd "$tmp/tgz" && npm pack --silent "$dir/$here" "$dir/cli" >/dev/null)
cd "$tmp/app"
echo '{"private":true}' >package.json
npm install --silent --no-audit --no-fund --omit=optional "$tmp/tgz/caprock-$here-$version.tgz" "$tmp/tgz/caprock-cli-$version.tgz"
npx --no-install caprock version | tee "$tmp/out"
grep -qF "caprock $version " "$tmp/out"
export CAPROCK_DATA_DIR="$tmp/data"
echo '{}' | "node_modules/@caprock/$here/bin/caprock-hook"
npx --no-install caprock cost --since 1d
# The program's exit code comes through the launcher.
if npx --no-install caprock no-such-command 2>/dev/null; then echo "an error exited 0"; exit 1; fi
echo "ok"
