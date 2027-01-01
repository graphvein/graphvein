package clients

import (
	"reflect"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// ClientPrecisionRows are the rows of the client precision corrections
// table (docs/extract/clients.md, "Client precision corrections (T081)")
// in table order; CP-U is the single default branch and comes last. Every
// branch that decides one of these rows reports it through precisionTag
// (or, for the cached URL-object proof of CP-4, the typescript package's
// URL-object tag hook), so TestClientPrecisionContract can check that the
// code, the table and the fixture stay 1:1.
var ClientPrecisionRows = []string{"CP-1", "CP-2", "CP-3", "CP-4", "CP-5", "CP-6", "CP-7", "CP-8", "CP-9", "CP-10", "CP-11", "CP-12", "CP-U"}

var precisionTagHook func(row string)

// SetClientPrecisionTagHook installs (or, with nil, removes) the hook every
// client precision branch reports its row to, the parse-time branch of
// CP-4 included. Tests only; linking is single-threaded.
func SetClientPrecisionTagHook(hook func(row string)) {
	precisionTagHook = hook
	typescript.SetURLObjectTagHook(hook)
}

func precisionTag(row string) {
	if precisionTagHook != nil {
		precisionTagHook(row)
	}
}

// fetchMethodToken applies the Fetch standard's method checks to a known
// method string (row CP-2): a byte-case-insensitive match of DELETE, GET,
// HEAD, OPTIONS, POST or PUT is upper-cased, any other HTTP token is kept
// as written, and a value that is no token or a forbidden method (CONNECT,
// TRACE, TRACK) reports false: the Request constructor throws for it.
func fetchMethodToken(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		alnum := c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if !alnum && !strings.ContainsRune("!#$%&'*+-.^_`|~", rune(c)) {
			return "", false
		}
	}
	upper := strings.ToUpper(raw) // ASCII only: every byte is a token byte
	switch upper {
	case "CONNECT", "TRACE", "TRACK":
		return "", false
	case "DELETE", "GET", "HEAD", "OPTIONS", "POST", "PUT":
		return upper, true
	}
	return raw, true
}

// lowerCaseMethod reports whether a call method holds a lower-case ASCII
// letter, which only a fetch extension method kept as written can (row
// CP-3).
func lowerCaseMethod(method string) bool {
	for i := 0; i < len(method); i++ {
		if method[i] >= 'a' && method[i] <= 'z' {
			return true
		}
	}
	return false
}

// llhttpFramework reports whether a framework's server parses requests
// with llhttp (Node, and the httptools parser of the Python servers),
// which rejects a method token with a lower-case letter: the same set the
// exact OpenAPI adapter (RouteMatcher.Exact) already filters.
func llhttpFramework(framework string) bool {
	return framework == "express" || framework == "fastapi" || nextFramework(framework)
}

// nodeMethods are the methods Node's HTTP parser accepts in an HTTP/1.x
// request line: llhttp's METHODS_HTTP without PRI, which only opens the
// HTTP/2 preface (llhttp src/llhttp/constants.ts; the same 35 in llhttp
// 9.2.1, Node 22.0, and 9.4.4, Node 22.23.5 and 24.22.3, equal to their
// http.METHODS). Any other method is answered 400 before a handler runs.
var nodeMethods = map[string]bool{
	"ACL": true, "BIND": true, "CHECKOUT": true, "CONNECT": true, "COPY": true,
	"DELETE": true, "GET": true, "HEAD": true, "LINK": true, "LOCK": true,
	"M-SEARCH": true, "MERGE": true, "MKACTIVITY": true, "MKCALENDAR": true, "MKCOL": true,
	"MOVE": true, "NOTIFY": true, "OPTIONS": true, "PATCH": true, "POST": true,
	"PROPFIND": true, "PROPPATCH": true, "PURGE": true, "PUT": true, "QUERY": true,
	"REBIND": true, "REPORT": true, "SEARCH": true, "SOURCE": true, "SUBSCRIBE": true,
	"TRACE": true, "UNBIND": true, "UNLINK": true, "UNLOCK": true, "UNSUBSCRIBE": true,
}

// parserRejects reports whether the server of a framework's routes
// answers a request with this method 400 before any handler runs (row
// CP-3): llhttp rejects a lower-case letter (Node, and the httptools
// parser of the Python servers), and Node's llhttp also any method not in
// nodeMethods (Express and Next.js).
func parserRejects(method, framework string) bool {
	if lowerCaseMethod(method) && llhttpFramework(framework) {
		return true
	}
	return method != "" && (framework == "express" || nextFramework(framework)) && !nodeMethods[method]
}

// loopbackOrEmptyFallback reports whether s may stand after `??`/`||` of
// an environment base (rows CP-5 and EB-2): "" or a loopback origin with
// an optional port and nothing after. A path ("/base") is refused (T086
// Revision 1): with the variable unset it prefixes the request path, with
// the variable set it does not, so no single path holds for every reading.
func loopbackOrEmptyFallback(s string) bool {
	if s == "" {
		return true
	}
	rest, ok := strings.CutPrefix(s, "http://")
	if !ok {
		rest, ok = strings.CutPrefix(s, "https://")
	}
	if !ok {
		return false
	}
	for _, host := range []string{"localhost", "127.0.0.1", "[::1]"} {
		if port, found := strings.CutPrefix(rest, host); found {
			if port == "" {
				return true
			}
			digits, colon := strings.CutPrefix(port, ":")
			if !colon || digits == "" {
				return false
			}
			for i := 0; i < len(digits); i++ {
				if digits[i] < '0' || digits[i] > '9' {
					return false
				}
			}
			return true
		}
	}
	return false
}

