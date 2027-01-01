package tableaccess

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// prismaValues says which values of a file are a Prisma client (row CT-R4).
// The list is closed: `new PrismaClient(...)`; a `??`, `||`, `?:`, `as` or
// assignment one of whose sides is a client; `<client>.$extends(...)`; a name or
// member of the file that is given one; the call of a function or static method
// whose returns are clients; a call that gets a callback which makes and
// returns one (`remember("prisma", () => new PrismaClient())`). Names are followed
// through the imports of the same package. A call or a `new` that gets the client
// as an argument gives something else.
type prismaValues struct {
	files *supabaseLinker
	known map[string]bool
	// makes says of a file whether a client can come out of it (mayMake).
	makes map[string]bool
}

// maxValueSteps bounds the names, calls and files between an exported value and
// the construction of the client.
const maxValueSteps = 24

func newPrismaValues(in Input) *prismaValues {
	return &prismaValues{files: &supabaseLinker{in: in, trees: map[string]*clientTree{}}, known: map[string]bool{}, makes: map[string]bool{}}
}

func (v *prismaValues) close() { v.files.close() }

// exported reports a top-level name of a file that is a client.
func (v *prismaValues) exported(file, name string) bool {
	key := file + "#" + name
	is, known := v.known[key]
	if !known {
		if !v.mayMake(file) {
			v.known[key] = false
			return false
		}
		if t := v.files.tree(file); t != nil {
			is = v.top(file, t, name, map[string]bool{})
		}
		v.known[key] = is
	}
	return is
}

// mayMake reports a file that names PrismaClient, or leads by its imports to one
// of its package that does. Every value ends at the construction of the client,
// so the many other files that a package exports need not be parsed.
func (v *prismaValues) mayMake(file string) bool {
	if may, known := v.makes[file]; known {
		return may
	}
	seen, next := map[string]bool{file: true}, []string{file}
	for len(next) > 0 {
		f := next[len(next)-1]
		next = next[:len(next)-1]
		may, known := v.makes[f]
		if may || !known && bytes.Contains(v.files.in.Sources[f], []byte("PrismaClient")) {
			v.makes[file] = true
			return true
		}
		data := v.files.in.TypeScript[f].Routes
		if known || data == nil || len(data.Scopes) == 0 || v.files.in.Modules == nil {
			continue
		}
		for _, b := range data.Scopes[0].Bindings {
			if b.Module == "" {
				continue
			}
			target := v.files.in.Modules.ImportBinding(f, b.Module, b.Export, "")
			if target.External || target.Ambiguous {
				continue
			}
			if target.Namespace || target.CommonJS {
				// Which of its names is used is not looked at.
				v.makes[file] = true
				return true
			}
			if to := target.File; to != "" && !seen[to] {
				seen[to] = true
				next = append(next, to)
			}
		}
	}
	for f := range seen {
		v.makes[f] = false
	}
	return false
}

// top is a top-level name of a file, or what its `export default` gives.
func (v *prismaValues) top(file string, t *clientTree, name string, seen map[string]bool) bool {
	if name != defaultValue {
		return v.name(file, t, t.root, name, seen)
	}
	for _, s := range t.root.Children {
		if s.Kind == "export_statement" && s.Fields["value"] != nil {
			return v.value(file, t, s.Fields["value"], false, seen)
		}
	}
	return false
}

// defaultValue is the module resolver's name for the unnamed value of
// `export default`.
const defaultValue = "@default"

// place finds the declaration behind an import binding: a file of the repository
// and a name of it.
func (in Input) place(file string, b facts.RouteBinding, member string) (valueName, bool) {
	if b.Module == "" || in.Modules == nil {
		return valueName{}, false
	}
	target := in.Modules.ImportBinding(file, b.Module, b.Export, member)
	if target.External || target.Ambiguous || target.Namespace {
		return valueName{}, false
	}
	return valueName{target.File, target.Name}, target.File != "" && target.Name != ""
}

