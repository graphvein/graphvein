# entry-go-grammar

Forms of the Go grammar audit for the entry rows (docs/contract/claims/entry-go.md,
section "Grammar audit"), one Go module per form, each a cobra program. The
tests index the fixture in both tiers (`entry-go-grammar.golden.json`, and
the inferred records in `entry-go-inferred.golden.json`); the oracle
(`scripts/oracle/entry_go/run.sh`) builds and runs every module.

| module | rows | form | claim |
|---|---|---|---|
| `forever` | GG-75 | `for {}` nothing ends | the registration after it is dead (not claimed) |
| `loopbreak` | GG-75, GG-93 | `for {}` with a `break` | the registration after it (in a helper) is conditional |
| `selectempty` | GG-87 | `select {}` | dead after it |
| `selectcase` | GG-87 | a `select` with a case | conditional after it |
| `receive` | GG-151 | `<-ch` | conditional after it |
| `gotostmt` | GG-92 | `goto` | every registration of the function is conditional |
| `unknowncall` | GG-100 | `f()()` | conditional after it, in both tiers |
| `external` | GG-150 | a call of a module outside the audits (`mousetrap.StartedByExplorer`); a standard library call the dependency audit lists as returning (`strings.ToLower`) | conditional after the first, unconditional under EA-5 in the inferred tier; unconditional after the second |
| `checkerr` | GG-147 | `cobra.CheckErr(err)` | conditional after it |
| `checknil` | GG-147 | `cobra.CheckErr(nil)` | unconditional after it |
| `exits` | GG-144..GG-146 | `(*log.Logger).Fatal`, `syscall.Exit`, `runtime.Goexit` | dead after them |
| `dotimport` | GG-14 | `import . "github.com/spf13/cobra"` | the module's commands are refused |
| `typealias` | GG-35 | a literal of `type C = cobra.Command` | not read: the child is unproven |
