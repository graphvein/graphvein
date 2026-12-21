package routes

import (
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/golang"
)

// The DefaultServeMux's library registrations (contract row GR-C7, task
// T126). A program's DefaultServeMux holds, besides the module's own
// http.Handle and http.HandleFunc calls, the patterns that packages
// linked into the program register on it. The audit read every non-test
// file of the Go 1.27.5 standard library (src/, without cmd/, testdata
// and //go:build ignore files) for http.Handle, http.HandleFunc and
// DefaultServeMux registrations (TestGoDefaultMuxAudit repeats it
// against the local toolchain):
//
//   - net/http/pprof (pprof.go:95-105) registers five patterns in init,
//     with "GET " unless GODEBUG httpmuxgo121=1 (a module without GR-V2
//     is refused before this list is read);
//   - expvar (expvar.go:380-386) registers "GET /debug/vars" in init;
//   - net/rpc's HandleHTTP registers DefaultRPCPath and DefaultDebugPath
//     ("/_goRPC_", "/debug/rpc", server.go:145-146, 722-724), and the
//     method (*Server).HandleHTTP the two paths its caller passes
//     (server.go:714-717): a module that imports net/rpc makes the gate
//     opaque.
//
// Any dependency of the program may import these packages or call
// rpc.HandleHTTP, whatever the module imports (T126 review rcg-A2), so
// every audited pattern is a sibling of every DefaultServeMux gate. A
// package outside the module that registers at a path it chooses is
// assumption GR-V7.

// goDefaultMuxLibraryPatterns are the standard library registrations on
// the DefaultServeMux whose patterns the library fixes, by package.
var goDefaultMuxLibraryPatterns = map[string][]string{
	"net/http/pprof": {"GET /debug/pprof/", "GET /debug/pprof/cmdline", "GET /debug/pprof/profile", "GET /debug/pprof/symbol", "GET /debug/pprof/trace"},
	"expvar":         {"GET /debug/vars"},
	"net/rpc":        {"/_goRPC_", "/debug/rpc"},
}

// goDefaultMuxXPatterns are the registrations on the DefaultServeMux of
// modules outside the standard library whose patterns the module fixes
// (developer decision 2026-12-21): golang.org/x/net at v0.62.0, read as
// text from the Go module proxy (every non-test file; BSD-3-Clause), where
// only trace/trace.go:130-131 registers, in init, debugRequestsPath and
// debugEventsPath ("/debug/requests", "/debug/events", trace.go:91-92,
// with no method). TestGoDefaultMuxXNetAudit repeats the audit when the
// module is in the local module cache. Like the standard library's, these
// are siblings of every DefaultServeMux gate: any dependency may import
// the package.
var goDefaultMuxXPatterns = map[string][]string{
	"golang.org/x/net/trace": {"/debug/events", "/debug/requests"},
}

// goDefaultMuxXNetVersion is the golang.org/x/net release the audit read.
const goDefaultMuxXNetVersion = "v0.62.0"

// goDefaultMuxOpaque are standard library packages that register on the
// DefaultServeMux at paths their callers choose: a module importing one
// may register anywhere.
var goDefaultMuxOpaque = map[string]bool{"net/rpc": true}

// goDefaultMuxAssumption is the path assumption of a route reached
// through a DefaultServeMux hop.
const goDefaultMuxAssumption = "GR-V7"