// ownVariable reports a name that the file declares without a value: what it is
// given later is the file's own.
func (v *prismaValues) ownVariable(file string, offset int, name string) bool {
	t := v.files.tree(file)
	if t == nil {
		return false
	}
	for n := t.innermost(offset); n != nil; n = t.parents[n] {
		if functionNode(n) && (binds(n.Fields["parameters"], name) || binds(n.Fields["parameter"], name)) {
			return false
		}
		if d := declared(n, name); d != nil {
			return d.Kind == "variable_declarator" && d.Fields["name"].Kind == "identifier" && d.Fields["value"] == nil
		}
	}
	return false
}

// declared is what a block declares under a name: a variable, function, class or
// import statement.
func declared(block *parse.Node, name string) *parse.Node {
	switch block.Kind {
	case "program", "statement_block", "switch_case", "switch_default":
	default:
		return nil
	}
	for _, s := range block.Children {
		if s.Kind == "export_statement" && s.Fields["declaration"] != nil {
			s = s.Fields["declaration"]
		}
		switch s.Kind {
		case "lexical_declaration", "variable_declaration":
			for _, d := range s.Children {
				if d.Kind == "variable_declarator" && binds(d.Fields["name"], name) {
					return d
				}
			}
		case "function_declaration", "generator_function_declaration", "class_declaration", "abstract_class_declaration":
			if text(s.Fields["name"]) == name {
				return s
			}
		case "import_statement":
			for _, c := range s.Children {
				if c.Kind == "import_clause" && imports(c, name) {
					return s
				}
			}
		}
	}
	return nil
}

// imports reports a clause that binds a name: `{ prisma as shared }` binds shared.
func imports(n *parse.Node, name string) bool {
	if n.Kind == "import_specifier" && n.Fields["alias"] != nil {
		return n.Fields["alias"].Text == name
	}
	return n.Kind == "identifier" && n.Text == name || slices.ContainsFunc(n.Children, func(c *parse.Node) bool { return imports(c, name) })
}

// lookup finds the declaration of a name used at a node; nil for a parameter or a
// name of outside.
func lookup(t *clientTree, at *parse.Node, name string) *parse.Node {
	for n := at; n != nil; n = t.parents[n] {
		if functionNode(n) && (binds(n.Fields["parameters"], name) || binds(n.Fields["parameter"], name)) {
			return nil
		}
		if d := declared(n, name); d != nil {
			return d
		}
	}
	return nil
}

func peeled(n *parse.Node) *parse.Node {
	for n != nil {
		switch n.Kind {
		case "parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression":
			inner := uncommented(n)
			if len(inner) == 0 {
				return nil
			}
			n = inner[0]
		case "type_assertion":
			inner := uncommented(n)
			n = inner[len(inner)-1]
		default:
			return n
		}
	}
	return nil
}

// value reports an expression that is a client; seen ends circles.
func (v *prismaValues) value(file string, t *clientTree, n *parse.Node, awaited bool, seen map[string]bool) bool {
	n = peeled(n)
	if n == nil || len(seen) > maxValueSteps {
		return false
	}
	switch n.Kind {
	case "new_expression":
		c := n.Fields["constructor"]
		if c == nil || c.Kind != "identifier" || c.Text != "PrismaClient" {
			return false
		}
		d := lookup(t, n, "PrismaClient")
		return d == nil || d.Kind != "class_declaration"
	case "binary_expression":
		return (slices.Contains(n.Tokens, "??") || slices.Contains(n.Tokens, "||")) && (v.value(file, t, n.Fields["left"], false, seen) || v.value(file, t, n.Fields["right"], false, seen))
	case "ternary_expression":
		return v.value(file, t, n.Fields["consequence"], false, seen) || v.value(file, t, n.Fields["alternative"], false, seen)
	case "assignment_expression", "augmented_assignment_expression":
		return v.value(file, t, n.Fields["right"], false, seen) || v.value(file, t, n.Fields["left"], false, seen)
	case "await_expression":
		inner := uncommented(n)
		return len(inner) == 1 && v.value(file, t, inner[0], true, seen)
	case "identifier":
		return v.name(file, t, n, n.Text, seen)
	case "member_expression":
		return v.member(file, t, n, seen)
	case "call_expression":
		return v.call(file, t, n, awaited, seen)
	}
	return false
}

