package entry_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/entry/entrytest"
	"github.com/graphvein/graphvein/internal/testscope"
)

// TestEntryTables keeps every family's code table 1:1 with its public
// table and checks that no row id is in two tables.
func TestEntryTables(t *testing.T) {
	owner := map[string]string{}
	for _, table := range entry.Tables {
		entrytest.CheckTable(t, *table)
		for _, id := range table.Rows {
			if other, ok := owner[id]; ok {
				t.Errorf("row %s is in tables %s and %s", id, other, table.Name)
			}
			owner[id] = table.Name
		}
	}
}

func span(line int) contract.Span {
	return contract.Span{StartLine: line, StartColumn: 0, EndLine: line, EndColumn: 10}
}

const hash = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// TestBuilder makes synthetic commands and tools through the builder and
// checks the records, the identity rule and every foundation row's tag.
func TestBuilder(t *testing.T) {
	tests, err := testscope.Compile([]string{"tests/**"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var nodes []contract.Node
	var edges []contract.Edge
	var diags []contract.Diagnostic
	var refineNodes []contract.Node
	var refineEdges []contract.Edge
	tagged := entrytest.Collect(t, func() {
		b := entry.NewBuilder(tests)
		site := entry.Site{File: "cmd/root.go", Owner: "function:cmd/root.go#newRoot", OwnerName: "newRoot", Hash: hash}
		site.Span = span(3)
		root := b.Command(entry.Command{Site: site, Row: "ECB-K1", Framework: "cobra", Program: "tool", Runnable: false, Handler: entry.Handler{Kind: entry.HandlerNone}})
		site.Span = span(7)
		serve := b.Command(entry.Command{Site: site, Row: "ECB-R1", Framework: "cobra", Program: "tool", Path: []string{"serve"}, Aliases: []string{"s"},
			Runnable: true, Handler: entry.Handler{Kind: entry.HandlerFunction, Identity: "function:cmd/serve.go#runServe"}, VersionBasis: entry.BasisManifestRange})
		site.Span = span(9)
		again := b.Command(entry.Command{Site: site, Row: "ECB-R1", Framework: "cobra", Path: []string{"serve"}, Runnable: true, Handler: entry.Handler{Kind: entry.HandlerInline}})
		if !b.Subcommand(root, serve, "cmd/root.go", span(7)) || !b.Subcommand(root, again, "cmd/root.go", span(9)) {
			t.Error("subcommand edges refused")
		}
		if b.Subcommand(root, "cli_command:cmd/other.go#CLI", "cmd/root.go", span(9)) {
			t.Error("a subcommand edge to a command the builder did not make")
		}
		readOnly := true
		b.Tool(entry.Tool{Site: entry.Site{File: "tests/server.py", Span: span(2), Hash: hash}, Row: "EMC-R1", Name: "search", Library: "mcp_python",
			ReadOnly: &readOnly, Handler: entry.Handler{Kind: entry.HandlerFunction, Identity: "function:tests/server.py#search"}})
		// Refused records (EF-11): every one is a diagnostic, none a node.
		b.Command(entry.Command{Site: site, Row: "ECB-R1", Framework: "argparse", Handler: entry.Handler{Kind: entry.HandlerNone}})
		b.Tool(entry.Tool{Site: site, Row: "EMC-R1", Name: "x", Library: "mcp_python", Handler: entry.Handler{Kind: entry.HandlerFunction}})
		b.Tool(entry.Tool{Site: site, Row: "EMC-R1", Name: "x", Library: "mcp_python", Handler: entry.Handler{Kind: entry.HandlerNone}, Extra: map[string]any{"name": "y"}})
		b.Tool(entry.Tool{Site: entry.Site{File: "../x.py", Span: span(1), Hash: hash}, Row: "EMC-R1", Name: "x", Library: "mcp_python", Handler: entry.Handler{Kind: entry.HandlerNone}})
		// The inferred tier (EF-13..EF-16): an inferred child of a fact
		// root, and inferences the builder refuses.
		site.Span = span(11)
		inf := entry.Inference{Assumes: []string{"EA-3", "EA-2"}, VersionRead: "github.com/spf13/cobra@v1.10.2", Confidence: 0.8, Evidence: entry.EvidenceChecked, Adjudicated: 146}
		lint := b.Command(entry.Command{Site: site, Inference: inf, Row: "ECB-R1", Framework: "cobra", Program: "tool", Path: []string{"lint"},
			Runnable: true, Handler: entry.Handler{Kind: entry.HandlerFunction, Identity: "function:cmd/lint.go#runLint"}})
		if !b.Subcommand(root, lint, "cmd/root.go", span(11)) {
			t.Error("subcommand edge to an inferred child refused")
		}
		for _, bad := range []entry.Inference{
			{Assumes: []string{"EA-99"}, Confidence: 0.5, Evidence: entry.EvidenceChecked},
			{Assumes: []string{"EA-3", "EA-3"}, Confidence: 0.5, Evidence: entry.EvidenceChecked},
			{Assumes: []string{"EA-2"}, Confidence: 0.5, Evidence: entry.EvidenceUnchecked},
			{Assumes: []string{"EA-3"}, VersionRead: "m@v1", Confidence: 0.5, Evidence: entry.EvidenceChecked},
			{Assumes: []string{"EA-3"}, Confidence: 1, Evidence: entry.EvidenceChecked},
			{Assumes: []string{"EA-3"}, Confidence: 0.5},
			{Assumes: []string{"EA-3"}, Confidence: 0.5, Evidence: "some"},
			{Assumes: []string{"EA-3"}, Confidence: 0.5, Evidence: entry.EvidenceLimited, Adjudicated: -1},
			{VersionRead: "m@v1"},
			{Evidence: entry.EvidenceChecked},
		} {
			b.Tool(entry.Tool{Site: site, Inference: bad, Row: "EMG-R1", Name: "x", Library: "mcp_go", Handler: entry.Handler{Kind: entry.HandlerNone}})
		}
		if !b.Diagnose("cmd/root.go", "warning", entry.CodeCommandDuplicate, "two commands named serve") {
			t.Error("a shared code was refused")
		}
		if b.Diagnose("cmd/root.go", "warning", "my_own_code", "x") {
			t.Error("a code outside the shared set was accepted")
		}
		nodes, edges, diags = b.Output()
		refineNodes, refineEdges = refineRuns(t)
		if d := entry.UnreadRegistrations(nodes, "cmd/root.go", span(11), span(40)); len(d) != 1 || d[0].Message != "1 command registered with cobra in this file is not read: Graphvein could not read its name or the program it belongs to" {
			t.Errorf("registrations not read: %v", d)
		}
	})
	checkRefined(t, refineNodes, refineEdges)
	ids := []string{}
	for _, n := range nodes {
		ids = append(ids, n.Identity)
		if err := contract.Validate(n); err != nil {
			t.Errorf("%s: %v", n.Identity, err)
		}
	}
	want := []string{
		"cli_command:cmd/root.go#newRoot.CLI",
		"cli_command:cmd/root.go#newRoot.CLI%20serve",
		"cli_command:cmd/root.go#newRoot.CLI%20serve%402",
		"mcp_tool:tests/server.py#TOOL%20search",
		"cli_command:cmd/root.go#newRoot.CLI%20lint",
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("identities %v, want %v", ids, want)
	}
	if nodes[2].Name != "CLI serve@2" || nodes[0].Attributes["name"] != nil || nodes[1].Attributes["name"] != "serve" {
		t.Errorf("names: %q %v %v", nodes[2].Name, nodes[0].Attributes["name"], nodes[1].Attributes["name"])
	}
	if nodes[1].Attributes["handler"] != "function" || nodes[1].Attributes["handler_identity"] != "function:cmd/serve.go#runServe" || nodes[1].Attributes["version_basis"] != "manifest_range" {
		t.Errorf("serve attributes %v", nodes[1].Attributes)
	}
	if nodes[3].Attributes["scope"] != "test" || nodes[3].Attributes["read_only"] != true || nodes[3].Attributes["transport"] != "mcp" {
		t.Errorf("tool attributes %v", nodes[3].Attributes)
	}
	if a := nodes[4].Attributes; a["tier"] != entry.TierInferred || !slices.Equal(a["assumes"].([]any), []any{"EA-2", "EA-3"}) ||
		a["version_read"] != "github.com/spf13/cobra@v1.10.2" {
		t.Errorf("inferred attributes %v", a)
	}
	if _, ok := nodes[1].Attributes["tier"]; ok {
		t.Errorf("a fact record stores a tier: %v", nodes[1].Attributes)
	}
	var kinds []string
	for _, e := range edges {
		inferred := e.Target == "cli_command:cmd/root.go#newRoot.CLI%20lint" && e.Kind != "contains"
		if inferred != (e.Provenance == "inferred") || inferred && e.Confidence != 0.8 || !inferred && e.Confidence != 1 {
			t.Errorf("%s %s: provenance %s confidence %v", e.Kind, e.Target, e.Provenance, e.Confidence)
		}
		if err := contract.Validate(e); err != nil {
			t.Errorf("%s %s: %v", e.Kind, e.Target, err)
		}
		kinds = append(kinds, e.Kind)
	}
	wantKinds := []string{"contains", "contains", "exposes_cli_command", "contains", "has_subcommand", "has_subcommand", "contains", "exposes_tool",
		"contains", "exposes_cli_command", "has_subcommand"}
	if !slices.Equal(kinds, wantKinds) {
		t.Errorf("edge kinds %v, want %v", kinds, wantKinds)
	}
	refused := 0
	for _, d := range diags {
		if err := contract.Validate(d); err != nil {
			t.Errorf("%s: %v", d.Code, err)
		}
		if d.Code == entry.CodeRecordRefused {
			refused++
			if !strings.Contains(d.Message, "was not stored") {
				t.Errorf("refusal message %q", d.Message)
			}
		}
	}
	if refused != 14 {
		t.Errorf("%d refusals, want 14: %v", refused, diags)
	}
	entrytest.CheckCovered(t, entry.Foundation, tagged, map[string]string{"EF-D": "the default claims nothing and has no branch", "EF-20": "TestSharedGroupsAreBounded reaches it for each family"})
}

// refineRuns makes one program in a fact run and a shipped run and splits
// them (row EF-18): the root is a fact in both; "lint" is conditional in
// the fact run and unconditional under EA-5 in the shipped run, with the
// handler EA-3 adds; "vendored" only the shipped run claims (EA-2).
func refineRuns(t *testing.T) ([]contract.Node, []contract.Edge) {
	t.Helper()
	run := func(shipped bool) *entry.Builder {
		b := entry.NewBuilder(testscope.Rules{})
		site := entry.Site{File: "cmd/root.go", Hash: hash, Span: span(3)}
		root := b.Command(entry.Command{Site: site, Row: "ECB-K1", Framework: "cobra", Program: "tool", Handler: entry.Handler{Kind: entry.HandlerNone}})
		site.Span = span(5)
		lint := entry.Command{Site: site, Row: "ECB-R1", Framework: "cobra", Program: "tool", Path: []string{"lint"}, Runnable: true,
			Conditional: true, Handler: entry.Handler{Kind: entry.HandlerUnproven}, Extra: map[string]any{"aliases_unknown": true}}
		if shipped {
			lint.Inference = entry.Inference{Assumes: []string{"EA-5", "EA-3"}, Confidence: 0.6, Evidence: entry.EvidenceLimited, Adjudicated: 6}
			lint.Conditional = false
			lint.Handler = entry.Handler{Kind: entry.HandlerFunction, Identity: "function:cmd/lint.go#runLint"}
			lint.Extra = nil
			lint.Aliases = []string{}
		}
		b.Subcommand(root, b.Command(lint), "cmd/root.go", span(5))
		if shipped {
			site.Span = span(7)
			v := b.Command(entry.Command{Site: site, Row: "ECB-R1", Framework: "cobra", Program: "tool", Path: []string{"vendored"},
				Handler: entry.Handler{Kind: entry.HandlerNone}, Inference: entry.Inference{Assumes: []string{"EA-2"}, VersionRead: "github.com/spf13/cobra@v1.10.2",
					Confidence: 0.3, Evidence: entry.EvidenceUnchecked}})
			b.Subcommand(root, v, "cmd/root.go", span(7))
		}
		return b
	}
	nodes, edges, _ := entry.RefineForTest(run(true), run(false))
	return nodes, edges
}

// checkRefined checks the split of refineRuns: three records, the root a
// plain fact, "lint" a fact record (conditional, handler unproven) with a
// refinement holding only what the inferred tier adds, "vendored" an
// inferred record; the command tree edge to "lint" a fact, the handler
// edge and the edge to "vendored" inferred.
func checkRefined(t *testing.T, nodes []contract.Node, edges []contract.Edge) {
	t.Helper()
	if len(nodes) != 3 {
		t.Fatalf("%d split records, want 3", len(nodes))
	}
	if _, ok := entry.Refinement(nodes[0]); ok || nodes[0].Attributes["tier"] != nil {
		t.Errorf("root: %v", nodes[0].Attributes)
	}
	lint := nodes[1]
	r, ok := entry.Refinement(lint)
	if !ok || lint.Attributes["tier"] != nil || lint.Attributes["conditional"] != true || lint.Attributes["handler"] != entry.HandlerUnproven {
		t.Fatalf("lint fact record: %v", lint.Attributes)
	}
	if err := contract.Validate(lint); err != nil {
		t.Errorf("lint: %v", err)
	}
	adds, _ := r[entry.RefinementAdds].(map[string]any)
	wantAdds := map[string]any{"conditional": false, "handler": entry.HandlerFunction, "handler_identity": "function:cmd/lint.go#runLint", "aliases": []any{}}
	if !reflect.DeepEqual(adds, wantAdds) || r["tier"] != entry.TierInferred || r["confidence"] != 0.6 || r["evidence"] != entry.EvidenceLimited ||
		r["adjudicated"] != 6 || !slices.Equal(entry.RefinementRemoved(r), []string{"aliases_unknown"}) {
		t.Errorf("lint refinement: %v", r)
	}
	view, ok := entry.InferredView(lint)
	if a := view.Attributes; !ok || a["conditional"] != false || a["handler"] != entry.HandlerFunction || a["tier"] != entry.TierInferred ||
		a[entry.RefinementKey] != nil || a["aliases_unknown"] != nil {
		t.Errorf("lint inferred view: %v", view.Attributes)
	}
	if fact, ok := entry.FactView(lint); !ok || fact.Attributes[entry.RefinementKey] != nil || lint.Attributes[entry.RefinementKey] == nil {
		t.Errorf("lint fact view: %v", fact.Attributes)
	}
	if nodes[2].Attributes["tier"] != entry.TierInferred || nodes[2].Attributes[entry.RefinementKey] != nil {
		t.Errorf("vendored: %v", nodes[2].Attributes)
	}
	got := map[string]string{}
	for _, e := range edges {
		if e.Kind != "contains" {
			got[e.Kind+" "+e.Target] = e.Provenance
		}
	}
	want := map[string]string{
		"has_subcommand cli_command:cmd/root.go#CLI%20lint":      "fact",
		"exposes_cli_command cli_command:cmd/root.go#CLI%20lint": "inferred",
		"has_subcommand cli_command:cmd/root.go#CLI%20vendored":  "inferred",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("split edges %v, want %v", got, want)
	}
}

// TestBuilderUnknownAbsent: a fact a family marks unknown is not stored
// (rows EF-1, EF-2), so no reader takes the default for a fact; unmarked
// facts are stored with their value, false included.
func TestBuilderUnknownAbsent(t *testing.T) {
	b := entry.NewBuilder(testscope.Rules{})
	site := entry.Site{File: "cmd/root.go", Span: span(3), Hash: hash}
	b.Command(entry.Command{Site: site, Row: "ECB-K1", Framework: "cobra", Handler: entry.Handler{Kind: entry.HandlerUnproven},
		Extra: map[string]any{"aliases_unknown": true, "hidden_unknown": true, "deprecated_unknown": true, "runnable_unknown": true}})
	site.Span = span(5)
	b.Command(entry.Command{Site: site, Row: "ECB-K1", Framework: "cobra", Path: []string{"x"}, Handler: entry.Handler{Kind: entry.HandlerNone}})
	b.Tool(entry.Tool{Site: site, Row: "EMG-R1", Name: "a", Library: "mcp_go", Handler: entry.Handler{Kind: entry.HandlerUnproven},
		Extra: map[string]any{"runtime_changed_unknown": true}})
	site.Span = span(7)
	b.Tool(entry.Tool{Site: site, Row: "EMG-R1", Name: "b", Library: "mcp_go", Handler: entry.Handler{Kind: entry.HandlerNone}})
	nodes, _, diags := b.Output()
	if len(nodes) != 4 || len(diags) != 0 {
		t.Fatalf("%d nodes, diagnostics %v", len(nodes), diags)
	}
	for _, key := range []string{"aliases", "hidden", "deprecated", "runnable"} {
		if _, ok := nodes[0].Attributes[key]; ok {
			t.Errorf("unknown %s stored: %v", key, nodes[0].Attributes)
		}
		if _, ok := nodes[1].Attributes[key]; !ok {
			t.Errorf("proven %s not stored: %v", key, nodes[1].Attributes)
		}
	}
	if _, ok := nodes[2].Attributes["runtime_changed"]; ok {
		t.Errorf("unknown runtime_changed stored: %v", nodes[2].Attributes)
	}
	if v, ok := nodes[3].Attributes["runtime_changed"]; !ok || v != false {
		t.Errorf("proven runtime_changed: %v", nodes[3].Attributes)
	}
}

// TestLinkStubs: until a family fills its pass, Link claims nothing, so
// the stored records of every repository stay as they were.
func TestLinkStubs(t *testing.T) {
	nodes, edges, diags := entry.Link(entry.Input{Sources: map[string][]byte{"main.go": []byte("package main\n")}})
	if len(nodes)+len(edges)+len(diags) != 0 {
		t.Errorf("stub passes made %d nodes, %d edges, %d diagnostics", len(nodes), len(edges), len(diags))
	}
}

// TestScopedVersionRead checks EF-15 for a scoped npm module: the
// release follows the last "@" (`@modelcontextprotocol/server@2.4.0`), in
// the builder's check and in the assumption text a record shows.
func TestScopedVersionRead(t *testing.T) {
	b := entry.NewBuilder(testscope.Rules{})
	site := entry.Site{File: "srv.ts", Span: span(3), Hash: hash}
	in := entry.Inference{Assumes: []string{"EA-2"}, VersionRead: "@modelcontextprotocol/server@2.4.0", Confidence: 0.3, Evidence: entry.EvidenceUnchecked}
	if id := b.Tool(entry.Tool{Site: site, Inference: in, Row: "EMT-R1", Name: "a", Library: "mcp_typescript", Handler: entry.Handler{Kind: entry.HandlerInline}}); id == "" {
		t.Fatal("a scoped version read was refused")
	}
	nodes, _, _ := b.Output()
	if len(nodes) != 1 || nodes[0].Attributes["version_read"] != "@modelcontextprotocol/server@2.4.0" {
		t.Fatalf("records %v", nodes)
	}
	text, ok := entry.AssumptionTextRead("EA-2", "@modelcontextprotocol/server@2.4.0")
	if !ok || !strings.Contains(text, "release 2.4.0") {
		t.Errorf("EA-2 text %q", text)
	}
}

// TestReleasesRead: a record resting on the releases of two libraries
// read under EA-2 lists both (row EF-15, `releases_read`; developer
// decision 2026-12-09), the version read among them; EA-2's text is given
// once per library, naming it.
func TestReleasesRead(t *testing.T) {
	b := entry.NewBuilder(testscope.Rules{})
	site := entry.Site{File: "srv.ts", Span: span(3), Hash: hash}
	in := entry.Inference{Assumes: []string{"EA-2", "EA-6"}, VersionRead: "@modelcontextprotocol/sdk@1.32.2",
		ReleasesRead: []string{"@modelcontextprotocol/sdk@1.32.2", "commander@15.1.0"}, Confidence: 0.3, Evidence: entry.EvidenceUnchecked}
	if id := b.Tool(entry.Tool{Site: site, Inference: in, Row: "EMT-R1", Name: "a", Library: "mcp_typescript", Handler: entry.Handler{Kind: entry.HandlerInline}}); id == "" {
		t.Fatal("a record with two releases read was refused")
	}
	bad := in
	bad.ReleasesRead = []string{"commander@15.1.0", "yargs@18.2.0"}
	if id := b.Tool(entry.Tool{Site: entry.Site{File: "srv.ts", Span: span(4), Hash: hash}, Inference: bad, Row: "EMT-R1", Name: "b", Library: "mcp_typescript", Handler: entry.Handler{Kind: entry.HandlerInline}}); id != "" {
		t.Error("releases read without the version read were accepted")
	}
	nodes, _, _ := b.Output()
	if len(nodes) != 1 {
		t.Fatalf("records %v", nodes)
	}
	got, _ := json.Marshal(nodes[0].Attributes["releases_read"])
	if string(got) != `[{"library":"@modelcontextprotocol/sdk","release":"1.32.2"},{"library":"commander","release":"15.1.0"}]` {
		t.Errorf("releases_read %s", got)
	}
	texts, ok := entry.AssumptionTextsRead("EA-2", in.ReleasesRead)
	if !ok || len(texts) != 2 || !strings.Contains(texts[0], "The code of @modelcontextprotocol/sdk") || !strings.Contains(texts[0], "release 1.32.2") ||
		!strings.Contains(texts[1], "The code of commander") || !strings.Contains(texts[1], "release 15.1.0") {
		t.Errorf("EA-2 texts %q", texts)
	}
	if texts, _ := entry.AssumptionTextsRead("EA-6", in.ReleasesRead); len(texts) != 1 {
		t.Errorf("EA-6 texts %q", texts)
	}
}

// TestAssumptionEA7: EA-7 is listed with the developer's text of
// 2026-12-09, names no release, and is the last id of the list.
func TestAssumptionEA7(t *testing.T) {
	text, ok := entry.AssumptionText("EA-7")
	if !ok || text != "The program runs as its source reads: its build steps, module loading and launchers do not change which code runs or in what order." {
		t.Errorf("EA-7 text %q (%v)", text, ok)
	}
	if last := entry.Assumptions[len(entry.Assumptions)-1]; last.ID != "EA-9" || last.Text != "The program runs this command: of those that stand below no other, the one with the most subcommands." {
		t.Errorf("last assumption %s: %q", last.ID, last.Text)
	}
	if texts, _ := entry.AssumptionTextsRead("EA-7", []string{"commander@15.1.0", "yargs@18.2.0"}); len(texts) != 1 || texts[0] != text {
		t.Errorf("EA-7 texts %q", texts)
	}
}
