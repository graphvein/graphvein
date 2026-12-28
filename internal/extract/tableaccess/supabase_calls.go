package tableaccess

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/supabase"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// This file links the calls of a proven Supabase client that reach no table
// (ADR 0130, docs/extract/supabase.md): `.rpc('f')` to a function of the
// project's migrations (rows SB-R), `.functions.invoke('f')` to an edge
// function (rows SB-E) and `.storage.from('b').<op>()` to a storage bucket
// (rows SB-S). The client proof is row SB-K1's, with rows SB-K2 and SB-K3
// below. Every link is inferred and has the confidence of its weakest
// assumption (callConfidence).

// SupabaseCallConfidence is the confidence of a link that rests on an
// assumption confirmed for fewer than five things (ADR 0130).
const SupabaseCallConfidence = 0.3

// judgedCalls counts, for each assumption, the different things it named in the
// links that were judged on real code, all of them right: 19 functions, 14 edge
// functions (16 links) and 7 buckets (19 links) (docs/extract/supabase.md). SB-V1 is not
// listed: table links state its confidence, which is higher.
var judgedCalls = map[string]int{"SB-V7": 19, "SB-V8": 14, "SB-V9": 7}

// callConfidence is the lowest confidence of the assumptions a link rests on,
// each by its own count (entry.InferredFamily.Band).
func callConfidence(assumes []string) float64 {
	out := inferredConfidence
	for _, id := range assumes {
		if id == "SB-V1" {
			continue
		}
		c, ok := entry.InferredFamily{Family: "supabase_call", Set: id, Adjudicated: judgedCalls[id]}.Confidence()
		if !ok {
			c = SupabaseCallConfidence
		}
		out = min(out, c)
	}
	return out
}

// SupabaseCallContract lists the rows of docs/extract/supabase.md this
// package implements; TestSupabaseCallContract keeps the two 1:1.
var SupabaseCallContract = []Row{
	{ID: "SB-K2", Side: SideReader, Forms: []string{"jsr:", "npm:", "esm.sh", "import map"}, Branch: "clientModule", Verification: VerificationMapped},
	{ID: "SB-K3", Side: SideReader, Forms: []string{"kept client"}, Branch: "keptClient", Verification: VerificationMapped},
	{ID: "SB-K4", Side: SideReader, Assumptions: []string{"SB-V10"}, Forms: []string{"parameter", "default value", "React's `cache`", "no call", "another argument", "spread", "given another value", "used as a value", "loaded at run time", "component file", "method", "different clients", "too many functions", "published package", "other project"}, Branch: "parameterClient", Verification: VerificationMapped},
	{ID: "SB-K5", Side: SideReader, Forms: []string{"class field", "loaded package", "given another value", "another value", "related class"}, Branch: "fieldClient", Verification: VerificationMapped},
	{ID: "SB-K6", Side: SideReader, Assumptions: []string{"SB-V10"}, Forms: []string{"object at the call", "another argument", "given another value", "published package"}, Branch: "receivedClient", Verification: VerificationMapped},
	{ID: "SB-K7", Side: SideReader, Forms: []string{"useMemo", "useState", "cache", "several functions", "too many functions"}, Branch: "hookClient", Verification: VerificationMapped},
	{ID: "SB-K8", Side: SideReader, Forms: []string{"returned object", "destructured", "another result", "written member", "too many functions"}, Branch: "returnedObject", Verification: VerificationMapped},
	{ID: "SB-P1", Side: SideReader, Forms: []string{"no project", "several projects", "project elsewhere"}, Branch: "projectOf", Verification: VerificationMapped},
	{ID: "SB-R1", Side: SideClaim, Tool: SupabaseTool, Assumptions: []string{"SB-V1", "SB-V7"}, Forms: []string{"literal", "bounded const", "overloads", "unnamed json", "get: true", "head: true", "function_unresolved", "function_list_incomplete", "function_uncertain", "function_not_exposed", "ambiguous_overload", "arguments_do_not_fit"}, Branch: "claimFunctionCall", Verification: VerificationOracle},
	{ID: "SB-R2", Side: SideClaim, Tool: SupabaseTool, Assumptions: []string{"SB-V1", "SB-V7"}, Forms: []string{"non-literal schema"}, Branch: "callSchema", Verification: VerificationOracle},
	{ID: "SB-R3", Side: SideClaim, Tool: SupabaseTool, Branch: "dynamicName", Verification: VerificationMapped},
	{ID: "SB-R4", Side: SideClaim, Tool: SupabaseTool, Branch: "unprovenCaller", Verification: VerificationMapped},
	{ID: "SB-E2", Side: SideClaim, Tool: SupabaseTool, Assumptions: []string{"SB-V8"}, Forms: []string{"options.method", "region", "edge_function_unresolved", "edge_function_list_incomplete", "edge_function_disabled"}, Branch: "claimInvoke", Verification: VerificationOracle},
	{ID: "SB-E3", Side: SideClaim, Tool: SupabaseTool, Assumptions: []string{"SB-V8"}, Forms: []string{"subpath", "invalid name"}, Branch: "invokedSlug", Verification: VerificationOracle},
	{ID: "SB-E4", Side: SideClaim, Tool: SupabaseTool, Forms: []string{"edge_function_dynamic", "client_unproven"}, Branch: "refusedInvoke", Verification: VerificationMapped},
	{ID: "SB-S2", Side: SideClaim, Tool: SupabaseTool, Assumptions: []string{"SB-V9"}, Forms: []string{"write", "read", "url only", "const bucket", "destinationBucket", "bucket_dynamic", "bucket_unresolved", "bucket_list_incomplete", "bucket_uncertain", "storage_op_unread", "builder_unread"}, Branch: "claimBucket", Verification: VerificationOracle},
	{ID: "SB-S3", Side: SideClaim, Tool: SupabaseTool, Forms: []string{"bucket_dynamic", "client_unproven"}, Branch: "refusedBucket", Verification: VerificationMapped},
}

// SupabaseCallAssumptionTexts are the assumptions of the rows, with the
// texts of docs/extract/supabase.md.
var SupabaseCallAssumptionTexts = []AssumptionText{
	{ID: "SB-V7", Title: "Schema open to the API", Text: "The Supabase API serves the function's schema, and the caller is allowed to run the function."},
	{ID: "SB-V8", Title: "Edge function deployed from this repository", Text: "The edge function that runs under this name in the Supabase project is the one in this repository."},
	{ID: "SB-V9", Title: "Storage bucket created as declared", Text: "The Supabase project has the storage bucket that the migrations or `config.toml` declare."},
	{ID: "SB-V10", Title: "Same client from code outside the repository", Text: "Code outside this repository that calls the function, or creates the class, passes a client of the same Supabase project."},
}

