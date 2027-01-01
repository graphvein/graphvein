package traverse_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/traverse"
)

// TestWalkRows keeps the rows of the document 1:1 with this package.
func TestWalkRows(t *testing.T) {
	doc, err := os.ReadFile("../../docs/lang/callers.md")
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, m := range regexp.MustCompile(`(?m)^\|\s*(WK-[0-9]+)\s*\|`).FindAllSubmatch(doc, -1) {
		rows = append(rows, string(m[1]))
	}
	if !slices.Equal(rows, traverse.WalkRows) {
		t.Errorf("the document has %v, the code %v", rows, traverse.WalkRows)
	}
}

func TestFromCreated(t *testing.T) {
	class, file := "class:src/a.ts#A", "file:src/a.ts#src%2Fa.ts"
	edge := func(kind, source, target string) contract.Edge {
		return contract.Edge{Kind: kind, Source: source, Target: target}
	}
	for _, c := range []struct {
		node string
		edge contract.Edge
		want bool
	}{
		{class, edge("contains", class, "method:src/a.ts#A.constructor"), true},
		{"class:a.py#A", edge("contains", "class:a.py#A", "method:a.py#A.__init__"), true},
		{class, edge("contains", class, "method:src/a.ts#A.save"), false},
		{class, edge("contains", class, "method:src/a.ts#A.B.constructor"), false},
		{class, edge("calls", class, "function:src/b.ts#b"), false},
		{class, edge("calls", "function:src/b.ts#b", class), false},
		{class, edge("renders", "class:src/b.ts#B", class), true},
		{file, edge("imports", "file:src/b.ts#src%2Fb.ts", file), false},
		{file, edge("runs_module", "edge_function:src/a.ts#a", file), true},
		{"function:src/a.ts#a", edge("calls", "function:src/b.ts#b", "function:src/a.ts#a"), true},
	} {
		if got := traverse.FromCreated(c.node, c.edge); got != c.want {
			t.Errorf("%s: %s %s -> %s: %v, want %v", c.node, c.edge.Kind, c.edge.Source, c.edge.Target, got, c.want)
		}
	}
}

// TestCreatedReach: a node that a level reaches in another way too is
// followed after all, also when an earlier level reached it by a call only.
func TestCreatedReach(t *testing.T) {
	class := "class:src/a.ts#A"
	call := traverse.Step{To: class, Edge: contract.Edge{Kind: "calls", Source: class, Target: "function:src/b.ts#b"}}
	field := traverse.Step{To: class, Edge: contract.Edge{Kind: "contains", Source: class, Target: "client_call:src/a.ts#A.get"}}
	own := traverse.Step{To: class, Edge: contract.Edge{Kind: "contains", Source: class, Target: "method:src/a.ts#A.constructor"}}
	creates := contract.Edge{Kind: "calls", Source: "function:src/c.ts#c", Target: class}
	never := func(string) bool { return false }
	for _, s := range []traverse.Step{call, field} {
		c := traverse.Created{}
		if c.Reach([]traverse.Step{s}, never); c.Follows(class, creates) {
			t.Errorf("reached by %s: what creates the class is followed", s.Edge.Kind)
		}
		if got := c.Reach([]traverse.Step{own}, func(string) bool { return true }); !slices.Equal(got, []string{class}) || !c.Follows(class, creates) {
			t.Errorf("reached by its constructor later: %v", got)
		}
	}
	c := traverse.Created{}
	if got := c.Reach([]traverse.Step{call, own}, never); len(got) != 0 || !c.Follows(class, creates) {
		t.Errorf("reached both ways in one level: %v", got)
	}
}

// consumers are the walks along `calls` edges. Each of them takes from this
// package what a class or a file leads to that a call reached.
var consumers = map[string]string{
	"access/access.go":             "tables a route writes",
	"access/front.go":              "routes in front of a call",
	"changes/impact.go":            "change impact, one repository and project",
	"query/query.go":               "callers and impact, project.go through levelEdges",
	"server/architecture_chain.go": "chain of the architecture view",
	"server/flow.go":               "flow of an endpoint",
	"server/flow_tables.go":        "tables of a flow",
	"server/securityoutside.go":    "outside systems of a route",
	"server/shares.go":             "routes that share code",
}

// oneStep read `calls` edges without following them on from a class.
var oneStep = map[string]string{
	"changes/classify.go":            "names the edges of a change",
	"pages/collect.go":               "links between parts",
	"query/blindspots.go":            "checks the unresolved calls",
	"query/edge_assumptions.go":      "names what an edge rests on",
	"query/project.go":               "levelEdges of query.go",
	"server/architecture_folders.go": "links between folders",
	"server/architecture_links.go":   "links between parts",
	"server/precision.go":            "counts edges",
	"server/questions.go":            "callers of one function",
	"server/questions_follow.go":     "calls inside one function",
	"server/questions_helpers.go":    "callers of functions only",
}

// TestConsumers fails when a new file reads `calls` edges: it follows them
// by the rule of this package, or says here why it needs none.
func TestConsumers(t *testing.T) {
	reads := regexp.MustCompile(`(?m)(Edges|edges|edgeKinds|EdgesOfKind|chainRule|rule|Kind [!=]=|range \[\]string\{|kinds :=).*"calls"`)
	found := map[string]bool{}
	for _, dir := range []string{"access", "changes", "mcp", "pages", "query", "server", "uncalled"} {
		files, err := filepath.Glob(filepath.Join("..", dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %v %v", dir, files, err)
		}
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(file, "_test.go") || !reads.Match(data) {
				continue
			}
			name := filepath.ToSlash(strings.TrimPrefix(file, ".."+string(filepath.Separator)))
			found[name] = true
			if _, ok := consumers[name]; ok {
				if !regexp.MustCompile(`traverse\.(FromCreated|Created|ConstructedClass)\b`).Match(data) {
					t.Errorf("%s follows calls without the rule for a created class", name)
				}
			} else if _, ok := oneStep[name]; !ok {
				t.Errorf("%s reads calls edges: name it as a consumer, or say why it follows none", name)
			}
		}
	}
	for _, list := range []map[string]string{consumers, oneStep} {
		for name := range list {
			if !found[name] {
				t.Errorf("%s reads no calls edges any more", name)
			}
		}
	}
}
