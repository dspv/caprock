#!/usr/bin/env bash
# npm ci in the current folder, tried again when it fails: a runner that
# loses the network for a few minutes (ENETUNREACH, v0.253.0) outlasts npm's
# own retries, and the release then makes no iOS version. A failure that is
# not the network's fails the same way each time and is reported at the end.
# Arguments go to npm ci. NPM_CI_WAITS: seconds before each new try.
set -euo pipefail

read -r -a waits <<<"${NPM_CI_WAITS:-20 60 120}"
for wait in "${waits[@]}" last; do
  if npm ci --no-audit --no-fund --loglevel=error "$@"; then exit 0; fi
  if [ "$wait" = last ]; then break; fi
  echo "npm-ci: npm ci failed in $(basename "$PWD"), again in ${wait}s" >&2
  sleep "$wait"
done
echo "npm-ci: npm ci failed $((${#waits[@]} + 1)) times" >&2
exit 1
