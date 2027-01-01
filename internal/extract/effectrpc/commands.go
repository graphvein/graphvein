package effectrpc

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Commands of Effect's command line library (ADR 0153, rows EC-1 to EC-D of
// docs/extract/effect-commands.md). They are read here, where the values of a
// program can be followed, and claimed by the entry point pass.

const onCommand = "cli.Command."

// command is a command value; every step makes a new one.
type command struct {
	name string
	file string
	site facts.ClientCall
	// handler is what runs, "" for none; its kind is one of the words of
	// Command.Handler.
	handler, identity string
	aliases           []string
	hidden            bool
	subs              []child
	// open marks a list of subcommands that is not read to its end; unknown a
	// step that is not a function of the library.
	open, unknown bool
	// replaced marks a handler that is set after the subcommands: it runs for
	// them, too.
	replaced bool
	nested   bool
}

type child struct {
	command     *command
	conditional bool
}

func (c *command) value() value { return value{kind: commandValue, command: c} }

// unknownStep is the command after a function that is not followed (row EC-5).
func (c *command) unknownStep() value {
	tag("EC-5")
	out := *c
	out.unknown = true
	return out.value()
}

// commandKeepers are the functions of Command that leave the name, the
// subcommands and the handler alone.
var commandKeepers = names(`withDescription withShortDescription withSharedFlags withGlobalFlags annotate annotateMerge withExamples provide provideSync provideEffect provideEffectDiscard transformHandler`)

// commandLibrary reads a call of a function of Command.
func (l *linker) commandLibrary(v value, file string, scope int, e facts.RouteExpr) value {
	name, args := strings.TrimPrefix(v.name, onCommand), e.Args
	if (name == "make" || name == "prompt") && len(args) > 0 {
		text, _, ok := l.constant(file, scope, args[0])
		site := l.index(file).ending[end(e)]
		if !ok || text == "" || site == nil {
			return value{}
		}
		tag("EC-1")
		c := &command{name: text, file: file, site: *site, nested: v.nested}
		if len(args) > 2 {
			c.handler, c.identity = l.commandHandler(file, scope, args[2])
		}
		return c.value()
	}
	s := &step{name: v.name, file: file, scope: scope, args: args, nested: v.nested}
	if len(args) > 0 {
		if on := l.eval(file, scope, args[0]); on.kind == commandValue {
			s.args = args[1:]
			return l.applied(s, on)
		}
	}
	return value{kind: httpStep, step: s}
}

// commandStep is what a function of Command makes of a command.
func (l *linker) commandStep(s *step, on value) value {
	if on.kind != commandValue {
		return value{}
	}
	out := *on.command
	name := strings.TrimPrefix(s.name, onCommand)
	switch {
	case commandKeepers[name]:
	case name == "unlisted" && len(s.args) == 0:
		out.hidden = true
	case name == "withHandler" && len(s.args) == 1:
		tag("EC-3")
		out.handler, out.identity = l.commandHandler(s.file, s.scope, s.args[0])
		out.replaced = len(out.subs) > 0 && !out.nested
	case name == "withAlias" && len(s.args) == 1:
		if text, _, ok := l.constant(s.file, s.scope, s.args[0]); ok {
			// A second alias takes the place of the first.
			out.aliases = []string{text}
		}
	case name == "withSubcommands" && len(s.args) == 1:
		tag("EC-2")
		// A second list takes the place of the first.
		out.subs, out.open, out.replaced = nil, false, false
		out.subs, out.open = l.commandList(s.file, s.scope, s.args[0], false, 0)
	case name == "run" || name == "runWith" || name == "wizard":
		return value{}
	default:
		return on.command.unknownStep()
	}
	return out.value()
}

// Handler kinds, in the words of the entry points.
const (
	handlerFunction = "function"
	handlerInline   = "inline"
	handlerUnproven = "unproven"
)

