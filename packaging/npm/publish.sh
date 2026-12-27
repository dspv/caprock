#!/usr/bin/env bash
# publish.sh DIR [npm publish options]: publishes the packages
# scripts/npm-packages.py made in DIR, `@caprock/cli` last. Stops at the first
# error; run again, it skips what npm has already. Options are passed on:
# --dry-run tries everything and publishes nothing.
set -euo pipefail
dir=$1
shift
while read -r p <&3; do
  name=$(node -p 'require(require("path").resolve(process.argv[1])).name' "$dir/$p/package.json")
  version=$(node -p 'require(require("path").resolve(process.argv[1])).version' "$dir/$p/package.json")
  if [ "$(npm view "$name@$version" version 2>/dev/null)" = "$version" ]; then
    echo "$name $version: on npm already"
    continue
  fi
  echo "$name $version"
  (cd "$dir/$p" && npm publish --access public "$@") || { echo "stopped at $name; run the same command again to go on"; exit 1; }
done 3<"$dir/order.txt" # not stdin: npm asks for the security key there
echo "all published"
