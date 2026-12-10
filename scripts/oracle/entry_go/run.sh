#!/usr/bin/env bash
# The Go entry oracle of T104 (cobra, go-sdk, mark3labs/mcp-go; docs in
# README.md next to this file). Opt-in, never run by CI; it needs the Go
# module proxy.
#
# Every probe module under the fixture directories is copied to OUT, the
# libraries it selects are replaced by patched scratch copies (hooks/: a
# dump at cobra's ExecuteC, at go-sdk's Server.Run and mark3labs' serving
# calls, and of every server built), and each exported function the
# driver can call (gendriver/) or each main package runs in a process of
# its own, in two modes: base (CGO_ENABLED=0, no ENTRY_FIXTURE_* set) and
# extra (CGO_ENABLED=1, ENTRY_FIXTURE_EXTRA, _TASKS, _SELF, _BAD, _FATAL
# set). The events go to OUT/events.jsonl; summarize/ turns them into
# OUT/truth.jsonl (per probe and call) and the dumps of TestCobraOracle,
# TestGoMCPOracle and TestGoClosedOracle.
#
# Library versions: each probe first runs with the version its go.mod or
# go.work selects (a replace or a workspace included); then, unless the
# probe replaces the library itself or is a workspace, once per version
# listed in ORACLE_COBRA_VERSIONS, ORACLE_GOSDK_VERSIONS and
# ORACLE_M3_VERSIONS (defaults: README.md). A version a probe does not
# compile against is recorded as a build failure.
#
# Usage:
#   bash scripts/oracle/entry_go/run.sh OUT [FIXTURE_DIR...]
#
# FIXTURE_DIR defaults to testdata/fixtures/entry-go-round0; each of its
# subdirectories holding a go.mod or go.work is one probe (a directory
# that is itself a module is one probe). Writes only under OUT and the Go
# module cache. Fixture code only, never corpus code. Bash 3.2
# compatible.
set -euo pipefail

die() { printf 'entry_go oracle: %s\n' "$*" >&2; exit 1; }

