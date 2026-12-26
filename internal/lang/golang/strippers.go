package golang

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// A function that only takes a prefix off the request path and passes the
// request on (row RW-strip of docs/lang/go-routes.md, T150): a project's
// own copy of net/http's StripPrefix. Its statements are a closed list; one
// other statement and the function is not read.

// stripper reads a declaration with the wrapper signature and exactly one
// more parameter, a string. stringsName and urlName are the file's names of
// the strings and net/url packages.
func (c *requestCapture) stripper(d *parse.Node, handler int, stringsName, urlName string) (facts.GoStripper, bool) {
	names, decls := paramNames(d.Fields["parameters"])
	if d.Kind != "function_declaration" || len(names) != 2 || stringsName == "" {
		return facts.GoStripper{}, false
	}
	prefix := 1 - handler
	if t := decls[prefix].Fields["type"]; decls[prefix].Kind != "parameter_declaration" || t == nil || t.Text != "string" || names[prefix] == "" || names[prefix] == "_" {
		return facts.GoStripper{}, false
	}
	s := &stripBody{c: c, prefix: names[prefix], handler: names[handler], strings: stringsName, url: urlName, vars: map[string]string{}}
	list := blockStatements(d.Fields["body"])
	if len(list) == 2 {
		// if prefix == "" { return h }
		cond, block, ok := plainIf(list[0])
		inner := blockStatements(block)
		if !ok || !s.emptyPrefix(cond) || len(inner) != 1 || inner[0].Kind != "return_statement" || goSourceText(inner[0]) != "return "+s.handler {
			return facts.GoStripper{}, false
		}
		list = list[1:]
	}
	if len(list) != 1 || list[0].Kind != "return_statement" {
		return facts.GoStripper{}, false
	}
	values := kids(firstChild(list[0]))
	if len(values) != 1 || values[0].Kind != "call_expression" || goSourceText(values[0].Fields["function"]) != c.http+".HandlerFunc" {
		return facts.GoStripper{}, false
	}
	args := kids(values[0].Fields["arguments"])
	if len(args) != 1 || args[0].Kind != "func_literal" {
		return facts.GoStripper{}, false
	}
	inner, types := paramNames(args[0].Fields["parameters"])
	if len(inner) != 2 || !c.httpType(types[0].Fields["type"], "ResponseWriter") || !c.requestType(types[1].Fields["type"]) {
		return facts.GoStripper{}, false
	}
	s.writer, s.request = inner[0], inner[1]
	taken := map[string]bool{"": true, "_": true}
	for _, n := range []string{s.prefix, s.handler, s.writer, s.request, c.http, stringsName, urlName} {
		if n == urlName && urlName == "" {
			continue
		}
		if taken[n] {
			return facts.GoStripper{}, false
		}
		taken[n] = true
	}
	s.taken = taken
	if !s.run(blockStatements(args[0].Fields["body"])) {
		return facts.GoStripper{}, false
	}
	return facts.GoStripper{Name: facts.Text(d.Fields["name"]), Param: handler, Line: line(d)}, true
}

// Roles of the names a stripper's handler declares.
const (
	stripPath    = "path"    // the request path without the prefix
	stripRawPath = "rawpath" // the escaped request path without the prefix
	stripCopy    = "copy"    // a copy of the request
)

// stripBody reads the statements of a stripper's handler.
type stripBody struct {
	c                                              *requestCapture
	prefix, handler, writer, request, strings, url string
	// vars are the declared names' roles, taken the names already in use.
	vars  map[string]string
	taken map[string]bool
	// built counts the steps of a copy written field by field.
	built int
	// stripped is the request whose path was replaced.
	stripped string
}

// run reports that the statements end by serving the request with the prefix
// taken off its path, whatever else they answer themselves being the prefix
// alone or a path outside it.
func (s *stripBody) run(list []*parse.Node) bool {
	for i, n := range list {
		last := i == len(list)-1
		switch n.Kind {
		case "expression_statement":
			if !last || s.stripped == "" {
				return false
			}
			return goSourceText(n) == s.handler+".ServeHTTP("+s.writer+","+s.stripped+")"
		case "if_statement":
			if last {
				return s.guarded(n)
			}
			if !s.branch(n) {
				return false
			}
		default:
			if !s.step(goSourceText(n)) {
				return false
			}
		}
	}
	return false
}

// step reads one simple statement by its text.
func (s *stripBody) step(text string) bool {
	r := s.request
	trimmed := map[string]string{
		s.strings + ".TrimPrefix(" + r + ".URL.Path," + s.prefix + ")":    stripPath,
		s.strings + ".TrimPrefix(" + r + ".URL.RawPath," + s.prefix + ")": stripRawPath,
	}
	if name, value, ok := strings.Cut(text, ":="); ok {
		role := trimmed[value]
		switch {
		case role != "":
		case value == r+".Clone("+r+".Context())":
			role, s.built = stripCopy, 4
		case value == "new("+s.c.http+".Request)":
			role = stripCopy
			s.built = 1
		}
		if role == "" || s.taken[name] || strings.ContainsAny(name, ",. ") {
			return false
		}
		s.taken[name], s.vars[name] = true, role
		return true
	}
	target, value, ok := strings.Cut(text, "=")
	if !ok {
		return false
	}
	copied := ""
	for name, role := range s.vars {
		if role == stripCopy {
			copied = name
		}
	}
	if copied != "" {
		// The copy net/http's own StripPrefix writes, in its order.
		for i, want := range []string{"*" + copied + "=*" + r, copied + ".URL=new(" + s.url + ".URL)", "*" + copied + ".URL=*" + r + ".URL"} {
			if text == want {
				if s.built != i+1 || i == 1 && s.url == "" {
					return false
				}
				s.built++
				return true
			}
		}
	}
	on, field, ok := strings.Cut(target, ".URL.")
	if !ok || on != r && (on != copied || copied == "" || s.built != 4) {
		return false
	}
	role := trimmed[value]
	if role == "" {
		role = s.vars[value]
	}
	switch {
	case field == "Path" && role == stripPath && s.stripped == "":
		s.stripped = on
		return true
	case field == "RawPath" && role == stripRawPath:
		return true
	}
	return false
}

