package routes

// FactoryRow is one row of the fastapi-router-factories claim table
// (docs/extract/routes.md, "Router factories", T083, ADR 0096). Forms are
// phrases the row's text must name; Tags are the refusal and outcome tags
// the code reports for the row through frTag, so every tag the code uses
// belongs to exactly one row (TestFRContract keeps the table, the
// document and the code 1:1).
type FactoryRow struct {
	ID    string
	Forms []string
	Tags  []string
}

// FastAPIFactoryContract lists the rows in document order.
var FastAPIFactoryContract = []FactoryRow{
	{"FR-1", []string{"module-level, undecorated, non-async, non-generator", "binds exactly one name `r`, once", "`@r.<verb>(…)`/`@r.api_route(…)`", "the final `return r`", "`r` rebound", "two routers", "`r.prefix =`", "`r.routes` manipulation", "`r.add_api_route` or `r.include_router`", "outside a false-folded `if`", "another or conditional own `return`", "async or generator F", "`*args`/`**kwargs` reaching `APIRouter(...)`", "a call whose callee resolves to `fastapi.APIRouter`, with no positional argument", "an attribute such as `shared.router`, an imported or module-level router", "a positional argument of `APIRouter(...)`", "an own `raise` or `assert` outside a false-folded `if`"},
		[]string{"FR-1/not-router", "FR-1/rebound", "FR-1/two-routers", "FR-1/reference", "FR-1/return", "FR-1/async", "FR-1/generator", "FR-1/unpack", "FR-1/call-use", "FR-1/positional", "FR-1/raise", "FR-1/assert"}},
	{"FR-2", []string{"`X.include_router(F(args), …)`", "resolved uniquely", "ADR 0019's rules", "not in a helper context", "one path chain per instance", "bound to a name first", "argument unpacking", "`from m import *`", "`__all__`", "a star-imported F", "mentions the name `globals` or `vars`"},
		[]string{"FR-2/instance", "FR-2/helper-context", "FR-2/ambiguous", "FR-2/binding", "FR-2/empty-path", "FR-2/star"}},
	{"FR-3", []string{"`APIRouter(prefix=p)`", "literal or stable module literal", "default when it is a string literal", "a hop in `unresolved_mounts`", "a non-literal default", "`p` rebound in F", "a local name of F bound once to a string literal", "named by a `global`, `nonlocal` or `del` statement"},
		[]string{"FR-3/supplied", "FR-3/default", "FR-3/hop", "FR-3/non-literal-default", "FR-3/rebound", "FR-3/assert", "FR-3/other-prefix", "FR-3/local"}},
	{"FR-4", []string{"`if C:`", "`and`, `or`, `not`", "Python truthiness", "false means no path for this instance", "`conditional: true`", "reassigned in F: unknown", "`elif`/`else` chains, walrus or calls in C", "a loop body or the loop's `else`, a `match` arm, a `try` body, an `except` clause or a `try`'s `else` in F"},
		[]string{"FR-4/false", "FR-4/true", "FR-4/unknown"}},
	{"FR-5", []string{"registration patterns inside F", "a pattern from a parameter: no route node"}, nil},
	{"FR-D", []string{"anything else", "`route_unmounted`"}, nil},
}

// frTag reports a row tag to the contract test (nil outside tests).
var frTagHook func(tag string)

func frTag(tag string) {
	if frTagHook != nil {
		frTagHook(tag)
	}
}
