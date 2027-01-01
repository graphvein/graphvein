package effectrpc

import (
	"slices"
	"sort"
	"strings"

	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Tools of Effect's tool library that an MCP server offers (ADR 0153, rows
// ET-1 to ET-D of docs/contract/claims/entry-effect.md).

const (
	onTool    = "ai.Tool."
	onToolkit = "ai.Toolkit."
	onServer  = "ai.McpServer."
	// enabledWhen says to which clients a tool is offered.
	enabledWhen = "ai.McpSchema.EnabledWhen"
)

type tool struct {
	name                  string
	file                  string
	site                  facts.ClientCall
	readOnly, destructive *bool
	// nested marks Effect 3.
	nested bool
	// filtered marks a tool that the code offers to some clients only.
	filtered bool
}

func (t *tool) key() string { return siteOf(t.file, t.site.Expression) }

// toolkit is a set of tools; open marks a part that is not read.
type toolkit struct {
	tools []*tool
	open  bool
}

func (t *toolkit) value() value { return value{kind: toolkitValue, toolkit: t} }

// aiCall reads a call of a function of the tool modules.
func (l *linker) aiCall(v value, file string, scope int, e facts.RouteExpr) (value, bool) {
	args := e.Args
	switch v.name {
	case onTool + "make":
		name, _, ok := l.first(file, scope, args)
		site := l.index(file).ending[end(e)]
		if !ok || name == "" || site == nil {
			return value{}, true
		}
		return value{kind: toolValue, tool: &tool{name: name, file: file, site: *site, nested: v.nested}}, true
	case onToolkit + "make":
		kit := &toolkit{}
		for _, a := range args {
			l.addTools(kit, file, scope, a, 0)
		}
		return kit.value(), true
	case onToolkit + "merge":
		kit := &toolkit{}
		for _, a := range args {
			if m := l.eval(file, scope, a); m.kind == toolkitValue {
				for _, t := range m.toolkit.tools {
					kit.add(t)
				}
				kit.open = kit.open || m.toolkit.open
			} else {
				kit.open = true
			}
		}
		return kit.value(), true
	}
	return value{}, false
}

// add puts a tool in a kit; of two with one name the last counts.
func (k *toolkit) add(t *tool) {
	for i := range k.tools {
		if k.tools[i].name == t.name {
			k.tools[i] = t
			return
		}
	}
	k.tools = append(k.tools, t)
}

func (l *linker) addTools(kit *toolkit, file string, scope int, a facts.RouteExpr, depth int) {
	if spread, ok := spreadOf(a); ok && depth < 4 {
		list, at, in := spread, file, scope
		if list.Kind == "identifier" {
			var ok bool
			if at, in, list, ok = l.listOf(file, scope, list); !ok {
				kit.open = true
				return
			}
		}
		elements, ok := l.index(at).effect.Arrays[list.Offset]
		if !ok {
			kit.open = true
			return
		}
		for _, x := range elements {
			l.addTools(kit, at, in, x, depth+1)
		}
		return
	}
	if v := l.eval(file, scope, a); v.kind == toolValue {
		kit.add(v.tool)
	} else {
		kit.open = true
	}
}

// toolStep reads a method of a tool or a toolkit.
func (l *linker) toolStep(on value, name, file string, scope int, e facts.RouteExpr) value {
	if on.kind == toolkitValue {
		if name == "annotate" && len(e.Args) == 2 && l.eval(file, scope, e.Args[0]).name == enabledWhen {
			kit := &toolkit{open: on.toolkit.open}
			for _, t := range on.toolkit.tools {
				x := *t
				x.filtered = true
				kit.tools = append(kit.tools, &x)
			}
			return kit.value()
		}
		if name == "annotate" || name == "annotateMerge" {
			return on
		}
		return value{}
	}
	t := *on.tool
	switch name {
	case "annotate":
		if len(e.Args) != 2 {
			return value{}
		}
		var known *bool
		if k := e.Args[1].Kind; k == "true" || k == "false" {
			b := k == "true"
			known = &b
		}
		switch l.eval(file, scope, e.Args[0]).name {
		case onTool + "Readonly":
			t.readOnly = known
		case onTool + "Destructive":
			t.destructive = known
		case enabledWhen:
			t.filtered = true
		}
	case "annotateMerge", "annotateContext":
		// The hints in it are not read.
		t.readOnly, t.destructive = nil, nil
	case "setParameters", "setSuccess", "setFailure", "addDependency", "addRequirement":
	default:
		return value{}
	}
	return value{kind: toolValue, tool: &t}
}

// toolHandler is what runs a tool.
type toolHandler struct{ kind, identity string }

// Tools reads the tools that the MCP servers of a repository offer, and counts
// those that no server was found for.
func Tools(in Input) ([]entrypoint.EffectTool, []entrypoint.EffectUnlisted) {
	paths := facts.Paths(in.TypeScript)
	if !importsPart(in.TypeScript, paths, "ai") {
		return nil, nil
	}
	l := newLinker(in)
	l.http = true
	// registrars are the parameters of functions that end in a registration;
	// the value says that they go through a function that is not followed.
	registrars := map[string]bool{}
	type served struct {
		kit      *toolkit
		steps    bool
		optional bool
	}
	place := l.emptyReach()
	// hides says that a server leaves tools out of its list for some callers.
	hides := false
	var kits []served
	seen := map[string]bool{}
	handlers := map[string][]toolHandler{}
	var made []*tool
	counts := map[string]int{}
	for round := range 4 {
		more := false
		for _, file := range paths {
			if !l.takesPart(file) {
				continue
			}
			test := l.test(file)
			// taken records what a registration gets: a toolkit, a parameter, or
			// the result of a function that gets one of them (steps).
			var at0 *facts.ClientCall
			var taken func(at string, scope int, a facts.RouteExpr, steps bool)
			taken = func(at string, scope int, a facts.RouteExpr, steps bool) {
				if a.Kind == "as_expression" || a.Kind == "satisfies_expression" {
					if inner, ok := l.unwrap(at, a); ok {
						a = inner
					}
				}
				switch v := l.eval(at, scope, a); {
				case v.kind == toolkitValue && (len(v.toolkit.tools) > 0 || a.Kind != "call_expression" || len(a.Args) == 0 || steps):
					if key := siteOf(at, a); !test && !seen[key] {
						seen[key] = true
						kits = append(kits, served{v.toolkit, steps, place.optional(file, at0)})
					}
				case v.kind == passedIn:
					if old, known := registrars[v.http.root]; !known || steps && !old {
						registrars[v.http.root], more = steps, true
					}
				case a.Kind == "call_expression" && len(a.Args) > 0 && !steps:
					taken(at, scope, a.Args[0], true)
				}
			}
			r := l.in.TypeScript[file].Routes
			for i := range r.Clients {
				c := &r.Clients[i]
				e := c.Expression
				if e.Kind != "call_expression" || e.Object == nil || len(e.Args) == 0 {
					continue
				}
				callee := *e.Object
				f := l.eval(file, c.Scope, callee)
				at0 = c
				hides = hides || !test && f.kind == external && f.name == onServer+"visibility"
				switch {
				case f.kind == external && (f.name == onServer+"toolkit" || f.name == onServer+"registerToolkit"):
					taken(file, c.Scope, e.Args[0], false)
				case f.kind == function:
					params := l.index(f.fn.file).signatures[f.fn.scope].params
					for n, a := range e.Args {
						if n >= len(params) || params[n].Name == "" || params[n].Rest {
							continue
						}
						if steps, known := registrars[parameterKey(f.fn.file, f.fn.scope, params[n].Name)]; known {
							taken(file, c.Scope, a, steps)
						}
					}
				case round == 0 && f.kind == external && f.name == onTool+"make" && !test:
					if v := l.eval(file, c.Scope, e); v.kind == toolValue {
						made = append(made, v.tool)
					} else {
						// Its name is not read.
						tag("ET-D")
						counts[file]++
					}
				case round == 0 && f.kind == method && f.name == "toLayer" && f.inner != nil && f.inner.kind == toolkitValue && !test:
					l.toolHandlers(f.inner.toolkit, file, c.Scope, e.Args[0], handlers)
				}
			}
		}
		if !more {
			break
		}
	}
	var out []entrypoint.EffectTool
	listed := map[string]bool{}
	for _, k := range kits {
		for _, t := range k.kit.tools {
			if listed[t.key()] {
				continue
			}
			listed[t.key()] = true
			tag("ET-1")
			n := entrypoint.EffectTool{File: t.file, Owner: t.site.Owner, OwnerName: t.site.OwnerName, Span: t.site.Span, Hash: t.site.Hash, Name: t.name,
				ReadOnly: t.readOnly, Destructive: t.destructive, Steps: k.steps, Release: "4", Filtered: t.filtered || hides, Conditional: k.optional}
			if t.nested {
				n.Release = "3"
			}
			if h := handlers[t.key()]; len(h) == 1 {
				tag("ET-2")
				n.Handler, n.Identity = h[0].kind, h[0].identity
			}
			if k.steps {
				tag("ET-3")
			}
			out = append(out, n)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Span.StartLine < b.Span.StartLine || a.Span.StartLine == b.Span.StartLine && a.Span.StartColumn < b.Span.StartColumn
	})
	for _, t := range made {
		if !listed[t.key()] {
			tag("ET-D")
			counts[t.file]++
		}
	}
	var unlisted []entrypoint.EffectUnlisted
	for _, file := range paths {
		if counts[file] > 0 {
			unlisted = append(unlisted, entrypoint.EffectUnlisted{File: file, Count: counts[file]})
		}
	}
	return out, unlisted
}

// toolHandlers reads <toolkit>.toLayer(H) with H an object, also behind
// Effect.succeed or Effect.gen (row ET-2).
func (l *linker) toolHandlers(kit *toolkit, file string, scope int, e facts.RouteExpr, out map[string][]toolHandler) {
	v := l.eval(file, scope, e)
	if inner := l.gives(v); inner.kind != unknown {
		v = inner
	}
	if v.kind == service && len(e.Args) == 0 {
		return
	}
	if v.kind != object {
		return
	}
	entries := l.index(v.file).effect.Objects[v.expr.Offset]
	if slices.ContainsFunc(entries, func(x facts.EffectEntry) bool { return x.Spread || x.Computed != nil }) {
		return
	}
	for _, x := range entries {
		for _, t := range kit.tools {
			if t.name != x.Key {
				continue
			}
			h := toolHandler{kind: handlerInline}
			if x.Value.Kind != "method_definition" {
				h.kind, h.identity = l.commandHandler(v.file, v.scope, x.Value)
			}
			if !slices.Contains(out[t.key()], h) {
				out[t.key()] = append(out[t.key()], h)
			}
		}
	}
}

func aiName(name string) bool { return strings.HasPrefix(name, "ai.") }