// commandHandler reads the function that runs a command (row EC-3).
func (l *linker) commandHandler(file string, scope int, e facts.RouteExpr) (kind, identity string) {
	if isFunction(e) {
		return handlerInline, ""
	}
	switch v := l.eval(file, scope, e); v.kind {
	case function:
		if v.fn.name != "" {
			if id := l.named(v.fn.file, v.fn.name, ""); strings.HasPrefix(id, "function:") {
				return handlerFunction, id
			}
		}
		if e.Kind == "call_expression" {
			return handlerInline, ""
		}
	}
	return handlerUnproven, ""
}

// commandList reads a list of commands: its elements in order, also groups of
// them, spreads of other lists and a choice; open is true when a part is not
// read (row EC-2).
func (l *linker) commandList(file string, scope int, e facts.RouteExpr, conditional bool, depth int) (out []child, open bool) {
	if depth > 6 {
		return nil, true
	}
	switch e.Kind {
	case "array":
		elements, ok := l.index(file).effect.Arrays[e.Offset]
		if !ok {
			return nil, true
		}
		for _, x := range elements {
			more, unread := l.commandElement(file, scope, x, conditional, depth)
			out, open = append(out, more...), open || unread
		}
		return out, open
	case "identifier":
		if at, in, value, ok := l.listOf(file, scope, e); ok {
			return l.commandList(at, in, value, conditional, depth+1)
		}
	case "as_expression", "satisfies_expression":
		// The list starts where the expression starts.
		if _, ok := l.index(file).effect.Arrays[e.Offset]; ok {
			return l.commandList(file, scope, facts.RouteExpr{Kind: "array", Offset: e.Offset}, conditional, depth+1)
		}
	case "call_expression":
		// sorted([a, b], on): the elements that are given, and whatever the
		// function makes of them.
		if c := l.index(file).ending[end(e)]; c != nil && len(c.Expression.Args) > 0 && c.Expression.Args[0].Kind == "array" {
			out, _ := l.commandList(file, scope, c.Expression.Args[0], conditional, depth+1)
			for i := range out {
				if x := out[i].command.unknownStep(); x.kind == commandValue {
					out[i].command = x.command
				}
			}
			return out, true
		}
	case "ternary_expression":
		if arms := l.arms(file, e); len(arms) == 2 {
			a, x := l.commandList(file, scope, arms[0], true, depth+1)
			b, y := l.commandList(file, scope, arms[1], true, depth+1)
			return append(a, b...), x || y
		}
	}
	return nil, true
}

// arms are the two values a conditional expression picks from.
func (l *linker) arms(file string, e facts.RouteExpr) []facts.RouteExpr {
	if arms := l.index(file).effect.Choices[e.Offset]; len(arms) == 2 {
		return arms
	}
	return e.Args
}

// listOf follows a name to the constant that holds a list.
func (l *linker) listOf(file string, scope int, e facts.RouteExpr) (string, int, facts.RouteExpr, bool) {
	b, at, ok := l.lexical(file, scope, e.Name)
	if !ok || b.Mutable {
		return "", 0, facts.RouteExpr{}, false
	}
	if b.Module != "" {
		x := l.in.Modules.ImportBinding(file, b.Module, b.Export, "")
		if x.File == "" || x.External || x.Ambiguous || x.Namespace {
			return "", 0, facts.RouteExpr{}, false
		}
		file, at = x.File, 0
		if b, _, ok = l.lexical(file, 0, x.Name); !ok || b.Mutable || b.Module != "" {
			return "", 0, facts.RouteExpr{}, false
		}
	}
	return file, at, b.Value, b.Value.Kind != "" && b.Value.Kind != "parameter" && b.Value.Kind != "function"
}

func (l *linker) commandElement(file string, scope int, x facts.RouteExpr, conditional bool, depth int) ([]child, bool) {
	switch x.Kind {
	case "spread_element":
		if list, ok := spreadOf(x); ok {
			return l.commandList(file, scope, list, conditional, depth+1)
		}
		return nil, true
	case "object":
		// { group: "...", commands: [...] }
		if list, ok := x.Properties()["commands"]; ok && !x.Spread() {
			return l.commandList(file, scope, list, conditional, depth+1)
		}
		return nil, true
	case "ternary_expression":
		if arms := l.arms(file, x); len(arms) == 2 {
			a, m := l.commandElement(file, scope, arms[0], true, depth+1)
			b, n := l.commandElement(file, scope, arms[1], true, depth+1)
			return append(a, b...), m || n
		}
		return nil, true
	}
	if v := l.eval(file, scope, x); v.kind == commandValue {
		return []child{{v.command, conditional}}, false
	}
	return nil, true
}