// defaultMuxLibrary returns the sibling patterns of the DefaultServeMux
// of the module holding file that no registration of the module states:
// every audited standard library pattern, sorted; opaque when a Go file
// of the module imports a package that registers at caller-chosen paths,
// or stores or passes the DefaultServeMux or its registration functions
// where no rule follows them (defaultMuxValueUse).
func (l *goLinker) defaultMuxLibrary(file string) (patterns []string, opaque bool) {
	base, _ := golang.ModuleAt(file, l.modules)
	if d, ok := l.defaultLib[base]; ok {
		return d.patterns, d.opaque
	}
	defer func() {
		if l.defaultLib == nil {
			l.defaultLib = map[string]goDefaultLib{}
		}
		l.defaultLib[base] = goDefaultLib{patterns, opaque}
	}()
	for _, list := range goDefaultMuxLibraryPatterns {
		patterns = append(patterns, list...)
	}
	for _, list := range goDefaultMuxXPatterns {
		patterns = append(patterns, list...)
	}
	sort.Strings(patterns)
	var paths []string
	for p := range l.files {
		if strings.HasSuffix(p, ".go") {
			if b, _ := golang.ModuleAt(p, l.modules); b == base {
				paths = append(paths, p)
			}
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		for _, imp := range l.files[p].Imports {
			if goDefaultMuxOpaque[imp.Module] {
				opaque = true
			}
		}
		if l.defaultMuxValueUse(p) {
			opaque = true
		}
	}
	return patterns, opaque
}

// defaultMuxValueUse reports a use of the DefaultServeMux API in file
// that no rule follows to a registration (T126 review rcg-A3): a
// package-level var whose value mentions http.DefaultServeMux,
// http.Handle or http.HandleFunc; a local binding that stores
// http.DefaultServeMux (its later uses, such as a type assertion, are not
// read as the mux); http.Handle or http.HandleFunc (or the
// DefaultServeMux's Handle and HandleFunc methods) used as a value
// anywhere but as the function of a call. Registrations called directly,
// serving positions, StripPrefix and GR-O4-bound arguments are read by
// their own rows, and any other position of the DefaultServeMux value
// escapes (GR-C4).
func (l *goLinker) defaultMuxValueUse(file string) bool {
	g := l.files[file].Go
	if g == nil || g.Routes == nil {
		return false
	}
	at := goAt{rec: &goRecord{file: file, fn: &facts.GoRouteFunc{Blocks: []facts.GoBlock{{Kind: facts.GoBlockBody}}}}}
	for i := range g.Routes.Vars {
		for j := range g.Routes.Vars[i].Values {
			if l.httpMention(at, &g.Routes.Vars[i].Values[j], true) {
				return true
			}
		}
	}
	for _, rec := range l.records[file] {
		fn := rec.fn
		for _, bd := range fn.Bindings {
			at := goAt{rec, bd.Block, goStart(bd.Span)}
			for j := range bd.Values {
				v := &bd.Values[j]
				if l.storesDefaultMux(at, v) || l.httpMention(at, v, false) {
					return true
				}
			}
		}
		for i := range fn.Calls {
			c := &fn.Calls[i]
			if l.httpMention(goAt{rec, c.Block, goStart(c.Span)}, &c.Call, false) {
				return true
			}
		}
		for _, r := range fn.Returns {
			for j := range r.Values {
				if l.httpMention(goAt{rec, r.Block, goStart(r.Span)}, &r.Values[j], false) {
					return true
				}
			}
		}
		for i := range fn.Escapes {
			es := &fn.Escapes[i]
			if l.httpMention(goAt{rec, es.Block, goStart(es.Span)}, &es.Value, false) {
				return true
			}
		}
	}
	return false
}

// goDefaultMuxRegister are the DefaultServeMux registration functions of
// net/http (and the same-named methods of the DefaultServeMux).
var goDefaultMuxRegister = map[string]bool{"Handle": true, "HandleFunc": true}

// httpMention reports, in expression e, http.Handle or http.HandleFunc
// (or http.DefaultServeMux.Handle or .HandleFunc) other than as the
// function of a call; with mux, also http.DefaultServeMux anywhere.
func (l *goLinker) httpMention(at goAt, e *facts.GoExpr, mux bool) bool {
	if e == nil {
		return false
	}
	switch e.Kind {
	case facts.GoSelector:
		if l.defaultMuxSelector(at, e) {
			return mux
		}
		if goDefaultMuxRegister[e.Name] && (l.netHTTPName(at, e.Object) || l.defaultMuxSelector(at, e.Object)) {
			return true
		}
		return l.httpMention(at, e.Object, mux)
	case facts.GoCall:
		if c := e.Callee; c != nil && c.Kind == facts.GoSelector && goDefaultMuxRegister[c.Name] && (l.netHTTPName(at, c.Object) || l.defaultMuxSelector(at, c.Object)) {
			// A direct registration call: its arguments may still
			// mention the API.
		} else if l.httpMention(at, e.Callee, mux) {
			return true
		}
		for i := range e.Args {
			if l.httpMention(at, &e.Args[i], mux) {
				return true
			}
		}
		return false
	case facts.GoFuncLit:
		// Its body is a record of its own.
		return false
	}
	for _, x := range []*facts.GoExpr{e.Object, e.Type, e.Left, e.Right} {
		if l.httpMention(at, x, mux) {
			return true
		}
	}
	for i := range e.Args {
		if l.httpMention(at, &e.Args[i], mux) {
			return true
		}
	}
	for i := range e.Elements {
		if l.httpMention(at, e.Elements[i].Key, mux) || l.httpMention(at, &e.Elements[i].Value, mux) {
			return true
		}
	}
	return false
}

// storesDefaultMux reports a binding value that is http.DefaultServeMux
// itself (or its address or dereference): the binding stores the mux.
func (l *goLinker) storesDefaultMux(at goAt, e *facts.GoExpr) bool {
	for e != nil && e.Kind == facts.GoUnary {
		e = e.Object
	}
	return e != nil && l.defaultMuxSelector(at, e)
}

// defaultMuxSelector reports e is http.DefaultServeMux.
func (l *goLinker) defaultMuxSelector(at goAt, e *facts.GoExpr) bool {
	return e != nil && e.Kind == facts.GoSelector && e.Name == "DefaultServeMux" && l.netHTTPName(at, e.Object)
}

// netHTTPName reports e is a name of the net/http import at at.
func (l *goLinker) netHTTPName(at goAt, e *facts.GoExpr) bool {
	imp, ok := l.importOf(at, e)
	return ok && imp.framework == goNetHTTP
}

// goDefaultLib is one module's defaultMuxLibrary answer.
type goDefaultLib struct {
	patterns []string
	opaque   bool
}

// goMuxComposition reports a composition kind on a ServeMux: a net/http
// hop (GR-C3) or a router at its "/" (GR-C7: chi, or gin since T126).
func goMuxComposition(kind string) bool {
	return kind == "mux" || kind == "muxchi" || kind == "muxgin"
}
