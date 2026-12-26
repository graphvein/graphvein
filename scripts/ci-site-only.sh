#!/usr/bin/env bash
# Says whether a pull request changed only the website (site/) since a push
# of it that passed the full CI matrix, so that ci.yml can run the website's
# checks alone. Called by the `changes` job of .github/workflows/ci.yml,
# exercised offline by scripts/test-ci-site-only.sh.
#
# Usage: bash scripts/ci-site-only.sh BASE HEAD
#   BASE  the commit of main the pull request is merged with
#   HEAD  the pull request's head commit
#
# site_only=true needs an earlier commit H of the pull request with
# - BASE an ancestor of H, so that H was tested with the same main,
# - a successful pull_request run of ci.yml on H whose jobs postgres and
#   main (Windows, macOS) each succeeded, and
# - no file outside site/ changed between H and HEAD (documentation outside
#   site/ counts as a change: tests read some of it).
# A run that itself tested the website alone counts: its code is that of the
# full run it followed. site/ is a Go module of its own that the program does
# not import. Anything else, a failed lookup included, answers false and the
# full matrix runs. Exits 0 with either answer; exit 2 is a usage error.
#
# Reads the API through `gh api` with GH_TOKEN (actions: read).
# Bash 3.2 compatible.
set -euo pipefail

REQUIRED_JOBS='postgres
main (windows-2025)
main (macos-15)'

repo=${GITHUB_REPOSITORY:-}
if [ -z "$repo" ] || [ $# -ne 2 ]; then
  echo "usage: GITHUB_REPOSITORY=owner/name bash scripts/ci-site-only.sh BASE HEAD" >&2
  exit 2
fi
base=$(git rev-parse -q --verify "$1^{commit}") || { echo "ci-site-only: $1 is not a commit" >&2; exit 2; }
head=$(git rev-parse -q --verify "$2^{commit}") || { echo "ci-site-only: $2 is not a commit" >&2; exit 2; }

answer() {
  echo "ci-site-only: $2"
  if [ -n "${GITHUB_OUTPUT:-}" ]; then echo "site_only=$1" >> "$GITHUB_OUTPUT"; fi
  exit 0
}

# run_passed RUN_ID: every required job of the run succeeded.
run_passed() {
  local names
  names=$(gh api "repos/$repo/actions/runs/$1/jobs?per_page=100" \
    --jq '.jobs[] | select(.conclusion == "success") | .name') || return 1
  while IFS= read -r job; do
    printf '%s\n' "$names" | grep -xF -- "$job" > /dev/null || return 1
  done <<EOF
$REQUIRED_JOBS
EOF
}

for tested in $(git rev-list --max-count=30 "$base..$head" || true); do
  [ "$tested" != "$head" ] || continue
  git merge-base --is-ancestor "$base" "$tested" || continue
  changed=$(git diff --no-renames --name-only "$tested" "$head" --) || continue
  # Commits come newest first: what an older one lacks, all older ones lack.
  if [ -n "$(printf '%s\n' "$changed" | sed -e '/^$/d' -e '/^site\//d')" ]; then
    answer false "files outside site/ changed since $tested"
  fi
  runs=$(gh api "repos/$repo/actions/workflows/ci.yml/runs?head_sha=$tested&event=pull_request&status=success&per_page=20" \
    --jq '.workflow_runs[].id' || true)
  for run in $runs; do
    case $run in '' | *[!0-9]*) continue ;; esac
    if run_passed "$run"; then
      answer true "only site/ changed since $tested, which passed run $run"
    fi
  done
done
answer false "no earlier push of this pull request passed the full matrix"
