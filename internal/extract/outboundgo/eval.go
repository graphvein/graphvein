package outboundgo

import (
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// maxEvalSteps bounds one evaluation (names followed, calls read).
const maxEvalSteps = 64

// scope is where an expression is read: a file and, for a function's
// expression, the function record.
type scope struct {
	file string
	fn   *facts.GoOutFunc
}

// evaluator reads URL expressions of one call.
type evaluator struct {
	l     *linker
	steps int
	// constant and evaluated say what the value went through (the
	// resolution of the path entry).
	constant, evaluated bool
	// joined and sprinted mark a value built by url.JoinPath or
	// fmt.Sprintf.
	joined, sprinted bool
	// appended and assembled mark a value that later += extend, and one a
	// url.URL literal spells (url_parts.go).
	appended, assembled bool
	// visiting holds the locals and names being evaluated (no cycles).
	visiting map[string]bool
	// line is the line of the call being read: a local's default flow
	// applies only when it is written before the call.
	line int
	// choice fixes the arm a branch local reads (key: the local), and
	// found is the first branch local met without a choice: the URL is
	// then evaluated once per arm (the branch rule).
	choice map[string]int
	found  *branchLocal
}

// branchLocal is a local every arm of one exhaustive branch statement
// stores to, read after the statement.
type branchLocal struct {
	key  string
	arms int
	line int
}

func (l *linker) newEvaluator() *evaluator { return &evaluator{l: l, visiting: map[string]bool{}} }

func other(text string) []segment { return []segment{{Kind: SegOther, Text: text}} }

// eval returns the segments of e's string value.
func (ev *evaluator) eval(s scope, e facts.GoOutExpr) []segment {
	ev.steps++
	if ev.steps > maxEvalSteps {
		return other(exprText(e))
	}
	switch e.Kind {
	case facts.GoOutString:
		if e.Result != 0 {
			break
		}
		return []segment{{Kind: SegLiteral, Text: e.Value}}
	case facts.GoOutAdd:
		left := ev.eval(s, *e.Left)
		return append(left, ev.eval(s, *e.Right)...)
	case facts.GoOutLocal:
		return ev.local(s, e)
	case facts.GoOutFree:
		if v, ok := ev.packageValue(s.file, e.Name); ok {
			return v
		}
	case facts.GoOutSelect:
		if e.X != nil && e.X.Kind == facts.GoOutFree {
			if dir, ok := ev.l.moduleBinding(s.file, e.X.Name); ok {
				if v, ok := ev.constIn(dir, e.Name); ok {
					return v
				}
			}
		}
	case facts.GoOutCall:
		if v, ok := ev.call(s, e); ok {
			return v
		}
	}
	return other(exprText(e))
}

// local reads a function local: a parameter is its name; a local stored
// once is its value; the default flow of row OB-E3 gives an environment
// read its default.
func (ev *evaluator) local(s scope, e facts.GoOutExpr) []segment {
	if s.fn == nil || e.Local < 1 || e.Local > len(s.fn.Locals) {
		return other(e.Name)
	}
	l := s.fn.Locals[e.Local-1]
	key := s.file + "#" + s.fn.Name + "#" + strconv.Itoa(e.Local)
	if l.Param || l.Addr || ev.visiting[key] {
		return other(e.Name)
	}
	ev.visiting[key] = true
	defer delete(ev.visiting, key)
	if v, ok := ev.extended(s, e, l); ok {
		return v
	}
	if arms, line, ok := branchStores(l, ev.line); ok {
		if k, chosen := ev.choice[key]; chosen {
			ev.evaluated = true
			return ev.eval(s, l.Values[1+k])
		}
		if ev.found == nil {
			ev.found = &branchLocal{key: key, arms: arms, line: line}
		}
		return other(e.Name)
	}
	switch {
	case len(l.Values) == 1:
		ev.evaluated = true
		return ev.eval(s, l.Values[0])
	case len(l.Values) == 2 && l.HasDefault && l.DefaultLine < ev.line:
		v := ev.eval(s, l.Values[0])
		if len(v) == 1 && v[0].Kind == SegEnv && !v[0].HasDef {
			ev.evaluated = true
			v[0].Def, v[0].HasDef = l.Default, true
			return v
		}
	}
	return other(e.Name)
}

// maxArms bounds the alternatives of one branch statement.
const maxArms = 8

// branchStores reports a local stored by its declaration and then once
// directly in every arm of one exhaustive branch statement, in arm order,
// read after the statement ends (line is the read's line): it holds
// exactly one arm's value there. It returns the arm count and the
// statement's line.
func branchStores(l facts.GoOutLocalVar, line int) (int, int, bool) {
	if len(l.Values) < 3 || l.Values[0].Arm != nil {
		return 0, 0, false
	}
	first := l.Values[1].Arm
	if first == nil || first.Arms != len(l.Values)-1 || first.Arms > maxArms || line <= first.End {
		return 0, 0, false
	}
	for i, v := range l.Values[1:] {
		if v.Arm == nil || v.Arm.Line != first.Line || v.Arm.Arm != i+1 {
			return 0, 0, false
		}
	}
	return first.Arms, first.Line, true
}

// packageValue reads a package-level name of file's package: a string
// constant (the Consts of every file of the package), or a var whose
// initializer is its only value (no file of the package stores to it, and
// every file of the package was read and carries the outbound payload, so
// that every store is known).
func (ev *evaluator) packageValue(file, name string) ([]segment, bool) {
	if ev.l.binding(file, name) != "" {
		return nil, false
	}
	pkg := ev.l.packageOf(file)
	if pkg == nil {
		return nil, false
	}
	if v, ok := ev.constIn(pkg.dir, name); ok {
		return v, true
	}
	if !pkg.allOutbound || pkg.unread || pkg.stores[name] {
		return nil, false
	}
	var found *facts.GoOutVar
	var foundFile string
	for _, f := range pkg.files {
		o := ev.l.files[f].Go.Outbound
		if ev.l.files[f].Go.Rejected || ev.l.files[f].Go.LoneCR {
			return nil, false
		}
		for i := range o.Vars {
			if o.Vars[i].Name == name {
				if found != nil {
					return nil, false
				}
				found, foundFile = &o.Vars[i], f
			}
		}
	}
	key := "var#" + pkg.dir + "#" + name
	if found == nil || found.Value == nil || ev.visiting[key] {
		return nil, false
	}
	ev.visiting[key] = true
	defer delete(ev.visiting, key)
	ev.evaluated = true
	return ev.eval(scope{file: foundFile}, *found.Value), true
}

// constIn reads a string constant of the package in dir.
func (ev *evaluator) constIn(dir, name string) ([]segment, bool) {
	pkg := ev.l.packageAt(dir)
	if pkg == nil {
		return nil, false
	}
	var found *facts.GoConst
	var foundFile string
	for _, f := range pkg.files {
		g := ev.l.files[f].Go
		if g == nil || g.Rejected || g.LoneCR {
			return nil, false
		}
		for i := range g.Consts {
			if g.Consts[i].Name == name {
				if found != nil {
					return nil, false
				}
				found, foundFile = &g.Consts[i], f
			}
		}
	}
	key := "const#" + dir + "#" + name
	if found == nil || ev.visiting[key] {
		return nil, false
	}
	ev.visiting[key] = true
	defer delete(ev.visiting, key)
	v, ok := ev.constExpr(foundFile, found.Value)
	if ok {
		ev.constant = true
	}
	return v, ok
}

// constExpr reads a constant's string-shaped value (GoExpr).
func (ev *evaluator) constExpr(file string, e facts.GoExpr) ([]segment, bool) {
	ev.steps++
	if ev.steps > maxEvalSteps {
		return nil, false
	}
	switch e.Kind {
	case facts.GoString:
		return []segment{{Kind: SegLiteral, Text: e.Value}}, true
	case facts.GoIdentifier:
		return ev.packageConst(file, e.Name)
	case facts.GoSelector:
		if e.Object != nil && e.Object.Kind == facts.GoIdentifier {
			if dir, ok := ev.l.moduleBinding(file, e.Object.Name); ok {
				return ev.constIn(dir, e.Name)
			}
		}
	case facts.GoBinary:
		if e.Value == "+" && e.Left != nil && e.Right != nil {
			left, ok := ev.constExpr(file, *e.Left)
			if !ok {
				return nil, false
			}
			right, ok := ev.constExpr(file, *e.Right)
			return append(left, right...), ok
		}
	}
	return nil, false
}

func (ev *evaluator) packageConst(file, name string) ([]segment, bool) {
	pkg := ev.l.packageOf(file)
	if pkg == nil || ev.l.binding(file, name) != "" {
		return nil, false
	}
	return ev.constIn(pkg.dir, name)
}

// call reads the calls of row OB-GO4 and OB-E3: os.Getenv, the value of
// os.LookupEnv, fmt.Sprintf with a literal format and url.JoinPath.
func (ev *evaluator) call(s scope, e facts.GoOutExpr) ([]segment, bool) {
	pkgPath, name := ev.l.packageFunc(s.file, e)
	switch {
	case pkgPath == "os" && name == "Getenv" && e.Result == 0 && len(e.Args) == 1:
		if key, ok := ev.literal(s, e.Args[0]); ok {
			return []segment{{Kind: SegEnv, Env: key, Form: outbound.EnvGoGetenv}}, true
		}
	case pkgPath == "os" && name == "LookupEnv" && e.Result == 0 && len(e.Args) == 1:
		if key, ok := ev.literal(s, e.Args[0]); ok {
			return []segment{{Kind: SegEnv, Env: key, Form: outbound.EnvGoLookupEnv}}, true
		}
	case pkgPath == "fmt" && name == "Sprintf" && e.Result == 0 && len(e.Args) >= 1 && !e.Ellipsis:
		return ev.sprintf(s, e)
	case pkgPath == "net/url" && name == "JoinPath" && e.Result == 0 && len(e.Args) >= 1 && !e.Ellipsis:
		return ev.joinPath(s, e)
	case e.X != nil && e.X.Kind == facts.GoOutSelect && e.X.Name == "String" && e.X.X != nil && e.Result == 0 && len(e.Args) == 0:
		return ev.urlString(s, *e.X.X)
	}
	return nil, false
}

// literal reads a string literal, or a name whose value is one.
func (ev *evaluator) literal(s scope, e facts.GoOutExpr) (string, bool) {
	v := ev.eval(s, e)
	if len(v) == 1 && v[0].Kind == SegLiteral {
		return v[0].Text, true
	}
	return "", false
}

// sprintf reads fmt.Sprintf with a literal format whose verbs are only
// %s, %v and %d (row OB-GO4): %s and %v give their argument's value, %d a
// hole, %% a percent sign. Any other verb, flag, width, precision or
// argument index, or an argument count that does not match, reads
// nothing.
func (ev *evaluator) sprintf(s scope, e facts.GoOutExpr) ([]segment, bool) {
	format, ok := ev.literal(s, e.Args[0])
	if !ok {
		return nil, false
	}
	args := e.Args[1:]
	var out []segment
	lit := ""
	next := 0
	for i := 0; i < len(format); i++ {
		c := format[i]
		if c != '%' {
			lit += string(c)
			continue
		}
		if i+1 >= len(format) {
			return nil, false
		}
		i++
		verb := format[i]
		if verb == '%' {
			lit += "%"
			continue
		}
		if verb != 's' && verb != 'v' && verb != 'd' || next >= len(args) {
			return nil, false
		}
		if lit != "" {
			out = append(out, segment{Kind: SegLiteral, Text: lit})
			lit = ""
		}
		if verb == 'd' {
			out = append(out, segment{Kind: SegHole, Text: exprText(args[next])})
		} else {
			v := ev.eval(s, args[next])
			if len(v) == 1 && v[0].Kind == SegOther && args[next].Kind == facts.GoOutInt {
				return nil, false
			}
			out = append(out, v...)
		}
		next++
	}
	if next != len(args) {
		return nil, false
	}
	if lit != "" {
		out = append(out, segment{Kind: SegLiteral, Text: lit})
	}
	ev.evaluated, ev.sprinted = true, true
	return out, true
}

// joinPath reads url.JoinPath(base, elem...) (net/url semantics, checked
// by TestJoinPathOracle): with a literal base the standard library itself
// joins (holes stand in as placeholders); with a base the evaluator does
// not give (an environment read or another expression), the elements are
// joined as JoinPath joins them below the base's path, which is refused
// when an element holds a "." or ".." segment that could climb into it.
func (ev *evaluator) joinPath(s scope, e facts.GoOutExpr) ([]segment, bool) {
	base := ev.eval(s, e.Args[0])
	var parts [][]segment
	for _, a := range e.Args[1:] {
		parts = append(parts, ev.eval(s, a))
	}
	return ev.join(base, parts)
}

// join joins evaluated elements below an evaluated base as net/url's
// JoinPath does (url.JoinPath and (*URL).JoinPath share the join: the
// function parses its base and calls the method).
func (ev *evaluator) join(base []segment, parts [][]segment) ([]segment, bool) {
	var elems []string
	var holes []segment
	for _, part := range parts {
		var b strings.Builder
		for _, seg := range part {
			switch seg.Kind {
			case SegLiteral:
				b.WriteString(seg.Text)
			default:
				b.WriteString(placeholder(len(holes)))
				holes = append(holes, segment{Kind: SegHole, Text: seg.Text})
			}
		}
		elems = append(elems, b.String())
	}
	ev.evaluated, ev.joined = true, true
	if len(base) == 1 && base[0].Kind == SegLiteral {
		joined, err := url.JoinPath(base[0].Text, elems...)
		if err != nil {
			return nil, false
		}
		return restoreHoles(joined, holes), true
	}
	if len(base) != 1 || base[0].Kind != SegEnv && base[0].Kind != SegOther {
		return nil, false
	}
	for _, el := range elems {
		for _, part := range strings.Split(el, "/") {
			if part == "." || part == ".." {
				return nil, false
			}
		}
	}
	p := path.Join(append([]string{"/"}, elems...)...)
	if len(elems) > 0 && strings.HasSuffix(elems[len(elems)-1], "/") && !strings.HasSuffix(p, "/") {
		p += "/"
	}
	if strings.Contains(p, "%") || (&url.URL{Path: p}).EscapedPath() != p {
		// A path net/url escapes (a space, `?`, `#`) or unescapes (`%`)
		// before sending it: the joined text is not the path sent
		// (T126, the net/url oracle of row OB-GO5).
		return nil, false
	}
	if len(elems) == 0 || p == "/" {
		return base, true
	}
	return append(base, restoreHoles(p, holes)...), true
}

// placeholder is the stand-in of hole i in a joined path: letters only, so
// that the standard library's escaping leaves it as it is.
func placeholder(i int) string { return "gvholeq" + strings.Repeat("x", i) + "q" }

// restoreHoles splits a joined string back into literals and holes.
func restoreHoles(s string, holes []segment) []segment {
	var out []segment
	for {
		best, at := -1, -1
		for i := range holes {
			if j := strings.Index(s, placeholder(i)); j >= 0 && (at < 0 || j < at || j == at && len(placeholder(i)) > len(placeholder(best))) {
				best, at = i, j
			}
		}
		if best < 0 {
			if s != "" {
				out = append(out, segment{Kind: SegLiteral, Text: s})
			}
			return out
		}
		if at > 0 {
			out = append(out, segment{Kind: SegLiteral, Text: s[:at]})
		}
		out = append(out, holes[best])
		s = s[at+len(placeholder(best)):]
	}
}

// exprText spells a reduced expression for base_expression and messages.
func exprText(e facts.GoOutExpr) string {
	switch e.Kind {
	case facts.GoOutString:
		return strconv.Quote(e.Value)
	case facts.GoOutInt:
		return e.Value
	case facts.GoOutLocal, facts.GoOutFree:
		return e.Name
	case facts.GoOutSelect:
		if e.X != nil {
			return exprText(*e.X) + "." + e.Name
		}
	case facts.GoOutCall:
		var args []string
		for _, a := range e.Args {
			args = append(args, exprText(a))
		}
		callee := ""
		if e.X != nil {
			callee = exprText(*e.X)
		}
		suffix := ""
		if e.Ellipsis {
			suffix = "..."
		}
		return callee + "(" + strings.Join(args, ",") + suffix + ")"
	case facts.GoOutAdd:
		if e.Left != nil && e.Right != nil {
			return exprText(*e.Left) + "+" + exprText(*e.Right)
		}
	case facts.GoOutAddr:
		if e.X != nil {
			return "&" + exprText(*e.X)
		}
	case facts.GoOutStar:
		if e.X != nil {
			return "*" + exprText(*e.X)
		}
	case facts.GoOutComposite:
		if e.X != nil {
			return exprText(*e.X) + "{...}"
		}
	case facts.GoOutFuncLit:
		return "func(...){...}"
	}
	if e.Text != "" {
		return e.Text
	}
	return "..."
}
