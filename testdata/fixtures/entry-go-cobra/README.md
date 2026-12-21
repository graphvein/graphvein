# entry-go-cobra

T104 (ADR 0103), rows ECB-* of `docs/contract/claims/entry-go.md`: cobra
command trees. The golden is `entry-go-cobra.golden.json`
(`internal/index/entrygo/entry_go_test.go`, `TestEntryGoFixtures`).

| program | where | rows |
|---|---|---|
| `tool` | `internal/cli` (run by `cmd/tool`) | factories (K2), package vars, literal children, aliases, hidden, deprecated, named, method-value, inline, stored and wrapped handlers, a conditional child, a name/alias clash; the group `misc` holds a non-literal name and a spread, so its literal child's handler is not proven (a sibling may share its name) |
| `admin` | `internal/admin` | package vars joined in `init` and a helper, a helper called in a branch, `DisableDefaultCmd` |
| `broken` | `internal/broken` | a command added to itself (cobra panics) |
| `alpha`, `beta` | `internal/multi` | two roots in one package |
| `pruned` | `internal/pruned` | `RemoveCommand` |
| `pfx` | `prefixed/` (own module) | `cobra.EnablePrefixMatching` |
| `brand` | `branded/` (own module) | a store to `Use` on every command |
| `fac` | `internal/factory` | one factory called twice: a child added to one call's object only (R1) |
| `late` | `internal/late` | a registration after a plain `return`, a registration and a `Run` store after `Execute` (R4, R6, R14) |
| `selfcond` | `internal/selfcond` | a self-add in a branch that does not run (R11) |
| `plat` | `internal/plat` | a child registered in a file with a build constraint (`tagged.go`, tag `entryextra`; R7) |
| `compl` | `internal/compl` | a store of the whole `CompletionOptions` (R5) |
| `ungated` | `internal/ungated` | a file without a cobra import renames, rewires and removes children (R3) |
| `fielded` | `fielded/` (own module) | `Use` and `Run` stored through a struct field (R2) |
| `ranged` | `ranged/` (own module) | `Hidden` and `Run` stored through a range variable over a slice literal holding the commands (R2; Revision 2 refused the elements of a composite; since T126, ADR 0103 Revision 8, row ECB-K4, the table is read element by element: `x` and `y` are claimed with `hidden_unknown` and their handlers unproven, the root's `Hidden` is not written) |
| `embedded` | `embedded/` (own module) | `Aliases` and `Run` stored through an embedding struct (R2; Revision 2: the command is an element of the struct literal, not claimed) |
| `fieldremove` | `fieldremove/` (own module) | `RemoveCommand` through a struct field (R2; Revision 2: the root is an element of the struct literal, not claimed) |
| `comphelper` | `comphelper/` (own module) | `DisableDefaultCmd` stored through a helper's parameter (R5) |

The module-wide refusals live in their own Go modules so they do not
change the other programs. The packages hold no accessor returning a root
(a return is an occurrence the closed world refuses outside a factory);
the scratch oracle driver adds one to its own copy. The Revision 2 probes
are in `entry-go-closed`. The code compiles against cobra v1.10.2;
`TestCobraOracle` compares the claims with cobra's own listing when
`GRAPHVEIN_COBRA_ORACLE` names the dumps of a scratch driver
(`ENTRY_FIXTURE_EXTRA` unset, and set with the build tag `entryextra`).
