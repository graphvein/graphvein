package electron

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/parse"
)

// maxUnits bounds the source text of the syntax trees kept at a time.
const maxUnits = 3 << 22

// loc is a place in a file. Records keep places, not nodes, so that a tree
// can be dropped and read again.
type loc struct {
	file       string
	start, end uint32
	kind       string
}

// unit is one parsed file.
type unit struct {
	file    string
	root    *parse.Node
	parents map[*parse.Node]*parse.Node
	scopes  map[*parse.Node]map[string]*decl
	// calls are the file's calls in the order of the text.
	calls []*parse.Node
	// news are its `new X()`, classes its classes.
	news, classes []*parse.Node
	// written holds the declarations of objects that a statement of the file
	// changes, reassigned those of names that get another value.
	written, reassigned map[*decl]bool
	// later are the values that assignments give to a let or var.
	later map[*decl][]*parse.Node
	// filled are the lists, by the name they hang on, that a method such as
	// push changes.
	filled map[*decl][]*parse.Node
	size   int
}

var scriptBlock = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)

// componentFile reports a file whose script stands in a <script> element.
func componentFile(file string) bool {
	switch path.Ext(file) {
	case ".vue", ".svelte", ".html":
		return true
	}
	return false
}

// scriptOnly blanks everything but the script elements, so that every offset
// stays.
func scriptOnly(source []byte) ([]byte, string) {
	out := bytes.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		return ' '
	}, bytes.ToValidUTF8(source, []byte(" ")))
	if len(out) != len(source) {
		// A character of several bytes became one space.
		out = make([]byte, len(source))
		for i, b := range source {
			out[i] = ' '
			if b == '\n' {
				out[i] = b
			}
		}
	}
	language := "typescript"
	for _, m := range scriptBlock.FindAllSubmatchIndex(source, -1) {
		if tagText := string(source[m[2]:m[3]]); strings.Contains(tagText, "tsx") || strings.Contains(tagText, "jsx") {
			language = "tsx"
		}
		copy(out[m[4]:m[5]], source[m[4]:m[5]])
	}
	return out, language
}

func scriptFile(file string) bool {
	switch path.Ext(file) {
	case ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs":
		return true
	}
	return false
}

func languageOf(file string) string {
	switch path.Ext(file) {
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	case ".tsx":
		return "tsx"
	}
	return "typescript"
}

func (l *linker) job(file string) (parse.Job, bool) {
	source, ok := l.in.Sources[file]
	if !ok {
		return parse.Job{}, false
	}
	language := languageOf(file)
	if componentFile(file) {
		source, language = scriptOnly(source)
	} else if _, known := l.in.TypeScript[file]; !known || !scriptFile(file) {
		return parse.Job{}, false
	}
	return parse.Job{Language: language, Source: source}, true
}

// unit reads a file, nil when it is no script of the index or has no tree.
func (l *linker) unit(file string) *unit {
	l.rests(file)
	if u, ok := l.units[file]; ok {
		return u
	}
	job, ok := l.job(file)
	if !ok {
		return nil
	}
	return l.keep(file, len(job.Source), l.root(file, job))
}

func (l *linker) keep(file string, size int, root *parse.Node) *unit {
	var u *unit
	if root != nil {
		u = newUnit(file, root)
		u.size = size
	}
	if l.unitBytes += size; l.unitBytes > maxUnits {
		l.units, l.unitBytes = map[string]*unit{}, size
	}
	l.units[file] = u
	return u
}

// each hands the trees of files on in order.
func (l *linker) each(files []string, visit func(*unit)) {
	for _, file := range files {
		if u := l.unit(file); u != nil {
			visit(u)
		}
	}
}

func newUnit(file string, root *parse.Node) *unit {
	u := &unit{file: file, root: root, parents: map[*parse.Node]*parse.Node{}, scopes: map[*parse.Node]map[string]*decl{}}
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		if n.Kind == "call_expression" {
			u.calls = append(u.calls, n)
		}
		switch n.Kind {
		case "new_expression":
			u.news = append(u.news, n)
		case "class_declaration", "abstract_class_declaration", "class":
			if n.Fields["body"] != nil {
				u.classes = append(u.classes, n)
			}
		}
		for _, c := range n.Children {
			u.parents[c] = n
			visit(c)
		}
	}
	visit(root)
	return u
}

func (u *unit) at(n *parse.Node) loc { return loc{u.file, n.Start, n.End, n.Kind} }

// node finds the node of a place.
func (l *linker) node(p loc) (*unit, *parse.Node) {
	if p.kind == "" {
		return nil, nil
	}
	u := l.unit(p.file)
	if u == nil {
		return nil, nil
	}
	n := u.root
	for n != nil && (n.Start != p.start || n.End != p.end || n.Kind != p.kind) {
		var inner *parse.Node
		for _, c := range n.Children {
			if c.Start <= p.start && c.End >= p.end {
				inner = c
				break
			}
		}
		n = inner
	}
	return u, n
}

