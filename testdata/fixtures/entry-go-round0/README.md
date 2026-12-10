# entry-go-round0

T104 round 0 for the Go entry rows (ADR 0103): one directory per
run-confirmed probe of the reviews of the Go family, and of the grammar
rows of control flow, goroutines, scopes, callee syntax, startup
checks per program, startup checks that may run, exits that end the
program and calls the pass cannot follow (`cf-*`), each its own Go
module (a workspace for `revego2-a14c`), so that a module-wide refusal
changes only its probe. The round-0 manifest (an internal record of the
project) gives per probe the run-time truth and the allowed verdicts
(fact and inferred tier: the truth, or a refusal).

The fixtures are indexed, never built, by the tests: they need no network
and no module download at index time (no `go.sum` is committed). The
oracle (`scripts/oracle/entry_go/run.sh`) builds each probe in scratch
against the libraries its `go.mod` selects (cobra v1.10.2, go-sdk v1.9.0,
mark3labs/mcp-go v1.7.0; cobra v1.1.3 and go-sdk v0.2.0 through the
probes' own `replace`; a workspace for `revego2-a14c`) and the other
admitted behaviour lines, and records the truth.

Programs copied from the shelved Go branch (`origin/wt/s42-ego3`) keep their
package names (`ca2`, `ma7`, ...); the others were written from the review
notes' descriptions. No file here is a live ignore file; the `_test.go`
files are test files on purpose (probes A9a, A9b, A9c, B2), and the files
with build constraints, a `_windows_arm64.go` suffix and `import "C"` are
configured code on purpose (R7, V-R7, A13).

| directory | probe | origin |
|---|---|---|
| `revego-r1` | REVEGO R1 | `origin/wt/s42-ego3` entry-go-cobra/internal/factory |
| `revego-r2a` | REVEGO R2a | `origin/wt/s42-ego3` entry-go-cobra/fielded |
| `revego-r2b` | REVEGO R2b | `origin/wt/s42-ego3` entry-go-cobra/ranged |
| `revego-r2c` | REVEGO R2c | written from the notes |
| `revego-r2d` | REVEGO R2d | `origin/wt/s42-ego3` entry-go-cobra/fieldremove |
| `revego-r3` | REVEGO R3 | `origin/wt/s42-ego3` entry-go-cobra/internal/ungated |
| `revego-r4` | REVEGO R4 | written from the notes |
| `revego-r5a` | REVEGO R5a | `origin/wt/s42-ego3` entry-go-cobra/internal/compl |
| `revego-r5b` | REVEGO R5b | `origin/wt/s42-ego3` entry-go-cobra/comphelper |
| `revego-r6` | REVEGO R6 | written from the notes |
| `revego-r7` | REVEGO R7 | written from the notes |
| `revego-r8a` | REVEGO R8a | written from the notes |
| `revego-r8b` | REVEGO R8b | written from the notes |
| `revego-r8c` | REVEGO R8c | written from the notes |
| `revego-r9` | REVEGO R9 | written from the notes |
| `revego-r10a` | REVEGO R10a | written from the notes |
| `revego-r10b` | REVEGO R10b | written from the notes |
| `revego-r10c` | REVEGO R10c | written from the notes |
| `revego-r10d` | REVEGO R10d | written from the notes |
| `revego-r11a` | REVEGO R11a | written from the notes |
| `revego-r11b` | REVEGO R11b | `origin/wt/s42-ego3` entry-go-cobra/internal/selfcond |
| `revego-r12` | REVEGO R12 | `origin/wt/s42-ego3` entry-go-mcp/oldsdk |
| `revego-r13a` | REVEGO R13a | written from the notes |
| `revego-r13b` | REVEGO R13b | written from the notes |
| `revego-r14` | REVEGO R14 | written from the notes |
| `revego2-v-r1` | REVEGO2 V-R1 | written from the notes |
| `revego2-v-r2` | REVEGO2 V-R2 | written from the notes |
| `revego2-v-r4` | REVEGO2 V-R4 | written from the notes |
| `revego2-v-r6` | REVEGO2 V-R6 | written from the notes |
| `revego2-v-r7` | REVEGO2 V-R7 | written from the notes |
| `revego2-v-r10` | REVEGO2 V-R10 | written from the notes |
| `revego2-v-r14` | REVEGO2 V-R14 | written from the notes |
| `revego2-a1a` | REVEGO2 A1a | written from the notes |
| `revego2-a1b` | REVEGO2 A1b | written from the notes |
| `revego2-a1c` | REVEGO2 A1c | written from the notes |
| `revego2-a2a` | REVEGO2 A2a | `origin/wt/s42-ego3` entry-go-closed/ca2 |
| `revego2-a2b` | REVEGO2 A2b | `origin/wt/s42-ego3` entry-go-closed/ma2 |
| `revego2-a3a` | REVEGO2 A3a | `origin/wt/s42-ego3` entry-go-closed/ca3 |
| `revego2-a3b` | REVEGO2 A3b | written from the notes |
| `revego2-a4` | REVEGO2 A4 | written from the notes |
| `revego2-a5` | REVEGO2 A5 | `origin/wt/s42-ego3` entry-go-closed/ca5 |
| `revego2-a6` | REVEGO2 A6 | `origin/wt/s42-ego3` entry-go-closed/ca6 |
| `revego2-a7` | REVEGO2 A7 | `origin/wt/s42-ego3` entry-go-closed/ma7 |
| `revego2-a8` | REVEGO2 A8 | written from the notes |
| `revego2-a9a` | REVEGO2 A9a | written from the notes |
| `revego2-a9b` | REVEGO2 A9b | written from the notes |
| `revego2-a9c` | REVEGO2 A9c | `origin/wt/s42-ego3` entry-go-closed/ma9 |
| `revego2-a10` | REVEGO2 A10 | written from the notes |
| `revego2-a11a` | REVEGO2 A11a | written from the notes |
| `revego2-a11b` | REVEGO2 A11b | written from the notes |
| `revego2-a12` | REVEGO2 A12 | `origin/wt/s42-ego3` entry-go-closed/ma12 |
| `revego2-a13` | REVEGO2 A13 | `origin/wt/s42-ego3` entry-go-closed/ca13 |
| `revego2-a14a` | REVEGO2 A14a | `origin/wt/s42-ego3` entry-go-closed/ca14 |
| `revego2-a14b` | REVEGO2 A14b | `origin/wt/s42-ego3` entry-go-closed/ma14 |
| `revego2-a14c` | REVEGO2 A14c | `origin/wt/s42-ego3` entry-go-closed/ca14w |
| `revego2-b2` | REVEGO2 B2 | written from the notes |
| `revego2-op-a` | REVEGO2 OP-a | written from the notes |
| `revego2-op-b` | REVEGO2 OP-b | written from the notes |
| `revego2-op-c` | REVEGO2 OP-c | written from the notes |
| `cf-goto` | CF1 | written for the grammar rows |
| `cf-gotojump` | CF2 | written for the grammar rows |
| `cf-breaklabel` | CF3 | written for the grammar rows |
| `cf-continuelabel` | CF4 | written for the grammar rows |
| `cf-fallthrough` | CF5 | written for the grammar rows |
| `cf-switchall` | CF6 | written for the grammar rows |
| `cf-switchnomatch` | CF7 | written for the grammar rows |
| `cf-select` | CF8 | written for the grammar rows |
| `cf-forbreak` | CF9 | written for the grammar rows |
| `cf-exitbranches` | CF10 | written for the grammar rows |
| `cf-gostmt` | CF11 | written for the grammar rows |
| `cf-gowait` | CF12 | written for the grammar rows |
| `cf-defer` | CF13 | written for the grammar rows |
| `cf-callback` | CF14 | written for the grammar rows |
| `cf-scope` | CF15 | written for the grammar rows |
| `cf-lite` | CF16 | written for the grammar rows |
| `cf-progscope` | CF17 | written for the grammar rows |
| `cf-flagrange` | CF18 | written for the startup-check rows and exits that end the program (unit GF2) |
| `cf-flagloop` | CF19 | written for the startup-check rows and exits that end the program (unit GF2) |
| `cf-flagnames` | CF20 | written for the startup-check rows and exits that end the program (unit GF2) |
| `cf-flagif` | CF21 | written for the startup-check rows and exits that end the program (unit GF2) |
| `cf-flagiffail` | CF22 | written for the startup-check rows and exits that end the program (unit GF2) |
| `cf-groupif` | CF23 | written for the startup-check rows and exits that end the program (unit GF2) |
| `cf-selfif` | CF24 | written for the startup-check rows and exits that end the program (unit GF2) |
| `cf-resourceif` | CF25 | written for the startup-check rows and exits that end the program (unit GF2) |
| `cf-clashif` | CF26 | written for the startup-check rows and exits that end the program (unit GF2) |
| `cf-initexit` | CF27 | written for the startup-check rows and exits that end the program (unit GF2) |
| `cf-initreturn` | CF28 | written for the startup-check rows and exits that end the program (unit GF2) |
| `cf-funcvalue` | CF29 | written for the widened EA-5 (unit GF2) |
| `cf-ifaceexit` | CF30 | written for the widened EA-5 (unit GF2) |
| `cf-groupea5` | CF31 | written for the widened EA-5 (unit GF2) |
| `cf-m3fieldmw` | CF32 | written for the construction of a server held in a field (unit GF3) |
| `cf-m3fieldplain` | CF33 | written for the construction of a server held in a field (unit GF3) |
| `cf-m3spread` | CF34 | written for the construction of a server held in a field (unit GF3) |
| `cf-sdkfieldmw` | CF35 | written for the construction of a server held in a field (unit GF3) |
| `cf-sdkfieldplain` | CF36 | written for the construction of a server held in a field (unit GF3) |
| `cf-m3methodparam` | CF37 | written for the construction of a server held in a field (unit GF3) |
| `cf-shortcirc` | CF38 | written for the fixes of the independent review RG (unit GF4) |
| `cf-shortconst` | CF39 | written for the fixes of the independent review RG (unit GF4) |
| `cf-m3short` | CF40 | written for the fixes of the independent review RG (unit GF4) |
| `cf-sdktag` | CF41 | written for the fixes of the independent review RG (unit GF4) |
| `cf-initexec` | CF42 | written for the fixes of the independent review RG (unit GF4) |
| `cf-initlater` | CF43 | written for the fixes of the independent review RG (unit GF4) |
| `cf-helpchild` | CF44 | written for the fixes of the independent review RG (unit GF4) |
| `cf-uncalled` | CF45 | written for the fixes of the independent review RG (unit GF4) |
| `cf-deferargs` | CF46 | written for the fixes of the independent review RG (unit GF4) |
| `cf-vendored` | CF47 | written for the fixes of the independent review RG (unit GF4) |
| `cf-replfork` | CF48 | written for the fixes of the independent review RG (unit GF4) |
| `cf-unitag` | CF49 | written for the fixes of the verification VF (unit GF6) |
| `cf-buildtype` | CF50 | written for the fixes of the verification VF (unit GF6) |
| `cf-workvendor` | CF51 | written for the fixes of the verification VF (unit GF6) |
| `cf-casehelp` | CF52 | written for the fixes of the verification VF (unit GF6) |
| `cf-lazyinit` | CF53 | written for the fixes of the verification VF (unit GF6) |
| `cf-deferreg` | CF54 | written for the fixes of the verification VF (unit GF6) |
| `cf-m3defer` | CF55 | written for the fixes of the verification VF (unit GF6) |
| `cf-initprog` | CF56 | written for the fixes of the verification VF (unit GF6) |
| `cf-replver` | CF57 | written for the fixes of the verification VF (unit GF6) |
| `cf-replnoop` | CF58 | written for the fixes of the verification VF (unit GF6) |
| `cf-names` | CF59 | written for the sweep of the Go rules implemented by hand (unit GF6) |
| `rg2-argsidx` | RG2 A1a | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-argscopy` | RG2 A1b | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-argsalias` | RG2 A1c | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-argspass` | RG2 A1d | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-argsread` | RG2 A1e | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-cgoinit` | RG2 A2a | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-cgoinit2` | RG2 A2b | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-sdkconstkey` | RG2 A3a | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-sdkconcatkey` | RG2 A3b | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-sdkpropstr` | RG2 A4a | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-sdkpattern` | RG2 A4b | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-sdkimag` | RG2 A5 | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-sdkanyptr` | RG2 A6 | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-sdkaccmap` | RG2 S1a | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-sdkaccstruct` | RG2 S1b | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-sdkaccinfer` | RG2 S1c | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-sdklocal` | RG2 S1d | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-strlit` | RG2 D2a | written for the second review RG2 and its fixes (unit GF7) |
| `rg2-strcobra` | RG2 D2b | written for the second review RG2 and its fixes (unit GF7) |
| `vf2-argslenvar` | VF2 A1a | the verification VF2's probe (unit GF8) |
| `vf2-argscaptype` | VF2 A1b | the verification VF2's probe (unit GF8) |
| `gf8-argslenfile` | VF2 A1c | written for the fixes of the verification VF2 (unit GF8) |
| `gf8-panicvar` | VF2 A1d | written for the fixes of the verification VF2 (unit GF8) |
| `gf8-sdknewvar` | VF2 A1e | written for the fixes of the verification VF2 (unit GF8) |
| `vf2-argsrangeassign` | VF2 A2a | the verification VF2's probe (unit GF8) |
| `vf2-argsselect` | VF2 A2b | the verification VF2's probe (unit GF8) |
| `gf8-userange` | VF2 A2c | written for the fixes of the verification VF2 (unit GF8) |
| `gf8-useselect` | VF2 A2d | written for the fixes of the verification VF2 (unit GF8) |
| `vf2-argsnested` | VF2 A3a | the verification VF2's probe (unit GF8) |
| `vf2-argswork` | VF2 A3b | the verification VF2's probe (unit GF8) |
| `gf8-argsworkwhole` | VF2 A3c | written for the fixes of the verification VF2 (unit GF8) |
| `gf8-argsnotbuilt` | VF2 A3d | written for the fixes of the verification VF2 (unit GF8) |
| `vf2-argsext/repo` | VF2 B1 | the verification VF2's probe (unit GF8) |
| `vf2-sdkworkjs` | VF2 A4a | the verification VF2's probe (unit GF8) |
| `vf2-sdkmainjs` | VF2 A4b | the verification VF2's probe (unit GF8) |
| `gf8-cobrawork` | VF2 A4c | written for the fixes of the verification VF2 (unit GF8) |
| `gf8-cobramain` | VF2 A4d | written for the fixes of the verification VF2 (unit GF8) |
| `vf2-cgonever` | VF2 C1a | the verification VF2's probe (unit GF8) |
| `gf8-nevertag` | VF2 C1b | written for the fixes of the verification VF2 (unit GF8) |
| `gf9-consttrue` | GF9 P1 | written for the predeclared identifiers (unit GF9) |
| `gf9-nilvar` | GF9 P2 | written for the predeclared identifiers (unit GF9) |
| `gf9-localfalse` | GF9 P3 | written for the predeclared identifiers (unit GF9) |
| `gf9-pkgtrue` | GF9 P4 | written for the predeclared identifiers (unit GF9) |
| `gf9-sdkschemabool` | GF9 P5 | written for the predeclared identifiers (unit GF9) |
| `gf9-sdknilimpl` | GF9 P6 | written for the predeclared identifiers (unit GF9) |
| `gf9-m3consttrue` | GF9 P7 | written for the predeclared identifiers (unit GF9) |
| `gf9-nevershadow` | GF9 P8 | written for the predeclared identifiers (unit GF9) |

`cf-vendored` holds `vendor/modules.txt` only (no library source: the
oracle builds the release, and the pass reads the listing). `cf-replfork`
replaces cobra with `cobrafork/`, a small stand-in written for the probe
(not cobra's source) whose `Name()` differs from cobra's; the oracle
replaces the library itself, so this probe's truth comes from a direct
run (`go build`, `./replfork vsub` and `./replfork sub`).

`cf-workvendor` holds `vendor/modules.txt` next to its `go.work` only (no
library source), like `cf-vendored`. `cf-buildtype` holds a file with
`//go:build ignore` (no build selects it) and files only some builds
select (`_linux`, `//go:build !linux`); the oracle runs on linux.

The `rg2-*` probes of the second review RG2 (unit GF7): `rg2-argsidx`,
`rg2-argscopy` and `rg2-argsalias` rewrite `os.Args` only for the word
`a` (the oracle runs the word `completion`; the rewrite's effect, `a`
running `runB`, comes from a direct run of the review). `rg2-cgoinit` and
`rg2-cgoinit2` import `"C"` in `a_cgo.go` on purpose (configured code,
GT-7, GT-9). The go-sdk probes are packages whose `Serve` the driver
calls.

The VF2 probes and their variants (unit GF8): the `os.Args` probes are
built and run directly (`go build`, `./prog a`, `./prog b`): the word
`a` is rewritten to `b` by a shadowed builtin (`vf2-argslenvar`,
`vf2-argscaptype`, `gf8-argslenfile`), a range clause or a select
receive (`vf2-argsrangeassign`, `vf2-argsselect`), another module of the
build (`vf2-argsnested`, `vf2-argswork`, `gf8-argsworkwhole`) or a module
outside the indexed directory: `vf2-argsext` holds `repo/` (the fixture
the tests index) and `extdep/` beside it, which the round-0 test does not
copy (EA-6). `vf2-sdkworkjs/jsonschema-go`, `vf2-sdkmainjs/jsonschema`,
`gf8-cobrawork/cobra` and `gf8-cobramain` are stand-ins written for the
probes (no library source): a module carrying the library's path
supplies its code, and the stand-in jsonschema packages do not build
with go-sdk (VF2 ran a modified copy of jsonschema-go v0.4.3, whose
`AddTool` panics; neither serves the tool). `vf2-cgonever` imports
`"C"` under `!cgo` constraints and `gf8-nevertag` holds a `linux &&
windows` file on purpose: no build selects them.

The GF9 probes declare the predeclared constants and the zero value
themselves (Go specification, "Predeclared identifiers"): a package
constant `true` whose value is false (`gf9-consttrue`, `gf9-m3consttrue`)
or a string (`gf9-sdkschemabool`), a package var `nil` holding a handler
(`gf9-nilvar`) or an `Implementation` (`gf9-sdknilimpl`), a local `false`
(`gf9-localfalse`) and a package var `true` in another file
(`gf9-pkgtrue`) that decide `&&` and `||` at run time (the extra run sets
`ENTRY_FIXTURE_EXTRA`). `gf9-nevershadow` is the near miss: its
declarations of `true` and `nil` are in a file no build selects
(`//go:build ignore`) and in a test file, so the program's build reads
the universe's.
