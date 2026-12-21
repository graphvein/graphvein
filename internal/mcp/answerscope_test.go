package mcp

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// deleteFlowRoute is the answer-scope fixture's DELETE /flows/:id, called
// by web/src/flows.js and by documentation examples.
const deleteFlowRoute = "route:api/server.js#DELETE%20%2Fflows%2F%3Aid"

// getFlowRoute is the fixture's GET /flows/:id, called by web/src/flows.js,
// by the Compose-built service in docs/server and by a documentation
// example.
const getFlowRoute = "route:api/server.js#GET%20%2Fflows%2F%3Aid"

// answerScopeSession is the golden of the T124 answers on the
// answer-scope fixture, on both backends: documentation examples left out
// of production answers and counted (MC-46), listed in the documentation
// scope and marked in all; the unresolved tool's file filter (MC-47); the
// frameworks found, not read, named by the answers that do not cover them
// (MC-48); and the endpoint tool's page naming the callers list (MC-4).
//
// TestSessionGoldens runs it, so its rows count among the rows the
// sessions reach.
func answerScopeSession(t *testing.T, w, s store.Store) {
	root := copyFixtureTest(t, "../../testdata/fixtures/answer-scope", nil)
	indexRepository(t, root, w, "scope")
	session := runSession(t, Options{Root: root, Repository: "scope", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, root, []toolCall{
		{"endpoints", args()},
		{"endpoints", args("scope", "documentation")},
		{"endpoint", args("target", deleteFlowRoute)},
		{"endpoint", args("target", deleteFlowRoute, "scope", "documentation")},
		{"endpoint", args("target", "GET /calc/{id}")},
		{"callers", args("target", deleteFlowRoute)},
		{"callers", args("target", deleteFlowRoute, "scope", "documentation")},
		{"callers", args("target", deleteFlowRoute, "scope", "all")},
		{"callers", args("target", deleteFlowRoute, "scope", "with_documentation")},
		{"endpoint", args("target", deleteFlowRoute, "scope", "with_documentation")},
		{"callers", args("target", deleteFlowRoute, "scope", "test")},
		{"impact", args("target", "function:api/server.js#deleteFlow", "depth", 2)},
		// Row DS-P (review finding F4): the Compose-built service in
		// docs/server is a production caller of GET /flows/:id; the
		// website/docs example is a documentation one.
		{"callers", args("target", getFlowRoute)},
		{"unresolved", args()},
		{"unresolved", args("file", "docs/")},
		{"unresolved", args("file", "api/server.js")},
		{"unresolved", args("file", "web/src/none.js")},
		{"unresolved", args("file", "/abs/path.js")},
		{"find", args("term", "Controller", "file", "shipping/src/main/java/shop/Controller.java")},
		{"chain", args("target", "class:shipping/src/main/java/shop/Controller.java#Controller", "direction", "down", "depth", 1)},
		{"callers", args("target", "class:shipping/src/main/java/shop/Controller.java#Controller")},
	})
	golden.Check(t, filepath.Join("testdata", "session-answer-scope.golden.json"), session.Calls)
}
