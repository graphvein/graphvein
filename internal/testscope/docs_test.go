package testscope

import (
	"github.com/graphvein/graphvein/internal/contract"
	"os"
	"reflect"
	"regexp"
	"testing"
)

// TestDocContract keeps DocRows equal to the documentation scope table
// (docs/extract/documentation-scope.md) and checks that the cases below
// reach every row.
func TestDocContract(t *testing.T) {
	data, err := os.ReadFile("../../docs/extract/documentation-scope.md")
	if err != nil {
		t.Fatal(err)
	}
	// The classification rows; the answer rows (DS-A*, DS-M*) are the
	// server's and the MCP server's, tested there.
	var table []string
	for _, m := range regexp.MustCompile(`(?m)^\| (DS-[0-9A-Z]+) \|`).FindAllStringSubmatch(string(data), -1) {
		if !regexp.MustCompile(`^DS-[AM]`).MatchString(m[1]) {
			table = append(table, m[1])
		}
	}
	if !reflect.DeepEqual(table, DocRows) {
		t.Errorf("table rows %v, code rows %v", table, DocRows)
	}
	reached := map[string]bool{}
	SetDocTagHook(func(row string) { reached[row] = true })
	defer SetDocTagHook(nil)
	rules, err := Compile([]string{"guides/"}, []string{"docs/internal/"})
	if err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]Scope{
		"docs/api/delete-flow.js": Documentation, // DS-1
		"doc/conf.py":             Documentation, // DS-1
		"packages/site/versioned_docs/version-1.9/x.js": Documentation, // DS-2
		"website/docs/x.js":                             Documentation, // DS-3
		"website/versioned_docs/x.js":                   Documentation, // DS-3
		"guides/run.py":                                 Documentation, // DS-4
		"docs/internal/server.js":                       "",            // DS-X
		"docs":                                          "",            // DS-U: a file
		"src/docs/page.tsx":                             "",            // DS-U
		"versioned_docs/version-/x.js":                  "",            // DS-U
		"Docs/x.js":                                     "",            // DS-U: case
		"website/src/x.js":                              "",            // DS-U
	} {
		if got := ClassifyDocs(file, rules); got != want {
			t.Errorf("%s: %q, want %q", file, got, want)
		}
	}
	test := map[string]any{"scope": "test"}
	if LabelDocs(test, "docs/x.test.js", Rules{}, DocEvidence{}) || test["scope"] != "test" {
		t.Errorf("a test call changed: %v", test)
	}
	call := map[string]any{"status": "linked"}
	if !LabelDocs(call, "docs/x.js", Rules{}, DocEvidence{}) || call["scope"] != "documentation" || call["status"] != "linked" || len(call) != 2 {
		t.Errorf("a documentation call: %v", call)
	}
	production := map[string]any{}
	if LabelDocs(production, "src/x.js", Rules{}, DocEvidence{}) || len(production) != 0 {
		t.Errorf("a production call changed: %v", production)
	}
	// DS-P: production evidence for a documentation folder keeps its
	// calls production: a Compose service's folder, an image build's
	// folder, a folder of a file
	// registering a route outside test scope, a server entry in code, and
	// a call an outbound pass decided server-side. The root and test
	// routes are no evidence.
	tests, err := Compile([]string{"docs/e2e/"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	evidence := DocEvidenceOf([]contract.Node{
		{Kind: "compose_identity", Attributes: map[string]any{"folder": "docs/server"}},
		{Kind: "compose_identity", Attributes: map[string]any{"folder": "."}},
		{Kind: "compose_identity", Attributes: map[string]any{"folder": nil}},
		{Kind: "image_build", Attributes: map[string]any{"folder": "docs/worker", "source": "build_script"}},
		{Kind: "image_build", Attributes: map[string]any{"folder": nil, "source": "skaffold", "unread": "context . is the repository root"}},
		{Kind: "route", File: "docs/api/routes/app.js", Attributes: map[string]any{"framework": "express"}},
		{Kind: "route", File: "server.js", Attributes: map[string]any{"framework": "express"}},
		{Kind: "route", File: "docs/demo/app.test.js", Attributes: map[string]any{"scope": "test"}},
		{Kind: "route", File: "docs/e2e/app.js", Attributes: map[string]any{}},
		{Kind: "service_listener", Attributes: map[string]any{"source": "code", "folder": "docs/py"}},
		{Kind: "service_listener", Attributes: map[string]any{"source": "command", "folder": "docs"}},
	}, tests)
	if !reflect.DeepEqual(evidence.folders, []string{"docs/api/routes", "docs/py", "docs/server", "docs/worker"}) {
		t.Errorf("evidence folders %v", evidence.folders)
	}
	for file, want := range map[string]bool{
		"docs/server/index.js":      false, // Compose service folder
		"docs/server/lib/client.js": false,
		"docs/worker/sync.js":       false, // image build folder
		"docs/api/routes/app.js":    false, // route file's folder
		"docs/api/delete-flow.js":   true,  // a sibling folder
		"docs/py/main.py":           false, // code listener
		"docs/demo/x.js":            true,  // a test route is no evidence
		"docs/e2e/x.js":             true,  // nor a route in a test file
		"docs/serverless/x.js":      true,  // a prefix that is not a folder
		"docs/x.js":                 true,  // a command listener is no evidence
	} {
		attrs := map[string]any{}
		if got := LabelDocs(attrs, file, Rules{}, evidence); got != want {
			t.Errorf("%s: labelled %v, want %v", file, got, want)
		}
	}
	side := map[string]any{"server_side": "route_file"}
	if LabelDocs(side, "docs/x.js", Rules{}, DocEvidence{}) || side["scope"] != nil {
		t.Errorf("a server-side call was labelled: %v", side)
	}
	if evidence.Documentation("docs/server/a.js", nil, Rules{}) || !evidence.Documentation("docs/a.js", nil, Rules{}) {
		t.Error("Documentation must apply the evidence to any node")
	}
	for _, row := range DocRows {
		if !reached[row] {
			t.Errorf("row %s is not reached", row)
		}
	}
}
