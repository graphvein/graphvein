# entry-go-deps

Calls of audited dependencies before a registration (docs/contract/claims/entry-go.md,
sections "Dependency audit" and "Startup checks"), one Go module per form.
The tests index the fixture in both tiers (`entry-go-deps.golden.json`,
and the inferred records in `entry-go-inferred.golden.json`); the oracle
(`scripts/oracle/entry_go/run.sh`) builds and runs every module.

| module | form | claim |
|---|---|---|
| `flagsok` | flags with literal names on proven commands' `Flags()` and `PersistentFlags()` (also through a local bound to the set), none defined twice, no shorthand clash in the merge; `os.Getenv` before a registration | pflag's checks pass (facts); `os.Getenv` returns: the child is unconditional |
| `flagsparam` | a flag defined through a parameter | the check is not evaluated: handlers unproven in the fact tier, kept under EA-3 in the inferred tier |
| `flagsdup` | one flag name defined twice on one set | pflag panics on every run: handlers refused in both tiers |
| `flagsmerge` | the root's persistent `-d` and a child's local `-d` under another name | cobra's merge panics when the child runs: the child's handler refused in both tiers, the root's stands |
| `stdblock` | `io.ReadAll(os.Stdin)` before a registration | may block indefinitely: conditional in both tiers |
| `stdcallback` | `fmt.Println` of a literal, then of a module value with a `String` method | the first returns (unconditional after it); the second may run repository code: conditional in the fact tier, unconditional under EA-5 |
| `grouped` | a child with a literal group its parent adds, after a call outside the audits | conditional in the fact tier; unconditional under EA-5 (the group check passes, so the program may rest on EA-5) |
| `mcpcheck` | go-sdk `AddResource` with a URI from a function before a tool | the URI check is not evaluated: the tool's handler unproven in the fact tier, kept under EA-3 |
