package routes

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// An object of better-auth that a program keeps in a global variable (row
// LC-45 of docs/contract/claims/login-checks.md).

// tsKeptObjects are the calls of the closed list whose object is read through
// a global variable.
var tsKeptObjects = []string{tsExternal + "better-auth#betterAuth()"}

// global is the value of an expression that reads a member of globalThis. It
// is known when one place of the repository sets that member, to an object of
// the closed list, and no code may set it otherwise.
func (h *tsLogin) global(file string, scope int, d facts.RouteExpr) logincheck.Value {
	path := h.globalPath(file, scope, d, 0)
	if len(path) == 0 {
		return logincheck.Value{}
	}
	at, w, ok := h.l.globalWriter(path[0])
	if !ok || w.X == nil {
		return logincheck.Value{}
	}
	made := h.value(at, 0, *w.X, 0)
	if len(made) == 0 || !slices.Contains(tsKeptObjects, made[0].S) || slices.ContainsFunc(made, func(v logincheck.Value) bool { return v.S != made[0].S }) {
		return logincheck.Value{}
	}
	v := logincheck.Value{S: made[0].S}
	module, name, _ := strings.Cut(v.S, "#")
	v.S = strings.Join(append([]string{module + tsKept + logincheck.GlobalObject(path[0], at, w.Line) + "#" + name}, path[1:]...), ".")
	return v
}

// globalPath are the members of globalThis that an expression reads.
func (h *tsLogin) globalPath(file string, scope int, d facts.RouteExpr, depth int) []string {
	uses := &facts.LoginGlobals{}
	if s := h.l.r.files[file].Login; s != nil && s.Globals != nil {
		uses = s.Globals
	}
	// top reports a name that no inner scope declares again.
	top := func(name string) bool {
		_, at, own := h.l.r.binding(file, scope, name)
		return !own || at == 0
	}
	switch d.Kind {
	case "identifier":
		if !top(d.Name) {
			return nil
		}
		return uses.Read[d.Name]
	case "member_expression":
		if d.Object == nil {
			return nil
		}
		if o := d.Object; o.Kind == "identifier" {
			if top(o.Name) && slices.Contains(uses.Alias, o.Name) {
				return []string{d.Name}
			}
			if _, _, own := h.l.r.binding(file, scope, o.Name); !own && (o.Name == "globalThis" || o.Name == "global") {
				return []string{d.Name}
			}
		}
		p := h.globalPath(file, scope, *d.Object, depth+1)
		if len(p) == 0 && depth < 4 {
			// The object may be a constant of another file.
			f, s, o := h.l.derefAll(file, scope, *d.Object, 0)
			if f != file || o.Kind != d.Object.Kind || o.Name != d.Object.Name {
				p = h.globalPath(f, s, o, depth+1)
			}
		}
		if len(p) > 0 {
			return append(slices.Clone(p), d.Name)
		}
	}
	return nil
}

// globalWriter is the one place that sets a member of globalThis; ok is false
// without one, with several, and when some code may set any member.
func (l *shapeLinker) globalWriter(name string) (file string, w facts.LoginGlobalWrite, ok bool) {
	if l.globals == nil {
		l.globals = map[string][]globalPlace{}
		for f, data := range l.r.files {
			if data.Login == nil || data.Login.Globals == nil {
				continue
			}
			for _, w := range data.Login.Globals.Written {
				l.globals[w.Name] = append(l.globals[w.Name], globalPlace{f, w})
			}
		}
	}
	if len(l.globals[""]) > 0 || len(l.globals[name]) != 1 {
		return "", w, false
	}
	p := l.globals[name][0]
	return p.file, p.write, true
}

type globalPlace struct {
	file  string
	write facts.LoginGlobalWrite
}