// Reason codes of supabase_access_unknown entries.
const (
	ReasonProjectAmbiguous       = "project_ambiguous"
	ReasonProjectElsewhere       = "project_elsewhere"
	ReasonFunctionUnresolved     = "function_unresolved"
	ReasonFunctionListIncomplete = "function_list_incomplete"
	ReasonFunctionUncertain      = "function_uncertain"
	ReasonFunctionNotExposed     = "function_not_exposed"
	ReasonAmbiguousOverload      = "ambiguous_overload"
	ReasonArgumentsDoNotFit      = "arguments_do_not_fit"
	ReasonFunctionDynamic        = "function_dynamic"
	ReasonEdgeUnresolved         = "edge_function_unresolved"
	ReasonEdgeListIncomplete     = "edge_function_list_incomplete"
	ReasonEdgeDisabled           = "edge_function_disabled"
	ReasonEdgeDynamic            = "edge_function_dynamic"
	ReasonBucketUnresolved       = "bucket_unresolved"
	ReasonBucketListIncomplete   = "bucket_list_incomplete"
	ReasonBucketUncertain        = "bucket_uncertain"
	ReasonBucketDynamic          = "bucket_dynamic"
	ReasonStorageOpUnread        = "storage_op_unread"
)

// SupabaseReasons lists the vocabulary in the docs' order.
var SupabaseReasons = []string{
	ReasonNoSchemaSource, ReasonProjectAmbiguous, ReasonProjectElsewhere, ReasonFunctionUnresolved, ReasonFunctionListIncomplete, ReasonFunctionUncertain,
	ReasonFunctionNotExposed, ReasonAmbiguousOverload, ReasonArgumentsDoNotFit, ReasonFunctionDynamic, ReasonEdgeUnresolved, ReasonEdgeListIncomplete, ReasonEdgeDisabled, ReasonEdgeDynamic,
	ReasonBucketUnresolved, ReasonBucketListIncomplete, ReasonBucketUncertain, ReasonBucketDynamic, ReasonStorageOpUnread, ReasonBuilderUnread, ReasonClientUnproven,
}

// SupabaseAccess is one supabase_access entry of an owner node: the data of
// one edge the contract's edges cannot carry, joined by (kind, target).
type SupabaseAccess struct {
	Kind       string   `json:"kind"`
	Target     string   `json:"target"`
	Rows       []string `json:"rows"`
	Operations []string `json:"operations,omitempty"`
	// Methods are the HTTP methods of an rpc or an invocation; a method
	// that is not a literal is left out and MethodUnknown set.
	Methods       []string `json:"methods,omitempty"`
	MethodUnknown bool     `json:"method_unknown,omitempty"`
	Subpaths      []string `json:"subpaths,omitempty"`
	Regions       []string `json:"regions,omitempty"`
	// URLOnly is set when every site only builds a URL (getPublicUrl).
	URLOnly      bool     `json:"url_only,omitempty"`
	Assumes      []string `json:"assumes"`
	Verification string   `json:"verification"`
}

// SupabaseUnknown is one supabase_access_unknown entry: a call a row
// recognises but does not link.
type SupabaseUnknown struct {
	Row string `json:"row"`
	// Kind is what the call names: db_function, edge_function or
	// storage_bucket.
	Kind       string        `json:"kind"`
	Name       string        `json:"name,omitempty"`
	Line       int           `json:"line"`
	Span       contract.Span `json:"span"`
	Reason     string        `json:"reason"`
	Candidates []string      `json:"candidates"`
}

// callSite is one linked call before aggregation.
type callSite struct {
	owner, file string
	span        contract.Span
	kind        string
	target      string
	rows        []string
	operation   string
	method      string
	noMethod    bool
	subpath     string
	region      string
	urlOnly     bool
	assumes     []string
	// For the oracle: the chain as written, its receiver, the consts it
	// names, the client's schema and the names the request must carry.
	chain, receiver, schema, name string
	consts                        map[string]string
	bound                         *constBound
}

// storageOps are the StorageFileApi methods (storage-js 2.5.4 to 2.119.2)
// and whether each one writes the bucket.
var storageOps = map[string]bool{
	"upload": true, "uploadToSignedUrl": true, "createSignedUploadUrl": true, "update": true, "move": true, "copy": true, "remove": true,
	"download": false, "list": false, "info": false, "exists": false, "createSignedUrl": false, "createSignedUrls": false, "getPublicUrl": false,
}

// supabaseCalls is one file's pass over the SB-R, SB-E and SB-S rows.
type supabaseCalls struct {
	d supabaseFile
	a *analysis
}

// linkSupabaseCalls reads a file's call chains for the rows of this file.
func linkSupabaseCalls(l *supabaseLinker, file string, f facts.Facts, a *analysis) {
	if f.Routes == nil || len(f.Routes.Clients) == 0 {
		return
	}
	d := supabaseFile{l: l, file: file}
	d.pkg, d.ok = npmPackage(file, l.in.Sources)
	x := supabaseCalls{d: d, a: a}
	inner := map[chainKey]bool{}
	for _, c := range f.Routes.Clients {
		e := c.Expression
		if e.Kind == "call_expression" && e.Object != nil && e.Object.Kind == "member_expression" && e.Object.Object != nil && e.Object.Object.Kind == "call_expression" {
			inner[keyOf(*e.Object.Object)] = true
		}
	}
	followed := map[chainKey]bool{}
	type pending struct {
		c     facts.ClientCall
		recv  facts.RouteExpr
		links []chainLink
		bound *constBound
	}
	var buckets []pending
	for _, c := range f.Routes.Clients {
		if c.Expression.Kind != "call_expression" || inner[keyOf(c.Expression)] {
			continue
		}
		recv, links := callChain(c.Expression)
		if len(links) == 0 {
			continue
		}
		if brecv, blinks, value, ok := x.constBucket(c, recv, links); ok {
			followed[keyOf(value)] = true
			buckets = append(buckets, pending{c, brecv, append(slices.Clone(blinks), links...), &constBound{Name: recv.Name, Text: value.Text}})
			continue
		}
		switch {
		case links[0].name == "rpc" && len(links[0].args) >= 1, links[0].name == "schema" && len(links) > 1 && links[1].name == "rpc" && len(links[1].args) >= 1:
			x.functionCall(c, recv, links)
		case recv.Kind == "member_expression" && recv.Name == "functions" && recv.Object != nil && links[0].name == "invoke" && len(links[0].args) >= 1:
			x.invoke(c, *recv.Object, links[0])
		case recv.Kind == "member_expression" && recv.Name == "storage" && recv.Object != nil && links[0].name == "from" && len(links[0].args) >= 1:
			buckets = append(buckets, pending{c: c, recv: recv, links: links})
		}
	}
	for _, b := range buckets {
		x.bucket(b.c, *b.recv.Object, b.links, b.bound, followed[keyOf(b.c.Expression)])
	}
}