[ $# -ge 1 ] || die "usage: run.sh OUT [FIXTURE_DIR...]"
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../.." && pwd)
mkdir -p "$1"
out=$(cd "$1" && pwd)
shift
if [ $# -eq 0 ]; then
	set -- "$repo/testdata/fixtures/entry-go-round0"
fi

cobra_versions=${ORACLE_COBRA_VERSIONS-"v1.10.2 v1.9.1 v1.8.1 v1.6.0 v1.5.0 v1.1.3 v1.0.0"}
gosdk_versions=${ORACLE_GOSDK_VERSIONS-"v1.9.0 v1.8.0"}
m3_versions=${ORACLE_M3_VERSIONS-"v1.7.0 v0.44.0"}

export GOFLAGS=-mod=mod
export GOWORK=
unset GOWORK
tools=$out/tools
mkdir -p "$tools" "$out/libs" "$out/work"
(cd "$repo" && go build -o "$tools/gendriver" ./scripts/oracle/entry_go/gendriver && go build -o "$tools/summarize" ./scripts/oracle/entry_go/summarize)
events=$out/events.jsonl
: > "$events"

# lib_slug PATH: a file name for a module path.
lib_slug() { printf '%s' "$1" | tr '/' '_'; }

# prepare_lib PATH VERSION: a patched copy of the library release; prints
# its directory.
prepare_lib() {
	local lib=$1 ver=$2 dest src
	dest=$out/libs/$(lib_slug "$lib")-$ver
	if [ ! -f "$dest/.oracle-ready" ]; then
		src=$(cd "$out" && go mod download -json "$lib@$ver" | sed -n 's/^[[:space:]]*"Dir": "\(.*\)",$/\1/p')
		[ -n "$src" ] || die "cannot download $lib@$ver"
		rm -rf "$dest"
		cp -R "$src" "$dest"
		chmod -R u+w "$dest"
		case $lib in
		github.com/spf13/cobra)
			awk '
				/^func \(c \*Command\) ExecuteC\(/ { inexec = 1 }
				inexec && !done && /^\tif c\.TraverseChildren \{/ {
					print "\tif c.oracleDump() {"
					print "\t\treturn c, nil"
					print "\t}"
					done = 1
				}
				inexec && !named && /^\tc\.InitDefaultHelpCmd\(\)/ {
					print "\toracleProgram = c.Name()"
					named = 1
				}
				# A panic in AddCommand (a self-add, a group at v1.6.0)
				# comes before ExecuteC: name the tree it happens in.
				/^func \(c \*Command\) AddCommand\(/ { print; print "\toracleProgram = c.Root().Name()"; next }
				{ print }
				END { if (!done) exit 1 }
			' "$dest/command.go" > "$dest/command.go.new" || die "cobra $ver: no hook point in ExecuteC"
			mv "$dest/command.go.new" "$dest/command.go"
			cp "$here/hooks/cobra_hook.go.tmpl" "$dest/oracle_hook.go"
			;;
		github.com/modelcontextprotocol/go-sdk)
			sed -e 's/^func NewServer(/func oracleOrigNewServer(/' \
				-e 's/^func (s \*Server) Run(/func (s *Server) oracleOrigRun(/' \
				"$dest/mcp/server.go" > "$dest/mcp/server.go.new"
			mv "$dest/mcp/server.go.new" "$dest/mcp/server.go"
			grep -q '^func oracleOrigNewServer(' "$dest/mcp/server.go" || die "go-sdk $ver: no NewServer"
			cp "$here/hooks/gosdk_hook.go.tmpl" "$dest/mcp/oracle_hook.go"
			case $ver in
			v0.*) cp "$here/hooks/gosdk_connect_v0.go.tmpl" "$dest/mcp/oracle_connect.go" ;;
			*) cp "$here/hooks/gosdk_connect_v1.go.tmpl" "$dest/mcp/oracle_connect.go" ;;
			esac
			;;
		github.com/mark3labs/mcp-go)
			sed -e 's/^func NewMCPServer(/func oracleOrigNewMCPServer(/' "$dest/server/server.go" > "$dest/server/x" && mv "$dest/server/x" "$dest/server/server.go"
			sed -e 's/^func (s \*StdioServer) Listen(/func (s *StdioServer) oracleOrigListen(/' "$dest/server/stdio.go" > "$dest/server/x" && mv "$dest/server/x" "$dest/server/stdio.go"
			sed -e 's/^func (s \*SSEServer) Start(/func (s *SSEServer) oracleOrigStart(/' "$dest/server/sse.go" > "$dest/server/x" && mv "$dest/server/x" "$dest/server/sse.go"
			sed -e 's/^func (s \*StreamableHTTPServer) Start(/func (s *StreamableHTTPServer) oracleOrigStart(/' "$dest/server/streamable_http.go" > "$dest/server/x" && mv "$dest/server/x" "$dest/server/streamable_http.go"
			grep -q '^func oracleOrigNewMCPServer(' "$dest/server/server.go" || die "mcp-go $ver: no NewMCPServer"
			cp "$here/hooks/m3_hook.go.tmpl" "$dest/server/oracle_hook.go"
			;;
		esac
		touch "$dest/.oracle-ready"
	fi
	printf '%s\n' "$dest"
}

# note PROBE CALL MODE EVENT TEXT: an event written by this script.
# limit runs a command with a time limit (ENTRY_ORACLE_TIMEOUT seconds,
# default 20): a command still running then is killed and limit returns
# 124, which the caller records as a run that blocks.
limit() {
	local pid start
	"$@" &
	pid=$!
	start=$SECONDS
	while kill -0 "$pid" 2> /dev/null; do
		if [ $((SECONDS - start)) -ge "${ENTRY_ORACLE_TIMEOUT:-20}" ]; then
			kill -KILL "$pid" 2> /dev/null || true
			wait "$pid" 2> /dev/null || true
			return 124
		fi
		sleep 0.2
	done
	wait "$pid"
}

note() {
	printf '{"probe":"%s","call":"%s","mode":"%s","event":"%s","kind":"run","run":"%s","library_versions":"%s","text":%s}\n' \
		"$1" "$2" "$3" "$4" "$runtag" "$versions" "$(printf '%s' "$5" | tail -c 2000 | tr '\t' ' ' | tr -d '\000-\010\013-\037' | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g' | awk 'BEGIN{printf "\""} {printf "%s\\n", $0} END{printf "\""}')" >> "$events"
}

