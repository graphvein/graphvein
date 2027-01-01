package electron

import (
	"path"
	"regexp"
	"sort"

	"github.com/graphvein/graphvein/internal/parse"
)

// named is how a function is reached by its name.
type named struct {
	// name is as the code writes it, shown as it is called: "start", "new Tray".
	name, shown string
	// member is a method or property: any object may stand before it.
	member bool
	// exported is one that stands as exports.name.
	exported bool
	// of is the node that declares it.
	of *parse.Node
}

// nameFor is the name of a function, false for one without a name of its own,
// such as a callback.
func (l *linker) nameFor(u *unit, fn *parse.Node) (named, bool) {
	switch fn.Kind {
	case "function_declaration", "generator_function_declaration":
		if n := fn.Fields["name"]; n != nil {
			return named{name: n.Text, shown: n.Text, of: fn}, true
		}
	case "method_definition":
		name := keyOf(fn.Fields["name"])
		if name == "constructor" {
			c := u.parents[u.parents[fn]]
			if n := c.Fields["name"]; n != nil {
				return named{name: n.Text, shown: "new " + n.Text, of: c}, true
			}
			return named{}, false
		}
		return named{name: name, shown: name, member: true, of: fn}, name != "" && !hasToken(fn, "get") && !hasToken(fn, "set")
	}
	p := outer(u, fn)
	if p == nil {
		return named{}, false
	}
	switch p.Kind {
	case "variable_declarator":
		if n := p.Fields["name"]; n.Kind == "identifier" {
			return named{name: n.Text, shown: n.Text, of: p}, true
		}
	case "assignment_expression":
		// exports.start = function () {}, this.start = () => {}
		left := plain(p.Fields["left"])
		if left == nil || plain(p.Fields["right"]) != fn {
			break
		}
		if left.Kind == "identifier" {
			return named{name: left.Text, shown: left.Text, of: p}, left.Text != "exports"
		}
		if name := nameOf(left); left.Kind == "member_expression" && name != "" && name != "exports" && name != "prototype" {
			of := exportsText.MatchString(left.Fields["object"].Text)
			return named{name: name, shown: name, member: !of, exported: of, of: p}, true
		}
	case "pair":
		name := keyOf(p.Fields["key"])
		return named{name: name, shown: name, member: true, of: p}, name != ""
	case "public_field_definition", "field_definition":
		name := memberKey(p)
		return named{name: name, shown: name, member: true, of: p}, name != ""
	}
	return named{}, false
}

// use is a place outside tests that names a function.
type use struct {
	u *unit
	n *parse.Node
}