// writtenByImporter reports whether another module member-writes the
// module-level binding name of file (row CP-8): an import binding that
// resolves to it carries the parse-time flag RouteBinding.MemberWritten,
// or a namespace import of file does. The binding is then unknown.
func (r *resolver) writtenByImporter(file, name string) bool {
	r.indexImporters()
	if r.importing.writes[[2]string{file, name}] || r.importing.writes[[2]string{file, ""}] {
		precisionTag("CP-8")
		return true
	}
	return false
}

// escapedByImporter reports whether another module passes the
// module-level binding name of file to a call, stores, aliases or
// member-calls it (row CP-8, T094: RouteBinding.MemberEscaped, or a
// namespace path naming no export): its object value is unknown.
func (r *resolver) escapedByImporter(file, name string) bool {
	r.indexImporters()
	return r.importing.escapes[[2]string{file, name}] || r.importing.escapes[[2]string{file, ""}]
}

// escapedByImporterFor is escapedByImporter for the binding name of file
// whose value v is read, with row UB-2's narrowing: an object literal
// whose importers only call its own arrow function members (`O.k(…)`, k
// a key of v.Builders) has not escaped, since an arrow function has no
// `this` and cannot write `O` but by name, which its own file would show
// (URLBinding.Leaked, Mutated).
func (r *resolver) escapedByImporterFor(file, name string, v *facts.URLBinding) bool {
	if !r.escapedByImporter(file, name) {
		return false
	}
	key := [2]string{file, name}
	if len(v.Builders) == 0 || r.importing.beyondCall[key] || r.importing.escapes[[2]string{file, ""}] {
		return true
	}
	for _, m := range r.importing.memberCalls[key] {
		if v.Builders[m] == nil {
			return true
		}
	}
	builderTag("UB-2")
	return false
}

// aliasedByImporter returns the member paths of the module-level binding
// name of file that another module may write through an alias or a member
// call (row CP-8, T094: RouteBinding.ImportAliased resolved).
func (r *resolver) aliasedByImporter(file, name string) []facts.MemberPath {
	r.indexImporters()
	return append(r.importing.aliases[[2]string{file, name}], r.importing.aliases[[2]string{file, ""}]...)
}

// importerIndex is what the importers of a module do with its bindings, keyed by
// file and local name; an empty name stands for every binding of a module that
// is reached through a namespace import.
type importerIndex struct {
	// writes are the bindings another module member-writes (row CP-8).
	writes map[[2]string]bool
	// aliases are the member paths another module may write through an alias
	// or a member call (row CP-8, T094).
	aliases map[[2]string][]facts.MemberPath
	escapes map[[2]string]bool
	// beyondCall marks the escapes that are not member calls alone;
	// memberCalls lists the names importers call as `O.m(…)` (row UB-2).
	beyondCall  map[[2]string]bool
	memberCalls map[[2]string][]string
}

// importerKey is importerIndex's key for ModuleResolver.Once: the resolver, whose
// copies resolve in other ways, and the files.
type importerKey struct {
	modules *typescript.ModuleResolver
	files   uintptr
}

// indexImporters builds importing once for the files and modules: Evaluate has
// a resolver of its own for every value it is asked for.
func (r *resolver) indexImporters() {
	if r.importing != nil {
		return
	}
	if r.modules == nil {
		r.importing = &importerIndex{}
		return
	}
	r.importing = r.modules.Once(importerKey{r.modules, reflect.ValueOf(r.files).Pointer()}, func() any { return r.readImporters() }).(*importerIndex)
}

func (r *resolver) readImporters() *importerIndex {
	x := &importerIndex{writes: map[[2]string]bool{}, aliases: map[[2]string][]facts.MemberPath{}, escapes: map[[2]string]bool{}, beyondCall: map[[2]string]bool{}, memberCalls: map[[2]string][]string{}}
	importers := make([]string, 0, len(r.files))
	for importer := range r.files {
		importers = append(importers, importer)
	}
	sort.Strings(importers)
	for _, importer := range importers {
		f := r.files[importer]
		if f.Routes == nil || len(f.Routes.URLScopes) == 0 {
			continue
		}
		names := make([]string, 0, len(f.Routes.URLScopes[0].Bindings))
		for name := range f.Routes.URLScopes[0].Bindings {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, local := range names {
			b := f.Routes.URLScopes[0].Bindings[local]
			if b.Module == "" || !b.MemberWritten && !b.MemberEscaped && len(b.ImportAliased) == 0 {
				continue
			}
			target := r.modules.ImportBinding(importer, b.Module, b.Export, "")
			if target.External || target.File == "" {
				continue
			}
			key := [2]string{target.File, target.Name}
			if target.Namespace {
				key = [2]string{target.File, ""}
			}
			if b.MemberWritten {
				x.writes[key] = true
			}
			if b.MemberEscaped {
				x.escapes[key] = true
				if b.EscapedBeyondCall || target.Namespace {
					x.beyondCall[key] = true
				}
				x.memberCalls[key] = append(x.memberCalls[key], b.MemberCalls...)
			}
			for _, p := range b.ImportAliased {
				if !target.Namespace {
					x.aliases[key] = append(x.aliases[key], p)
					continue
				}
				// A namespace path starts with the export it reads.
				if len(p) == 0 || p[0].Any {
					x.escapes[key] = true
					x.beyondCall[key] = true
					continue
				}
				member := r.modules.ImportBinding(importer, b.Module, b.Export, p[0].Name)
				if member.External || member.File == "" || member.Namespace {
					continue
				}
				k := [2]string{member.File, member.Name}
				x.aliases[k] = append(x.aliases[k], p[1:])
			}
		}
	}
	return x
}
