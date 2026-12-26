#!/usr/bin/env bash
# Offline test of scripts/ci-site-only.sh with throwaway commits and a mock
# gh. Run by scripts/test.sh. Bash 3.2 compatible.
set -euo pipefail
src=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
t=$(mktemp -d)
trap 'rm -rf -- "$t"' EXIT
fail() { echo "test-ci-site-only: FAIL: $*" >&2; [ ! -s "$t/out.txt" ] || sed 's/^/  | /' "$t/out.txt" >&2; exit 1; }

mkdir -p "$t/bin" "$t/repo/site"
# The mock knows one passed run per line of runs.txt: COMMIT RUN, and the
# successful jobs of each run in jobs-RUN.txt.
cat > "$t/bin/gh" <<'EOF'
#!/usr/bin/env bash
[ "${1:-}" = api ] || exit 1
[ ! -e "$MOCK_DIR/down" ] || exit 1
case "$2" in
  */jobs\?*) run=${2#*/runs/}; cat "$MOCK_DIR/jobs-${run%%/*}.txt" ;;
  *head_sha=*) sha=${2#*head_sha=}; sed -n "s/^${sha%%&*} //p" "$MOCK_DIR/runs.txt" ;;
  *) exit 1 ;;
esac
EOF
chmod +x "$t/bin/gh"
export MOCK_DIR=$t PATH="$t/bin:$PATH" GITHUB_REPOSITORY=owner/public
printf 'postgres\nmain (windows-2025)\nmain (macos-15)\nchanges\n' > "$t/jobs-1.txt"
printf 'postgres\nmain (macos-15)\n' > "$t/jobs-2.txt"
: > "$t/runs.txt"

cd "$t/repo"
git init -q -b main .
git config user.name T; git config user.email t@example.org; git config core.autocrlf false; git config commit.gpgsign false
commit() { mkdir -p "$(dirname "$1")"; echo "$2" > "$1"; git add -A; git commit -qm "$2"; git rev-parse HEAD; }
main0=$(commit a.go zero)
code=$(commit a.go one)
site1=$(commit site/x.css two)
site2=$(commit site/y.css three)

expect() {
  # expect true|false BASE HEAD NAME
  : > "$t/output"
  GITHUB_OUTPUT="$t/output" bash "$src/ci-site-only.sh" "$2" "$3" > "$t/out.txt" 2>&1 || fail "$4: exit status"
  [ "$(cat "$t/output")" = "site_only=$1" ] || fail "$4: want $1, got $(cat "$t/output")"
}
expect false "$main0" "$site1" "no run yet"
echo "$code 2" > "$t/runs.txt"
expect false "$main0" "$site1" "a run without Windows"
echo "$code 1" > "$t/runs.txt"
expect true "$main0" "$site1" "only the site changed"
expect true "$main0" "$site2" "two site changes after the tested commit"
expect false "$main0" "$code" "the tested commit itself has no earlier run"
touch "$t/down"; expect false "$main0" "$site1" "the API is down"; rm "$t/down"
git checkout -q "$site1"
expect false "$main0" "$(commit README.md doc)" "a document outside site/"
git checkout -q "$site1"
expect false "$main0" "$(commit siteX/a.go code)" "a folder whose name starts alike"
git checkout -q "$site1"; git mv a.go site/a.go; git commit -qm move
expect false "$main0" "$(git rev-parse HEAD)" "code moved into site/"
# main moved on after the tested commit and was merged in.
git checkout -q "$main0"; main1=$(commit b.go other)
git checkout -q "$site1"; git merge -q --no-edit "$main1" 2> /dev/null
expect false "$main1" "$(commit site/z.css four)" "tested with an older main"
if bash "$src/ci-site-only.sh" "$main0" > "$t/out.txt" 2>&1; then fail "a missing argument accepted"; fi
echo "test-ci-site-only: ok"
