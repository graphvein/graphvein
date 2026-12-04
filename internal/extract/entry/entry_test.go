package entry_test

import (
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
		if !b.Diagnose("cmd/root.go", "warning", entry.CodeCommandDuplicate, "two commands named serve") {
			t.Error("a shared code was refused")
		}
		if b.Diagnose("cmd/root.go", "warning", "my_own_code", "x") {
			t.Error("a code outside the shared set was accepted")
		}
		nodes, edges, diags = b.Output()
	})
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
	var kinds []string
	for _, e := range edges {
		if err := contract.Validate(e); err != nil {
			t.Errorf("%s %s: %v", e.Kind, e.Target, err)
		}
		kinds = append(kinds, e.Kind)
	}
	wantKinds := []string{"contains", "contains", "exposes_cli_command", "contains", "has_subcommand", "has_subcommand", "contains", "exposes_tool"}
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
	if refused != 4 {
		t.Errorf("%d refusals, want 4: %v", refused, diags)
	}
	entrytest.CheckCovered(t, entry.Foundation, tagged, map[string]string{"EF-D": "the default claims nothing and has no branch"})
}

// TestLinkStubs: until a family fills its pass, Link claims nothing, so
// the stored records of every repository stay as they were.
func TestLinkStubs(t *testing.T) {
	nodes, edges, diags := entry.Link(entry.Input{Sources: map[string][]byte{"main.go": []byte("package main\n")}})
	if len(nodes)+len(edges)+len(diags) != 0 {
		t.Errorf("stub passes made %d nodes, %d edges, %d diagnostics", len(nodes), len(edges), len(diags))
	}
}
