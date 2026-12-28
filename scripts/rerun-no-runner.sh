#!/usr/bin/env bash
# Decide whether a finished `ci` run on master, or a `release` run for a tag,
# is re-run because GitHub never gave a macOS job a runner
# (.github/workflows/rerun-no-runner.yml).
#
#   scripts/rerun-no-runner.sh JOBS_JSON RUN_ATTEMPT
#
# JOBS_JSON is the run attempt's jobs as the REST API returns them
# (GET …/actions/runs/{id}/attempts/{n}/jobs), one page or several pages
# concatenated, as `gh api --paginate` writes them. RUN_ATTEMPT is that
# attempt's number.
#
# The first line printed is `decision=rerun` or `decision=keep`; the rest is a
# Markdown report for the job summary. It exits 0 whenever it decided, 2 on a
# usage error or JSON it cannot read (the workflow then re-runs nothing).
#
# Re-run only when every job that did not pass is a macOS job that ran zero
# steps (cancelled or failed: the runner GitHub never gave it), at least one
# of them waited RERUN_MIN_WAIT seconds for a machine (default 600, as the
# daemon's own auto-rerun: one that ended sooner was more likely cancelled by
# someone), and the attempt is below RERUN_MAX_ATTEMPT (default 3, so a run is
# re-run at most twice). A job that ran steps and failed is a real failure; a
# Windows or Linux job without a runner is not excused (CLAUDE.md rule 2).
# Both keep the run red.
#
# GitHub's macOS images are asked for as `macos-…`, and as `xcode-…` by the iOS
# workflows: v0.250.12's iPhone build sat 27 minutes in the queue on 2026-12-28
# and was not started again, because only the first was known here.
#
# One job is a consequence, not a failure of its own: `app-latest` of a release
# whose macOS app build got no runner. It fails because the .dmg is missing.
# release.yml means to skip it then, but its condition reads the build's
# result, and at v0.250.0 (2026-12-26) the job ran although the build was
# listed as cancelled. Re-running the failed jobs re-runs it too.
set -euo pipefail

usage() {
  echo "usage: $0 JOBS_JSON RUN_ATTEMPT" >&2
  exit 2
}

[ "$#" -eq 2 ] || usage
jobs_file=$1
attempt=$2
[ -r "$jobs_file" ] || usage
[[ "$attempt" =~ ^[1-9][0-9]*$ ]] || usage

max_attempt=${RERUN_MAX_ATTEMPT:-3}
min_wait=${RERUN_MIN_WAIT:-600}

# One TSV row per job: name, conclusion, steps run, macOS?, seconds waited.
rows=$(jq -r -s '
  [.[] | .jobs // [] | .[]]
  | .[]
  | [ .name,
      (.conclusion // "none"),
      ((.steps // []) | length),
      (if any((.labels // [])[]; test("^(macos|xcode)-")) then "macOS" else "not macOS" end),
      ((try ((.completed_at | fromdateiso8601) - (.started_at | fromdateiso8601)) catch 0) // 0)
    ]
  | @tsv' "$jobs_file") || {
  echo "decision=keep"
  echo "Could not read the jobs list; nothing re-run." >&2
  exit 2
}

# The macOS app build, when it is one GitHub gave no runner.
no_app_build=$(awk -F'\t' '$1 ~ /^app build \(macos/ && ($2 == "cancelled" || $2 == "failure") && $3 == 0 && $4 == "macOS"' <<<"$rows")

excused=()
follows=()
real=()
waited=0
while IFS=$'\t' read -r name conclusion steps os wait; do
  [ -n "$name" ] || continue
  case "$conclusion" in
    success | skipped | neutral) continue ;;
  esac
  if [ "$os" = macOS ] && [ "$steps" = 0 ] && { [ "$conclusion" = cancelled ] || [ "$conclusion" = failure ]; }; then
    excused+=("$name ($conclusion, 0 steps, waited ${wait%.*}s)")
    if [ "${wait%.*}" -ge "$min_wait" ]; then
      waited=1
    fi
  elif [ "$name" = app-latest ] && [ "$conclusion" = failure ] && [ -n "$no_app_build" ]; then
    follows+=("$name ($conclusion, $steps steps)")
  else
    real+=("$name ($conclusion, $steps steps, $os)")
  fi
done <<<"$rows"

decision=keep
if [ "${#real[@]}" -gt 0 ]; then
  why="a job that GitHub did give a runner, or a non-macOS job, did not pass: the run stays red"
elif [ "${#excused[@]}" -eq 0 ]; then
  why="no job failed: nothing to re-run"
elif [ "$attempt" -ge "$max_attempt" ]; then
  why="attempt $attempt: already re-run $((max_attempt - 1)) times, left to a person"
elif [ "$waited" = 0 ]; then
  why="no macOS job waited ${min_wait}s for a runner: more likely cancelled by someone than starved"
else
  decision=rerun
  why="every job that did not pass is a macOS job GitHub never gave a runner: re-running the failed jobs (attempt $((attempt + 1)))"
fi

echo "decision=$decision"
echo "### Re-run jobs GitHub never ran: $decision"
echo
echo "Attempt $attempt: $why."
if [ "${#excused[@]}" -gt 0 ]; then
  echo
  echo "macOS jobs without a runner:"
  for j in "${excused[@]}"; do echo "- $j"; done
fi
if [ "${#follows[@]}" -gt 0 ]; then
  echo
  echo "Failed for want of the macOS app:"
  for j in "${follows[@]}"; do echo "- $j"; done
fi
if [ "${#real[@]}" -gt 0 ]; then
  echo
  echo "Jobs that keep the run red:"
  for j in "${real[@]}"; do echo "- $j"; done
fi
