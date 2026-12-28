package routes_test

import (
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// springShapeRoute is what the golden holds of one route.
type springShapeRoute struct {
	Shape      *routeshape.Shape
	Uses       any
	Validation any
}

func springShapesOf(t *testing.T, snapshot store.Snapshot) map[string]springShapeRoute {
	t.Helper()
	out := map[string]springShapeRoute{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "route" {
			continue
		}
		value, ok := routeshape.Stored(n.Attributes)
		if !ok {
			t.Errorf("%s has no shape", n.Name)
			continue
		}
		shape, err := routeshape.FromAttribute(value)
		if err != nil {
			t.Fatalf("%s: %v", n.Name, err)
		}
		out[n.Name] = springShapeRoute{Shape: shape, Uses: n.Attributes[routeshape.ModelUsesKey], Validation: n.Attributes[routes.SpringValidationAttribute]}
	}
	return out
}

// TestSpringShapeFixture checks the shapes of the fixture's routes against
// the goldens and that the fixture reaches every form of the contract.
func TestSpringShapeFixture(t *testing.T) {
	var mu sync.Mutex
	forms := map[string]bool{}
	routes.SetSpringShapeTag(func(form string) { mu.Lock(); forms[form] = true; mu.Unlock() })
	defer routes.SetSpringShapeTag(nil)
	for _, app := range []string{"shop", "custom", "values"} {
		snapshot := indexSpring(t, "../../../testdata/fixtures/route-shape-spring/"+app)
		for _, d := range snapshot.Diagnostics {
			if d.Code == "route_shape_refused" || d.Code == "spring_routes_failed" {
				t.Errorf("%s: %s", d.Code, d.Message)
			}
		}
		golden.Check(t, "../../../testdata/fixtures/route-shape-spring."+app+".golden.json", springShapesOf(t, snapshot))
	}
	known := map[string]bool{}
	for _, r := range routes.SpringShapeRows() {
		for _, form := range r.Forms {
			known[form] = true
			if !forms[form] {
				t.Errorf("form %s is not reached by the fixture", form)
			}
		}
	}
	for form := range forms {
		if !known[form] {
			t.Errorf("the code reports %s, which the contract does not list", form)
		}
	}
}

// TestSpringShapeContract keeps the contract document and the code table
// 1:1: ids, order and forms, with no form in two rows.
func TestSpringShapeContract(t *testing.T) {
	data, err := os.ReadFile("../../../docs/contract/claims/route-shape-spring.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.ReplaceAll(string(data), "\r\n", "\n")
	var got []string
	for _, m := range regexp.MustCompile(`(?m)^\| (SH-J\d+|D) \| [^|]* \| ([^|]*)\|`).FindAllStringSubmatch(doc, -1) {
		got = append(got, m[1]+" "+strings.TrimSpace(strings.ReplaceAll(m[2], "`", "")))
	}
	var want []string
	owner := map[string]string{}
	for _, r := range routes.SpringShapeRows() {
		want = append(want, r.ID+" "+strings.Join(r.Forms, ", "))
		for _, f := range r.Forms {
			if owner[f] != "" {
				t.Errorf("form %s in %s and %s", f, owner[f], r.ID)
			}
			owner[f] = r.ID
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("document\n%s\ncode\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
