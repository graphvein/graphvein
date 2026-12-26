package mcp

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// uncalledSession is the golden of the verdicts of routes without a linked
// caller (ADR 0114) on the uncalled-routes fixture, on both backends: in
// the lists (MC-49), of one route and of the routes a walk reaches
// (MC-50), and the endpoints filter with its refusals (MC-51).
// TestSessionGoldens runs it.
func uncalledSession(t *testing.T, w, s store.Store) {
	root := copyFixtureTest(t, "../../testdata/fixtures/uncalled-routes", nil)
	indexRepository(t, root, w, "shop")
	session := runSession(t, Options{Root: root, Repository: "shop", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, root, []toolCall{
		{"endpoints", args()},
		{"endpoints", args("uncalled", "possible_callers")},
		{"endpoints", args("uncalled", "any", "method", "GET")},
		{"endpoints", args("uncalled", "not_checked")},
		{"endpoints", args("uncalled", "dead")},
		{"endpoints", args("uncalled", "any", "transport", "cli")},
		{"endpoint", args("target", "GET /history/{id}")},
		{"endpoint", args("target", "GET /health")},
		{"callers", args("target", "DELETE /sessions/{id}")},
		{"callers", args("target", "PATCH /profile")},
		{"impact", args("target", "PUT /settings")},
		{"unresolved", args()},
	})
	golden.Check(t, filepath.Join("testdata", "session-uncalled.golden.json"), session.Calls)
}
