#!/usr/bin/env bash
# The echo v4 and gorilla/mux oracle of task T098 (ADR 0101). Opt-in,
# never run by CI; it needs the Go module proxy.
#
# 1. Graphvein's TestGoEchoMuxClaimsExport links the go-routes-echomux
#    fixture and writes the full paths it claims to OUT/claims.json.
# 2. For each pinned pair (go.mod: echo v4.12.0, mux v1.7.3; go.b.mod:
#    echo v4.16.6, mux v1.8.1; go.sum and go.b.sum pin the modules; only echo and
#    mux are pinned, their golang.org/x/* dependencies are kept current,
#    so go.mod's go directive follows them), the
#    fixture apps (main.go and more.go of echoapp and muxapp; muxapp's
#    unrun.go holds what mux panics on and is not copied) are copied into
#    a scratch module under OUT with their serving calls replaced by Dump
#    hooks, and oracle_main.go.tmpl lists
#    the real routers' routes, dispatches a sample request per route and
#    compares the claims: any claim the router does not serve is a
#    disagreement (exit status 1). Fixture code only, no corpus code.
#
# Usage:
#   bash scripts/oracle/go_echomux/run.sh OUT
#
# Writes only under OUT. Bash 3.2 compatible.
set -euo pipefail

die() { printf 'go_echomux oracle: %s\n' "$*" >&2; exit 1; }

[ $# -eq 1 ] || die "usage: run.sh OUT"
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../.." && pwd)
fixture=$repo/testdata/fixtures/go-routes-echomux
mkdir -p "$1"
out=$(cd "$1" && pwd)

(
	cd "$repo"
	GRAPHVEIN_GO_ECHOMUX_OUT="$out" go test ./internal/extract/routes -run '^TestGoEchoMuxClaimsExport$' -count=1 -v
)

status=0
for pair in a b; do
	app=$out/app-$pair
	rm -rf "$app"
	mkdir -p "$app/echoapp" "$app/muxapp" "$app/muxfields" "$app/muxreview"
	mod=go.mod
	sum=go.sum
	if [ "$pair" = b ]; then
		mod=go.b.mod
		sum=go.b.sum
	fi
	cp "$here/$mod" "$app/go.mod"
	cp "$here/$sum" "$app/go.sum"
	cp "$here/oracle_main.go.tmpl" "$app/main.go"
	sed -e 's|_ = e.Start(":8080")|Dump(e)|' \
		-e 's|^func Start() {|var Dump func(*echo.Echo)\
\
func Start() {|' "$fixture/echoapp/main.go" > "$app/echoapp/main.go"
	sed -e 's|return http.ListenAndServe(":8080", r)|return Dump(r)|' \
		-e 's|^func Serve() error {|var Dump func(*mux.Router) error\
\
func Serve() error {|' "$fixture/muxapp/main.go" > "$app/muxapp/main.go"
	# T108: the more.go roots, serving through the same hooks.
	sed -e 's|_ = e.Start(":8080")|Dump(e)|' "$fixture/echoapp/more.go" > "$app/echoapp/more.go"
	sed -e 's|return http.ListenAndServe(":8080", r)|return Dump(r)|' "$fixture/muxapp/more.go" > "$app/muxapp/more.go"
	# T126: muxfields serves its two root routers through Dump.
	for f in server.go api.go users.go; do
		sed -e 's|http.ListenAndServe(":8080", |Dump(|' \
			-e 's|^func NewServer() \*Server {|var Dump func(*mux.Router) error\
\
func NewServer() *Server {|' "$fixture/muxfields/$f" > "$app/muxfields/$f"
	done
	printf '\nvar _ http.Handler\n' >> "$app/muxfields/server.go"
	# T126 review 2: the muxreview repros serve through the same hook.
	mkdir -p "$app/muxreview"
	for f in fields.go flip.go order.go runs.go; do
		sed -e 's|http.ListenAndServe(":8080", |Dump(|' "$fixture/muxreview/$f" > "$app/muxreview/$f"
	done
	printf '\nvar Dump func(*mux.Router) error\n\nvar _ http.Handler\n' >> "$app/muxreview/runs.go"
	# T126 Revision 3: empty mux paths and the owners of field stores.
	mkdir -p "$app/muxempty" "$app/muxowners/other"
	for f in muxempty/main.go muxowners/owners.go muxowners/stores.go muxowners/other/other.go; do
		sed -e 's|http.ListenAndServe(":8080", |Dump(|' \
			-e 's|"example.com/echomux/|"echomuxoracle/|' "$fixture/$f" > "$app/$f"
	done
	# T126 review 3: its repros, and go-routes-mux-exact (no StrictSlash).
	mkdir -p "$app/muxthird" "$app/muxexact" "$app/muxgeneric/set"
	cp "$fixture/muxgeneric/set/set.go" "$app/muxgeneric/set/"
	sed -e 's|http.ListenAndServe(":8080", |Dump(|' -e 's|"example.com/echomux/|"echomuxoracle/|' "$fixture/muxgeneric/serve.go" > "$app/muxgeneric/serve.go"
	printf '\nvar Dump func(*mux.Router) error\n' >> "$app/muxgeneric/serve.go"
	grep -q 'Dump(root)' "$app/muxgeneric/serve.go" || die "muxgeneric: serving call not found"
	for f in serve.go stores.go owners.go bare.go; do
		sed -e 's|http.ListenAndServe(":8080", |Dump(|' "$fixture/muxthird/$f" > "$app/muxthird/$f"
	done
	sed -e 's|http.ListenAndServe(":8080", |Dump(|' "$fixture/../go-routes-mux-exact/exact.go" > "$app/muxexact/exact.go"
	printf '\nvar Dump func(*mux.Router) error\n' >> "$app/muxthird/serve.go"
	printf '\nvar Dump func(*mux.Router) error\n' >> "$app/muxexact/exact.go"
	printf '\nvar _ http.Handler\n' >> "$app/muxthird/owners.go"
	grep -q 'Dump(root)' "$app/muxthird/serve.go" || die "muxthird: serving call not found"
	grep -q 'Dump(r)' "$app/muxexact/exact.go" || die "muxexact: serving call not found"
	printf '\nvar Dump func(*mux.Router) error\n' | tee -a "$app/muxempty/main.go" >> "$app/muxowners/stores.go"
	grep -q 'Dump(r)' "$app/muxempty/main.go" || die "muxempty: serving call not found"
	grep -q 'Dump(root)' "$app/muxowners/owners.go" || die "muxowners: serving call not found"
	grep -q 'Dump(b.TwiceR)' "$app/muxreview/runs.go" || die "muxreview: serving call not found"
	grep -q 'Dump(s.RootRouter)' "$app/muxfields/server.go" || die "muxfields: serving call not found"
	grep -q 'Dump(e)' "$app/echoapp/main.go" || die "echoapp: serving call not found"
	grep -q 'Dump(r)' "$app/muxapp/main.go" || die "muxapp: serving call not found"
	printf 'pair %s (%s)\n' "$pair" "$mod"
	if ! (cd "$app" && go run . "$out/claims.json") | tee "$out/result-$pair.txt"; then
		status=1
	fi
done
exit "$status"
