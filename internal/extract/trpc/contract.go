package trpc

// Row is one row of the tRPC claim contract (docs/extract/trpc.md;
// docs/contract/claims/trpc.md). Every branch that states a fact, or
// refuses one, reports its row through tag, so TestTRPCContract can check
// that the code, both tables and the fixtures stay 1:1.
type Row struct {
	ID string
}

// Contract lists the rows in table order; TR-D is the single default branch
// and comes last.
var Contract = []Row{
	{ID: "TR-K1"}, {ID: "TR-K2"}, {ID: "TR-K3"}, {ID: "TR-K4"}, {ID: "TR-K5"}, {ID: "TR-K6"}, {ID: "TR-K7"}, {ID: "TR-K8"}, {ID: "TR-K9"}, {ID: "TR-K10"},
	{ID: "TR-C1"}, {ID: "TR-C2"}, {ID: "TR-C3"}, {ID: "TR-C4"}, {ID: "TR-C5"}, {ID: "TR-C6"}, {ID: "TR-C7"}, {ID: "TR-C8"}, {ID: "TR-C9"}, {ID: "TR-C10"},
	{ID: "TR-P1"}, {ID: "TR-P2"}, {ID: "TR-P3"},
	{ID: "TR-U1"}, {ID: "TR-U2"},
	{ID: "TR-D"},
}

var tagHook func(row string)

// SetTagHook installs (or, with nil, removes) the hook every branch reports
// its row to. Tests only; linking is single-threaded.
func SetTagHook(hook func(row string)) { tagHook = hook }

func tag(row string) {
	if tagHook != nil {
		tagHook(row)
	}
}

// Assumption ids of rpc_procedure and rpc_call nodes (attribute assumes);
// their texts are in the attribute assumption_texts at the same index.
const (
	// AssumeTypeRouter: the server a typed client reaches serves the router
	// its type names (TR-V2).
	AssumeTypeRouter = "trpc_type_router"
	// AssumeVersion: the router was read by the rules of a version that no
	// lockfile states, or of a prerelease (TR-V1).
	AssumeVersion = "trpc_version"
	// AssumeDeclarations: the router type comes from a declaration file that
	// is not in the repository (TR-C10).
	AssumeDeclarations = "trpc_declaration_output"
)

// TypedConfidence is the confidence of a link that rests on AssumeTypeRouter:
// it was checked for 15 routers and held for 13. The assumption is about one
// named router, so the band counts routers, not links (row EF-17 of
// docs/contract/claims/entry-points.md): the lower bound of 13 of 15 is 0.62,
// rounded to one decimal.
const TypedConfidence = 0.6
