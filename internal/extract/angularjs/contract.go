// Package angularjs links the `$http` calls of AngularJS 1.x pages (ADR
// 0113, docs/extract/angularjs-http.md). AngularJS sends a path-absolute
// URL to the origin its page came from, so a call is linked only through
// the nginx service that serves the page and the script as committed
// (identity.Model.Page and Hop); a call without that proof is recorded
// unplaced with its reason, never linked by its path.
package angularjs

// Row is one row of the document's tables. Reason is the unplaced reason
// of a refusal.
type Row struct {
	ID     string
	Reason string
	// Reader marks a row the script reader applies
	// (internal/lang/typescript/angularjs.go); the others are this pass's.
	Reader bool
}

const (
	changed   = "page_requests_changed"
	notServed = "page_server_not_read"
)

// Rows are the rows of docs/extract/angularjs-http.md, in its order.
// TestRows keeps both equal and checks that every row is reached.
var Rows = []Row{
	{ID: "AJ-1", Reader: true}, {ID: "AJ-2", Reader: true}, {ID: "AJ-3", Reader: true}, {ID: "AJ-4", Reader: true},
	{ID: "AJ-5", Reader: true}, {ID: "AJ-6", Reader: true}, {ID: "AJ-7", Reader: true}, {ID: "AJ-8", Reader: true},
	{ID: "AJ-P1"}, {ID: "AJ-P2"}, {ID: "AJ-P3"},
	{ID: "AJ-R1", Reason: changed}, {ID: "AJ-R2", Reason: changed}, {ID: "AJ-R3", Reason: changed}, {ID: "AJ-R4", Reason: changed},
	{ID: "AJ-R5", Reason: changed}, {ID: "AJ-R6", Reason: changed}, {ID: "AJ-R7", Reason: notServed}, {ID: "AJ-R8", Reason: notServed},
	{ID: "AJ-R9", Reason: notServed},
	{ID: "AJ-U"},
}

// claimTag is a test-only hook reporting the rows a branch applies.
var claimTag func(row string)

// SetClaimTag installs (or, with nil, removes) the row hook.
func SetClaimTag(hook func(row string)) { claimTag = hook }

func tag(row string) {
	if claimTag != nil {
		claimTag(row)
	}
}