func spanOf(n *parse.Node) contract.Span {
	return contract.Span{StartLine: int(n.Row) + 1, StartColumn: int(n.Column), EndLine: int(n.EndRow) + 1, EndColumn: int(n.EndColumn)}
}

// children are a node's children without comments.
func children(n *parse.Node) []*parse.Node {
	if n == nil {
		return nil
	}
	if !slices.ContainsFunc(n.Children, func(c *parse.Node) bool { return c.Kind == "comment" }) {
		return n.Children
	}
	return slices.DeleteFunc(slices.Clone(n.Children), func(c *parse.Node) bool { return c.Kind == "comment" })
}

// plain drops what changes no value: parentheses, type assertions and `!`.
func plain(n *parse.Node) *parse.Node {
	for n != nil {
		switch n.Kind {
		case "parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression", "instantiation_expression":
			list := children(n)
			if len(list) == 0 {
				return n
			}
			if n = list[0]; n.Kind == "sequence_expression" {
				// (0, bus.register)(...) as compilers write it.
				if s := children(n); len(s) == 2 && s[0].Kind == "number" {
					n = s[1]
				}
			}
		case "type_assertion":
			list := children(n)
			if len(list) == 0 {
				return n
			}
			n = list[len(list)-1]
		default:
			return n
		}
	}
	return nil
}

func isFunction(n *parse.Node) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case "function_declaration", "generator_function_declaration", "function_expression", "generator_function", "arrow_function", "method_definition":
		return true
	}
	return false
}

// function is the innermost function around a node, nil at the top level.
func (u *unit) function(n *parse.Node) *parse.Node {
	for p := u.parents[n]; p != nil; p = u.parents[p] {
		if isFunction(p) {
			return p
		}
	}
	return nil
}

func (u *unit) inside(n, outer *parse.Node) bool {
	return n != nil && outer != nil && n.Start >= outer.Start && n.End <= outer.End
}

// calleeOf is what a call calls. The grammar gives an `await` in front of a
// call with type arguments to its callee.
func calleeOf(call *parse.Node) *parse.Node {
	c := plain(call.Fields["function"])
	if c != nil && c.Kind == "await_expression" && len(children(c)) == 1 {
		c = plain(children(c)[0])
	}
	return c
}

func argumentsOf(call *parse.Node) []*parse.Node { return children(call.Fields["arguments"]) }

// nameOf is the last name of a callee: f of f() and of a.b.f().
func nameOf(callee *parse.Node) string {
	if callee == nil {
		return ""
	}
	switch callee.Kind {
	case "identifier":
		return callee.Text
	case "member_expression":
		if p := callee.Fields["property"]; p != nil {
			return p.Text
		}
	case "subscript_expression":
		if v, ok := literal(callee.Fields["index"]); ok {
			return v
		}
	}
	return ""
}

// literal is the text of a string without a computed part.
func literal(n *parse.Node) (string, bool) {
	n = plain(n)
	if n == nil || n.Kind != "string" && n.Kind != "template_string" || len(n.Text) < 2 {
		return "", false
	}
	for _, c := range n.Children {
		if c.Kind == "template_substitution" {
			return "", false
		}
	}
	return unquote(n.Text[1 : len(n.Text)-1])
}

var simpleEscapes = map[byte]string{'\\': "\\", '\'': "'", '"': "\"", '`': "`", '/': "/", '$': "$"}

// unquote decodes the escapes that a channel name may hold; any other one
// leaves the text unknown.
func unquote(s string) (string, bool) {
	if !strings.Contains(s, "\\") {
		return s, !strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 })
	}
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			out.WriteByte(s[i])
			continue
		}
		i++
		if i >= len(s) {
			return "", false
		}
		v, ok := simpleEscapes[s[i]]
		if !ok {
			return "", false
		}
		out.WriteString(v)
	}
	return out.String(), true
}

// keyOf is the name of a property, "" for a computed one that is no text.
func keyOf(n *parse.Node) string {
	if n == nil {
		return ""
	}
	switch n.Kind {
	case "property_identifier", "identifier", "shorthand_property_identifier", "shorthand_property_identifier_pattern", "private_property_identifier", "number":
		return n.Text
	case "string":
		v, _ := literal(n)
		return v
	case "computed_property_name":
		if c := children(n); len(c) == 1 {
			v, _ := literal(c[0])
			return v
		}
	}
	return ""
}

func hasToken(n *parse.Node, token string) bool { return n != nil && slices.Contains(n.Tokens, token) }
