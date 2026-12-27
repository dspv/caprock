#!/usr/bin/env bash
# packages-tried.sh OWNER/REPO RUN: may this run of pypi.yml or npm.yml
# publish? Every "installs and runs" job must have passed. One exception: a Mac
# job GitHub never gave a machine (it ends with no step run) is a warning, as
# in ci.yml's verdict, since a release would otherwise wait for hours on a
# queue that says nothing about the packages. A Mac job that ran and failed
# still stops it.
set -euo pipefail
gh api --paginate "repos/$1/actions/runs/$2/jobs?per_page=100" --jq '.jobs[]' | jq -rs '
  map(select(.name | startswith("installs and runs ("))) as $j
  | ($j | map(select(.conclusion != "success"))) as $not
  | ($not | map(select((.name | contains("macos")) and ((.steps // []) | length) == 0 and (.conclusion == "cancelled" or .conclusion == "failure")))) as $norunner
  | if ($j | length) < 2 then "bad: only \($j | length) jobs found"
    elif ($not | length) > ($norunner | length) then "bad: " + ($not - $norunner | map("\(.name): \(.conclusion)") | join(", "))
    elif ($norunner | length) > 0 then "warn: GitHub gave no machine for " + ($norunner | map(.name) | join(", "))
    else "ok" end' | {
  read -r answer
  case "$answer" in
    ok) echo "every system passed" ;;
    warn:*) echo "::warning::${answer#warn: }; published without it" ;;
    *) echo "::error::${answer#bad: }"; exit 1 ;;
  esac
}
