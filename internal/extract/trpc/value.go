package trpc

import (
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// kind says what a value of the evaluator is.
type kind int

const (
	// unknown is every value the rows do not read (row TR-D).
	unknown kind = iota
	// external is a name of a package: module and name.
	external
	// namespace is an imported module: file.
	namespace
	// initChain is initTRPC, also after .context() and .meta().
	initChain
	// builderRoot is what .create() returns.
	builderRoot
	// rootMember is a member of the builder root that is called: name.
	rootMember
	// builder is a procedure builder.
	builder
	builderMember
	// middlewareValue is what <t>.middleware(...) returns: steps.
	middlewareValue
	middlewareMember
	procedureValue
	routerValue
	// routerCaller is <router>.createCaller.
	routerCaller
	// callerFactory is createCallerFactory(<router>).
	callerFactory
	// record is an object literal whose entries a router takes over.
	record
	// function is a function of the repository.
	function
	// client is a proxy that calls procedures by path: form says which.
	client
	// contextHooks is what createTRPCContext returns; hydration what
	// createHydrationHelpers returns; hookOf their functions.
	contextHooks
	hydration
	hookOf
)

// Forms of a client value, the form attribute of a call.
const (
	formVanilla = "vanilla"
	formHook    = "hook"
	formUtils   = "utils"
	formOptions = "options"
	formCaller  = "caller"
	formQueries = "queries"
	// formHydrated is the caller of createHydrationHelpers: a caller whose
	// last segment may be prefetch.
	formHydrated = "hydrated"
)

// value is what an expression evaluates to.
type value struct {
	kind kind
	// lazy marks a router that lazy() loads.
	lazy         bool
	file, module string
	name         string
	root         *root
	router       *router
	procedure    *procedure
	client       *clientValue
	form         string
	path         []string
	// dynamic marks a path with a computed segment.
	dynamic bool
	fn      *functionValue
	// object is a record's literal, read in scope and frame.
	object facts.RouteExpr
	scope  int
	frame  *frame
	// promise marks the result of an async function that is not awaited.
	promise bool
	// steps are the middleware of a builder or a middleware, in the order
	// they run; others are those of the other ways in which the code makes the
	// builder, and unsure says that there are more ways than are kept.
	steps  []logincheck.ProcedureStep
	others [][]logincheck.ProcedureStep
	unsure bool
	// made is the function call that made a procedure, "" outside one: the
	// same source gives another procedure in each call.
	made string
}

// root is one initTRPC instance.
type root struct {
	version   version
	separator string
}

// clientValue is what a client was made with; the proxies derived from it
// share it.
type clientValue struct {
	// router is nil when no proven router was found: the client is then
	// unproven, and none of its calls is linked.
	router  *router
	assumes []assumption
	// inferred marks a router found through row TR-C10.
	inferred bool
}

type assumption struct{ id, text string }

// frame holds the arguments of the call whose function is being read, so a
// return that starts at a parameter is read with the value passed for it
// (row TR-K6).
type frame struct {
	id     string
	depth  int
	file   string
	scope  int
	params map[string]value
}

type functionValue struct {
	file    string
	scope   int
	returns []facts.RouteExpr
	async   bool
}

// procedure is one procedure definition.
type procedure struct {
	file string
	end  int
	kind string
	root *root
	// resolver is the argument of .query() and the like, read in scope.
	resolver *facts.RouteExpr
	scope    int
	// within is the function of a helper that calls resolver, nil when the
	// procedure runs resolver itself.
	within *logincheck.Within
	steps  []logincheck.ProcedureStep
	others [][]logincheck.ProcedureStep
	unsure bool
	// The rest is set when the procedure is found in a router.
	identity string
	key      string
	paths    map[string]bool
	at       contract.Span
	// builders are those of the call that gives each path.
	builders map[string]logincheck.Builders
}

// router is one router: the entries of a router literal, or the merged
// entries of several.
type router struct {
	file string
	end  int
	// key is the router's own among those of one place that several calls of
	// a function make.
	key  string
	root *root
	// refused says why no entry of the router is read; its procedures keep
	// their nodes.
	refused string
	// open marks a router that may have more keys than its entries.
	open    bool
	entries []entry
	// inputs are the routers mergeRouters merged into this one.
	inputs []*router
	flat   *flat
}

// entry is one key of a router. Exactly one of value and record is used.
type entry struct {
	key string
	// value is evaluated in file and scope when it is needed.
	expr   facts.RouteExpr
	file   string
	scope  int
	frame  *frame
	record []entry
	nested bool
	// uncertain marks a key that a later spread or computed key may
	// replace, or that a record's own spread leaves open.
	uncertain bool
	open      bool
	// span is the whole property.
	span contract.Span
}

// flat is a router's procedures by composed path. unread are the paths
// below which something was not read ("" for the router itself).
type flat struct {
	procedures map[string]*procedure
	// builders are what the call that gives each path makes it with.
	builders map[string]logincheck.Builders
	unread   []string
	// mounted are the routers reached below this one.
	mounted map[*router]bool
	// loaded are the paths of the lazy routers, which only later releases
	// keep when another router mounts or merges this one (row TR-K5).
	loaded []string
}

// within reports a path at or below prefix.
func within(prefix, path string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+".")
}

// lookup finds the procedure at path; read is false when the path may name
// something that was not read.
func (f *flat) lookup(path string) (p *procedure, read bool) {
	if p := f.procedures[path]; p != nil {
		return p, true
	}
	for _, u := range f.unread {
		if u == "" || within(u, path) {
			return nil, false
		}
	}
	return nil, true
}
