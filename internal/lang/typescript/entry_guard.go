package typescript

import (
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// Process-entry guards (toolchain rows GTS-43, GTS-47..GTS-49): the
// capture marks a branch whose condition reads which file is the
// process's entry (TSBlock.Guard). A condition of the closed list of
// accepted shapes gets its form and the branch's polarity; any other
// condition that reads the entry's identity is TSGuardRead. The pass
// decides each per program (pass_typescript_guard.go).

// entryGuard is what a condition says about the process entry.
type entryGuard struct {
	form string
	// not: the condition holds when the form is false; part: the form is
	// one operand of a `&&` condition.
	not, part bool
}

// guardName is the dotted name of an identifier, `import.meta` or a
// member chain of them (no optional link), or "".
func guardName(n *parse.Node) string {
	n = unwrapParens(n)
	switch {
	case n == nil:
		return ""
	case n.Kind == "identifier":
		return decodeIdentifier(n.Text)
	case n.Kind == "meta_property" && n.Text == "import.meta":
		return "import.meta"
	case n.Kind == "member_expression" && !optional(n):
		if o := guardName(n.Fields["object"]); o != "" {
			return o + "." + decodeIdentifier(text(n.Fields["property"]))
		}
	}
	return ""
}

// guardArgv1 reports `process.argv[1]`.
func guardArgv1(n *parse.Node) bool {
	n = unwrapParens(n)
	if n == nil || n.Kind != "subscript_expression" || optional(n) || guardName(n.Fields["object"]) != "process.argv" {
		return false
	}
	i := unwrapParens(n.Fields["index"])
	return i != nil && i.Kind == "number" && i.Text == "1"
}

// guardCall returns the single argument of a call whose callee is one of
// names (no optional link), or nil.
func guardCall(n *parse.Node, names ...string) *parse.Node {
	n = unwrapParens(n)
	if n == nil || n.Kind != "call_expression" || optional(n) {
		return nil
	}
	callee := guardName(n.Fields["function"])
	match := false
	for _, name := range names {
		match = match || callee == name
	}
	if !match {
		return nil
	}
	if n.Fields["arguments"] == nil {
		return nil
	}
	args := nonComments(n.Fields["arguments"].Children)
	var real []*parse.Node
	for _, a := range args {
		if a.Kind != "(" && a.Kind != ")" && a.Kind != "," {
			real = append(real, a)
		}
	}
	if len(real) != 1 || real[0].Kind == "spread_element" {
		return nil
	}
	return real[0]
}

// guardArgvPath reports the entry script's path: process.argv[1], or it
// through path.resolve or realpathSync (one argument).
func guardArgvPath(n *parse.Node) bool {
	if guardArgv1(n) {
		return true
	}
	if a := guardCall(n, "path.resolve", "resolve", "realpathSync", "fs.realpathSync", "realpathSync.native", "fs.realpathSync.native"); a != nil {
		return guardArgvPath(a)
	}
	return false
}

// guardArgvURL reports the entry script's file URL:
// pathToFileURL(<path>).href or `file://${<path>}`.
func guardArgvURL(n *parse.Node) bool {
	n = unwrapParens(n)
	if n == nil {
		return false
	}
	if n.Kind == "member_expression" && !optional(n) && text(n.Fields["property"]) == "href" {
		if a := guardCall(n.Fields["object"], "pathToFileURL", "url.pathToFileURL"); a != nil {
			return guardArgvPath(a)
		}
		return false
	}
	if n.Kind == "template_string" {
		var parts []*parse.Node
		for _, ch := range n.Children {
			if ch.Kind != "comment" {
				parts = append(parts, ch)
			}
		}
		if len(parts) == 2 && parts[0].Kind == "string_fragment" && parts[0].Text == "file://" && parts[1].Kind == "template_substitution" {
			kids := nonComments(parts[1].Children)
			return len(kids) == 1 && guardArgvPath(kids[0])
		}
	}
	return false
}

// guardSelfPath reports the module's own file path: `__filename` (CommonJS)
// or `import.meta.filename`, fileURLToPath(import.meta.url) (ES module).
func guardSelfPath(n *parse.Node) (cjs, ok bool) {
	switch guardName(n) {
	case "__filename":
		return true, true
	case "import.meta.filename":
		return false, true
	}
	if a := guardCall(n, "fileURLToPath", "url.fileURLToPath"); a != nil && guardName(a) == "import.meta.url" {
		return false, true
	}
	return false, false
}

// guardForm matches one operand of a condition against the closed list:
// its form and whether it holds when the form is false.
func guardForm(n *parse.Node) (string, bool, bool) {
	n = unwrapParens(n)
	if n == nil {
		return "", false, false
	}
	switch n.Kind {
	case "unary_expression":
		if len(n.Tokens) == 1 && n.Tokens[0] == "!" {
			if form, not, ok := guardForm(n.Fields["argument"]); ok {
				return form, !not, true
			}
		}
		return "", false, false
	case "member_expression":
		switch guardName(n) {
		case "module.parent":
			// `module.parent` is set in a module another loads: the
			// form (no parent) is false there.
			return facts.TSGuardParent, true, true
		case "import.meta.main":
			return facts.TSGuardMetaMain, false, true
		}
		return "", false, false
	case "binary_expression":
		op := operatorOf(n)
		not := false
		switch op {
		case "===", "==":
		case "!==", "!=":
			not = true
		default:
			return "", false, false
		}
		l, r := n.Fields["left"], n.Fields["right"]
		for _, pair := range [][2]*parse.Node{{l, r}, {r, l}} {
			a, b := pair[0], pair[1]
			if guardName(a) == "require.main" && guardName(b) == "module" {
				return facts.TSGuardMain, not, true
			}
			if guardName(a) == "import.meta.url" && guardArgvURL(b) {
				return facts.TSGuardArgvESM, not, true
			}
			if cjs, ok := guardSelfPath(a); ok && guardArgvPath(b) {
				if cjs {
					return facts.TSGuardArgvCJS, not, true
				}
				return facts.TSGuardArgvESM, not, true
			}
		}
	}
	return "", false, false
}

// guardOf classifies a branch condition: a closed-list form (alone,
// negated, or one operand of `&&`), TSGuardRead for any other condition
// that reads the process entry's identity, or none.
func (c *entryCapture) guardOf(cond *parse.Node) (entryGuard, bool) {
	if form, not, ok := guardForm(cond); ok {
		return entryGuard{form: form, not: not}, true
	}
	n := unwrapParens(cond)
	if n != nil && n.Kind == "binary_expression" && operatorOf(n) == "&&" {
		var ops []*parse.Node
		var flat func(x *parse.Node)
		flat = func(x *parse.Node) {
			x = unwrapParens(x)
			if x != nil && x.Kind == "binary_expression" && operatorOf(x) == "&&" {
				flat(x.Fields["left"])
				flat(x.Fields["right"])
				return
			}
			ops = append(ops, x)
		}
		flat(n)
		for _, op := range ops {
			if form, not, ok := guardForm(op); ok {
				return entryGuard{form: form, not: not, part: true}, true
			}
		}
	}
	if c.readsEntry(cond) {
		return entryGuard{form: facts.TSGuardRead}, true
	}
	return entryGuard{}, false
}

// readsEntry reports an expression that reads the process entry's
// identity (GTS-49): require.main, module.parent, process.mainModule,
// import.meta.main, process.argv[1], the module's own location
// (import.meta.url, filename, dirname, __filename, __dirname) together
// with process.argv, or a name the file binds to such a value
// (entryNames).
func (c *entryCapture) readsEntry(n *parse.Node) bool {
	direct, argv, loc := false, false, false
	var walk func(x *parse.Node)
	walk = func(x *parse.Node) {
		if x == nil || direct {
			return
		}
		switch x.Kind {
		case "identifier":
			name := decodeIdentifier(x.Text)
			switch {
			case name == "__filename" || name == "__dirname":
				loc = true
			case c.guardNames[name]:
				direct = true
			}
		case "member_expression":
			switch guardName(x) {
			case "require.main", "module.parent", "process.mainModule", "import.meta.main":
				direct = true
				return
			case "import.meta.url", "import.meta.filename", "import.meta.dirname":
				loc = true
			case "process.argv":
				argv = true
			}
		case "subscript_expression":
			if guardArgv1(x) {
				direct = true
				return
			}
		case "meta_property":
			loc = true
		}
		for _, ch := range x.Children {
			walk(ch)
		}
	}
	walk(n)
	return direct || argv && loc
}

// scanGuardNames collects the names the file binds to a value that reads
// the process entry's identity (a variable initialised with one, a
// function returning one), by name and in any scope: a branch on such a
// name is TSGuardRead (GTS-49). Two rounds follow a name bound to
// another.
func (c *entryCapture) scanGuardNames(root *parse.Node) {
	c.guardNames = map[string]bool{}
	for round := 0; round < 2; round++ {
		var walk func(n *parse.Node)
		walk = func(n *parse.Node) {
			if n == nil {
				return
			}
			switch n.Kind {
			case "variable_declarator":
				name := n.Fields["name"]
				if v := unwrapParens(n.Fields["value"]); name != nil && name.Kind == "identifier" && v != nil {
					if v.Kind == "arrow_function" || v.Kind == "function_expression" || v.Kind == "function" {
						if c.returnsEntry(v) {
							c.guardNames[decodeIdentifier(name.Text)] = true
						}
					} else if c.readsEntry(v) {
						c.guardNames[decodeIdentifier(name.Text)] = true
					}
				}
			case "function_declaration":
				if name := n.Fields["name"]; name != nil && c.returnsEntry(n) {
					c.guardNames[decodeIdentifier(name.Text)] = true
				}
			}
			for _, ch := range n.Children {
				walk(ch)
			}
		}
		walk(root)
	}
}

// returnsEntry reports a function whose expression body or a return
// statement of its own body reads the process entry's identity.
func (c *entryCapture) returnsEntry(fn *parse.Node) bool {
	body := fn.Fields["body"]
	if body == nil {
		return false
	}
	if body.Kind != "statement_block" {
		return c.readsEntry(body)
	}
	found := false
	var walk func(n *parse.Node)
	walk = func(n *parse.Node) {
		if n == nil || found {
			return
		}
		switch n.Kind {
		case "function_declaration", "function_expression", "function", "arrow_function", "generator_function", "generator_function_declaration", "class_declaration", "class":
			return
		case "return_statement":
			for _, ch := range n.Children {
				if c.readsEntry(ch) {
					found = true
					return
				}
			}
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(body)
	return found
}

// guardBlock opens a branch block and marks the guard its condition g
// sets: whether the branch runs when the condition holds (then, the
// right operand of `&&`) or when it does not (else, the right operand of
// `||`). The other branch of a `&&` condition is TSGuardRead (it runs
// when any operand fails).
func (c *entryCapture) guardBlock(fr *entryFrame, kind string, parent int, n *parse.Node, g entryGuard, ok, holds bool) int {
	b := c.block(fr, kind, parent, n)
	if !ok || kind == facts.TSBlockNever {
		return b
	}
	blk := &fr.f.Blocks[b]
	switch {
	case g.form == facts.TSGuardRead || g.part && !holds:
		blk.Guard = facts.TSGuardRead
	default:
		blk.Guard, blk.GuardNot, blk.GuardPart = g.form, g.not != !holds, g.part
	}
	return b
}