var lazyCommand = regexp.MustCompile(`import\(\s*["']([^"']+)["']\s*\)\s*\.then\(\s*\(?\s*(\w+)\s*\)?\s*=>\s*(\w+)\.(\w+)\s*,?\s*\)`)

// Commands reads the command lines of a repository: every command below a
// command that production code runs, parents first.
func Commands(in Input) ([]entrypoint.EffectCommand, []entrypoint.EffectUnlisted) {
	paths := facts.Paths(in.TypeScript)
	if !importsPart(in.TypeScript, paths, "cli") {
		return nil, nil
	}
	l := newLinker(in)
	l.http = true
	var roots, made []*command
	counts := map[string]*entrypoint.EffectUnlisted{}
	// tops are the commands with subcommands as far as their pipes were read,
	// below what stands below another one. runners are the parameters that a
	// function runs; given says that a call of one gives a command not read.
	tops, below := map[string]*command{}, map[string]bool{}
	runners, given := map[string]bool{}, false
	seen := map[string]bool{}
	for _, file := range paths {
		if !l.takesPart(file) {
			continue
		}
		r := l.in.TypeScript[file].Routes
		for i := range r.Clients {
			c := &r.Clients[i]
			e := c.Expression
			if e.Kind != "call_expression" || e.Object == nil {
				continue
			}
			if !l.test(file) && named(*e.Object, "pipe", "withSubcommands") {
				if v := l.eval(file, c.Scope, e); v.kind == commandValue && (len(v.command.subs) > 0 || v.command.open) {
					tops[v.command.key()] = v.command
					for _, s := range v.command.subs {
						below[s.command.key()] = true
					}
				}
			}
			if !named(*e.Object, "run", "runWith", "make", "prompt") {
				continue
			}
			v := l.eval(file, c.Scope, *e.Object)
			if v.kind != external {
				continue
			}
			switch strings.TrimPrefix(v.name, onCommand) {
			case "make", "prompt":
				if l.test(file) {
					continue
				}
				if m := l.eval(file, c.Scope, e); m.kind == commandValue {
					made = append(made, m.command)
				} else {
					// Its name is not read.
					tag("EC-D")
					counts[file] = &entrypoint.EffectUnlisted{File: file, Count: 1 + counted(counts[file])}
				}
			case "run", "runWith":
				if l.test(file) {
					continue
				}
				run := l.commandRun(file, c, e)
				if run == nil {
					if key := l.commandParameter(file, c, e); key != "" {
						runners[key] = true
					}
					continue
				}
				if key := run.key(); !seen[key] {
					seen[key] = true
					roots = append(roots, run)
				}
			}
		}
	}
	for range 4 {
		more := false
		for _, file := range paths {
			if len(runners) == 0 || !l.takesPart(file) && !l.importsRunner(file, runners) || l.test(file) {
				continue
			}
			for i := range l.in.TypeScript[file].Routes.Clients {
				c := &l.in.TypeScript[file].Routes.Clients[i]
				e := c.Expression
				if e.Kind != "call_expression" || e.Object == nil || len(e.Args) == 0 || !named(*e.Object) {
					continue
				}
				f := l.eval(file, c.Scope, *e.Object)
				if f.kind != function {
					continue
				}
				params := l.index(f.fn.file).signatures[f.fn.scope].params
				for n, a := range e.Args {
					if n >= len(params) || params[n].Name == "" || !runners[parameterKey(f.fn.file, f.fn.scope, params[n].Name)] {
						continue
					}
					switch v := l.eval(file, c.Scope, a); {
					case v.kind == commandValue:
						if key := v.command.key(); !seen[key] {
							seen[key] = true
							roots = append(roots, v.command)
						}
					case v.kind == passedIn:
						if !runners[v.http.root] {
							runners[v.http.root], more = true, true
						}
					default:
						given = true
					}
				}
			}
		}
		if !more {
			break
		}
	}
	assumed := map[string]bool{}
	if given && len(roots) == 0 {
		if top := onlyTop(tops, below); top != nil {
			tag("EC-6")
			assumed[top.key()] = true
			roots = append(roots, top)
		}
	}
	sort.SliceStable(roots, func(i, j int) bool { return roots[i].key() < roots[j].key() })
	var out []entrypoint.EffectCommand
	listed := map[string]bool{}
	var emit func(program string, path []string, c *command, parent int, conditional, adopted, replaced bool, above []string)
	emit = func(program string, path []string, c *command, parent int, conditional, adopted, replaced bool, above []string) {
		if slices.Contains(above, c.key()) || len(path) > 12 || len(out) > 5000 {
			return
		}
		listed[c.key()] = true
		release := "4"
		if c.nested {
			release = "3"
		}
		n := entrypoint.EffectCommand{File: c.file, Owner: c.site.Owner, OwnerName: c.site.OwnerName, Span: c.site.Span, Hash: c.site.Hash, Program: program, Path: path, Aliases: c.aliases, Hidden: c.hidden,
			Conditional: conditional, Handler: c.handler, Identity: c.identity, Steps: c.unknown, Adopted: adopted, Parent: parent, Release: release, Assumed: len(above) == 0 && assumed[c.key()] || parent >= 0 && out[parent].Assumed}
		if replaced || c.unknown && c.handler == "" {
			n.Handler, n.Identity = handlerUnproven, ""
		}
		out = append(out, n)
		at := len(out) - 1
		for _, s := range c.subs {
			// One that a later command of its name replaces has a program, too.
			listed[s.command.key()] = true
		}
		subs := lastOfName(c.subs)
		if c.open {
			for _, x := range l.adopted(c) {
				if !slices.ContainsFunc(subs, func(s child) bool { return s.command.name == x.name }) {
					tag("EC-4")
					emit(program, append(slices.Clone(path), x.name), x, at, conditional, true, c.replaced, append(above, c.key()))
				}
			}
		}
		for _, s := range subs {
			emit(program, append(slices.Clone(path), s.command.name), s.command, at, conditional || s.conditional, adopted, replaced || c.replaced, append(above, c.key()))
		}
	}
	for _, r := range roots {
		emit(r.name, nil, r, -1, false, false, false, nil)
	}
	for _, m := range made {
		if listed[m.key()] {
			continue
		}
		tag("EC-D")
		if counts[m.file] == nil {
			counts[m.file] = &entrypoint.EffectUnlisted{File: m.file}
		}
		counts[m.file].Count++
	}
	var unlisted []entrypoint.EffectUnlisted
	for _, file := range paths {
		if u := counts[file]; u != nil {
			unlisted = append(unlisted, *u)
		}
	}
	return out, unlisted
}

