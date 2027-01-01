package effectrpc

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Tables that name the procedures or routes of a repository (ADR 0154, rows
// PT-1 to PT-U of docs/extract/login-checks.md). The index only says that the
// table is there: whether it holds the permissions, the user declares.

// TableAttribute is the attribute of a file node that holds its tables.
const TableAttribute = "entry_point_tables"

// Table is a constant object whose keys are entry points.
type Table struct {
	Name    string       `json:"name"`
	Line    int          `json:"line"`
	Entries []TableEntry `json:"entries"`
	// Unread counts entries whose key is not read, spreads among them.
	Unread int `json:"unread,omitempty"`
}

// TableEntry is one entry: the entry point, the text of its value and where it
// is written.
type TableEntry struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	File  string `json:"file"`
	Line  int    `json:"line"`
	// Needs says that the value certainly names something: a text, a constant,
	// a list that is not empty, a call. Unsure marks an entry that a later
	// part of the table, which is not read, may replace.
	Needs  bool `json:"needs,omitempty"`
	Unsure bool `json:"unsure,omitempty"`
}

// leastEntries is how many entry points an object names to count as a table.
const leastEntries = 3

// Tables reads the tables of production code by file. names are the entry
// points: the path of a procedure, or a method and a path.
func Tables(in Input, names map[string]bool) map[string][]Table {
	if len(names) == 0 {
		return nil
	}
	l := newLinker(in)
	l.http = true
	out := map[string][]Table{}
	for _, file := range facts.Paths(in.TypeScript) {
		r := in.TypeScript[file].Routes
		if r == nil || len(r.Scopes) == 0 || l.test(file) || l.copied(file) {
			continue
		}
		consts := make([]string, 0, len(r.KeyedObjects))
		for name := range r.KeyedObjects {
			consts = append(consts, name)
		}
		sort.Strings(consts)
		for _, name := range consts {
			t := Table{Name: name, Line: l.line(file, r.Scopes[0].Bindings[name].Value.Offset)}
			l.tableEntries(&t, file, name, 0)
			known := 0
			for _, e := range t.Entries {
				if names[e.Key] {
					known++
				}
			}
			if known >= leastEntries {
				tag("PT-1")
				out[file] = append(out[file], t)
			}
		}
	}
	return out
}

// tableEntries adds the entries of the object a constant holds; a later entry
// of a key takes the place of the earlier one.
func (l *linker) tableEntries(t *Table, file, name string, depth int) {
	unread := func() {
		t.Unread++
		for i := range t.Entries {
			t.Entries[i].Unsure = true
		}
	}
	b, at, ok := l.lexical(file, 0, name)
	if ok && b.Module != "" {
		x := l.in.Modules.ImportBinding(file, b.Module, b.Export, "")
		if x.File == "" || x.External || x.Ambiguous || x.Namespace {
			unread()
			return
		}
		file = x.File
		b, at, ok = l.lexical(file, 0, x.Name)
		name = x.Name
	}
	if !ok || at != 0 || b.Mutable || b.Module != "" || depth > 4 || l.changed(file, 0, name) {
		unread()
		return
	}
	put := func(e TableEntry) {
		for i := range t.Entries {
			if t.Entries[i].Key == e.Key {
				t.Entries[i] = e
				return
			}
		}
		t.Entries = append(t.Entries, e)
	}
	entries := l.in.TypeScript[file].Routes.KeyedObjects[name]
	if entries == nil {
		unread()
		return
	}
	for _, e := range entries {
		switch {
		case e.Spread && e.Value.Kind == "identifier":
			l.tableEntries(t, file, e.Value.Name, depth+1)
		case e.Spread:
			unread()
		default:
			key := e.Key
			if e.Computed != nil {
				text, _, ok := l.constant(file, 0, *e.Computed)
				if !ok {
					unread()
					continue
				}
				key = text
			}
			put(TableEntry{Key: key, Value: clients.Compact(e.Value.Text), File: file, Line: e.Line, Needs: l.needs(file, e.Value, 0)})
		}
	}
}

var quotedText = regexp.MustCompile(`"[^"]+"|'[^']+'`)

// needs reports a value of a table that certainly names what a caller needs
// (row PT-2): a text that is not empty, a constant or a member with such a value
// or one that is not known, a list with such an element, a call. Nothing else
// counts, whatever it is.
func (l *linker) needs(file string, e facts.RouteExpr, depth int) bool {
	if depth > 4 {
		return false
	}
	switch e.Kind {
	case "literal":
		return e.Name != "" && strings.ContainsAny(e.Text[:min(1, len(e.Text))], "\"'`")
	case "call_expression":
		return true
	case "array":
		return slices.ContainsFunc(e.Args, func(a facts.RouteExpr) bool { return a.Kind != "spread_element" && l.needs(file, a, depth+1) }) || len(e.Args) == 0 && quotedText.MatchString(e.Text)
	case "member_expression":
		head := e
		for head.Kind == "member_expression" && head.Object != nil {
			head = *head.Object
		}
		if head.Kind != "identifier" {
			return false
		}
		// Roles.none, with const Roles = { none: null }.
		if e.Object.Kind == "identifier" {
			if at, _, held, ok := l.listOf(file, 0, *e.Object); ok && held.Kind == "object" {
				v, ok := held.Properties()[e.Name]
				return ok && l.needs(at, v, depth+1)
			}
		}
		if text, _, ok := l.constant(file, 0, e); ok {
			// The evaluator writes these values as text.
			return !slices.Contains([]string{"", "undefined", "null", "false", "NaN", "0"}, text)
		}
		_, _, ok := l.lexical(file, 0, head.Name)
		return ok
	case "identifier":
		b, _, ok := l.lexical(file, 0, e.Name)
		if !ok || b.Mutable {
			return false
		}
		if b.Module != "" {
			x := l.in.Modules.ImportBinding(file, b.Module, b.Export, "")
			if x.External {
				return true
			}
			if x.File == "" || x.Ambiguous || x.Namespace {
				return false
			}
			return l.needs(x.File, facts.RouteExpr{Kind: "identifier", Name: x.Name}, depth+1)
		}
		if b.Value.Kind == "function" {
			return true
		}
		return l.needs(file, b.Value, depth+1)
	}
	return false
}

// EntryPoints are the names a table can have: the paths of the procedures and
// the methods with the paths of the routes among the nodes.
func EntryPoints(nodes []contract.Node) map[string]bool {
	out := map[string]bool{}
	for _, n := range nodes {
		if n.Attributes["scope"] == "test" {
			continue
		}
		switch n.Kind {
		case "rpc_procedure":
			if p, _ := n.Attributes["path"].(string); p != "" {
				out[p] = true
			}
			if list, ok := n.Attributes["paths"].([]string); ok {
				for _, p := range list {
					out[p] = true
				}
			}
		case "route":
			method, _ := n.Attributes["method"].(string)
			for _, template := range templates(n) {
				out[method+" "+template] = true
			}
		}
	}
	return out
}
