package routes

import (
	"regexp"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
)

// StartRow is one row of the fastapi-factory-starts claim table
// (docs/extract/routes.md, "Application factory starts", T092 Revision
// 3). Forms are phrases the row's text must name; Tags are the outcome and
// refusal tags the code reports for the row through fsTag
// (TestFSContract keeps the table, the document and the code 1:1).
type StartRow struct {
	ID    string
	Forms []string
	Tags  []string
}

// FastAPIStartContract lists the rows in document order.
var FastAPIStartContract = []StartRow{
	{"FS-1", []string{"a call `F(args)` in a start position", "one stable module-level binding of a startable function", "module-level, undecorated, non-async, non-generator `def F(...)`", "imports `fastapi`, `starlette` or `uvicorn`", "ADR 0019's rules", "no argument a proven app or router", "keep the conditionality of their own statement context", "an argument that is a proven app or router", "not valid for F's signature", "a method, nested, decorated, async or generator F, a class"},
		[]string{"FS-1/start", "FS-1/proven-argument", "FS-1/invalid-call", "FS-1/not-startable"}},
	{"FS-2", []string{"`uvicorn.run(\"<module>:<F>\", …, factory=True)`", "the callee resolving to `uvicorn.run`", "first positional or `app=`", "`factory=True` a literal keyword", "no `**` unpacking", "from the calling file to one scanned module", "a string without `factory=True`", "an attribute path (`m:obj.attr`)", "F needing an argument (uvicorn exits)", "the uvicorn command line in a script, Procfile, Dockerfile, Makefile or compose file is row FS-4"},
		[]string{"FS-2/start", "FS-2/no-factory", "FS-2/import-string", "FS-2/module", "FS-2/not-startable", "FS-2/needs-argument", "FS-2/unpack"}},
	{"FS-3", []string{"`uvicorn.run(F(), …)` or `app = F()`", "which is an FS-1 call"}, nil},
	{"FS-4", []string{"a command line read from a committed file", "in a command position", "`uvicorn` or `python -m uvicorn` with the `--factory` flag", "`gunicorn` (or `python -m gunicorn`) with `-k`/`--worker-class` `uvicorn.workers.UvicornWorker`", "one positional `module:F()`", "spelled in full", "no shell expansion, glob or substitution", "exactly one scanned module", "`fastapi run`/`fastapi dev` (no factory form)", "a `gunicorn.conf.py` in a candidate directory", "an assignment to `PYTHONPATH`, `PYTHONHOME`, `UVICORN_*` or `GUNICORN_CMD_ARGS`", "a line in no command position"},
		[]string{"FS-4/start", "FS-4/no-factory", "FS-4/fastapi-cli", "FS-4/option", "FS-4/config", "FS-4/worker", "FS-4/substitution", "FS-4/environment", "FS-4/import-string", "FS-4/module", "FS-4/not-startable", "FS-4/needs-argument", "FS-4/position"}},
	{"FS-D", []string{"anything else", "not started"}, nil},
}

// startBody is a function body a start runs: its file and scope.
type startBody struct {
	file  string
	scope int
}

// fsTagHook receives the row tags the code reports (nil outside tests).
var fsTagHook func(tag string)

func fsTag(tag string) {
	if fsTagHook != nil {
		fsTagHook(tag)
	}
}