func counted(u *entrypoint.EffectUnlisted) int {
	if u == nil {
		return 0
	}
	return u.Count
}

// onlyTop is the command that stands below no other, when every one that does
// has the same name: the one with the most subcommands (row EC-6), which has
// those of the others, too.
func onlyTop(tops map[string]*command, below map[string]bool) *command {
	keys := make([]string, 0, len(tops))
	for key := range tops {
		if !below[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	var best *command
	for _, key := range keys {
		c := tops[key]
		if best != nil && best.name != c.name {
			return nil
		}
		if best == nil || len(c.subs) > len(best.subs) {
			best = c
		}
	}
	for _, key := range keys {
		// Another program of the same name: nothing says which one runs.
		for _, s := range tops[key].subs {
			if !slices.ContainsFunc(best.subs, func(x child) bool { return x.command.key() == s.command.key() }) {
				return nil
			}
		}
	}
	return best
}

// commandParameter is the parameter that Command.run(p, ...) runs, "" for
// anything else.
func (l *linker) commandParameter(file string, c *facts.ClientCall, e facts.RouteExpr) string {
	if len(e.Args) < 2 {
		return ""
	}
	a := e.Args[0]
	if a.Kind == "as_expression" {
		if inner, ok := l.unwrap(file, a); ok {
			a = inner
		}
	}
	if v := l.eval(file, c.Scope, a); v.kind == passedIn {
		return v.http.root
	}
	return ""
}

// importsRunner reports a file that imports the file of a runner.
func (l *linker) importsRunner(file string, runners map[string]bool) bool {
	r := l.in.TypeScript[file].Routes
	if r == nil || l.copied(file) {
		return false
	}
	for _, imp := range l.in.TypeScript[file].Imports {
		if target := l.in.Modules.Resolve(file, imp.Module); target.File != "" {
			for key := range runners {
				if strings.HasPrefix(key, "parameter "+target.File+" ") {
					return true
				}
			}
		}
	}
	return false
}

func (c *command) key() string { return siteOf(c.file, c.site.Expression) }

// lastOfName keeps the last of several commands with one name, as the library
// does; commands that a condition picks from all stay.
func lastOfName(subs []child) []child {
	var out []child
	for i, s := range subs {
		later := slices.ContainsFunc(subs[i+1:], func(x child) bool {
			return x.command.name == s.command.name && !x.conditional && !s.conditional
		})
		if !later {
			out = append(out, s)
		}
	}
	return out
}

// commandRun is the command that Command.run(C, ...), Command.runWith(C, ...)
// or C.pipe(Command.run(...)) runs (row EC-1).
func (l *linker) commandRun(file string, c *facts.ClientCall, e facts.RouteExpr) *command {
	if len(e.Args) > 1 {
		if v := l.eval(file, c.Scope, e.Args[0]); v.kind == commandValue {
			return v.command
		}
		return nil
	}
	if p, ok := l.index(file).steps[end(e)]; ok && p.call.Expression.Object.Object != nil {
		base := l.eval(file, p.call.Scope, *p.call.Expression.Object.Object)
		if v := l.piped(base, file, p.call.Scope, p.call.Expression.Args[:p.index]); v.kind == commandValue {
			return v.command
		}
	}
	return nil
}

// adopted are the commands that the file of a command names, where its list of
// subcommands is built when the code runs: the exports it imports, and those
// it loads with import("./file").then((m) => m.command) (row EC-4).
func (l *linker) adopted(c *command) []*command {
	var out []*command
	take := func(v value) {
		if v.kind == commandValue && v.command.key() != c.key() && !slices.ContainsFunc(out, func(x *command) bool { return x.key() == v.command.key() }) {
			out = append(out, v.command)
		}
	}
	for _, imp := range l.in.TypeScript[c.file].Imports {
		locals := make([]string, 0, len(imp.Bindings))
		for local := range imp.Bindings {
			locals = append(locals, local)
		}
		sort.Strings(locals)
		for _, local := range locals {
			if imp.Bindings[local] != "*" {
				take(l.resolve(c.file, 0, local))
			}
		}
	}
	for _, m := range lazyCommand.FindAllSubmatch(l.in.Sources[c.file], -1) {
		if string(m[2]) == string(m[3]) {
			take(l.binding(l.in.Modules.ImportBinding(c.file, string(m[1]), string(m[4]), "")))
		}
	}
	return out
}

func importsPart(files map[string]facts.Facts, paths []string, part string) bool {
	for _, p := range paths {
		for _, imp := range files[p].Imports {
			if path, _, ok := libraryName(imp.Module, "*"); ok && (path == part || strings.HasPrefix(path, part+".")) {
				return true
			}
		}
		for _, c := range files[p].ExportClauses {
			// A module that hands the library's own on.
			if path, _, ok := libraryName(c.Module, "*"); ok && (path == part || strings.HasPrefix(path, part+".")) {
				return true
			}
		}
	}
	return false
}