// usesOf are the places that name a function, outside of itself, of its
// import and of its export. It is false for a function that may be reached
// without its name. The search goes on while more says so.
func (l *linker) usesOf(u *unit, fn *parse.Node, more func(use) bool) bool {
	f, ok := l.nameFor(u, fn)
	if !ok {
		return false
	}
	stop, byMember := false, false
	found := func(x use) { stop = stop || !more(x) }
	collect := func(u *unit, names map[string]bool, own bool) {
		var visit func(*parse.Node)
		visit = func(n *parse.Node) {
			if stop {
				return
			}
			switch n.Kind {
			case "import_statement", "export_clause", "export_specifier", "comment", "type_annotation", "type_arguments", "interface_declaration", "type_alias_declaration", "type_query":
				return
			}
			if own && n == f.of {
				return
			}
			if len(n.Children) == 0 && names[n.Text] && !l.exportsOnly(u, n) {
				switch n.Kind {
				case "identifier", "shorthand_property_identifier":
					if byMember && n.Kind == "identifier" {
						return
					}
					// Another thing of that name in the same file is none of it.
					if !f.member && own && u.lookup(n, n.Text) != u.lookup(f.of, f.name) {
						return
					}
					found(use{u, n})
				case "property_identifier", "private_property_identifier", "shorthand_property_identifier_pattern":
					if f.member || f.exported || !own {
						found(use{u, n})
					}
				}
				return
			}
			if (n.Kind == "string" || n.Kind == "template_string") && f.member {
				if s, ok := literal(n); ok && names[s] {
					found(use{u, n})
				}
				return
			}
			for _, c := range n.Children {
				visit(c)
			}
		}
		visit(u.root)
	}
	names := map[string]bool{f.name: true}
	collect(u, names, true)
	// anywhere looks for x.name of any x, in every script.
	anywhere := func() bool {
		l.lookFor(regexp.MustCompile(`\b` + regexp.QuoteMeta(f.name) + `\b`))
		members := map[string]bool{f.name: true}
		l.outwards(u.file, func(file string) bool {
			if file != u.file && hasWord(l.in.Sources[file], f.name) && !l.test(file) {
				if other := l.unit(file); other != nil {
					collect(other, members, false)
				}
			}
			return !stop
		})
		return true
	}
	if f.member {
		return anywhere()
	}
	root := l.rootName(u, f.of)
	if root == "" || u.function(f.of) != nil && !f.exported {
		// Only its own file can name it.
		return true
	}
	names[root] = true
	seen := map[string]bool{u.file: true}
	for _, file := range l.importersOf(u.file, root) {
		if seen[file] || stop {
			continue
		}
		seen[file] = true
		here := map[string]bool{}
		for name := range names {
			here[name] = name != "default"
		}
		for local, export := range l.importsFrom(file) {
			if export == root || export == f.name || export == "default" {
				here[local] = true
			}
		}
		for _, c := range l.in.TypeScript[file].ExportClauses {
			if c.Alias != "" && names[c.Name] {
				names[c.Alias] = true
			}
		}
		if other := l.unit(file); other != nil {
			collect(other, here, false)
		}
	}
	// The module as a whole may be handed on: hub.start() in a file that does
	// not import it.
	byMember = true
	return anywhere()
}

// importsFrom gives the exported name for each name that a file imports.
func (l *linker) importsFrom(file string) map[string]string {
	out := map[string]string{}
	for _, i := range l.in.TypeScript[file].Imports {
		for local, export := range i.Bindings {
			out[local] = export
		}
	}
	return out
}

// outwards visits all scripts, those in the nearest folders of a file first: a
// name is mostly used close to where it is declared.
func (l *linker) outwards(file string, visit func(string) bool) {
	list := l.scripts()
	from, to := 0, 0
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		first, last := 0, len(list)
		if dir != "." && dir != "/" {
			first = sort.SearchStrings(list, dir+"/")
			last = sort.SearchStrings(list, dir+"0")
		}
		if from == to {
			from, to = first, first
		}
		for _, part := range [][]string{list[first:from], list[to:last]} {
			for _, f := range part {
				if !visit(f) {
					return
				}
			}
		}
		from, to = first, last
		if first == 0 && last == len(list) {
			return
		}
	}
}

// exportsOnly reports a name in `module.exports = { name }` or `exports.name =
// name`.
func (l *linker) exportsOnly(u *unit, n *parse.Node) bool {
	p := outer(u, n)
	if p != nil && p.Kind == "member_expression" && p.Fields["property"] == n {
		a := outer(u, p)
		return a != nil && a.Kind == "assignment_expression" && plain(a.Fields["left"]) == p && exportsText.MatchString(p.Fields["object"].Text)
	}
	if p != nil && p.Kind == "pair" {
		p = u.parents[p]
	}
	if p != nil && p.Kind == "object" {
		p = outer(u, p)
	}
	return p != nil && p.Kind == "assignment_expression" && exportsText.MatchString(p.Fields["left"].Text) ||
		p != nil && p.Kind == "export_statement"
}

var exportsText = regexp.MustCompile(`^(?:module\.)?exports(?:\.[\w$]+)?$`)

// uncalled reports a function of which the search for calls was complete and
// found none (row EL-L12).
func (l *linker) uncalled(u *unit, fn *parse.Node) bool {
	none := true
	whole := l.usesOf(u, fn, func(use) bool {
		none = false
		return false
	})
	return whole && none
}