// client proves a chain's receiver (rows SB-K1, SB-K2, SB-K3).
func (x supabaseCalls) client(c facts.ClientCall, recv facts.RouteExpr) supabaseClient {
	return x.d.client(c.Scope, recv)
}

func (x supabaseCalls) tag(t string) { x.d.l.in.tag(t) }

// declares reports a file whose package uses a Supabase JS package, or an
// edge function's file: only there an unproven receiver is worth an entry.
func (x supabaseCalls) declares() bool {
	return x.d.ok && x.d.l.packageDeclares(x.d.pkg) || x.d.l.edgeProject(x.d.file) != nil
}

func (x supabaseCalls) unknown(c facts.ClientCall, row, kind, name, reason, detail string, candidates []string) {
	if detail != "" {
		reason += ": " + detail
	}
	if candidates == nil {
		candidates = []string{}
	}
	sort.Strings(candidates)
	x.a.callUnknowns = append(x.a.callUnknowns, ownedUnknown{c.Owner, SupabaseUnknown{Row: row, Kind: kind, Name: name, Line: c.Span.StartLine, Span: c.Span, Reason: reason, Candidates: candidates}})
}

// ownedUnknown is an unknown entry with its owner.
type ownedUnknown struct {
	owner string
	entry SupabaseUnknown
}

func (x supabaseCalls) site(c facts.ClientCall, kind, target string, rows, assumes []string) callSite {
	return callSite{owner: c.Owner, file: x.d.file, span: c.Span, kind: kind, target: target, rows: rows, assumes: assumes}
}

// projectOf is row SB-P1's branch: the Supabase project a file's client
// talks to. Without one, reason says why.
func (x supabaseCalls) projectOf() (*supabase.Project, string, string) {
	p, several := supabase.ProjectOf(x.d.l.in.Supabase, x.d.file, x.d.l.in.Sources)
	switch {
	case p != nil:
		return p, "", ""
	case len(several) > 0:
		x.tag("SB-P1/several projects")
		return nil, ReasonProjectAmbiguous, strings.Join(several, ", ")
	case len(x.d.l.in.Supabase) > 0:
		x.tag("SB-P1/project elsewhere")
		var dirs []string
		for _, q := range x.d.l.in.Supabase {
			dirs = append(dirs, q.Dir)
		}
		if n := len(dirs); n > 3 {
			dirs = append(dirs[:3:3], strconv.Itoa(n-3)+" more")
		}
		return nil, ReasonProjectElsewhere, "this package has no Supabase project of its own; the repository has " + strings.Join(dirs, ", ")
	}
	x.tag("SB-P1/no project")
	return nil, ReasonNoSchemaSource, "the repository has no Supabase migrations, functions or config.toml"
}

// constName reads a name written as a string literal, a module const or
// a const of the function around the call.
func (x supabaseCalls) constName(scope int, e facts.RouteExpr) (string, bool, bool) {
	if v, form, ok := x.d.l.literalName(x.d.file, scope, e); ok {
		return v, form != "", true
	}
	if e.Kind != "identifier" {
		return "", false, false
	}
	b, at, ok := x.d.l.binding(x.d.file, scope, e.Name)
	if !ok || at == 0 || b.Mutable || b.Module != "" || b.Value.Kind != "literal" {
		return "", false, false
	}
	return b.Value.Name, true, true
}

func (x supabaseCalls) consts(c facts.ClientCall, links []chainLink) map[string]string {
	var out map[string]string
	put := func(e facts.RouteExpr) {
		if e.Kind != "identifier" {
			return
		}
		if v, _, ok := x.constName(c.Scope, e); ok {
			if out == nil {
				out = map[string]string{}
			}
			out[e.Name] = v
		}
	}
	for _, k := range links {
		if len(k.args) >= 1 {
			put(k.args[0])
		}
		if len(k.args) >= 3 && k.args[2].Kind == "object" {
			put(k.args[2].Properties()["destinationBucket"])
		}
	}
	return out
}

// functionCall reads `<client>[.schema('s')].rpc(name, args, options)`.
func (x supabaseCalls) functionCall(c facts.ClientCall, recv facts.RouteExpr, links []chainLink) {
	at := 0
	if links[0].name == "schema" {
		at = 1
	}
	call := links[at]
	name, isConst, named := x.constName(c.Scope, call.args[0])
	client := x.client(c, recv)
	if !client.proven {
		schema := "public"
		if at == 1 && len(links[0].args) >= 1 {
			schema, _, _ = x.constName(c.Scope, links[0].args[0])
		}
		x.unprovenCaller(c, client, schema, name, named)
		return
	}
	project, reason, detail := x.projectOf()
	schema, ok := x.callSchema(c, client, links, at, project)
	if !ok {
		return
	}
	if !named {
		x.dynamicName(c, call.args[0], schema, project)
		return
	}
	if isConst {
		x.tag("SB-R1/bounded const")
	} else {
		x.tag("SB-R1/literal")
	}
	if project == nil || project.Set == "" {
		if project != nil {
			reason, detail = ReasonNoSchemaSource, project.Dir+" has no migrations"
			if project.Unread != "" {
				detail = project.Unread
			}
		}
		x.unknown(c, "SB-R1", supabase.KindDBFunction, schema+"."+name, reason, detail, nil)
		return
	}
	target := x.claimFunctionCall(c, project, schema, name, call)
	if target == "" {
		return
	}
	rows := []string{"SB-R1"}
	if at == 1 {
		rows = append(rows, "SB-R2")
	}
	s := x.site(c, supabase.EdgeCallsDBFunction, target, rows, client.assumptions([]string{"SB-V1", "SB-V7"}))
	s.method, s.noMethod = x.callMethod(call)
	s.chain, s.receiver, s.schema, s.name, s.consts = links[len(links)-1].call.Text, recv.Text, client.schema, schema+"."+name, x.consts(c, links)
	x.a.calls = append(x.a.calls, s)
}

