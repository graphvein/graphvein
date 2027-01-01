package decision

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/scan"
)

// The node and edge kinds of ADR 0138.
const (
	// KindRecord is one decision record, KindLeftOut a file of a record
	// folder that is not listed as one.
	KindRecord  = "decision_record"
	KindLeftOut = "decision_left_out"
	// EdgeReplaces and EdgeAmends lead from the newer record to the older,
	// whichever of the two states it. A record that replaces another only in
	// part amends it: the older one still counts. EdgeNames leads from a record to a
	// file, route or service it names.
	EdgeReplaces = "record_replaces"
	EdgeAmends   = "record_amends"
	EdgeNames    = "record_names"
	// UnusedCode is the diagnostic of a declared folder without a record.
	UnusedCode = "declared_folder_without_records"
)

// LinkInput is what the index run hands to Link.
type LinkInput struct {
	Files []scan.File
	// Dropped are files whose records are not stored: nothing may lead to
	// them, and they are not missing.
	Dropped  func(file string) bool
	Skipped  []string
	Nodes    []contract.Node
	Accepted []config.AcceptedFolder
}

// Link reads the records of a repository and returns them as nodes, with
// edges to the files, routes and services they name.
func Link(in LinkInput) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	read := Input{Skipped: slices.Clone(in.Skipped), Routes: routesOf(in.Nodes), Services: servicesOf(in.Nodes)}
	files := map[string]*scan.File{}
	for i, f := range in.Files {
		if in.Dropped != nil && in.Dropped(f.Record.Path) {
			read.Skipped = append(read.Skipped, f.Record.Path)
			continue
		}
		read.Files = append(read.Files, f)
		files[f.Record.Path] = &in.Files[i]
	}
	for _, a := range in.Accepted {
		read.Accepted = append(read.Accepted, Declaration{Folder: a.Folder, Line: a.Line})
	}
	res := Read(read)
	l := linker{files: files, widths: map[string][]int{}, edges: map[string]*contract.Edge{}}
	for _, r := range res.Records {
		l.record(r)
	}
	for _, o := range res.LeftOut {
		l.node(KindLeftOut, o.Path, o.Path, o)
	}
	var diagnostics []contract.Diagnostic
	for _, a := range res.Unused {
		diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: config.File, Severity: "warning", Code: UnusedCode,
			Message: fmt.Sprintf("line %d: %s names %s, which holds no decision record", a.Line, config.AcceptedFoldersKey, a.Folder)})
	}
	edges := make([]contract.Edge, 0, len(l.edges))
	for _, e := range l.edges {
		edges = append(edges, *e)
	}
	slices.SortFunc(edges, func(a, b contract.Edge) int {
		return strings.Compare(a.Kind+"\x00"+a.Source+"\x00"+a.Target, b.Kind+"\x00"+b.Source+"\x00"+b.Target)
	})
	return l.nodes, edges, diagnostics
}

// CutShort reports records that the time limit left out or not read to the
// end: the next run may read more of them although nothing has changed.
func CutShort(nodes []contract.Node) bool {
	return slices.ContainsFunc(nodes, func(n contract.Node) bool {
		return n.Attributes["reason"] == string(TimeLimit) || n.Attributes["names_reason"] == string(NamesTimeLimit)
	})
}

type linker struct {
	files map[string]*scan.File
	// widths are the lengths of the lines of the files that state something.
	widths map[string][]int
	nodes  []contract.Node
	edges  map[string]*contract.Edge
}

func (l *linker) record(r Record) {
	id := l.node(KindRecord, r.Path, r.Title.Text, r)
	for _, o := range r.Relations {
		if o.Target == "" || o.Reason != "" {
			continue
		}
		newer, older := id, nodeID(KindRecord, o.Target)
		if o.Kind == ReplacedBy || o.Kind == AmendedBy {
			newer, older = older, newer
		}
		kind := EdgeReplaces
		if o.Partial || o.Kind == Amends || o.Kind == AmendedBy {
			kind = EdgeAmends
		}
		l.edge(kind, newer, older, "fact", 1, o.File, o.Line)
	}
	for _, m := range r.Mentions {
		for _, target := range m.Targets {
			switch m.Kind {
			case "file":
				target = nodeID("file", target)
			case "record":
				target = nodeID(KindRecord, target)
			}
			l.edge(EdgeNames, id, target, m.Provenance, m.Confidence, r.Path, m.Line)
		}
	}
}

