#!/usr/bin/env bash
# The oracle of routes behind a base path from configuration (task T150; rows
# UP-1, UP-2, UP-12 and UP-23). Opt-in, never run by CI; it needs the Go module
# proxy.
#
# 1. Graphvein's TestBasePathClaimsExport links the base-path-setting fixture
#    and writes the paths it claims, each with the line that registers it, to
#    OUT/claims.json.
# 2. The fixture's packages are copied below OUT with every handler replaced by
#    one that answers with its line, and oracle_main.go.tmpl builds them with the
#    real gorilla/mux, net/http, chi, gin and echo, once for each of three
#    values of the setting and three of a second one, and sends a request to
#    every claimed path. A request that another line answers, or none, is a
#    disagreement (exit 1). A path that assumes GR-V12 is checked where that
#    assumption holds; that it does not always hold must show too.
#
# Usage:
#   bash scripts/oracle/base_path/run.sh OUT
#
# Writes only under OUT. Bash 3.2 compatible.
set -euo pipefail

[ $# -eq 1 ] || { printf 'usage: run.sh OUT\n' >&2; exit 1; }
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../.." && pwd)
fixture=$repo/testdata/fixtures/base-path-setting
mkdir -p "$1"
out=$(cd "$1" && pwd)

(
	cd "$repo"
	GRAPHVEIN_BASE_PATH_OUT="$out" go test ./internal/extract/routes -run '^TestBasePathClaimsExport$' -count=1 -v
)
app=$out/app
rm -rf "$app"
mkdir -p "$app/config" "$app/shop" "$app/api" "$app/portal" "$app/cases" "$app/tagged"
cp "$here/go.mod" "$here/go.sum" "$app/"
cp "$fixture/config/config.go" "$app/config/config.go"
cp "$here/tagged.go.tmpl" "$app/tagged/tagged.go"
cp "$here/oracle_main.go.tmpl" "$app/main.go"
for name in shop api portal cases; do
	awk '{
		if (match($0, /^func [A-Z][A-Za-z]*\(/)) name = substr($0, 6, RLENGTH - 6)
		sub(/(go )?http\.ListenAndServe\(":95[0-9]*"/, "tagged.Serve(\"" name "\"")
		gsub(/, h\)/, ", tagged.H(" NR "))")
		gsub(/HandlerFunc\(h\)/, "HandlerFunc(tagged.H(" NR "))")
		gsub(/, g\)/, ", tagged.G(" NR "))")
		gsub(/, e\)/, ", tagged.E(" NR "))")
		sub(/^\t"example.com\/shop\/config"$/, "\t\"example.com/shop/config\"\n\t\"example.com/shop/tagged\"")
		print
	}' "$fixture/$name/$name.go" > "$app/$name/$name.go"
done
# The handlers Serve starts, by the function that makes their router.
sed -n 's|^\thttp.ListenAndServe(":93[0-9]*", \(.*\))$|\1|p' "$fixture/portal/portal.go" | awk '
	BEGIN { print "package portal\n\nimport (\n\t\"net/http\"\n\n\t\"example.com/shop/config\"\n)\n\nfunc Served(cfg config.Config) map[string]http.Handler {\n\treturn map[string]http.Handler{" }
	{ match($0, /[A-Z][a-z]+\(\)/); print "\t\t\"" substr($0, RSTART, RLENGTH - 2) "\": " $0 "," }
	END { print "\t}\n}" }' > "$app/portal/served.go"
# A call of every server of package cases.
awk 'BEGIN { print "package cases\n\nimport \"example.com/shop/config\"\n\nfunc All(cfg config.Config) {" }
	match($0, /^func [A-Z][A-Za-z]*\((cfg config.Config)?\) \{/) {
		name = $2; sub(/\(.*/, "", name)
		print "\t" name "(" ($0 ~ /cfg config/ ? "cfg" : "") ")"
	}
	END { print "}" }' "$fixture/cases/cases.go" > "$app/cases/all.go"
cd "$app"
go run . "$out/claims.json"
