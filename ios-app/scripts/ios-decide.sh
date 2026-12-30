#!/usr/bin/env bash
# Decides whether ios-release builds and what version it gives the build
# (README § Release). By hand: as the run's inputs say. On a release tag: only
# when what the app would carry differs from the last iOS release, so a
# desktop-only release makes no App Store version (owner, 2026-12-17).
#
# "Differs" is measured, not guessed: the phone's page is built in remote mode
# at this commit and at the last `ios/<version>` tag, and the files compared
# byte for byte (the build is reproducible: no version, date or commit is
# compiled in); a change to the native project, the Capacitor config or the
# app's packages counts too (not the store texts, README or these scripts). The version is the last one's minor plus one.
#
# Writes build, version, submit, destination, signing and whats_new to
# $GITHUB_OUTPUT. Needs the full history with tags (fetch-depth: 0).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)

out() { echo "$1=$2" >>"${GITHUB_OUTPUT:-/dev/stdout}"; }
say() { echo "ios-decide: $*"; }

if [ "${EVENT:-}" = "workflow_dispatch" ]; then
  out version "$INPUT_VERSION"
  out submit "$INPUT_SUBMIT"
  out destination "$INPUT_DESTINATION"
  out signing "$INPUT_SIGNING"
  out whats_new "$INPUT_WHATS_NEW"
  if [ -n "${INPUT_SUBMIT_BUILD:-}" ]; then out build no; else out build yes; fi
  exit 0
fi

last=$(git tag -l 'ios/*' --sort=-v:refname | head -1)
if [ -z "$last" ]; then
  say "no ios/* tag yet: nothing to compare with, no build"
  echo "::notice::No ios/* tag yet: the iOS app was not built (tag the last released commit ios/<version>)"
  out build no; out submit no
  exit 0
fi
say "last iOS release: $last ($(git rev-parse --short "$last"))"

changed=""
if ! git diff --quiet "$last" HEAD -- ios-app/ios ios-app/capacitor.config.json ios-app/package.json ios-app/package-lock.json; then
  changed="ios-app/ changed"
fi

hash_page() { (cd "$1/ui/dist-remote" && find . -type f | LC_ALL=C sort | xargs sha256sum); }
build_page() { (cd "$1/ui" && bash "$here/npm-ci.sh" && npx vite build --mode remote >/dev/null); }

if [ -z "$changed" ]; then
  root=$(git rev-parse --show-toplevel)
  base="${RUNNER_TEMP:-/tmp}/ios-base"
  rm -rf "$base"
  git worktree add --quiet --detach "$base" "$last"
  build_page "$root"
  build_page "$base"
  if ! diff <(hash_page "$base") <(hash_page "$root") >"${RUNNER_TEMP:-/tmp}/ios-page.diff"; then
    changed="the phone's page changed ($(grep -c '^[<>]' "${RUNNER_TEMP:-/tmp}/ios-page.diff") file lines)"
  fi
  git worktree remove --force "$base"
fi

if [ -z "$changed" ]; then
  say "nothing the app carries changed since $last: no build"
  echo "::notice::The iOS app carries nothing new since $last: no App Store version made"
  out build no; out submit no
  exit 0
fi

v=${last#ios/}
major=${v%%.*}; minor=${v#*.}; minor=${minor%%.*}
next="$major.$((minor + 1))"
say "$changed: building $next"
out build yes
out version "$next"
out submit review
out destination upload
out signing auto
out whats_new "Fixes and improvements."