// node stores one file of a record folder; its attributes are the fields of
// v as the API states them.
func (l *linker) node(kind, file, name string, v any) string {
	id := nodeID(kind, file)
	f := l.files[file]
	lines := strings.Split(string(f.Source), "\n")
	attributes := map[string]any{}
	if data, err := json.Marshal(v); err == nil {
		_ = json.Unmarshal(data, &attributes)
	}
	delete(attributes, "path")
	l.nodes = append(l.nodes, contract.Node{Type: "node", Identity: id, Kind: kind, Level: 3, Name: name, QualifiedName: file, File: file,
		Span: &contract.Span{StartLine: 1, EndLine: len(lines), EndColumn: len(lines[len(lines)-1])}, ContentHash: f.Record.ContentHash, Attributes: attributes})
	return id
}

// edge adds an edge, or its place to the edge of the same ends; the surer
// statement gives the provenance.
func (l *linker) edge(kind, source, target, provenance string, confidence float64, file string, line int) {
	at := contract.Evidence{File: file, Span: contract.Span{StartLine: line, EndLine: line, EndColumn: l.width(file, line)}}
	key := kind + "\x00" + source + "\x00" + target
	if e := l.edges[key]; e != nil {
		if confidence > e.Confidence {
			e.Provenance, e.Confidence = provenance, confidence
		}
		if !slices.Contains(e.Evidence, at) {
			e.Evidence = append(e.Evidence, at)
		}
		return
	}
	l.edges[key] = &contract.Edge{Type: "edge", Kind: kind, Source: source, Target: target, Provenance: provenance, Confidence: confidence, Evidence: []contract.Evidence{at}}
}

func (l *linker) width(file string, line int) int {
	widths, ok := l.widths[file]
	if f := l.files[file]; !ok && f != nil {
		for _, s := range strings.Split(string(f.Source), "\n") {
			widths = append(widths, len(s))
		}
		l.widths[file] = widths
	}
	if line < 1 || line > len(widths) {
		return 0
	}
	return widths[line-1]
}

func nodeID(kind, file string) string {
	id, err := contract.Identity(kind, file, file)
	if err != nil {
		return ""
	}
	return id
}

// routesOf are the routes with a path that is known to its start.
func routesOf(nodes []contract.Node) []Route {
	var out []Route
	for _, n := range nodes {
		if n.Kind != "route" {
			continue
		}
		method, _ := n.Attributes["method"].(string)
		var paths []struct {
			Template   *string `json:"template"`
			Resolution string  `json:"resolution"`
		}
		data, err := json.Marshal(n.Attributes["paths"])
		if err != nil || json.Unmarshal(data, &paths) != nil {
			continue
		}
		for _, p := range paths {
			if p.Template != nil && p.Resolution != "unresolved" {
				out = append(out, Route{Identity: n.Identity, Method: method, Path: *p.Template})
			}
		}
	}
	return out
}

// servicesOf are the Compose services. The same service in several Compose
// files of one folder (development, production) is one service.
func servicesOf(nodes []contract.Node) []Service {
	var out []Service
	seen := map[string]bool{}
	for _, n := range nodes {
		if n.Kind != identity.KindCompose {
			continue
		}
		name, _ := n.Attributes["service"].(string)
		folder, _ := n.Attributes["folder"].(string)
		if name == "" || folder != "" && seen[name+"\x00"+folder] {
			continue
		}
		seen[name+"\x00"+folder] = true
		out = append(out, Service{Identity: n.Identity, Name: name, Folder: folder})
	}
	return out
}
