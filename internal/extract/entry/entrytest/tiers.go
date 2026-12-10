package entrytest

import (
	"io"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/testscope"
)

// InferredConfidence is the confidence the synthetic inferred edges carry
// (a family's real value comes from its adjudicated sample, design
// record D3; the views only read it).
const InferredConfidence = 0.85

// RefinedConfidence is the confidence of the synthetic refinements (row
// EF-18) and of their inferred handler edge.
const RefinedConfidence = 0.9

// CobraRelease is the release the synthetic EA-2 record names as read.
const CobraRelease = "github.com/spf13/cobra@v1.10.2"

// TieredFixtureRecords are FixtureRecords plus three synthetic inferred
// records, in the record shape of the two tiers (design record D1): every
// node carries `tier`; an inferred one `assumes` (and `version_read` for
// EA-2); an edge with an inferred end is inferred with confidence
// InferredConfidence. The inferred records are the command "serve debug"
// (EA-3, handled by runServe, under "serve"), the command "export" (EA-2,
// inline handler) and the tool "fetch" (EA-4, handled by search), one in
// each evidence band (limited 6, unchecked 0, checked 180). Two fact
// records carry a refinement (row EF-18): the command "serve api"
// (revision 1; unconditional under EA-5, checked 146) and the tool
// "lookup" (handled by search under EA-3, limited 13, with an inferred
// handler edge). The views are built against this shape before a family
// pass emits it.
func TieredFixtureRecords(revision int, fn func(file, name string) string, hash func(file string) string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	nodes, edges, diags := FixtureRecords(revision, fn, hash)
	b := entry.NewBuilder(testscope.Rules{})
	const goFile, pyFile = "go/main.go", "py/entry_py/server.py"
	line := func(n int) contract.Span {
		return contract.Span{StartLine: n, StartColumn: 0, EndLine: n, EndColumn: 1}
	}
	goSite := entry.Site{File: goFile, Span: line(12), Hash: hash(goFile), Owner: fn(goFile, "newRoot"), OwnerName: "newRoot"}
	debug := b.Command(entry.Command{Site: goSite, Row: "EF-1", Framework: "cobra", Program: "entry-tool", Path: []string{"serve", "debug"},
		Runnable: true, Handler: entry.Handler{Kind: entry.HandlerFunction, Identity: fn(goFile, "runServe")}})
	goSite.Span = line(13)
	export := b.Command(entry.Command{Site: goSite, Row: "EF-1", Framework: "cobra", Program: "entry-tool", Path: []string{"export"},
		Runnable: true, Handler: entry.Handler{Kind: entry.HandlerInline}, VersionBasis: entry.BasisManifestRange})
	fetch := b.Tool(entry.Tool{Site: entry.Site{File: pyFile, Span: line(9), Hash: hash(pyFile)}, Row: "EF-2", Name: "fetch", Library: "fastmcp",
		Handler: entry.Handler{Kind: entry.HandlerFunction, Identity: fn(pyFile, "search")}})
	// "lookup" is a fact record whose handler the fact tier does not
	// prove; its refinement (row EF-18) adds the handler search under
	// EA-3, with an inferred handler edge.
	lookup := b.Tool(entry.Tool{Site: entry.Site{File: pyFile, Span: line(11), Hash: hash(pyFile)}, Row: "EF-2", Name: "lookup", Library: "fastmcp",
		Handler: entry.Handler{Kind: entry.HandlerUnproven}})
	newNodes, newEdges, newDiags := b.Output()
	newEdges = append(newEdges, contract.Edge{Type: "edge", Kind: entry.EdgeExposesTool, Source: fn(pyFile, "search"), Target: lookup, Provenance: "inferred",
		Confidence: RefinedConfidence, Evidence: []contract.Evidence{{File: pyFile, Span: line(11)}}})
	refine := func(n *contract.Node, assumes []string, evidence string, adjudicated int, adds map[string]any) {
		n.Attributes[entry.RefinementKey] = map[string]any{"tier": entry.TierInferred, "assumes": assumes, "confidence": RefinedConfidence,
			"evidence": evidence, "adjudicated": adjudicated, entry.RefinementAdds: adds}
	}
	for i := range newNodes {
		if newNodes[i].Identity == lookup {
			newNodes[i].Attributes["tier"] = entry.TierFact
			refine(&newNodes[i], []string{"EA-3"}, entry.EvidenceLimited, 13,
				map[string]any{"handler": entry.HandlerFunction, "handler_identity": fn(pyFile, "search")})
		}
	}
	// "serve api" (revision 1) is registered conditionally in the fact
	// tier; its refinement makes it unconditional under EA-5.
	for i := range nodes {
		if nodes[i].Kind == entry.KindCommand && nodes[i].Name == "CLI serve api" {
			refine(&nodes[i], []string{"EA-5"}, entry.EvidenceChecked, 146, map[string]any{"conditional": false})
		}
	}
	assumes := map[string][]string{debug: {"EA-3"}, export: {"EA-2", "EA-6"}, fetch: {"EA-4"}}
	// One record per evidence band (developer decision 2026-12-08).
	bands := map[string]struct {
		evidence    string
		adjudicated int
	}{debug: {entry.EvidenceLimited, 6}, export: {entry.EvidenceUnchecked, 0}, fetch: {entry.EvidenceChecked, 180}}
	for i := range nodes {
		nodes[i].Attributes["tier"] = entry.TierFact
	}
	for i := range newNodes {
		n := &newNodes[i]
		if n.Identity == lookup {
			continue
		}
		if ids, ok := assumes[n.Identity]; ok {
			n.Attributes["tier"] = entry.TierInferred
			n.Attributes["assumes"] = ids
			n.Attributes["evidence"] = bands[n.Identity].evidence
			n.Attributes["adjudicated"] = bands[n.Identity].adjudicated
			if n.Identity == export {
				n.Attributes["version_read"] = CobraRelease
			}
		}
	}
	for i := range newEdges {
		e := &newEdges[i]
		if assumes[e.Source] != nil || assumes[e.Target] != nil {
			e.Provenance, e.Confidence = "inferred", InferredConfidence
		}
	}
	// "serve debug" is a subcommand of the fact command "serve": the edge
	// is inferred, as its weaker end.
	serve := ""
	for _, n := range nodes {
		if n.Kind == entry.KindCommand && n.Name == "CLI serve" {
			serve = n.Identity
		}
	}
	if serve != "" {
		newEdges = append(newEdges, contract.Edge{Type: "edge", Kind: entry.EdgeSubcommand, Source: serve, Target: debug, Provenance: "inferred",
			Confidence: InferredConfidence, Evidence: []contract.Evidence{{File: goFile, Span: line(12)}}})
	}
	return append(nodes, newNodes...), append(edges, newEdges...), append(diags, newDiags...)
}