// branch reads an if statement before the last statement: it gives an empty
// rest the path "/", or answers the prefix alone, a path outside the prefix
// or, with an empty prefix, passes the request on unchanged.
func (s *stripBody) branch(n *parse.Node) bool {
	cond, block, ok := plainIf(n)
	list := blockStatements(block)
	if !ok || len(list) == 0 || s.stripped != "" {
		return false
	}
	name, empty := strings.CutSuffix(cond, `==""`)
	if role := s.vars[name]; empty && (role == stripPath || role == stripRawPath) {
		if len(list) == 1 && goSourceText(list[0]) == name+`="/"` {
			return true
		}
		return role == stripPath && s.answers(list)
	}
	switch {
	case s.emptyPrefix(cond):
		return len(list) == 2 && goSourceText(list[0]) == s.handler+".ServeHTTP("+s.writer+","+s.request+")" && goSourceText(list[1]) == "return"
	case cond == s.request+".URL.Path=="+s.prefix, cond == "!"+s.strings+".HasPrefix("+s.request+".URL.Path,"+s.prefix+")":
		return s.answers(list)
	}
	return false
}

// answers reports a branch that ends the request itself.
func (s *stripBody) answers(list []*parse.Node) bool {
	if goSourceText(list[len(list)-1]) != "return" {
		return false
	}
	for _, n := range list {
		if mentionsName(n, s.handler) {
			return false
		}
	}
	return true
}

// guarded reads net/http's own last statement: the request is served when
// the prefix was there, and answered otherwise.
func (s *stripBody) guarded(n *parse.Node) bool {
	if n.Fields["initializer"] != nil {
		return false
	}
	path, raw := "", ""
	for name, role := range s.vars {
		switch role {
		case stripPath:
			path = name
		case stripRawPath:
			raw = name
		}
	}
	u := s.request + ".URL."
	short := "len(" + path + ")<len(" + u + "Path)"
	cond := goSourceText(n.Fields["condition"])
	if path == "" || cond != short && (raw == "" || cond != short+"&&("+u+`RawPath==""||len(`+raw+")<len("+u+"RawPath))") {
		return false
	}
	if other := n.Fields["alternative"]; other != nil && mentionsName(other, s.handler) {
		return false
	}
	return s.run(blockStatements(n.Fields["consequence"]))
}

// emptyPrefix reports a condition that holds only for a prefix that adds
// nothing.
func (s *stripBody) emptyPrefix(cond string) bool {
	a, b := s.prefix+`==""`, s.prefix+`=="/"`
	return cond == a || cond == a+"||"+b || cond == b+"||"+a
}

// plainIf is an if statement's condition text and block; ok is false with an
// initializer or an else.
func plainIf(n *parse.Node) (cond string, block *parse.Node, ok bool) {
	if n.Kind != "if_statement" || n.Fields["initializer"] != nil || n.Fields["alternative"] != nil {
		return "", nil, false
	}
	return goSourceText(n.Fields["condition"]), n.Fields["consequence"], true
}

// goSourceText is the text, without spaces, of the statements and
// expressions a stripper may hold; "?" stands for any other syntax, which no
// accepted text holds.
func goSourceText(n *parse.Node) string {
	if n == nil {
		return ""
	}
	list := func(of []*parse.Node) string {
		parts := make([]string, 0, len(of))
		for _, x := range of {
			parts = append(parts, goSourceText(x))
		}
		return strings.Join(parts, ",")
	}
	switch n.Kind {
	case "identifier", "field_identifier", "package_identifier", "type_identifier":
		return n.Text
	case "interpreted_string_literal", "raw_string_literal":
		return n.Text
	case "selector_expression":
		return goSourceText(n.Fields["operand"]) + "." + goSourceText(n.Fields["field"])
	case "qualified_type":
		return goSourceText(n.Fields["package"]) + "." + goSourceText(n.Fields["name"])
	case "call_expression":
		return goSourceText(n.Fields["function"]) + "(" + list(kids(n.Fields["arguments"])) + ")"
	case "parenthesized_expression":
		return "(" + goSourceText(firstChild(n)) + ")"
	case "unary_expression":
		return operator(n) + goSourceText(n.Fields["operand"])
	case "binary_expression":
		return goSourceText(n.Fields["left"]) + operator(n) + goSourceText(n.Fields["right"])
	case "expression_list":
		return list(kids(n))
	case "expression_statement":
		return goSourceText(firstChild(n))
	case "short_var_declaration":
		return goSourceText(n.Fields["left"]) + ":=" + goSourceText(n.Fields["right"])
	case "assignment_statement":
		return goSourceText(n.Fields["left"]) + operator(n) + goSourceText(n.Fields["right"])
	case "return_statement":
		if v := firstChild(n); v != nil {
			return "return " + goSourceText(v)
		}
		return "return"
	}
	return "?"
}