func (v *prismaValues) enter(file string, t *clientTree, n *parse.Node, name string, seen map[string]bool) bool {
	key := fmt.Sprintf("%s:%d:%s", file, n.Start, name)
	if seen[key] {
		return false
	}
	seen[key] = true
	return true
}

// name reports a name that is given a client where it is declared or later.
func (v *prismaValues) name(file string, t *clientTree, at *parse.Node, name string, seen map[string]bool) bool {
	d := lookup(t, at, name)
	if d == nil || !v.enter(file, t, d, name, seen) {
		return false
	}
	if d.Kind == "import_statement" {
		next, to := v.follow(file, name, "")
		return next != nil && v.top(to.file, next, to.name, seen)
	}
	if d.Kind != "variable_declarator" || d.Fields["name"].Kind != "identifier" {
		return false
	}
	if v.value(file, t, d.Fields["value"], false, seen) {
		return true
	}
	return v.written(file, t, seen, func(left *parse.Node) bool {
		return left.Kind == "identifier" && left.Text == name && lookup(t, left, name) == d
	})
}

// written reports an assignment of a client to a place of the file.
func (v *prismaValues) written(file string, t *clientTree, seen map[string]bool, is func(*parse.Node) bool) bool {
	var visit func(*parse.Node) bool
	visit = func(n *parse.Node) bool {
		if n.Kind == "assignment_expression" || n.Kind == "augmented_assignment_expression" {
			if left := peeled(n.Fields["left"]); left != nil && is(left) && v.value(file, t, n.Fields["right"], false, seen) {
				return true
			}
		}
		return slices.ContainsFunc(n.Children, visit)
	}
	return visit(t.root)
}

// member reports a member of the file (`Clients.one`, `globalThis.db`) that is given
// a client, or a client of a namespace import.
func (v *prismaValues) member(file string, t *clientTree, n *parse.Node, seen map[string]bool) bool {
	object, property := peeled(n.Fields["object"]), text(n.Fields["property"])
	if object == nil || property == "" || !v.enter(file, t, n, "."+property, seen) {
		return false
	}
	if object.Kind == "identifier" {
		switch d := lookup(t, n, object.Text); {
		case d == nil:
		case d.Kind == "import_statement":
			next, to := v.follow(file, object.Text, property)
			return next != nil && v.top(to.file, next, to.name, seen)
		case d.Kind == "class_declaration":
			for _, m := range d.Fields["body"].Children {
				if m.Kind == "public_field_definition" || m.Kind == "field_definition" {
					if (text(m.Fields["name"]) == property || text(m.Fields["property"]) == property) && slices.Contains(m.Tokens, "static") && v.value(file, t, m.Fields["value"], false, seen) {
						return true
					}
				}
			}
		}
	}
	return v.written(file, t, seen, func(left *parse.Node) bool {
		if left.Kind != "member_expression" || text(left.Fields["property"]) != property {
			return false
		}
		o := peeled(left.Fields["object"])
		return o != nil && o.Text == object.Text && (o.Kind != "identifier" || lookup(t, left, o.Text) == lookup(t, n, o.Text))
	})
}

func (v *prismaValues) call(file string, t *clientTree, n *parse.Node, awaited bool, seen map[string]bool) bool {
	callee := peeled(n.Fields["function"])
	if callee == nil {
		return false
	}
	if callee.Kind == "member_expression" && text(callee.Fields["property"]) == "$extends" {
		return v.value(file, t, callee.Fields["object"], false, seen)
	}
	if to, in, fn := v.function(file, t, callee, 0); fn != nil && v.enter(to, in, fn, "()", seen) {
		if all, _ := v.returns(to, in, fn, awaited, seen); all {
			return true
		}
	}
	arguments := n.Fields["arguments"]
	if arguments == nil {
		return false
	}
	return slices.ContainsFunc(arguments.Children, func(a *parse.Node) bool {
		if a.Kind != "arrow_function" && a.Kind != "function_expression" {
			return false
		}
		all, makes := v.returns(file, t, a, awaited, seen)
		return all && makes
	})
}

