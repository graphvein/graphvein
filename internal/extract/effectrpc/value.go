package effectrpc

import (
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// kind says what a value of the evaluator is.
type kind int

const (
	// unknown is every value the rows do not read (row ER-D).
	unknown kind = iota
	// external is a name of an Effect package: name is its dotted path,
	// such as rpc.Rpc.make or effect.Effect.gen.
	external
	// namespace is an imported module of the repository: file.
	namespace
	// definition is a procedure, groupValue a group.
	definition
	groupValue
	// method is a method of a definition, group or runtime that is called:
	// name.
	method
	// client calls procedures by their tags.
	client
	// effect gives inner when it runs, promise when it is awaited.
	effect
	promise
	// maker is what a service constructor returns; service the class or
	// constant that holds one.
	maker
	service
	// runtime is a ManagedRuntime.
	runtime
	function
	// object is an object literal: file, scope and expr. typed is a value
	// of an interface or object type: file and typ.
	object
	typed
	// fnMaker is what Effect.fn("name") returns.
	fnMaker
	// The values of the HTTP client (http_values.go), read only by a linker
	// with http set: httpClient and httpRequest, passedIn a parameter that is
	// not known otherwise, requestMaker what HttpClientRequest.make(method)
	// returns, httpStep a step that waits for its client or request, flowed
	// flow(...).
	httpClient
	httpRequest
	passedIn
	requestMaker
	httpStep
	flowed
	// either is one of the values either, as a condition decides.
	either
	// commandValue is a command of a command line (commands.go).
	commandValue
	// serverPart is a part of an HTTP server (servers.go).
	serverPart
	// toolValue and toolkitValue are tools and sets of them (tools.go).
	toolValue
	toolkitValue
	// apiClient is a client that HttpApiClient makes from an API
	// (http_apiclient.go).
	apiClient
)

// value is what an expression evaluates to.
type value struct {
	kind kind
	name string
	file string
	// nested marks a name of @effect/rpc, whose client has a tag a.b as the
	// member b of its member a.
	nested bool
	scope  int
	expr   facts.RouteExpr
	typ    facts.EffectType

	def    *procedure
	prefix string
	group  *group
	client *clientValue
	// path are the members read from a client; dynamic marks a computed one.
	path    []string
	dynamic bool
	inner   *value
	fn      *functionValue
	service string
	// assumes is what an object or function rests on; a client keeps its
	// own.
	assumes []assumption
	// declared marks a function, object or service that only a type names:
	// a client it gives is known by its type, too. The inner of a typed value
	// is the object it was read as.
	declared bool
	http     *httpValue
	step     *step
	either   []value
	command  *command
	server   *serverValue
	tool     *tool
	toolkit  *toolkit
	api      *apiClientValue
}

// byType marks a value as known by its declared type alone: a client then
// rests on the assumption that its server serves the group (row ER-A4).
func (v value) byType() value {
	switch v.kind {
	case client:
		if slices.ContainsFunc(v.client.assumes, func(a assumption) bool { return a.id == AssumeType }) {
			return v
		}
		tag("ER-A4")
		return v.resting([]assumption{assumeType(v.client.group)})
	case effect, promise:
		inner := v.inner.byType()
		v.inner = &inner
	default:
		v.declared = true
	}
	return v
}

// supported is the value behind a declared type: the one that was read, when
// it is what the type says, else the declared one.
func supported(declared, read value) value {
	switch {
	case declared.kind == client && read.kind == client:
		if a, b := declared.client, read.client; a.group.same(b.group) && a.flat == b.flat && !read.dynamic && slices.Equal(declared.path, read.path) {
			return read
		}
	case (declared.kind == effect || declared.kind == promise) && read.kind == declared.kind:
		inner := supported(*declared.inner, *read.inner)
		declared.inner = &inner
		return declared
	case declared.kind == typed && (read.kind == object || read.kind == typed):
		declared.inner = &read
	case declared.kind == function && read.kind == function && declared.fn.file == read.fn.file && declared.fn.scope == read.fn.scope:
		return read
	}
	return declared.byType()
}

// resting adds assumptions to a value.
func (v value) resting(list []assumption) value {
	if len(list) == 0 {
		return v
	}
	switch v.kind {
	case client:
		c := *v.client
		c.assumes = append(append([]assumption(nil), c.assumes...), list...)
		v.client = &c
	case effect, promise:
		inner := v.inner.resting(list)
		v.inner = &inner
	default:
		v.assumes = append(append([]assumption(nil), v.assumes...), list...)
	}
	return v
}

func (v value) effect() value { return value{kind: effect, inner: &v} }

// gives is the value an effect or a service gives when it runs.
func (l *linker) gives(v value) value {
	if l.http && v.kind == external && (v.name == "http.HttpRouter.HttpRouter" || v.name == "http.HttpLayerRouter.HttpRouter") {
		return server(serverValue{router: true, layered: v.name == "http.HttpLayerRouter.HttpRouter"})
	}
	if l.http {
		v = l.standing(v)
	}
	switch v.kind {
	case effect:
		return *v.inner
	case service:
		out := l.shape(v.service)
		if v.declared {
			out = out.byType()
		}
		return out
	}
	return value{}
}

type clientValue struct {
	group  *group
	nested bool
	// flat marks a client that is a function of the tag.
	flat bool
	// assumes makes every link of the client inferred.
	assumes []assumption
}

// functionValue is a function of the repository; scope is its own scope,
// where its parameters are declared and its returns are read.
type functionValue struct {
	name    string
	file    string
	scope   int
	returns []facts.RouteExpr
	async   bool
	// effectful marks a generator run by Effect.fn: a call gives an effect.
	effectful bool
}

// procedure is one Rpc.make call.
type procedure struct {
	file string
	end  int
	call facts.ClientCall
	// tag is the text of the first argument, origin the constant it is
	// written as ("" for a literal).
	tag, origin string
	// stream is stream, request or "" when the options were not read.
	stream string
	test   bool
	// grouped marks a procedure that a group holds, entity one in a cluster
	// entity.
	grouped, entity bool
	identity        string
	rooted          bool
	// called marks a procedure that some call links to, tests included.
	called      bool
	paths       map[string]bool
	serverPaths map[string]bool
	handlers    []handler
	// path is what a client calls the procedure by: its tag, or for a
	// variant the tag behind the prefixes of a group. A definition that
	// groups hold under several paths is one procedure for each.
	path     string
	base     *procedure
	variants map[string]*procedure
}

// under is the procedure of the same definition at another path.
func (p *procedure) under(path string) *procedure {
	if p.base != nil {
		p = p.base
	}
	if path == p.path {
		return p
	}
	if v := p.variants[path]; v != nil {
		return v
	}
	v := &procedure{file: p.file, end: p.end, call: p.call, tag: p.tag, origin: p.origin, stream: p.stream, test: p.test, path: path, base: p,
		paths: map[string]bool{}, serverPaths: map[string]bool{}}
	if p.variants == nil {
		p.variants = map[string]*procedure{}
	}
	p.variants[path] = v
	return v
}

// entry is a procedure of a group at its path there.
type entry struct {
	path string
	def  *procedure
	// unsettled marks a procedure that a later part of the group, which was
	// not read, may replace or take out.
	unsettled bool
}

type group struct {
	file, name string
	line       int
	// local marks a name that a function declares, origin the group this one
	// is another name of.
	local   bool
	origin  *group
	entries []entry
	// open marks a group with parts that were not read, prefixed one whose
	// unread parts have another path than their tag.
	open, prefixed bool
	// parts are the parts that were not read.
	parts []part
	// omitted are the paths taken out after the last unread part.
	omitted []string
	// foreign marks a group with an unread part that is a definition of its
	// own: another procedure of the same tag is not the one it holds.
	foreign bool
}

// same reports two names of one group.
func (g *group) same(other *group) bool { return g.root() == other.root() }

// title is the name of a group in a text, or the line it is built on; "the
// group group" says less than its line.
func (g *group) title() string {
	if g.name == "" || g.name == "group" {
		return fmt.Sprintf("on line %d", g.line)
	}
	return g.name
}

func (g *group) root() *group {
	if g.origin != nil {
		return g.origin
	}
	return g
}

func (g *group) at(path string) *entry {
	for i := range g.entries {
		if g.entries[i].path == path {
			return &g.entries[i]
		}
	}
	return nil
}

// with returns the group with e in it, as a JavaScript Map keeps it: a
// repeated path keeps its place and gets the new procedure.
func with(entries []entry, e entry) []entry {
	out := append([]entry(nil), entries...)
	for i := range out {
		if out[i].path == e.path {
			out[i] = e
			return out
		}
	}
	return append(out, e)
}

// handler is one implementation of a procedure.
type handler struct {
	// identity is the function or constant that handles it, "" for one
	// written in place (inline) or not read.
	identity string
	inline   bool
	// unread marks handlers of the group whose object, or the part of it
	// that may hold this procedure, was not read.
	unread bool
	// body is the function that runs, for one that a call makes.
	body  *functionValue
	file  string
	span  contract.Span
	value facts.RouteExpr
	test  bool
	// layer is the module constant of layerFile the handlers are bound to,
	// tag the path they are written for.
	layer, layerFile, tag string
	assumes               []assumption
}

// libraryName is the dotted path of an export of an Effect package; nested
// marks @effect/rpc. An export of "*" is the module itself.
func libraryName(module, export string) (path string, nested, ok bool) {
	for _, root := range []struct {
		module, path string
		nested       bool
	}{
		{"@effect/rpc", "rpc", true}, {"effect/unstable/rpc", "rpc", false}, {"effect/rpc", "rpc", false},
		{"@effect/cluster", "cluster", true}, {"effect/unstable/cluster", "cluster", false}, {"effect/cluster", "cluster", false},
		{"@effect/platform", "http", true}, {"effect/unstable/httpapi", "http", false}, {"effect/unstable/http", "http", false}, {"effect/http-api", "http", false}, {"effect/http", "http", false},
		{"@effect/cli", "cli", true}, {"effect/unstable/cli", "cli", false}, {"effect/cli", "cli", false},
		{"@effect/ai", "ai", true}, {"effect/unstable/ai", "ai", false}, {"effect/ai", "ai", false},
		{"effect", "effect", false},
	} {
		rest, found := strings.CutPrefix(module, root.module)
		if !found || rest != "" && rest[0] != '/' {
			continue
		}
		path = root.path
		if rest != "" {
			if strings.Contains(rest[1:], "/") {
				return "", false, false
			}
			path += "." + rest[1:]
		}
		if export != "*" {
			path += "." + export
		}
		return path, root.nested, true
	}
	return "", false, false
}
