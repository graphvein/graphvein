# entry-go-toolchain

Toolchain rows of the Go entry claims (docs/contract/claims/entry-go.md,
section "Toolchain rows") that no round-0 probe covers: one Go module per
row, each a cobra program with one child. The tests index the fixture and
check its records (`entry-go-toolchain.golden.json`); the oracle
(`scripts/oracle/entry_go/run.sh`) can build every module but `gt24`
(a pseudo-version that does not exist on the module proxy) and the
`vendor` modules (no vendored source is committed: only `modules.txt`,
which is what the rows read).

| module | row | form |
|---|---|---|
| `gt11` | GT-11 | `//line`, `//go:generate`, `//go:embed`: positions and files only |
| `gt16` | GT-16 | a `retract` directive: no effect on the selected version |
| `gt17` | GT-17 | a `toolchain` directive: no effect |
| `gt18` | GT-18 | `ignore`, `tool` and `godebug` directives: no effect |
| `gt19` | GT-19 | a committed generated file is read like any file |
| `gt22a` | GT-22 | `vendor/modules.txt` agrees with `go.mod`: the version is a fact |
| `gt22b` | GT-22 | `vendor/modules.txt` replaces the library: the version is unknown |
| `gt24` | GT-24 | a pseudo-version inside line C5 that the audit did not read: EA-2 |