# run_probe PROBE_DIR NAME VERSION_OVERRIDES: one build and run of one
# probe. VERSION_OVERRIDES is a list of PATH@VERSION forcing a library.
run_probe() {
	local src=$1 probe=$2 overrides=$3 w mods m lib sel ver dir mode bin calls listed c rc errf
	w=$out/work/$probe
	rm -rf "$w"
	mkdir -p "$w"
	cp -R "$src/." "$w/"
	if [ -f "$w/go.work" ]; then
		# Workspace mode accepts no -mod=mod: each module's go.sum is
		# completed on its own first, the workspace then builds as is.
		export GOFLAGS=
		for m in $(cd "$w" && go work edit -json | sed -n 's/^[[:space:]]*"DiskPath": "\(.*\)"$/\1/p'); do
			(cd "$w/$m" && GOWORK=off GOFLAGS=-mod=mod go mod tidy) > "$w/tidy.log" 2>&1 || true
		done
		mods=$(cd "$w" && go work edit -json | sed -n 's/^[[:space:]]*"DiskPath": "\(.*\)"$/\1/p')
	else
		export GOFLAGS=-mod=mod
		mods=$(cd "$w" && find . -name go.mod -not -path '*/testdata/*' | sed -e 's|^\./||' -e 's|/*go\.mod$||' -e 's|^$|.|' | LC_ALL=C sort)
	fi
	runtag=pinned
	[ -n "$overrides" ] && runtag=$overrides
	versions=
	for m in $mods; do
		for lib in github.com/spf13/cobra github.com/modelcontextprotocol/go-sdk github.com/mark3labs/mcp-go; do
			grep -q "$lib v" "$w/$m/go.mod" || continue
			sel=
			for o in $overrides; do
				[ "${o%@*}" = "$lib" ] && sel=${o#*@}
			done
			if [ -z "$sel" ]; then
				if ! sel=$(cd "$w/$m" && go list -m -f '{{if .Replace}}{{if .Replace.Version}}{{.Replace.Version}}{{else}}patched{{end}}{{else}}{{.Version}}{{end}}' "$lib" 2> "$w/list.log"); then
					# A version no proxy serves (a probe's made-up
					# pseudo-version): nothing to build or run.
					note "$probe" "" base build_failed "$(cat "$w/list.log")"
					note "$probe" "" extra build_failed "$(cat "$w/list.log")"
					return 0
				fi
			fi
			# A workspace module after the first: the go.work replace to
			# the patched copy already applies to it.
			[ "$sel" = patched ] && continue
			[ -n "$sel" ] || die "$probe: no selected version of $lib"
			dir=$(prepare_lib "$lib" "$sel")
			if [ -f "$w/go.work" ]; then
				(cd "$w" && go work edit -replace "$lib=$dir")
			else
				(cd "$w/$m" && go mod edit -replace "$lib=$dir")
			fi
			case " $versions " in *" $lib@$sel "*) ;; *) versions="$versions $lib@$sel" ;; esac
		done
	done
	versions=${versions# }
	for m in $mods; do
		mkdir -p "$w/$m/zzoracle"
		"$tools/gendriver" -dir "$w/$m" -out "$w/$m/zzoracle/main.go"
		for mode in base extra; do
			local cgo=0 tags=
			# The extra run builds with cgo and the fixtures' own build
			# tag (entryextra), so that constrained files are selected.
			[ "$mode" = extra ] && cgo=1 && tags=entryextra
			bin=$w/bin-$mode/$(printf '%s' "$m" | tr '/.' '__')
			mkdir -p "$bin"
			errf=$w/build-$mode.log
			if ! (cd "$w/$m" && CGO_ENABLED=$cgo go build -tags "$tags" -o "$bin/driver" ./zzoracle) > "$errf" 2>&1; then
				note "$probe" "" "$mode" build_failed "$(cat "$errf")"
				continue
			fi
			mains=$(cd "$w/$m" && CGO_ENABLED=$cgo go list -tags "$tags" -f '{{if eq .Name "main"}}{{.ImportPath}}{{end}}' ./... | grep -v '/zzoracle$' || true)
			calls=
			for c in $mains; do
				(cd "$w/$m" && CGO_ENABLED=$cgo go build -tags "$tags" -o "$bin/$(basename "$c")" "$c") > "$errf" 2>&1 || note "$probe" "$c" "$mode" build_failed "$(cat "$errf")"
				calls="$calls main:$c"
			done
			# The module's other packages run through the driver too (a
			# module may hold main packages and library packages).
			if listed=$(ENTRY_ORACLE_LIST=1 "$bin/driver" -list 2> "$errf"); then
				calls="$calls $listed"
			else
				# The package initializes with a panic or an exit
				# (cobra v1.6.0 checks groups in AddCommand itself):
				# no driver call runs.
				note "$probe" "" "$mode" "exit:init" "$(cat "$errf")"
				[ -n "$calls" ] || continue
			fi
			for c in $calls; do
				local exe=$bin/driver
				case $c in main:*) exe=$bin/$(basename "${c#main:}") ;; esac
				[ -x "$exe" ] || continue
				set +e
				if [ "$mode" = extra ]; then
					ENTRY_FIXTURE_EXTRA=1 ENTRY_FIXTURE_TASKS=1 ENTRY_FIXTURE_SELF=1 ENTRY_FIXTURE_BAD=1 ENTRY_FIXTURE_FATAL=1 \
					ENTRY_ORACLE_EVENTS=$events ENTRY_ORACLE_PROBE=$probe ENTRY_ORACLE_CALL=$c ENTRY_ORACLE_MODE=$mode ENTRY_ORACLE_RUN=$runtag ENTRY_ORACLE_MODULE=$m \
					ENTRY_ORACLE_COBRA="$versions" ENTRY_ORACLE_GOSDK="$versions" ENTRY_ORACLE_M3="$versions" \
						limit "$exe" completion > "$w/stdout" 2> "$w/stderr" < /dev/null
				else
					ENTRY_ORACLE_EVENTS=$events ENTRY_ORACLE_PROBE=$probe ENTRY_ORACLE_CALL=$c ENTRY_ORACLE_MODE=$mode ENTRY_ORACLE_RUN=$runtag ENTRY_ORACLE_MODULE=$m \
					ENTRY_ORACLE_COBRA="$versions" ENTRY_ORACLE_GOSDK="$versions" ENTRY_ORACLE_M3="$versions" \
						limit "$exe" completion > "$w/stdout" 2> "$w/stderr" < /dev/null
				fi
				rc=$?
				set -e
				if [ "$rc" -eq 124 ]; then
					# Still running at the time limit: the call blocks (a
					# select {}, a loop nothing ends, a server).
					note "$probe" "$c" "$mode" blocks "$(cat "$w/stderr")"
				fi
				note "$probe" "$c" "$mode" "exit:$rc" "$(cat "$w/stderr")"
			done
		done
	done
}