// callSchema is row SB-R2's branch: `.schema('<s>')` before `.rpc(...)`.
func (x supabaseCalls) callSchema(c facts.ClientCall, client supabaseClient, links []chainLink, at int, project *supabase.Project) (string, bool) {
	if at == 0 {
		return client.schema, true
	}
	x.tag("SB-R2")
	if len(links[0].args) >= 1 {
		if s, _, ok := x.constName(c.Scope, links[0].args[0]); ok {
			return s, true
		}
	}
	x.tag("SB-R2/non-literal schema")
	name, _, _ := x.constName(c.Scope, links[at].args[0])
	x.unknown(c, "SB-R2", supabase.KindDBFunction, name, ReasonFunctionDynamic, "the schema is not a literal", functionsNamed(project, "", name))
	return "", false
}

// functionsNamed lists the project's functions of a schema and name (""
// for any).
func functionsNamed(p *supabase.Project, schema, name string) []string {
	var out []string
	if p == nil {
		return nil
	}
	for _, f := range p.DBFunctions {
		s, known := f.Attributes["schema"].(string)
		if (schema == "" || !known || s == schema) && (name == "" || f.Name == name) && f.Attributes["trigger"] != true {
			out = append(out, f.Identity)
		}
	}
	return out
}

// dynamicName is row SB-R3's branch.
func (x supabaseCalls) dynamicName(c facts.ClientCall, arg facts.RouteExpr, schema string, project *supabase.Project) {
	x.tag("SB-R3")
	x.unknown(c, "SB-R3", supabase.KindDBFunction, "", ReasonFunctionDynamic, firstLine(arg.Text), functionsNamed(project, schema, ""))
}

// unprovenCaller is row SB-R4's branch: the project's functions of that name
// are candidates, never a link. schema is "" when it is not a literal.
func (x supabaseCalls) unprovenCaller(c facts.ClientCall, client supabaseClient, schema, name string, named bool) {
	if !named || !x.declares() {
		return
	}
	x.tag("SB-R4")
	p, _, _ := x.projectOf()
	x.unknown(c, "SB-R4", supabase.KindDBFunction, name, ReasonClientUnproven, client.detail, functionsNamed(p, schema, name))
}

// callMethod reads the options of rpc: POST, or GET and HEAD from a literal
// `get: true` and `head: true`.
func (x supabaseCalls) callMethod(call chainLink) (string, bool) {
	if len(call.args) < 3 {
		return "POST", false
	}
	o := call.args[2]
	if o.Kind != "object" || o.Spread() || o.Invalid() {
		return "", true
	}
	for _, k := range []struct{ key, method string }{{"head", "HEAD"}, {"get", "GET"}} {
		v, ok := o.Properties()[k.key]
		if !ok || v.Text == "false" {
			continue
		}
		if v.Text != "true" {
			return "", true
		}
		if k.key == "head" {
			if a := call.args[1]; a.Kind != "object" || a.Spread() || nestedArguments(a) {
				// The library sends POST when a HEAD has an object among its
				// arguments.
				return "", true
			}
		}
		x.tag("SB-R1/" + k.key + ": true")
		return k.method, false
	}
	return "POST", false
}

// nestedArguments reports an argument value that is not a plain literal.
func nestedArguments(o facts.RouteExpr) bool {
	for _, v := range o.Properties() {
		if v.Kind != "literal" && v.Kind != "number" && v.Kind != "true" && v.Kind != "false" {
			return true
		}
	}
	return false
}

// functionParam is one parameter of a db_function node.
type functionParam struct {
	name, typ          string
	optional, variadic bool
}

// dbParams reads a db_function's parameters; ok is false when the pass could
// not read them.
func dbParams(n contract.Node) ([]functionParam, bool) {
	list, ok := n.Attributes["arguments"].([]any)
	if !ok {
		return nil, false
	}
	var out []functionParam
	for _, x := range list {
		m, _ := x.(map[string]any)
		p := functionParam{}
		switch s := m["name"].(type) {
		case string:
			p.name = s
		case *string:
			if s != nil {
				p.name = *s
			}
		}
		p.typ, _ = m["type"].(string)
		p.optional, _ = m["default"].(bool)
		p.variadic, _ = m["variadic"].(bool)
		out = append(out, p)
	}
	return out, true
}

// exposed reports whether the client library can call a function through
// PostgREST (SchemaCache.hs and Plan.hs at v12.2.12 and v13.0.8): it does not
// return trigger, and a parameter without a name is the only one and takes
// the JSON body, or has a default. PostgREST pairs the names of all parameters
// with the types of the input ones, so an OUT parameter before an input one
// gives that one a wrong name.
func exposed(n contract.Node) bool {
	if n.Attributes["trigger"] == true || n.Attributes["out_before_input"] == true {
		return false
	}
	params, ok := dbParams(n)
	if !ok {
		return true
	}
	unnamed, required := 0, 0
	for _, p := range params {
		if p.name == "" {
			unnamed++
			if !p.optional {
				required++
			}
		}
	}
	switch {
	case unnamed == 0 || takesBody(params):
		return true
	case unnamed == len(params):
		return unnamed == 1 && required == 0 && unnamedTypes[strings.ToLower(params[0].typ)]
	}
	return required == 0
}

var unnamedTypes = map[string]bool{"bytea": true, "json": true, "jsonb": true, "text": true, "xml": true}

// takesBody reports a function whose one parameter has no name and takes the
// whole JSON body.
func takesBody(params []functionParam) bool {
	return len(params) == 1 && params[0].name == "" && jsonParameter(params[0])
}

func jsonParameter(p functionParam) bool {
	return strings.EqualFold(p.typ, "json") || strings.EqualFold(p.typ, "jsonb")
}

