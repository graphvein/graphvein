package entrytest

import (
	"bytes"
	"errors"
	"io"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/testscope"
)

// FixtureRecords makes the synthetic CLI commands and MCP tools of
// testdata/fixtures/entry-manifests through the entry builders (no
// language pass reads them yet). fn names the stored function identity of
// a file and name, hash a file's content hash. Revision 2 is the changed
// fixture the change-impact test compares with revision 1: "serve" gains
// an alias, "serve api" is removed and "migrate" added, the tool "delete"
// is removed, "update" added and "search" served under another name.
func FixtureRecords(revision int, fn func(file, name string) string, hash func(file string) string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	b := entry.NewBuilder(testscope.Rules{})
	line := func(n int) contract.Span {
		return contract.Span{StartLine: n, StartColumn: 0, EndLine: n, EndColumn: 1}
	}
	site := func(file string, n int, owner string) entry.Site {
		s := entry.Site{File: file, Span: line(n), Hash: hash(file)}
		if owner != "" {
			s.Owner, s.OwnerName = fn(file, owner), owner
		}
		return s
	}
	handler := func(file, name string) entry.Handler {
		return entry.Handler{Kind: entry.HandlerFunction, Identity: fn(file, name)}
	}
	const goFile = "go/main.go"
	command := func(path []string, aliases []string, h entry.Handler, hidden bool) string {
		c := entry.Command{Site: site(goFile, 7+len(path), "newRoot"), Row: "EF-1", Framework: "cobra", Program: "entry-tool",
			Path: path, Aliases: aliases, Runnable: h.Kind != entry.HandlerNone, Handler: h, Hidden: hidden, Conditional: hidden}
		if len(path) == 1 && path[0] == "serve" {
			c.VersionBasis = entry.BasisManifestRange
		}
		return b.Command(c)
	}
	root := command(nil, nil, entry.Handler{Kind: entry.HandlerNone}, false)
	aliases := []string{"s"}
	if revision == 2 {
		aliases = []string{"s", "srv"}
	}
	serve := command([]string{"serve"}, aliases, handler(goFile, "runServe"), false)
	b.Subcommand(root, serve, goFile, line(8))
	if revision == 2 {
		b.Subcommand(root, command([]string{"migrate"}, nil, handler(goFile, "runAPI"), false), goFile, line(8))
	} else {
		b.Subcommand(serve, command([]string{"serve", "api"}, nil, handler(goFile, "runAPI"), true), goFile, line(9))
	}
	const pyFile = "py/entry_py/server.py"
	yes := true
	served := []string{"docs_search"}
	if revision == 2 {
		served = []string{"docs_find"}
	}
	b.Tool(entry.Tool{Site: site(pyFile, 1, ""), Row: "EF-2", Name: "search", Library: "fastmcp", Title: "Search", ReadOnly: &yes,
		ServedNames: served, Handler: handler(pyFile, "search")})
	name := "delete"
	if revision == 2 {
		name = "update"
	}
	b.Tool(entry.Tool{Site: site(pyFile, 5, ""), Row: "EF-2", Name: name, Library: "mcp_python", Destructive: &yes, RuntimeChanged: true,
		Handler: handler(pyFile, "delete")})
	return b.Output()
}

// WithFixtureRecords copies an index stream of
// testdata/fixtures/entry-manifests and adds FixtureRecords over the
// stream's own function nodes (of the given revision), so the plumbing is
// tested end to end without a language pass.
func WithFixtureRecords(in io.Reader, revision int) (io.Reader, error) {
	return withRecords(in, func(fn func(file, name string) string, hash func(file string) string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
		return FixtureRecords(revision, fn, hash)
	})
}

// recordsFunc makes synthetic records over a stream's function
// identities and file hashes.
type recordsFunc func(fn func(file, name string) string, hash func(file string) string) ([]contract.Node, []contract.Edge, []contract.Diagnostic)

// withRecords copies an index stream and adds the records make returns.
func withRecords(in io.Reader, build recordsFunc) (io.Reader, error) {
	r := contract.NewReader(in)
	// The stream keeps its order: header and files, nodes, edges, then
	// diagnostics; the new records join their own groups.
	var head, nodeRecs, edgeRecs, rest []any
	functions := map[[2]string]string{}
	hashes := map[string]string{}
	for {
		ev, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch rec := ev.Record.(type) {
		case *contract.Footer:
		case *contract.Node:
			if rec.Kind == "function" {
				functions[[2]string{rec.File, rec.QualifiedName}] = rec.Identity
			}
			nodeRecs = append(nodeRecs, rec)
		case *contract.Edge:
			edgeRecs = append(edgeRecs, rec)
		case *contract.Diagnostic:
			rest = append(rest, rec)
		case *contract.File:
			hashes[rec.Path] = rec.ContentHash
			head = append(head, rec)
		default:
			head = append(head, ev.Record)
		}
	}
	nodes, edges, diags := build(func(file, name string) string { return functions[[2]string{file, name}] }, func(file string) string { return hashes[file] })
	for _, n := range nodes {
		nodeRecs = append(nodeRecs, n)
	}
	for _, e := range edges {
		edgeRecs = append(edgeRecs, e)
	}
	for _, d := range diags {
		rest = append(rest, d)
	}
	records := append(append(append(head, nodeRecs...), edgeRecs...), rest...)
	var out bytes.Buffer
	w := contract.NewWriter(&out)
	for _, rec := range records {
		if err := w.Write(rec); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return &out, nil
}