for fixtures in "$@"; do
	[ -d "$fixtures" ] || die "no directory $fixtures"
	if [ -f "$fixtures/go.mod" ] || [ -f "$fixtures/go.work" ]; then
		probes=$fixtures
	else
		probes=$(find "$fixtures" -mindepth 1 -maxdepth 1 -type d | LC_ALL=C sort)
	fi
	for p in $probes; do
		[ -f "$p/go.mod" ] || [ -f "$p/go.work" ] || continue
		name=$(basename "$p")
		echo "probe $name" >&2
		run_probe "$p" "$name" ""
		# Other admitted releases, unless the probe selects the version
		# itself (a replace or a workspace: toolchain probes).
		if [ -f "$p/go.work" ] || [ ! -f "$p/go.mod" ] || grep -q '^replace' "$p/go.mod"; then
			continue
		fi
		for lib in github.com/spf13/cobra github.com/modelcontextprotocol/go-sdk github.com/mark3labs/mcp-go; do
			grep -q "$lib v" "$p/go.mod" || continue
			case $lib in
			github.com/spf13/cobra) list=$cobra_versions ;;
			github.com/modelcontextprotocol/go-sdk) list=$gosdk_versions ;;
			*) list=$m3_versions ;;
			esac
			pinned=$(sed -n "s|^[[:space:]]*$lib \(v[^ ]*\).*|\1|p" "$p/go.mod" | head -n 1)
			for v in $list; do
				[ "$v" = "$pinned" ] && continue
				run_probe "$p" "$name" "$lib@$v"
			done
		done
	done
done
"$tools/summarize" -events "$events" -out "$out" ${ORACLE_MAIN_ALIASES:+-main-alias "$ORACLE_MAIN_ALIASES"}
echo "entry_go oracle: events in $events, truth in $out/truth.jsonl" >&2
# ORACLE_MANIFEST names a round-0 manifest to compare the truth with.
if [ -n "${ORACLE_MANIFEST-}" ]; then
	(cd "$repo" && go run ./scripts/oracle/entry_go/checkmanifest -manifest "$ORACLE_MANIFEST" -truth "$out/truth.jsonl")
fi