// uvicornImport is the import string FS-2 reads: a dotted module of
// identifiers, ":" and one identifier (uvicorn's import_from_string also
// follows dotted attributes; those are not read).
var uvicornImport = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*):([A-Za-z_][A-Za-z0-9_]*)$`)

// startedFunctions returns the started functions by helperKey (rows FS-1
// to FS-3): the start calls at module level of every file, then those in
// the own body of each function started so far, one resolver step at a
// time; each function is started once.
func (r *fastapiResolver) startedFunctions(files map[string]facts.Facts, sources map[string][]byte) map[string]bool {
	started := map[string]bool{}
	calls := map[string][]facts.PythonStartCall{}
	type body = startBody
	var queue []body
	for _, file := range facts.Paths(files) {
		p := files[file].Python
		if p == nil {
			continue
		}
		for _, c := range p.Starts {
			key := helperKey(file, c.Scope)
			calls[key] = append(calls[key], c)
		}
		queue = append(queue, body{file, 0})
	}
	peek := r.peek
	r.peek = true
	defer func() { r.peek = peek }()
	// Command-line starts (row FS-4) start their function as a
	// module-level start call does.
	for _, b := range r.commandStarts(sources) {
		key := helperKey(b.file, b.scope)
		if !started[key] {
			started[key] = true
			queue = append(queue, b)
		}
	}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		for _, c := range calls[helperKey(at.file, at.scope)] {
			file, scope, ok := r.startTarget(at.file, c)
			if !ok {
				continue
			}
			key := helperKey(file, scope)
			if started[key] {
				continue
			}
			started[key] = true
			queue = append(queue, body{file, scope})
		}
	}
	return started
}

// startTarget is the function one start call starts, if any.
func (r *fastapiResolver) startTarget(file string, c facts.PythonStartCall) (string, int, bool) {
	e := c.Expression
	if e.Object == nil {
		return "", 0, false
	}
	b := r.modules.Callable(file, c.Scope, facts.CompactPython(e.Object.Text))
	if b.External {
		if b.File == "uvicorn" && b.Name == "run" {
			return r.uvicornStart(file, e)
		}
		return "", 0, false
	}
	target, scope, start, function := r.startable(b)
	if !function {
		return "", 0, false
	}
	if start == nil {
		fsTag("FS-1/not-startable")
		return "", 0, false
	}
	if _, valid := python.BindHelperArguments(start.Parameters, e); !valid {
		fsTag("FS-1/invalid-call")
		return "", 0, false
	}
	arguments := append([]facts.RouteExpr(nil), e.Args...)
	for _, k := range e.Keywords() {
		arguments = append(arguments, k.Value)
	}
	for _, a := range arguments {
		if r.object(file, c.Scope, a, map[string]bool{}).kind != "" {
			fsTag("FS-1/proven-argument")
			return "", 0, false
		}
	}
	fsTag("FS-1/start")
	return target, scope, true
}

// startable reads binding b: function reports a stable, single
// module-level function binding of a scanned file, and start its signature
// when a start may run it (undecorated, in gate FSG, neither async nor a
// generator), nil otherwise.
func (r *fastapiResolver) startable(b python.Binding) (string, int, *facts.PythonStart, bool) {
	if b.External || b.File == "" || b.Scope != 0 || b.Syntax.Value.Kind != "function_definition" {
		return "", 0, nil, false
	}
	data := r.files[b.File].Python
	at := b.Syntax.ClassScope
	if data == nil || at <= 0 || at >= len(data.Scopes) {
		return "", 0, nil, false
	}
	s := data.Scopes[at].Start
	if b.Syntax.Count != 1 || !b.Syntax.Stable || s == nil || s.Identity != b.Identity || s.Async || s.Generator {
		return b.File, at, nil, true
	}
	return b.File, at, s, true
}

// uvicornStart reads `uvicorn.run("<module>:<F>", ..., factory=True)`
// (row FS-2). Any other app argument is no FS-2 start (an inner `F()` call
// is an FS-1 call of its own, row FS-3).
func (r *fastapiResolver) uvicornStart(file string, e facts.RouteExpr) (string, int, bool) {
	var app facts.RouteExpr
	found, factory := false, false
	for _, a := range e.Args {
		if a.Kind == "list_splat" {
			fsTag("FS-2/unpack")
			return "", 0, false
		}
	}
	if len(e.Args) > 0 {
		app, found = e.Args[0], true
	}
	for _, k := range e.Keywords() {
		switch k.Name {
		case "":
			fsTag("FS-2/unpack")
			return "", 0, false
		case "app":
			if found {
				return "", 0, false
			}
			app, found = k.Value, true
		case "factory":
			factory = k.Value.Kind == "true"
		}
	}
	if !found || app.Kind != "literal" {
		return "", 0, false
	}
	if !factory {
		fsTag("FS-2/no-factory")
		return "", 0, false
	}
	m := uvicornImport.FindStringSubmatch(app.Name)
	if m == nil {
		fsTag("FS-2/import-string")
		return "", 0, false
	}
	module := r.modules.Resolve(file, m[1])
	if module.File == "" || module.External || len(module.Ambiguous) > 0 || r.files[module.File].Python == nil {
		fsTag("FS-2/module")
		return "", 0, false
	}
	target, scope, start, function := r.startable(r.modules.Callable(module.File, 0, m[2]))
	if !function || start == nil {
		fsTag("FS-2/not-startable")
		return "", 0, false
	}
	if _, valid := python.BindHelperArguments(start.Parameters, facts.RouteExpr{Kind: "call"}); !valid {
		fsTag("FS-2/needs-argument")
		return "", 0, false
	}
	fsTag("FS-2/start")
	return target, scope, true
}
