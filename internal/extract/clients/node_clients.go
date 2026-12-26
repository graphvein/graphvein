package clients

import (
	"encoding/json"
	pathpkg "path"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Node.js client libraries (rows OB-TS1 to OB-TS4 and OB-TS6 of
// docs/contract/claims/outbound-http.md, ADR 0107): got, ky, undici,
// node-fetch and npm request. A name proves a library only when the shared resolver
// resolves it to the external package (an import or require of it, not
// shadowed by a scanned module); a receiver's name proves nothing. The
// base-URL joins are those the real packages give (the TS-O truth tables:
// got 16.2.0, ky 2.2.0, undici 8.14.0, node-fetch 3.3.2 on Node.js 24).

// Library values of the Node.js clients (the client_call attribute).
const (
	libraryGot       = "got"
	libraryKy        = "ky"
	libraryUndici    = "undici"
	libraryNodeFetch = "node-fetch"
	libraryRequest   = "request"
)

// Joins stored in the client_call attribute base_join: how the call's
// path joins a base the identity layer resolves later (a base option
// whose value is not literal).
const (
	joinGot       = outbound.JoinGot
	joinKyPrefix  = outbound.JoinKyPrefix
	joinKyBaseURL = outbound.JoinKyBaseURL
	joinRequest   = outbound.JoinRequest
	joinAxios     = outbound.JoinAxios
)

// nodeVerbs are the got and ky request methods.
var nodeVerbs = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true}

// requestVerbs are npm request's verb functions (request 2.88 index.js:
// verbFunc and the defaults wrapper) and the methods they send.
var requestVerbs = map[string]string{"get": "GET", "head": "HEAD", "post": "POST", "put": "PUT", "patch": "PATCH", "del": "DELETE", "delete": "DELETE"}

// nodeTag is a test-only hook reporting the OB-TS row a branch applies.
var nodeTag func(row string)

// SetNodeClientTag installs (or, with nil, removes) the row hook.
func SetNodeClientTag(hook func(row string)) { nodeTag = hook }

func nodeRow(row string) {
	if nodeTag != nil {
		nodeTag(row)
	}
}

// nodeLibrary names the library and verb of an external binding: the
// default export of got, ky or node-fetch (or one of its verb members),
// and undici's request and fetch.
func nodeLibrary(v object) (library, verb string) {
	if v.kind != "external" {
		return "", ""
	}
	name := v.name
	switch v.file {
	case libraryGot, libraryKy:
		if name == "default" {
			return v.file, ""
		}
		if rest, ok := strings.CutPrefix(name, "default."); ok && nodeVerbs[rest] {
			return v.file, rest
		}
	case libraryNodeFetch:
		if name == "default" {
			return libraryNodeFetch, ""
		}
	case libraryUndici:
		if name == "request" || name == "fetch" {
			return libraryUndici, name
		}
	case libraryRequest:
		if name == "default" {
			return libraryRequest, ""
		}
		if rest, ok := strings.CutPrefix(name, "default."); ok && requestVerbs[rest] != "" {
			return libraryRequest, rest
		}
	}
	return "", ""
}

// nodeRequest recognises a request of a Node.js client library.
func (r *resolver) nodeRequest(file string, c facts.ClientCall) (request, bool) {
	e := c.Expression
	if e.Object == nil {
		return request{}, false
	}
	f := *e.Object
	library, verb := "", ""
	var instance object
	v := r.resolve(file, c.Scope, f, 0, nil)
	switch {
	case v.kind == "external":
		library, verb = nodeLibrary(v)
	case v.kind == libraryGot || v.kind == libraryKy || v.kind == libraryRequest:
		library, instance = v.kind, v
	}
	if library == "" && f.Kind == "member_expression" && f.Object != nil && (nodeVerbs[f.Name] || requestVerbs[f.Name] != "") {
		if rv := r.resolve(file, c.Scope, *f.Object, 0, nil); (rv.kind == libraryGot || rv.kind == libraryKy) && nodeVerbs[f.Name] || rv.kind == libraryRequest && requestVerbs[f.Name] != "" {
			library, instance, verb = rv.kind, rv, f.Name
		}
	}
	switch library {
	case libraryRequest:
		return requestCall(instance, verb, e.Args), true
	case libraryGot, libraryKy:
		if library == libraryGot {
			nodeRow("OB-TS1")
		} else {
			nodeRow("OB-TS2")
		}
		q := request{library: library, object: instance, url: arg(e.Args, 0), config: arg(e.Args, 1)}
		if verb != "" {
			q.method = expr{Kind: "literal", Name: strings.ToUpper(verb)}
		} else {
			q.method = configMethod(q.config)
		}
		return q, true
	case libraryNodeFetch:
		nodeRow("OB-TS4")
		return request{library: "fetch", reported: libraryNodeFetch, url: arg(e.Args, 0), method: configMethod(arg(e.Args, 1)), config: arg(e.Args, 1)}, true
	case libraryUndici:
		nodeRow("OB-TS3")
		if verb == "fetch" {
			return request{library: "fetch", reported: libraryUndici, url: arg(e.Args, 0), method: configMethod(arg(e.Args, 1)), config: arg(e.Args, 1)}, true
		}
		q := request{library: libraryUndici, url: arg(e.Args, 0), config: arg(e.Args, 1), method: configMethod(arg(e.Args, 1))}
		if _, ok := property(q.config, "path"); ok {
			// The path or origin option replaces the URL's (TU-03).
			q.url = expr{Kind: "dynamic", Text: q.url.Text}
		} else if _, ok := property(q.config, "origin"); ok {
			q.url = expr{Kind: "dynamic", Text: q.url.Text}
		}
		return q, true
	}
	return request{}, false
}

// nodeInstance reads got.extend(options), ky.create(options) and
// ky.extend(options), on the default export or on an instance: an
// instance object whose options are the chain's, in order.
func (r *resolver) nodeInstance(file string, scope int, e expr, depth int, seen map[string]bool) (object, bool) {
	if e.Object == nil || e.Object.Kind != "member_expression" || e.Object.Object == nil {
		return object{}, false
	}
	callee := *e.Object
	parent := r.resolve(file, scope, *callee.Object, depth, seen)
	library := ""
	switch {
	case parent.kind == "external" && parent.file == libraryGot && parent.name == "default" && callee.Name == "extend":
		library = libraryGot
	case parent.kind == "external" && parent.file == libraryKy && parent.name == "default" && (callee.Name == "create" || callee.Name == "extend"):
		library = libraryKy
	case parent.kind == libraryGot && callee.Name == "extend", parent.kind == libraryKy && callee.Name == "extend":
		library = parent.kind
	case parent.kind == "external" && parent.file == libraryRequest && parent.name == "default" && callee.Name == "defaults", parent.kind == libraryRequest && callee.Name == "defaults":
		// request.defaults(options): a request function whose calls
		// merge options under theirs (row OB-TS6).
		library = libraryRequest
	default:
		return object{}, false
	}
	v := object{kind: library, key: file + ":" + itoa(e.Offset), file: file, scope: scope}
	v.options = append(v.options, parent.options...)
	if len(e.Args) > 0 {
		v.options = append(v.options, nodeOptions{file: file, scope: scope, value: e.Args[0]})
	}
	return v, true
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// nodeOptions is one options object of a got or ky instance chain.
type nodeOptions struct {
	file  string
	scope int
	value expr
}

// option returns the last value of an option over the instance chain and
// the call's own options (later options win, as both libraries merge
// them); ok is false when absent, and known is false when an options
// object is not a literal object (its keys are not read).
func (r *resolver) option(file string, scope int, q request, name string) (value nodeOptions, ok, known bool) {
	known = true
	chain := append([]nodeOptions(nil), q.object.options...)
	if q.config.Kind != "" {
		chain = append(chain, nodeOptions{file: file, scope: scope, value: q.config})
	}
	for _, o := range chain {
		if o.value.Kind != "object" {
			known = false
			continue
		}
		props := o.value.Properties()
		if v, has := props[name]; has {
			value, ok = nodeOptions{file: o.file, scope: o.scope, value: v}, true
		}
	}
	return value, ok, known
}

// kyMajorTwo reports whether the nearest package.json above file declares
// ky with a version range of major 2 (the version whose prefix and
// baseUrl options the TS-O tables measured; ky 1 has prefixUrl instead).
func (r *resolver) kyMajorTwo(file string) bool {
	dir := pathpkg.Dir(file)
	for {
		name := "package.json"
		if dir != "." {
			name = dir + "/package.json"
		}
		if data, ok := r.sources[name]; ok {
			var m struct {
				Dependencies    map[string]string `json:"dependencies"`
				DevDependencies map[string]string `json:"devDependencies"`
			}
			if json.Unmarshal(data, &m) != nil {
				return false
			}
			v, ok := m.Dependencies[libraryKy]
			if !ok {
				v, ok = m.DevDependencies[libraryKy]
			}
			if ok {
				return majorTwo(v)
			}
		}
		if dir == "." || dir == "/" {
			return false
		}
		dir = pathpkg.Dir(dir)
	}
}

// majorTwo reports a version range all of whose versions have major 2:
// "2.x.y", "^2...", "~2...", "2", "2.x".
func majorTwo(v string) bool {
	v = strings.TrimSpace(v)
	v = strings.TrimLeft(v, "^~=v")
	if strings.ContainsAny(v, " |<>*") {
		return false
	}
	return v == "2" || strings.HasPrefix(v, "2.")
}

// nodeJoin applies a got or ky base option to the request URL (rows
// OB-TS1 and OB-TS2, the TS-O truth tables). It returns the URL result,
// the join to store for an unresolved base, and false when the library
// sends no request or the form is not read (the call is then dynamic).
func (r *resolver) nodeJoin(file string, scope int, q request, pieces []piece, u urlResult) (urlResult, string, bool) {
	leadingSlash := len(pieces) > 0 && pieces[0].literal && strings.HasPrefix(pieces[0].text, "/")
	if q.library == libraryGot {
		prefix, has, known := r.option(file, scope, q, "prefixUrl")
		if !known {
			return u, "", false
		}
		if _, has, _ := r.option(file, scope, q, "allowAbsoluteUrls"); has && u.origin != "" {
			// With allowAbsoluteUrls false got refuses it (TG-05).
			return u, "", false
		}
		if u.origin != "" {
			// An absolute URL bypasses prefixUrl (TG-04).
			nodeRow("OB-TS1/absolute")
			return u, "", true
		}
		if leadingSlash || !has || !u.valid {
			// got refuses a leading slash (TG-03, TG-09) and a relative
			// URL without prefixUrl.
			nodeRow("OB-TS1/refused")
			return u, "", false
		}
		text, literal := r.literal(prefix.file, prefix.scope, prefix.value, nil)
		if !literal {
			nodeRow("OB-TS1/join")
			u.base, u.expression = "unresolved", compact(prefix.value.Text)
			u.source = &baseSource{file: prefix.file, scope: prefix.scope, value: prefix.value}
			return u, joinGot, true
		}
		if strings.ContainsAny(text, "?#") || !absolute.MatchString(text) {
			// A prefix with a query fails (TG-11); it must be absolute.
			return u, "", false
		}
		nodeRow("OB-TS1/join")
		joined := r.template(file, scope, append([]piece{{literal: true, text: strings.TrimRight(text, "/") + "/"}}, pieces...))
		joined.base = "literal"
		if prefix.value.Kind != "literal" {
			joined.base = "constant"
		}
		return joined, "", joined.valid
	}
	// ky.
	prefix, hasPrefix, known := r.option(file, scope, q, "prefix")
	base, hasBase, knownBase := r.option(file, scope, q, "baseUrl")
	_, hasOld, knownOld := r.option(file, scope, q, "prefixUrl")
	if !known || !knownBase || !knownOld {
		return u, "", false
	}
	if !hasPrefix && !hasBase && !hasOld {
		// No base option: the URL stands as written, as for fetch.
		return u, "", true
	}
	if !r.kyMajorTwo(file) {
		// The options depend on the ky version: not read.
		nodeRow("OB-TS2/version")
		if u.origin != "" || !u.valid {
			return u, "", false
		}
		u.base, u.expression = "unresolved", "ky base options (ky version not proven)"
		return u, "", true
	}
	if hasOld {
		// ky 2 throws on prefixUrl (TK-09).
		return u, "", false
	}
	if u.origin != "" {
		if hasPrefix {
			return u, "", false
		}
		// An absolute URL bypasses baseUrl (TK-07).
		nodeRow("OB-TS2/absolute")
		return u, "", true
	}
	if !u.valid || len(pieces) == 0 || !pieces[0].literal {
		return u, "", false
	}
	input := append([]piece(nil), pieces...)
	if hasPrefix {
		text, literal := r.literal(prefix.file, prefix.scope, prefix.value, nil)
		if !literal {
			if hasBase {
				return u, "", false
			}
			nodeRow("OB-TS2/prefix")
			u.base, u.expression = "unresolved", compact(prefix.value.Text)
			u.source = &baseSource{file: prefix.file, scope: prefix.scope, value: prefix.value}
			return u, joinKyPrefix, true
		}
		// The prefix and the input are joined with one slash (TK-04 to
		// TK-06), before baseUrl resolves the result (TK-08).
		nodeRow("OB-TS2/prefix")
		input[0].text = strings.TrimLeft(input[0].text, "/")
		input = append([]piece{{literal: true, text: strings.TrimRight(text, "/") + "/"}}, input...)
		joined := r.template(file, scope, input)
		if joined.origin != "" {
			joined.base = "literal"
			if prefix.value.Kind != "literal" {
				joined.base = "constant"
			}
			return joined, "", joined.valid
		}
		if !hasBase {
			// A relative result is resolved against the page (or fails
			// in Node.js), as a fetch of it.
			return joined, "", joined.valid
		}
		leadingSlash = strings.HasPrefix(input[0].text, "/")
	}
	if !hasBase {
		return u, "", true
	}
	nodeRow("OB-TS2/baseUrl")
	text, literal := r.literal(base.file, base.scope, base.value, nil)
	if !literal {
		if !leadingSlash {
			// The result depends on the base's own path: not read.
			return u, "", false
		}
		u.base, u.expression = "unresolved", compact(base.value.Text)
		return u, joinKyBaseURL, true
	}
	if !absolute.MatchString(text) {
		return u, "", false
	}
	for _, p := range input {
		if p.literal && (strings.Contains(p.text, "./") || strings.HasPrefix(p.text, "//")) {
			// Dot segments and a network-path input resolve otherwise.
			return u, "", false
		}
	}
	origin, rest := splitOrigin(text)
	var lead string
	if leadingSlash {
		lead = origin
	} else {
		// Standard URL resolution: the input replaces the base's last
		// segment (TK-01, TK-03).
		dir := rest
		if i := strings.IndexAny(dir, "?#"); i >= 0 {
			dir = dir[:i]
		}
		if i := strings.LastIndex(dir, "/"); i >= 0 {
			dir = dir[:i+1]
		} else {
			dir = "/"
		}
		lead = origin + dir
	}
	joined := r.template(file, scope, append([]piece{{literal: true, text: lead}}, input...))
	joined.base = "literal"
	return joined, "", joined.valid
}

func literalBase(r *resolver, o nodeOptions) bool {
	_, ok := r.literal(o.file, o.scope, o.value, nil)
	return ok
}

// splitOrigin splits an absolute URL into its origin and the rest.
func splitOrigin(text string) (string, string) {
	start := len(absolute.FindString(text))
	end := strings.IndexAny(text[start:], "/?#")
	if end < 0 {
		return text, ""
	}
	return text[:start+end], text[start+end:]
}

// requestCall reads a call of npm request (row OB-TS6, request 2.88):
// request(uri[, options][, callback]), a verb function, the same on a
// request.defaults(options) function. The URI is the first argument when
// it is not an object, else its `uri` (or, without one, `url`) property;
// the options' `uri` never replaces a first-argument URI (initParams).
// The method is the verb's, else the options' `method`, else GET.
func requestCall(instance object, verb string, args []expr) request {
	nodeRow("OB-TS6")
	q := request{library: libraryRequest, object: instance}
	first := arg(args, 0)
	options := expr{}
	if first.Kind == "object" {
		options = first
		if u, ok := property(first, "uri"); ok {
			q.url = u
		} else if u, ok := property(first, "url"); ok {
			q.url = u
		} else {
			q.url = expr{Kind: "dynamic", Text: first.Text}
		}
	} else {
		q.url = first
		if second := arg(args, 1); second.Kind == "object" {
			options = second
		}
	}
	q.config = options
	switch {
	case verb != "":
		q.method = expr{Kind: "literal", Name: requestVerbs[verb], Text: requestVerbs[verb]}
	case options.Kind == "object":
		q.method = configMethod(options)
	default:
		q.method = defaultMethod()
	}
	return q
}

// requestJoin applies a request baseUrl option (the call's, else the
// last of the defaults chain) to the URI (row OB-TS6, request.js: the
// URI must be a path; one slash between them). It returns the URL
// result, the join to store for a base that is not literal, and false
// when request sends no request or the form is not read.
func (r *resolver) requestJoin(file string, scope int, q request, pieces []piece, u urlResult) (urlResult, string, bool) {
	base, has, known := r.option(file, scope, q, "baseUrl")
	if !known {
		return u, "", false
	}
	if !has {
		return u, "", true
	}
	if !u.valid || u.origin != "" || len(pieces) == 0 || !pieces[0].literal || strings.HasPrefix(pieces[0].text, "//") {
		// request refuses an absolute or network-path URI with baseUrl.
		return u, "", false
	}
	nodeRow("OB-TS6/baseUrl")
	text, literal := r.literal(base.file, base.scope, base.value, nil)
	if !literal {
		u.base, u.expression = "unresolved", compact(base.value.Text)
		u.source = &baseSource{file: base.file, scope: base.scope, value: base.value}
		return u, joinRequest, true
	}
	if !absolute.MatchString(text) || strings.ContainsAny(text, "?#") {
		return u, "", false
	}
	input := append([]piece(nil), pieces...)
	lead := strings.TrimSuffix(text, "/") + "/"
	if len(input) == 1 && input[0].text == "" {
		// An empty URI is the base itself.
		lead = text
	}
	input[0].text = strings.TrimPrefix(input[0].text, "/")
	joined := r.template(file, scope, append([]piece{{literal: true, text: lead}}, input...))
	joined.base = "literal"
	if base.value.Kind != "literal" {
		joined.base = "constant"
	}
	return joined, "", joined.valid
}
