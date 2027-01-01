package golang

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

var callerRowID = regexp.MustCompile(`(?m)^\|\s*(HV-[0-9U]+)\s*\|`)

// TestCallerContract keeps rows HV of docs/lang/callers.md 1:1 with
// CallerRows and with the branches that report them: the fixture reaches
// every row, and its records are those of the golden file.
func TestCallerContract(t *testing.T) {
	doc, err := os.ReadFile("../../../docs/lang/callers.md")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range callerRowID.FindAllStringSubmatch(strings.ReplaceAll(string(doc), "\r\n", "\n"), -1) {
		ids = append(ids, m[1])
	}
	if !slices.Equal(ids, CallerRows) {
		t.Errorf("document rows %v, CallerRows %v", ids, CallerRows)
	}
	reached := map[string]bool{}
	callerTagHook = func(row string) { reached[row] = true }
	defer func() { callerTagHook = nil }()
	run := runStructure(t, callersFixture)
	for _, row := range CallerRows {
		if !reached[row] {
			t.Errorf("row %s: no fixture case reaches it", row)
		}
	}
	type site struct {
		Kind, Site, Source, Target string
	}
	out := struct {
		Sites      []site
		HandedOver map[string][]facts.HandedOver
	}{HandedOver: map[string][]facts.HandedOver{}}
	for _, e := range run.edges {
		if e.Kind != "calls" && e.Kind != "passes_function" {
			continue
		}
		for _, v := range e.Evidence {
			out.Sites = append(out.Sites, site{e.Kind, callSite(v.File, v.Span), e.Source, e.Target})
		}
	}
	slices.SortFunc(out.Sites, func(a, b site) int { return strings.Compare(a.Site+a.Target, b.Site+b.Target) })
	for file, f := range run.files {
		if len(f.HandedOver) > 0 {
			out.HandedOver[file] = f.HandedOver
		}
	}
	golden.Check(t, callersFixture+".golden.json", out)
}
