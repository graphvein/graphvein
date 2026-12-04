package clients

// FetchInitIdentifierRows are the rows of the fetch init identifier claim
// contract (docs/extract/clients.md, "Fetch init identifier (T085 FI)") in
// table order; FI-D is the single default branch and comes last. Every
// branch that decides one of these rows reports it through fetchInitTag,
// so TestFIContract can check that the code, the table and the fixture
// stay 1:1.
var FetchInitIdentifierRows = []string{"FI-1", "FI-2", "FI-3", "FI-4", "FI-5", "FI-6", "FI-7", "FI-8", "FI-9", "FI-10", "FI-11", "FI-12", "FI-13", "FI-14", "FI-15", "FI-16", "FI-17", "FI-18", "FI-19", "FI-D"}

var fetchInitTagHook func(row string)

// SetFetchInitTagHook installs (or, with nil, removes) the hook every
// fetch init identifier branch reports its row to. Tests only; linking is
// single-threaded.
func SetFetchInitTagHook(hook func(row string)) {
	fetchInitTagHook = hook
}

func fetchInitTag(row string) {
	if fetchInitTagHook != nil {
		fetchInitTagHook(row)
	}
}