// claimFunctionCall is row SB-R1's branch: the one function of the
// project's migrations the call runs, "" (with an unknown entry) when the
// name does not decide it.
func (x supabaseCalls) claimFunctionCall(c facts.ClientCall, p *supabase.Project, schema, name string, call chainLink) string {
	full := schema + "." + name
	refuse := func(reason, detail string, list []contract.Node) string {
		x.tag("SB-R1/" + reason)
		var ids []string
		for _, n := range list {
			ids = append(ids, n.Identity)
		}
		x.unknown(c, "SB-R1", supabase.KindDBFunction, full, reason, detail, ids)
		return ""
	}
	var held, uncertain, hidden []contract.Node
	for _, n := range p.DBFunctions {
		if n.Name != name {
			continue
		}
		s, known := n.Attributes["schema"].(string)
		switch {
		case known && s != schema:
		case !known || n.Attributes["uncertain"] == true:
			uncertain = append(uncertain, n)
		case !exposed(n):
			hidden = append(hidden, n)
		default:
			held = append(held, n)
		}
	}
	for _, g := range p.FunctionGaps {
		if g.Name == name && (g.Schema == "" || g.Schema == schema) {
			return refuse(ReasonFunctionListIncomplete, g.Reason, append(held, uncertain...))
		}
	}
	switch {
	case len(uncertain) > 0:
		return refuse(ReasonFunctionUncertain, "a migration may have dropped, renamed or moved it", append(held, uncertain...))
	case len(held) == 0 && len(hidden) > 0:
		return refuse(ReasonFunctionNotExposed, "the Supabase API cannot call a trigger function, or one whose parameters have no names or follow an OUT parameter", hidden)
	case len(held) == 0:
		for _, g := range p.FunctionGaps {
			if g.Name == "" && (g.Schema == "" || g.Schema == schema) {
				return refuse(ReasonFunctionListIncomplete, g.Reason, nil)
			}
		}
		return refuse(ReasonFunctionUnresolved, "after all migrations in "+p.Set+" there is no function "+strings.TrimPrefix(full, "public."), nil)
	}
	sent, read := x.readArguments(call)
	if len(held) == 1 {
		if read {
			if why := argumentsDoNotFit(held[0], sent); why != "" {
				return refuse(ReasonArgumentsDoNotFit, why, held)
			}
		}
		return held[0].Identity
	}
	one, body, none := selectOverload(held, sent, read)
	switch {
	case none:
		return refuse(ReasonArgumentsDoNotFit, "none of its definitions has parameters of these names", held)
	case one == nil:
		return refuse(ReasonAmbiguousOverload, "the argument names do not select one of its definitions", held)
	case body:
		x.tag("SB-R1/unnamed json")
	default:
		x.tag("SB-R1/overloads")
	}
	return one.Identity
}

// sentArguments are the argument names a call sends: may holds every written
// name, sure those whose value cannot be undefined, which JSON leaves out.
// body is false when the request has no body (GET and HEAD), and bodyRead
// false when the options do not say.
type sentArguments struct {
	may, sure      map[string]bool
	body, bodyRead bool
}

// readArguments reads the arguments of rpc. read is false when they are not
// written out: a variable, a spread, a computed name.
func (x supabaseCalls) readArguments(call chainLink) (sent sentArguments, read bool) {
	sent = sentArguments{may: map[string]bool{}, sure: map[string]bool{}}
	if slices.ContainsFunc(call.args, func(a facts.RouteExpr) bool { return a.Kind == "spread_element" }) {
		return sent, false
	}
	method, unread := x.callMethod(call)
	sent.body, sent.bodyRead = method == "POST", !unread
	if len(call.args) < 2 || call.args[1].Kind == "undefined" || call.args[1].Kind == "null" {
		// The library sends an empty object, or null, which has no names.
		return sent, true
	}
	o := call.args[1]
	if o.Kind == "array" {
		// PostgREST reads the names of the first object of a list.
		if t := x.d.l.tree(x.d.file); t != nil {
			if n := t.at(o.Offset, o.Kind); n != nil && len(n.Children) > 0 {
				o = typescript.RouteSyntax(n.Children[0])
			}
		}
	}
	if o.Kind != "object" || o.Spread() || o.Invalid() {
		return sent, false
	}
	for k, v := range o.Properties() {
		if k == "" || strings.HasPrefix(k, "[") {
			return sent, false
		}
		if v.Kind == "undefined" {
			continue
		}
		sent.may[k] = true
		if certainValue(v) {
			sent.sure[k] = true
		}
	}
	return sent, true
}