// function finds the function a callee names: in the file, as a static method of a
// class in it, or behind an import of the same package.
func (v *prismaValues) function(file string, t *clientTree, callee *parse.Node, depth int) (string, *clientTree, *parse.Node) {
	name, member := callee, ""
	if callee.Kind == "member_expression" {
		name, member = peeled(callee.Fields["object"]), text(callee.Fields["property"])
	}
	if name == nil || name.Kind != "identifier" || depth > 4 {
		return "", nil, nil
	}
	return v.functionNamed(file, t, callee, name.Text, member, depth)
}

func (v *prismaValues) functionNamed(file string, t *clientTree, at *parse.Node, name, member string, depth int) (string, *clientTree, *parse.Node) {
	d := lookup(t, at, name)
	switch {
	case d == nil || depth > 4:
	case d.Kind == "import_statement":
		if next, to := v.follow(file, name, member); next != nil {
			return v.functionNamed(to.file, next, next.root, to.name, "", depth+1)
		}
		if next, to := v.follow(file, name, ""); next != nil && member != "" {
			return v.functionNamed(to.file, next, next.root, to.name, member, depth+1)
		}
	case member != "":
		if d.Kind != "class_declaration" {
			break
		}
		for _, m := range d.Fields["body"].Children {
			if m.Kind == "method_definition" && text(m.Fields["name"]) == member && slices.Contains(m.Tokens, "static") {
				return file, t, m
			}
		}
	case d.Kind == "function_declaration":
		return file, t, d
	case d.Kind == "variable_declarator":
		if f := peeled(d.Fields["value"]); f != nil && (f.Kind == "arrow_function" || f.Kind == "function_expression") {
			return file, t, f
		}
	}
	return "", nil, nil
}

// returns reports a function all of whose returns are clients, and whether one of
// them makes it there: a function that only hands an existing client on says
// nothing about the call that gets it.
func (v *prismaValues) returns(file string, t *clientTree, fn *parse.Node, awaited bool, seen map[string]bool) (all, makes bool) {
	body := fn.Fields["body"]
	if body == nil || slices.Contains(fn.Tokens, "*") || slices.Contains(fn.Tokens, "async") && !awaited {
		return false, false
	}
	var values []*parse.Node
	if body.Kind != "statement_block" {
		values = append(values, body)
	} else {
		var visit func(*parse.Node)
		visit = func(n *parse.Node) {
			for _, c := range n.Children {
				if c.Kind == "return_statement" {
					var value *parse.Node
					if inner := uncommented(c); len(inner) > 0 {
						value = inner[0]
					}
					values = append(values, value)
				} else if !functionNode(c) && c.Kind != "class_declaration" {
					visit(c)
				}
			}
		}
		visit(body)
	}
	for _, x := range values {
		// Each return is asked on its own: a circle of one says nothing about
		// the next.
		branch := map[string]bool{}
		for k := range seen {
			branch[k] = true
		}
		if x = peeled(x); x == nil || !v.value(file, t, x, awaited, branch) {
			return false, false
		}
		if x.Kind == "identifier" {
			// return client, declared in the function
			if d := lookup(t, x, x.Text); d != nil && inside(d, fn) {
				makes = true
			}
		} else if x.Kind != "member_expression" {
			makes = true
		}
	}
	return len(values) > 0, makes
}

func inside(n, of *parse.Node) bool { return of.Start <= n.Start && n.End <= of.End }

type valueName struct{ file, name string }

// follow is the declaration behind an imported name, in the same package.
func (v *prismaValues) follow(file, name, member string) (*clientTree, valueName) {
	data := v.files.in.TypeScript[file].Routes
	if data == nil || len(data.Scopes) == 0 {
		return nil, valueName{}
	}
	target, ok := v.files.in.place(file, data.Scopes[0].Bindings[name], member)
	if !ok {
		return nil, valueName{}
	}
	from, _ := npmPackage(file, v.files.in.Sources)
	if to, ok := npmPackage(target.file, v.files.in.Sources); !ok || to != from {
		return nil, valueName{}
	}
	return v.files.tree(target.file), target
}
