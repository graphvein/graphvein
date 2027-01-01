package golang

// CallerRows are the rows of docs/lang/callers.md that this package claims
// beside the TypeScript rows of the callers: a function handed over as a
// value. A contract test keeps them 1:1 with the document and with the
// branches that report them.
var CallerRows = []string{"HV-1", "HV-2", "HV-U"}

// callerTagHook receives the row of every handed over name; only tests set it.
var callerTagHook func(string)

func callerTag(row string) {
	if callerTagHook != nil {
		callerTagHook(row)
	}
}