// WithTieredFixtureRecords is WithFixtureRecords with TieredFixtureRecords.
func WithTieredFixtureRecords(in io.Reader, revision int) (io.Reader, error) {
	return withRecords(in, func(fn func(file, name string) string, hash func(file string) string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
		return TieredFixtureRecords(revision, fn, hash)
	})
}

// WithInferredOnlyRecords adds only the inferred records of
// TieredFixtureRecords (revision 1) and their edges: a repository whose
// every command and tool holds under assumptions.
func WithInferredOnlyRecords(in io.Reader) (io.Reader, error) {
	return withRecords(in, func(fn func(file, name string) string, hash func(file string) string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
		nodes, edges, diags := TieredFixtureRecords(1, fn, hash)
		kept := map[string]bool{}
		dropped := map[string]bool{}
		var outNodes []contract.Node
		for _, n := range nodes {
			if n.Attributes["tier"] == entry.TierInferred {
				kept[n.Identity] = true
				outNodes = append(outNodes, n)
			} else {
				dropped[n.Identity] = true
			}
		}
		var outEdges []contract.Edge
		for _, e := range edges {
			if !dropped[e.Source] && !dropped[e.Target] {
				outEdges = append(outEdges, e)
			}
		}
		return outNodes, outEdges, diags
	})
}

// SharedFixtureRecords are the synthetic records of
// testdata/fixtures/entry-shared: the program "docs-tool" with the
// commands "docs search" (fact, handled by runSearch) and "docs find"
// (inferred under EA-3, handled by runFind), and the MCP tool
// "search_docs" (fact, handled by toolSearch). Every handler calls the
// service function search, which the fixture's net/http route reaches
// too.
func SharedFixtureRecords(fn func(file, name string) string, hash func(file string) string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	b := entry.NewBuilder(testscope.Rules{})
	const file = "main.go"
	site := func(line int) entry.Site {
		return entry.Site{File: file, Span: contract.Span{StartLine: line, EndLine: line, EndColumn: 1}, Hash: hash(file)}
	}
	cmd := func(line int, path []string, h entry.Handler) string {
		return b.Command(entry.Command{Site: site(line), Row: "EF-1", Framework: "cobra", Program: "docs-tool", Path: path,
			Runnable: h.Kind != entry.HandlerNone, Handler: h})
	}
	fnH := func(name string) entry.Handler {
		return entry.Handler{Kind: entry.HandlerFunction, Identity: fn(file, name)}
	}
	root := cmd(16, nil, entry.Handler{Kind: entry.HandlerNone})
	docs := cmd(16, []string{"docs"}, entry.Handler{Kind: entry.HandlerNone})
	search := cmd(16, []string{"docs", "search"}, fnH("runSearch"))
	find := cmd(26, []string{"docs", "find"}, fnH("runFind"))
	b.Subcommand(root, docs, file, site(16).Span)
	b.Subcommand(docs, search, file, site(16).Span)
	b.Subcommand(docs, find, file, site(26).Span)
	b.Tool(entry.Tool{Site: site(21), Row: "EF-2", Name: "search_docs", Library: "mcp_go", Handler: fnH("toolSearch")})
	nodes, edges, diags := b.Output()
	for i := range nodes {
		nodes[i].Attributes["tier"] = entry.TierFact
		if nodes[i].Identity == find {
			nodes[i].Attributes["tier"] = entry.TierInferred
			nodes[i].Attributes["assumes"] = []string{"EA-3"}
			nodes[i].Attributes["evidence"] = entry.EvidenceLimited
			nodes[i].Attributes["adjudicated"] = 6
		}
	}
	for i := range edges {
		if edges[i].Source == find || edges[i].Target == find {
			edges[i].Provenance, edges[i].Confidence = "inferred", InferredConfidence
		}
	}
	return nodes, edges, diags
}

// WithSharedFixtureRecords adds SharedFixtureRecords to an index stream
// of testdata/fixtures/entry-shared.
func WithSharedFixtureRecords(in io.Reader) (io.Reader, error) {
	return withRecords(in, SharedFixtureRecords)
}