// argumentsDoNotFit says why the API finds no function for a call of a name
// with one definition (findProc): the written arguments leave out a required
// parameter, or have a name that is no parameter. It is "" when the call can
// reach the function, or the parameters were not read.
func argumentsDoNotFit(n contract.Node, sent sentArguments) string {
	params, ok := dbParams(n)
	if !ok || takesBody(params) && (sent.body || !sent.bodyRead) {
		return ""
	}
	names := map[string]bool{}
	for _, p := range params {
		names[p.name] = true
		if !p.optional && !sent.may[p.name] {
			if p.name == "" {
				return "the function takes the whole body of a request, and the call sends none"
			}
			return "the call does not send the required argument " + p.name
		}
	}
	var unknown []string
	for k := range sent.sure {
		if !names[k] {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) == 0 {
		return ""
	}
	return "the function has no parameter " + slices.Min(unknown)
}

// certainValue reports a written value that is sent for certain; JSON leaves
// out a key whose value is undefined.
func certainValue(v facts.RouteExpr) bool {
	switch v.Kind {
	case "literal", "template_string", "number", "true", "false", "null", "object", "array", "new_expression":
		return true
	case "unary_expression":
		return !strings.HasPrefix(v.Text, "void")
	case "binary_expression":
		// The result of these three operators is one of the operands.
		return !strings.Contains(v.Text, "&&") && !strings.Contains(v.Text, "||") && !strings.Contains(v.Text, "??")
	}
	return false
}

// selectOverload picks among functions of one name as PostgREST does
// (Plan.hs findProc, v12.2.12 and v13.0.8): the sent argument names contain
// every required parameter and nothing that is no parameter; without a
// match, a request with a body falls back to the one function with a single
// json or jsonb parameter, which must have no name to take it. JSON leaves
// out an argument whose value is undefined, so a definition that matches
// without the arguments that may be undefined is possible too, and only a
// single possible definition is taken. none reports that no definition takes
// the arguments.
func selectOverload(held []contract.Node, sent sentArguments, read bool) (one *contract.Node, body, none bool) {
	if !read {
		return nil, false, false
	}
	var possible, fallback []int
	for i, n := range held {
		params, ok := dbParams(n)
		if !ok {
			return nil, false, false
		}
		names, fits := map[string]bool{}, true
		for _, p := range params {
			names[p.name] = true
			fits = fits && (p.optional || sent.may[p.name])
		}
		for k := range sent.sure {
			fits = fits && names[k]
		}
		if fits {
			possible = append(possible, i)
		} else if len(params) == 1 && jsonParameter(params[0]) {
			fallback = append(fallback, i)
		}
	}
	switch {
	case len(possible) == 1 && matchesAll(held[possible[0]], sent.may):
		return &held[possible[0]], false, false
	case len(possible) > 0:
		return nil, false, false
	case len(fallback) == 0 || sent.bodyRead && !sent.body:
		return nil, false, true
	case len(fallback) == 1 && sent.body && sent.bodyRead:
		if params, _ := dbParams(held[fallback[0]]); takesBody(params) {
			return &held[fallback[0]], true, false
		}
		return nil, false, true
	}
	return nil, false, false
}

// matchesAll reports that every sent name is a parameter.
func matchesAll(n contract.Node, sent map[string]bool) bool {
	params, _ := dbParams(n)
	names := map[string]bool{}
	for _, p := range params {
		names[p.name] = true
	}
	for k := range sent {
		if !names[k] {
			return false
		}
	}
	return true
}

// invoke reads `<client>.functions.invoke(name, options)`.
func (x supabaseCalls) invoke(c facts.ClientCall, recv facts.RouteExpr, call chainLink) {
	name, _, named := x.constName(c.Scope, call.args[0])
	client := x.client(c, recv)
	if !client.proven || !named {
		x.refusedInvoke(c, client, call.args[0], name, named)
		return
	}
	project, reason, detail := x.projectOf()
	slug, subpath, ok := x.invokedSlug(name)
	if !ok {
		x.unknown(c, "SB-E3", supabase.KindEdgeFunction, name, ReasonEdgeUnresolved, "the name is not a function name with an optional path", nil)
		return
	}
	if project == nil {
		x.unknown(c, "SB-E2", supabase.KindEdgeFunction, slug, reason, detail, nil)
		return
	}
	target := project.Functions[slug]
	switch {
	case len(project.EdgeGaps) > 0:
		// An unread config may name another entry file or disable it.
		x.tag("SB-E2/" + ReasonEdgeListIncomplete)
		x.unknown(c, "SB-E2", supabase.KindEdgeFunction, slug, ReasonEdgeListIncomplete, project.EdgeGaps[0].Reason, edgeNamed(project, slug))
		return
	case project.Disabled[slug]:
		x.tag("SB-E2/" + ReasonEdgeDisabled)
		x.unknown(c, "SB-E2", supabase.KindEdgeFunction, slug, ReasonEdgeDisabled, slug+" is disabled in "+project.Config, []string{target})
		return
	case target == "":
		x.tag("SB-E2/" + ReasonEdgeUnresolved)
		x.unknown(c, "SB-E2", supabase.KindEdgeFunction, slug, ReasonEdgeUnresolved, project.Dir+" declares no edge function of this name", values(project.Functions))
		return
	}
	x.claimInvoke(c, client, recv, call, target, slug, subpath)
}

func edgeNamed(p *supabase.Project, slug string) []string {
	if p == nil || p.Functions[slug] == "" {
		return nil
	}
	return []string{p.Functions[slug]}
}

func values(m map[string]string) []string {
	var out []string
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// invokeCandidates is the project's edge function a call on an unproven
// client names.
func (x supabaseCalls) invokeCandidates(name string) []string {
	slug, _, _ := strings.Cut(name, "/")
	p, _, _ := x.projectOf()
	return edgeNamed(p, slug)
}

// refusedInvoke is row SB-E4's branch: a name that is not a literal, or a
// receiver that is no proven client.
func (x supabaseCalls) refusedInvoke(c facts.ClientCall, client supabaseClient, arg facts.RouteExpr, name string, named bool) {
	if !client.proven {
		if named && x.declares() {
			x.tag("SB-E4/" + ReasonClientUnproven)
			x.unknown(c, "SB-E4", supabase.KindEdgeFunction, name, ReasonClientUnproven, client.detail, x.invokeCandidates(name))
		}
		return
	}
	x.tag("SB-E4/" + ReasonEdgeDynamic)
	var candidates []string
	if p, _, _ := x.projectOf(); p != nil {
		candidates = values(p.Functions)
	}
	x.unknown(c, "SB-E4", supabase.KindEdgeFunction, "", ReasonEdgeDynamic, firstLine(arg.Text), candidates)
}

// invokedSlug is row SB-E3's branch: the client puts the name into the URL
// as written, so 'a/b' reaches the function a with the path b.
func (x supabaseCalls) invokedSlug(name string) (slug, subpath string, ok bool) {
	slug, subpath, nested := strings.Cut(name, "/")
	if !supabase.ValidSlug(slug) || strings.ContainsAny(subpath, "?#") {
		x.tag("SB-E3/invalid name")
		return "", "", false
	}
	if nested {
		x.tag("SB-E3/subpath")
	}
	return slug, subpath, true
}

// claimInvoke is row SB-E2's branch.
func (x supabaseCalls) claimInvoke(c facts.ClientCall, client supabaseClient, recv facts.RouteExpr, call chainLink, target, slug, subpath string) {
	rows := []string{"SB-E2"}
	if subpath != "" {
		rows = append(rows, "SB-E3")
	}
	s := x.site(c, supabase.EdgeInvokes, target, rows, client.assumptions([]string{"SB-V8"}))
	s.method, s.subpath = "POST", subpath
	if len(call.args) >= 2 {
		o := call.args[1]
		if o.Kind != "object" || o.Spread() || o.Invalid() {
			s.method, s.noMethod = "", true
		} else {
			if m, ok := o.Properties()["method"]; ok {
				if m.Kind == "literal" {
					x.tag("SB-E2/options.method")
					s.method = m.Name
				} else {
					s.method, s.noMethod = "", true
				}
			}
			if r, ok := o.Properties()["region"]; ok && r.Kind == "literal" {
				x.tag("SB-E2/region")
				s.region = r.Name
			}
		}
	}
	s.chain, s.receiver, s.name, s.consts = call.call.Text, recv.Text, slug, x.consts(c, []chainLink{call})
	x.a.calls = append(x.a.calls, s)
}

// constBucket follows `const b = <client>.storage.from('x')` to a use
// `b.upload(...)` in the same function (or both at module level).
func (x supabaseCalls) constBucket(c facts.ClientCall, recv facts.RouteExpr, links []chainLink) (facts.RouteExpr, []chainLink, facts.RouteExpr, bool) {
	none := facts.RouteExpr{}
	if recv.Kind != "identifier" {
		return none, nil, none, false
	}
	if _, op := storageOps[links[0].name]; !op {
		return none, nil, none, false
	}
	b, at, ok := x.d.l.binding(x.d.file, c.Scope, recv.Name)
	if !ok || b.Mutable || b.Module != "" || b.Value.Kind != "call_expression" || b.Value.Invalid() || at == 0 && !b.ModuleConst {
		return none, nil, none, false
	}
	scopes := x.d.l.in.TypeScript[x.d.file].Routes.Scopes
	for s := c.Scope; s != at; s = scopes[s].Parent {
		if s < 0 || s >= len(scopes) || scopes[s].Function || scopes[s].Parent == s {
			return none, nil, none, false
		}
	}
	brecv, blinks := callChain(b.Value)
	if brecv.Kind != "member_expression" || brecv.Name != "storage" || brecv.Object == nil || len(blinks) != 1 || blinks[0].name != "from" || len(blinks[0].args) < 1 {
		return none, nil, none, false
	}
	return brecv, blinks, b.Value, true
}

// bucket reads `<client>.storage.from(name).<op>(...)`.
func (x supabaseCalls) bucket(c facts.ClientCall, recv facts.RouteExpr, links []chainLink, bound *constBound, followed bool) {
	arg := links[0].args[0]
	name, _, named := x.constName(c.Scope, arg)
	client := x.client(c, recv)
	if !client.proven || !named {
		if !followed {
			x.refusedBucket(c, client, arg, name, named)
		}
		return
	}
	project, reason, detail := x.projectOf()
	if len(links) < 2 {
		if !followed {
			x.tag("SB-S2/" + ReasonBuilderUnread)
			x.unknown(c, "SB-S2", supabase.KindBucket, name, ReasonBuilderUnread, "the bucket is not used in the same expression or function", bucketNamed(project, name))
		}
		return
	}
	op := links[1].name
	if _, ok := storageOps[op]; !ok {
		x.tag("SB-S2/" + ReasonStorageOpUnread)
		x.unknown(c, "SB-S2", supabase.KindBucket, name, ReasonStorageOpUnread, op, bucketNamed(project, name))
		return
	}
	if project == nil {
		x.unknown(c, "SB-S2", supabase.KindBucket, name, reason, detail, nil)
		return
	}
	kind := supabase.EdgeReadsBucket
	if storageOps[op] {
		kind = supabase.EdgeWritesBucket
	}
	if op == "copy" || op == "move" {
		if to, written, ok := x.destination(c, links[1]); written {
			// Another bucket receives the object: copy only reads this one.
			if op == "copy" {
				kind = supabase.EdgeReadsBucket
			}
			if ok {
				x.tag("SB-S2/destinationBucket")
				if target := x.declaredBucket(c, project, to); target != "" {
					x.claimBucket(c, client, recv, links, bound, supabase.EdgeWritesBucket, target, to, op)
				}
			} else {
				x.tag("SB-S2/" + ReasonBucketDynamic)
				x.unknown(c, "SB-S2", supabase.KindBucket, "", ReasonBucketDynamic, "the bucket the object goes to is not a literal", values(project.Buckets))
			}
		}
	}
	if target := x.declaredBucket(c, project, name); target != "" {
		x.claimBucket(c, client, recv, links, bound, kind, target, name, op)
	}
}

// destination reads the third argument of copy and move: written is false
// when the object stays in the bucket, ok when the other bucket is a literal
// or a bounded const.
func (x supabaseCalls) destination(c facts.ClientCall, call chainLink) (name string, written, ok bool) {
	if slices.ContainsFunc(call.args, func(a facts.RouteExpr) bool { return a.Kind == "spread_element" }) {
		return "", true, false
	}
	if len(call.args) < 3 || call.args[2].Kind == "undefined" {
		return "", false, false
	}
	o := call.args[2]
	if o.Kind != "object" || o.Spread() || o.Invalid() {
		return "", true, false
	}
	v, has := o.Properties()["destinationBucket"]
	if !has {
		return "", false, false
	}
	name, _, ok = x.constName(c.Scope, v)
	return name, true, ok
}

// declaredBucket is the project's bucket of a name, "" (with an unknown
// entry) when it declares none for certain.
func (x supabaseCalls) declaredBucket(c facts.ClientCall, project *supabase.Project, name string) string {
	refuse := func(reason, detail string) string {
		x.tag("SB-S2/" + reason)
		x.unknown(c, "SB-S2", supabase.KindBucket, name, reason, detail, bucketNamed(project, name))
		return ""
	}
	switch target := project.Buckets[name]; {
	case project.UncertainBuckets[name]:
		return refuse(ReasonBucketUncertain, "a migration may have deleted it")
	case target != "":
		return target
	case len(project.BucketGaps) > 0:
		return refuse(ReasonBucketListIncomplete, project.BucketGaps[0].Reason)
	}
	return refuse(ReasonBucketUnresolved, "after all migrations and config.toml in "+project.Dir+" there is no bucket "+name)
}

func bucketNamed(p *supabase.Project, name string) []string {
	if p == nil || p.Buckets[name] == "" {
		return nil
	}
	return []string{p.Buckets[name]}
}

// claimBucket is row SB-S2's branch.
func (x supabaseCalls) claimBucket(c facts.ClientCall, client supabaseClient, recv facts.RouteExpr, links []chainLink, bound *constBound, kind, target, name, op string) {
	form := "read"
	if kind == supabase.EdgeWritesBucket {
		form = "write"
	}
	if op == "getPublicUrl" {
		form = "url only"
	}
	x.tag("SB-S2/" + form)
	if bound != nil {
		x.tag("SB-S2/const bucket")
	}
	s := x.site(c, kind, target, []string{"SB-S2"}, client.assumptions([]string{"SB-V9"}))
	s.operation, s.urlOnly = op, op == "getPublicUrl"
	s.chain, s.receiver, s.name, s.consts, s.bound = links[1].call.Text, recv.Text, name, x.consts(c, links[:2]), bound
	x.a.calls = append(x.a.calls, s)
}

// refusedBucket is row SB-S3's branch.
func (x supabaseCalls) refusedBucket(c facts.ClientCall, client supabaseClient, arg facts.RouteExpr, name string, named bool) {
	if !client.proven {
		if named && x.declares() {
			x.tag("SB-S3/" + ReasonClientUnproven)
			p, _, _ := x.projectOf()
			x.unknown(c, "SB-S3", supabase.KindBucket, name, ReasonClientUnproven, client.detail, bucketNamed(p, name))
		}
		return
	}
	x.tag("SB-S3/" + ReasonBucketDynamic)
	var candidates []string
	if p, _, _ := x.projectOf(); p != nil {
		candidates = values(p.Buckets)
	}
	x.unknown(c, "SB-S3", supabase.KindBucket, "", ReasonBucketDynamic, firstLine(arg.Text), candidates)
}

// denoModule reads the package of a Deno import specifier.
var denoModule = regexp.MustCompile(`^(jsr:|npm:|https://esm\.sh/)/?(@supabase/[a-z-]+)(@[^/?]+)?/?(\?.*)?$`)

// clientModule is row SB-K2's branch: the npm package an import specifier
// of an edge function names: `jsr:@supabase/supabase-js@2`, `npm:...`,
// `https://esm.sh/...`, or a name every import map of the project's
// functions that defines it gives one of these. Any other specifier is
// returned as written.
func (l *supabaseLinker) clientModule(file, module string) string {
	if m := denoModule.FindStringSubmatch(module); m != nil {
		form := m[1]
		if strings.HasPrefix(form, "https") {
			form = "esm.sh"
		}
		l.in.tag("SB-K2/" + form)
		return m[2]
	}
	if module == "" || strings.HasPrefix(module, ".") || strings.HasPrefix(module, "/") {
		return module
	}
	p := l.edgeProject(file)
	if p == nil {
		return module
	}
	found := ""
	for _, target := range l.importMaps(p)[module] {
		m := denoModule.FindStringSubmatch(target)
		if m == nil || found != "" && found != m[2] {
			return module
		}
		found = m[2]
	}
	if found == "" {
		return module
	}
	l.in.tag("SB-K2/import map")
	return found
}

// edgeProject is the project whose functions directory holds a file.
func (l *supabaseLinker) edgeProject(file string) *supabase.Project {
	for _, p := range l.in.Supabase {
		if strings.HasPrefix(file, p.Dir+"/functions/") {
			return p
		}
	}
	return nil
}

// importMaps are the names the import maps under a project's functions
// define, each with every target.
func (l *supabaseLinker) importMaps(p *supabase.Project) map[string][]string {
	if m, ok := l.maps[p.Dir]; ok {
		return m
	}
	out := map[string][]string{}
	for file, source := range l.in.Sources {
		switch path.Base(file) {
		case "deno.json", "import_map.json":
		default:
			continue
		}
		if !strings.HasPrefix(file, p.Dir+"/functions/") {
			continue
		}
		var v struct {
			Imports map[string]string `json:"imports"`
		}
		if json.Unmarshal(source, &v) != nil {
			continue
		}
		for name, target := range v.Imports {
			out[name] = append(out[name], target)
		}
	}
	l.maps[p.Dir] = out
	return out
}

// keptClient is row SB-K3's branch: a module-level `let` that starts empty
// and to which the file assigns nothing but proven clients of one schema
// (a client built on first use and kept). It is that client wherever it is
// read, or still empty, and then the call fails.
func (l *supabaseLinker) keptClient(file, name string, w clientWalk) (supabaseClient, bool) {
	r := l.in.TypeScript[file].Routes
	if r == nil {
		return supabaseClient{}, false
	}
	for _, lazy := range r.LazyLets {
		if lazy.Name != name {
			continue
		}
		var out supabaseClient
		var list []supabaseClient
		for i, write := range lazy.Writes {
			c := l.supabaseClient(file, write.Scope, write.Value, w.next())
			if !c.proven {
				return supabaseClient{detail: "`" + name + "` is also given another value: " + c.detail}, true
			}
			if i > 0 && c.schema != out.schema {
				return supabaseClient{detail: "`" + name + "` is given clients of different schemas"}, true
			}
			list = append(list, c)
			out = c
		}
		if slices.ContainsFunc(list, func(c supabaseClient) bool { return c.given }) {
			if out = sameClient(list); !out.proven {
				return supabaseClient{detail: "`" + name + "` may hold one of several clients: " + out.detail}, true
			}
		}
		if !out.proven {
			return supabaseClient{}, false
		}
		l.in.tag("SB-K3/kept client")
		return out, true
	}
	return supabaseClient{}, false
}

// aggregateCalls builds one edge per (kind, owner, target) with every site
// as evidence, and the owners' supabase_access and supabase_access_unknown
// attributes.
func aggregateCalls(a analysis, out Output) Output {
	type key struct{ kind, owner, target string }
	groups := map[key][]callSite{}
	for _, s := range a.calls {
		k := key{s.kind, s.owner, s.target}
		groups[k] = append(groups[k], s)
	}
	keys := make([]key, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		x, y := keys[i], keys[j]
		if x.kind != y.kind {
			return x.kind < y.kind
		}
		if x.owner != y.owner {
			return x.owner < y.owner
		}
		return x.target < y.target
	})
	accesses := map[string][]SupabaseAccess{}
	for _, k := range keys {
		e := contract.Edge{Type: "edge", Kind: k.kind, Source: k.owner, Target: k.target, Provenance: "inferred", Confidence: SupabaseCallConfidence}
		sets := map[string]map[string]bool{}
		put := func(set, v string) {
			if v == "" {
				return
			}
			if sets[set] == nil {
				sets[set] = map[string]bool{}
			}
			sets[set][v] = true
		}
		var rests []string
		checked := slices.ContainsFunc(groups[k], func(s callSite) bool { return !slices.Contains(s.assumes, "SB-V10") })
		x := SupabaseAccess{Kind: k.kind, Target: k.target, URLOnly: true, Verification: VerificationOracle}
		for _, s := range groups[k] {
			e.Evidence = append(e.Evidence, contract.Evidence{File: s.file, Span: s.span})
			for _, r := range s.rows {
				put("rows", r)
			}
			for _, v := range s.assumes {
				if v != "SB-V10" || !checked {
					put("assumes", v)
					rests = append(rests, v)
				}
			}
			put("operations", s.operation)
			put("methods", s.method)
			put("subpaths", s.subpath)
			put("regions", s.region)
			x.MethodUnknown = x.MethodUnknown || s.noMethod
			x.URLOnly = x.URLOnly && s.urlOnly
		}
		sort.Slice(e.Evidence, func(i, j int) bool { return evidenceLess(e.Evidence[i], e.Evidence[j]) })
		e.Evidence = dedupEvidence(e.Evidence)
		e.Confidence = callConfidence(rests)
		x.Rows, x.Assumes = sortedSet(sets["rows"]), sortedSet(sets["assumes"])
		for _, l := range []struct {
			set string
			to  *[]string
		}{{"operations", &x.Operations}, {"methods", &x.Methods}, {"subpaths", &x.Subpaths}, {"regions", &x.Regions}} {
			if len(sets[l.set]) > 0 {
				*l.to = sortedSet(sets[l.set])
			}
		}
		out.Edges = append(out.Edges, e)
		accesses[k.owner] = append(accesses[k.owner], x)
	}
	for owner, list := range accesses {
		attrs(out, owner)["supabase_access"] = list
	}
	unknowns := map[string][]SupabaseUnknown{}
	for _, u := range a.callUnknowns {
		unknowns[u.owner] = append(unknowns[u.owner], u.entry)
	}
	for owner, list := range unknowns {
		sort.SliceStable(list, func(i, j int) bool {
			return evidenceLess(contract.Evidence{Span: list[i].Span}, contract.Evidence{Span: list[j].Span})
		})
		attrs(out, owner)["supabase_access_unknown"] = list
	}
	return out
}
