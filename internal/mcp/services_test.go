package mcp

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// servicesSession is the golden of the service of a route (MC-52, ADR
// 0116) on the route-services fixture, on both backends: the list with its
// summary, the filter by a service and by the folders whose service is not
// known, the refusals and one route. TestSessionGoldens runs it.
func servicesSession(t *testing.T, w, s store.Store) {
	root := copyFixtureTest(t, "../../testdata/fixtures/route-services", nil)
	indexRepository(t, root, w, "services")
	session := runSession(t, Options{Root: root, Repository: "services", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, root, []toolCall{
		{"endpoints", args("path_prefix", "/health")},
		{"endpoints", args("service", "pay")},
		{"endpoints", args("service", "folder:*", "path_prefix", "/health")},
		{"endpoints", args("service", "nope")},
		{"endpoint", args("target", "GET /pay/{id}")},
		{"endpoint", args("target", "POST /pay/{id}")},
		{"endpoint", args("target", "GET /reports")},
	})
	golden.Check(t, filepath.Join("testdata", "session-services.golden.json"), session.Calls)
}

// serviceAddressSession is the golden of links made by an address listed
// for a service (row SI-D5): a caller and the service name it, on both
// backends.
func serviceAddressSession(t *testing.T, w, s store.Store) {
	root := copyFixtureTest(t, "../../testdata/fixtures/service-addresses", map[string]string{"_compose.yml": "compose.yml", "web/_Dockerfile": "web/Dockerfile"})
	yaml := "version: 1\nservices:\n  folders:\n    - {folder: billing, service: billing, addresses: [\"billing:8080\"]}\n"
	if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	indexRepository(t, root, w, "shop")
	session := runSession(t, Options{Root: root, Repository: "shop", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, root, []toolCall{
		{"endpoint", args("target", "GET /invoices/{id}")},
		{"callers", args("target", "GET /invoices/{id}")},
	})
	golden.Check(t, filepath.Join("testdata", "session-service-addresses.golden.json"), session.Calls)
}
