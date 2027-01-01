package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/graphvein/graphvein/internal/access"
	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/notread"
	routepaths "github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/extract/testcode"
	"github.com/graphvein/graphvein/internal/query"
	"github.com/graphvein/graphvein/internal/routeservice"
	"github.com/graphvein/graphvein/internal/shownhash"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
	"github.com/graphvein/graphvein/internal/traverse"
	"github.com/graphvein/graphvein/internal/uncalled"
)

// This file holds the API section endpoints (ADR 0042, docs/cli/serve.md):
// GET /api/v0/api/endpoints, /api/v0/api/endpoint and /api/v0/api/calls;
// flow.go adds /api/v0/api/flow (ADR 0045).
// They are read-only and uncached: every request reads the store after it
// arrives.

// errIndexChanged reports that the runs changed during both read attempts.
var errIndexChanged = errors.New("the index changed while reading; retry")

// apiError is a client error answered with the error envelope.
type apiError struct {
	status  int
	code    string
	message string
}

func (e *apiError) Error() string { return e.message }

func badRequest(format string, args ...any) error {
	return &apiError{http.StatusBadRequest, "bad_request", fmt.Sprintf(format, args...)}
}

// apiHandler serves one API section endpoint. compute parses the request
// (failing with an *apiError before any read) and returns a read function;
// the handler runs that function inside the consistency check.
type apiHandler struct {
	// services are the services of routes, kept while the run is the same.
	services serviceCache
	opt      Options
	compute  func(h *apiHandler, q url.Values) (readFunc, error)
}

// readFunc reads one response body. runs are the runs read before it.
type readFunc func(ctx context.Context, rd *reader, runs []store.Run) (any, error)

func (h *apiHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	read, err := h.compute(h, r.URL.Query())
	var body any
	if err == nil {
		body, err = h.consistent(ctx, read)
	}
	if ctx.Err() != nil {
		cancelled(w, ctx)
		return
	}
	var ae *apiError
	switch {
	case err == nil:
		if strings.HasPrefix(r.URL.Path, "/api/v0/schema/") {
			body = plainAnswer{body}
		}
		writeJSON(w, http.StatusOK, body)
	case errors.As(err, &ae):
		writeError(w, ae.status, ae.code, ae.message)
	case errors.Is(err, errIndexChanged):
		writeError(w, http.StatusServiceUnavailable, "index_changed", err.Error())
	default:
		logFailure(h.opt.logger(), r, err)
		writeError(w, http.StatusInternalServerError, "store_error", err.Error())
	}
}

// consistent runs read between two reads of the runs. Store reads are
// separate transactions, so an ingest may commit between them; when the
// latest run or the run count differs afterwards, the whole read is
// repeated once, then the request fails with errIndexChanged.
func (h *apiHandler) consistent(ctx context.Context, read readFunc) (any, error) {
	rd := &reader{ctx: ctx, s: h.opt.Store, repo: h.opt.Repository}
	for attempt := 0; attempt < 2; attempt++ {
		before, err := rd.runs()
		if err != nil {
			return nil, err
		}
		body, err := read(ctx, rd, before)
		if err != nil {
			return nil, err
		}
		after, err := rd.runs()
		if err != nil {
			return nil, err
		}
		if sameRuns(before, after) {
			return body, nil
		}
	}
	return nil, errIndexChanged
}

// sameRuns compares the run count and the latest run's ID and finish time.
func sameRuns(a, b []store.Run) bool {
	if len(a) != len(b) {
		return false
	}
	la, lb := latestStoreRun(a), latestStoreRun(b)
	if la == nil || lb == nil {
		return la == nil && lb == nil
	}
	return la.ID == lb.ID && la.FinishedAt == lb.FinishedAt
}

// reader wraps the store reads of one request with error context.
type reader struct {
	ctx  context.Context
	s    store.Store
	repo string
}

// testRules adds the files that the last index run found to be test code
// (package testcode) to the user's rules, so a page sorts code as that run did.
func (rd *reader) testRules(rules testscope.Rules) (testscope.Rules, error) {
	return testcode.WithStored(rd.ctx, rd.s, rd.repo, rules)
}

// keepingKinds is the reader for an answer that several parts read the same
// kinds of nodes for: each kind is read from the store once. No part may
// change what a node holds.
func (rd *reader) keepingKinds() *reader {
	return &reader{ctx: rd.ctx, s: &kindsKept{Store: rd.s, kinds: map[string][]contract.Node{}}, repo: rd.repo}
}

type kindsKept struct {
	store.Store
	mu    sync.Mutex
	kinds map[string][]contract.Node
}

func (k *kindsKept) Nodes(ctx context.Context, repository string, q store.Query) ([]contract.Node, error) {
	if q.Kind == "" || q != (store.Query{Kind: q.Kind}) {
		return k.Store.Nodes(ctx, repository, q)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	key := repository + "\x00" + q.Kind
	list, ok := k.kinds[key]
	if !ok {
		var err error
		if list, err = k.Store.Nodes(ctx, repository, q); err != nil {
			return nil, err
		}
		k.kinds[key] = list
	}
	return slices.Clone(list), nil
}

func (rd *reader) runs() ([]store.Run, error) {
	runs, err := rd.s.Runs(rd.ctx, rd.repo)
	if err != nil {
		return nil, fmt.Errorf("reading runs: %w", err)
	}
	return runs, nil
}

// withheldSites reads the sites of the route registrations whose path the
// Go linker withholds (couldn't-read row CR-44), so a view says "path
// withheld" for them rather than "path not known".
func (rd *reader) withheldSites() (map[routepaths.RouteSite]bool, error) {
	diagnostics, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, []string{routepaths.WithheldCode}, nil)
	if err != nil {
		return nil, fmt.Errorf("reading withheld route registrations: %w", err)
	}
	return routepaths.WithheldSites(diagnostics), nil
}

func (rd *reader) nodes(kind string) ([]contract.Node, error) {
	nodes, err := rd.s.Nodes(rd.ctx, rd.repo, store.Query{Kind: kind})
	if err != nil {
		return nil, fmt.Errorf("reading %s nodes: %w", kind, err)
	}
	if kind == httpTransport.CallKind {
		for i := range nodes {
			settleCall(&nodes[i])
		}
	}
	return nodes, nil
}

// columnsWithoutModelClaims reads every column node, a model column
// without its claims: /schema/sets never shows them, and decoding every
// model claim made langflow's /schema/sets about 30 % slower (ADR 0057).
func (rd *reader) columnsWithoutModelClaims() ([]contract.Node, error) {
	nodes, err := rd.s.NodesWithoutModelClaims(rd.ctx, rd.repo, store.Query{Kind: "column"})
	if err != nil {
		return nil, fmt.Errorf("reading column nodes: %w", err)
	}
	return nodes, nil
}

func (rd *reader) byIdentity(ids []string) (map[string]contract.Node, error) {
	out := map[string]contract.Node{}
	if len(ids) == 0 {
		return out, nil
	}
	nodes, err := rd.s.NodesByIdentity(rd.ctx, rd.repo, distinct(ids))
	if err != nil {
		return nil, fmt.Errorf("reading nodes by identity: %w", err)
	}
	for _, n := range nodes {
		settleCall(&n)
		out[n.Identity] = n
	}
	return out, nil
}

func (rd *reader) edges(ids []string, kind string, dir store.Direction) ([]contract.Edge, error) {
	if len(ids) == 0 {
		return []contract.Edge{}, nil
	}
	edges, err := rd.s.Edges(rd.ctx, rd.repo, ids, []string{kind}, dir)
	if err != nil {
		return nil, fmt.Errorf("reading %s %s edges: %w", dir, kind, err)
	}
	return edges, nil
}

// languages is the set of the stored files' languages, which decides
// whether a CLI or MCP transport is read for this repository
// (entrypoint.TransportReadIn, rows EF-30 and EF-36).
func (rd *reader) languages() (map[string]bool, error) {
	files, err := rd.s.Files(rd.ctx, rd.repo)
	if err != nil {
		return nil, fmt.Errorf("reading files: %w", err)
	}
	out := map[string]bool{}
	for _, f := range files {
		out[f.Language] = true
	}
	return out, nil
}

func (rd *reader) fileHashes() (map[string]string, error) {
	hashes, err := rd.s.FileHashes(rd.ctx, rd.repo)
	if err != nil {
		return nil, fmt.Errorf("reading file hashes: %w", err)
	}
	return hashes, nil
}

// containers maps each identity in ids to its incoming stored contains
// edge (the first by source identity when there are several). The owner of
// a call (/endpoint) and the enclosing function of an owner (/flow, ADR
// 0045) both use this rule.
func (rd *reader) containers(ids []string) (map[string]contract.Edge, error) {
	edges, err := rd.edges(ids, "contains", store.Incoming)
	if err != nil {
		return nil, err
	}
	first := map[string]contract.Edge{}
	for _, e := range edges {
		if cur, ok := first[e.Target]; !ok || e.Source < cur.Source {
			first[e.Target] = e
		}
	}
	return first, nil
}

// owners maps each call identity to the source of its incoming contains
// edge (the first by identity when there are several).
func (rd *reader) owners(callIDs []string) (map[string]*ownerRef, error) {
	first, err := rd.containers(callIDs)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(first))
	for _, e := range first {
		ids = append(ids, e.Source)
	}
	nodes, err := rd.byIdentity(ids)
	if err != nil {
		return nil, err
	}
	out := map[string]*ownerRef{}
	for call, e := range first {
		if n, ok := nodes[e.Source]; ok {
			out[call] = &ownerRef{ID: n.Identity, Kind: n.Kind, QualifiedName: n.QualifiedName}
		}
	}
	return out, nil
}

func distinct(ids []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

func identities(nodes []contract.Node) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.Identity
	}
	return out
}

// Shared response parts.

// ownerRef names the function, method or file that contains a call.
type ownerRef struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	QualifiedName string `json:"qualified_name"`
}

// edgeRef copies an edge's precision as stored.
type edgeRef struct {
	Kind       string  `json:"kind"`
	Provenance string  `json:"provenance"`
	Confidence float64 `json:"confidence"`
}

func refOf(e contract.Edge) edgeRef {
	return edgeRef{Kind: e.Kind, Provenance: e.Provenance, Confidence: e.Confidence}
}

// routeEdgeRef is an HTTP call edge with the match tier of the path entry
// that links to the endpoint.
type routeEdgeRef struct {
	edgeRef
	Match *string `json:"match"`
}

// ideStatus says whether IDE links could be built for this response, and
// the button label of the editor that built them (ADR 0044): the explicit or
// preset label, or null when the template is the user's own, so clients
// fall back to recognising the link's scheme. Editor and Source say which
// rule of the precedence in ADR 0050 chose that editor.
type ideStatus struct {
	Available bool    `json:"available"`
	Error     *string `json:"error"`
	Label     *string `json:"label"`
	// Editor is the preset whose format built the links; null for a
	// custom repository template or when no links could be built.
	Editor *string `json:"editor"`
	// Source is ideSourceRequest, ideSourceRepository or ideSourceBuiltin.
	Source string `json:"source"`
}

// presentedNode is a stored node, attributes verbatim, plus presentation:
// an IDE link, the current state of its file and, for call nodes, the
// source root of the calling site.
type presentedNode struct {
	query.Node
	FileState  *query.FileState `json:"file_state"`
	SourceRoot *string          `json:"source_root,omitempty"`
}

// presenter presents nodes for one request. A configuration error without
// an editor parameter drops every IDE link but keeps the data and the file
// states.
type presenter struct {
	p      *query.Presenter
	ide    ideStatus
	hashes map[string]string
	roots  *rootFinder
	// noCheckout presents a project member without a checkout here: no
	// file state (null, never "missing": the file is not known to be
	// gone) and no editor link.
	noCheckout bool
}

func (h *apiHandler) newPresenter(hashes map[string]string, editor *editorChoice) *presenter {
	return h.newPresenterReading(hashes, editor, nil)
}

// newPresenterReading is newPresenter with file reads done by read (nil:
// plain reads below the root). editor is the preset the request named
// (nil: none); it replaces the repository's ide setting (ADR 0050).
func (h *apiHandler) newPresenterReading(hashes map[string]string, editor *editorChoice, read func(string) ([]byte, error)) *presenter {
	ide, ideConfig := resolveIDE(h.opt, editor)
	if h.opt.noCheckout {
		// Nothing is read from disk: the member's files are elsewhere.
		read = func(string) ([]byte, error) { return nil, errNoCheckout }
	}
	qp := query.NewPresenter(h.opt.Root, ideConfig)
	if read != nil {
		qp = query.NewPresenterWithReader(h.opt.Root, ideConfig, read)
	}
	return &presenter{p: qp, ide: ide, hashes: hashes, roots: newRootFinder(hashes), noCheckout: h.opt.noCheckout}
}

func (p *presenter) node(n contract.Node) presentedNode {
	out := presentedNode{Node: p.p.Node(n, p.hashes[n.File])}
	out.ContentHash = shownhash.Of(out.ContentHash)
	if !p.ide.Available {
		out.IDE = nil
	}
	if n.File != "." && !p.noCheckout {
		state := p.p.FileState(n.File, p.hashes[n.File])
		out.FileState = &state
	}
	return out
}

func (p *presenter) call(n contract.Node) presentedNode {
	out := p.node(n)
	root := p.roots.find(n.File).root
	out.SourceRoot = &root
	return out
}

// Parameters.

// param returns a query parameter that may appear at most once.
func param(q url.Values, name string) (value string, present bool, err error) {
	values, present := q[name]
	if len(values) > 1 {
		return "", true, badRequest("parameter %s is given more than once", name)
	}
	if !present {
		return "", false, nil
	}
	return values[0], true, nil
}

func scopeParam(q url.Values) (string, error) {
	v, present, err := param(q, "scope")
	if err != nil || !present {
		return scopeProduction, err
	}
	switch v {
	case scopeProduction, scopeTest, scopeDocumentation, scopeWithDocumentation, scopeAll:
		return v, nil
	}
	return "", badRequest("scope must be production, test, documentation, with_documentation or all, not %q", v)
}

func rootParam(q url.Values) (*string, error) {
	v, present, err := param(q, "root")
	if err != nil || !present {
		return nil, err
	}
	return &v, nil
}

func transportParam(q url.Values, allowAll bool) ([]transport, string, error) {
	v, present, err := param(q, "transport")
	if err != nil {
		return nil, "", err
	}
	if !present && allowAll {
		v = "all"
	}
	if v == "all" && allowAll {
		return transports, v, nil
	}
	for _, t := range transports {
		if t.Name == v {
			return []transport{t}, v, nil
		}
	}
	if !present {
		return nil, "", badRequest("parameter transport is required: %s", transportNames())
	}
	if allowAll {
		return nil, "", badRequest("transport must be all, %s, not %q", transportNames(), v)
	}
	return nil, "", badRequest("transport must be %s, not %q", transportNames(), v)
}

// indexOf is the last run as /api/v0/status reports it; nil when not
// indexed.
func indexOf(runs []store.Run) *lastRun { return latestRun(runs) }

// GET /api/v0/api/endpoints

type endpointsResponse struct {
	APIVersion int      `json:"api_version"`
	Repository string   `json:"repository"`
	Index      *lastRun `json:"index"`
	Scope      string   `json:"scope"`
	Root       *string  `json:"root"`
	// Tier echoes the tier parameter (row EF-31) when the answer holds a
	// CLI or MCP transport that is extracted; the call transports have no
	// tiers.
	Tier       string             `json:"tier,omitempty"`
	Transports []transportSummary `json:"transports"`
	// Assumptions lists, with its text, every assumption id an inferred
	// row of the answer names (row EF-32); absent when no row is inferred.
	Assumptions []assumptionDoc `json:"assumptions,omitempty"`
	// Services are the services and folders the listed HTTP routes belong
	// to, with route counts (ADR 0116, rows RS-1..RS-9); absent unless two
	// known services own listed routes. Each row's service names its key.
	Services []routeservice.Count `json:"services,omitempty"`
	// Premise is the standing premise of every CLI and MCP record, fact
	// and inferred (row EF-38): present once when the answer holds the
	// CLI or MCP transport read for the repository, absent otherwise.
	Premise *assumptionDoc `json:"premise,omitempty"`
	// LoginChecks states once, with the number of routes, each assumption
	// and reason that the rows' login checks refer to by id.
	LoginChecks *access.Stated `json:"login_checks,omitempty"`
}

type transportSummary struct {
	Transport  string   `json:"transport"`
	Frameworks []string `json:"frameworks"`
	// EndpointCount is null when the transport is not extracted
	// (NotExtracted): 0 would read as "none".
	EndpointCount *int `json:"endpoint_count"`
	// NotExtracted, when set, says why the transport's records are not
	// extracted (T104 row EF-30): no merged language family reads the
	// transport in a language of this repository (only Go is merged). The
	// count is null and the endpoints list is empty, which is not "none".
	NotExtracted *string `json:"not_extracted,omitempty"`
	// LanguagesNotRead names, for a CLI or MCP transport that is read,
	// the language families of the repository's code that do not read it
	// (row EF-36: TypeScript, Python and Rust while only Go is merged),
	// and Partial says what that means for the list: the count covers the
	// read languages only, so it is not "none" for the others. Both are
	// absent when every language of the repository that has a family is
	// read.
	LanguagesNotRead []string `json:"languages_not_read,omitempty"`
	// LanguagesRead names, beside LanguagesNotRead, the families that do
	// read the transport (row EF-36), so a view can say where a 0 was
	// looked for ("none in Go") instead of a bare "none".
	LanguagesRead []string `json:"languages_read,omitempty"`
	Partial       *string  `json:"partial,omitempty"`
	// RegistrationsNotRead are, for a CLI or MCP transport, the commands or
	// tools found and not read (row EF-129); absent when there are none.
	RegistrationsNotRead *registrationsNotRead `json:"registrations_not_read,omitempty"`
	// PathAssumptions are the texts of the assumptions that the rows' paths
	// with an unknown prefix name (prefix_unknown.assumptions), each once.
	PathAssumptions []assumptionDoc `json:"path_assumptions,omitempty"`
	// NotRead is what the transport's list leaves out (row FN-S13): always for
	// CLI commands and MCP tools, for the other transports when no endpoint is
	// listed. An empty list is then not "none".
	NotRead *notReadHere `json:"not_read,omitempty"`
	// FactCount and InferredCount split a CLI or MCP transport's records
	// in scope by tier (row EF-31); set only in an answer that is not fact
	// only, so a fact answer holds fact counts alone. EndpointCount counts
	// the rows of the requested tier.
	// InferredCount counts the inferred records (those the fact tier does
	// not claim at all) and RefinedCount the fact records with an inferred
	// refinement (row EF-18), which FactCount counts as facts.
	FactCount     *int `json:"fact_count,omitempty"`
	InferredCount *int `json:"inferred_count,omitempty"`
	RefinedCount  *int `json:"refined_count,omitempty"`
	// ProgramCount is, for the CLI transport, how many of the listed
	// commands are a program's root (empty path): the program itself, not
	// one of its commands (T104 review RG, D5; row EF-23). EndpointCount
	// minus ProgramCount is the number of commands below the programs.
	ProgramCount *int `json:"program_count,omitempty"`
	// CallsModelled is false for the transports whose callers are not
	// modelled (CLI commands and MCP tools, T104 row EF-22); their
	// NeverCalled is null and their calls are all zero.
	CallsModelled bool            `json:"calls_modelled"`
	NeverCalled   *int            `json:"never_called"`
	Calls         callCounts      `json:"calls"`
	Roots         []rootCounts    `json:"roots"`
	OpenAPI       *openAPISummary `json:"openapi"`
	Endpoints     any             `json:"endpoints"`
	// Precision and CallersPrecision are the transport's scope labels, the
	// same as /endpoint's for each of its endpoints (T020): the summary
	// strip shows them without a client-side join.
	Precision        scopeLabel `json:"precision"`
	CallersPrecision scopeLabel `json:"callers_precision"`
	// NeverCalledInProject (serve --project, HTTP only) counts the routes
	// with neither a caller in the repository nor a project link:
	// never_called alone counts routes only other members call.
	NeverCalledInProject *int `json:"never_called_in_project,omitempty"`
	// PossiblyCalledInProject (serve --project, HTTP only) counts the
	// routes with neither a caller nor a project link that calls of other
	// members may still reach: candidates of an ambiguous outcome, or of
	// an incomplete one (T022 review). They are "possibly called
	// (ambiguous across repositories)", not never called.
	PossiblyCalledInProject *int `json:"possibly_called_in_project,omitempty"`
	// ProjectLinkedCalls (serve --project, HTTP only) counts the calls of
	// the scope and root that a stored project link connects to a route of
	// another member (T022 B9); calls.by_status keeps the repository's own
	// statuses.
	ProjectLinkedCalls *int `json:"project_linked_calls,omitempty"`
	// DocumentationLeftOut (production scope, T124 row DS-A1) counts the
	// calls in documentation examples the counts above leave out; absent
	// when there is none.
	DocumentationLeftOut *documentationLeftOut `json:"documentation_left_out,omitempty"`
	// Uncalled (HTTP routes, ADR 0114) counts the rows without a linked
	// caller by verdict and names once what all of them share: the client
	// code that is not read and the calls whose address is not known.
	// Absent when every row has a caller.
	Uncalled *uncalled.Summary `json:"uncalled,omitempty"`
}

// documentationLeftOut is what production scope left out of a transport's
// counts because it is in documentation examples (row DS-A1): the calls,
// the endpoints whose only stored callers they are (counted in
// never_called), and how to see them.
type documentationLeftOut struct {
	Calls                     int    `json:"calls"`
	CalledOnlyByDocumentation int    `json:"called_only_by_documentation"`
	How                       string `json:"how"`
}

// documentationCallers is an endpoint's callers in documentation
// examples that production scope left out, and how to see them.
type documentationCallers struct {
	Count int    `json:"count"`
	How   string `json:"how"`
}

// documentationHow is how to see what production scope left out.
const documentationHow = "scope=with_documentation"

// leftOutOf builds the transport's documentation_left_out (row DS-A1).
func leftOutOf(cov coverage) *documentationLeftOut {
	if cov.DocumentationCalls == 0 {
		return nil
	}
	out := &documentationLeftOut{Calls: cov.DocumentationCalls, How: documentationHow}
	for _, e := range cov.Endpoints {
		if cov.Callers[e.Identity] == 0 && cov.DocumentationCallers[e.Identity] > 0 {
			out.CalledOnlyByDocumentation++
		}
	}
	return out
}

type openAPISummary struct {
	Specs               int `json:"specs"`
	DocumentedEndpoints int `json:"documented_endpoints"`
}

type routeRow struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Method    *string `json:"method"`
	Path      *string `json:"path"`
	PathCount int     `json:"path_count"`
	// PrefixUnknown (T033 row UP-29) is set when Path is null and the
	// route has a path whose prefix the code does not fix: the known part
	// with the prefix marked, never a full path. PathCount counts full
	// paths only.
	PrefixUnknown *routePrefixView `json:"prefix_unknown,omitempty"`
	Pattern       *string          `json:"pattern"`
	Framework     *string          `json:"framework"`
	File          string           `json:"file"`
	Line          *int             `json:"line"`
	Scope         any              `json:"scope"`
	CallerCount   int              `json:"caller_count"`
	// DocumentationCallerCount (production scope, row DS-A1) counts the
	// callers in documentation examples caller_count leaves out.
	DocumentationCallerCount int      `json:"documentation_caller_count,omitempty"`
	Documented               bool     `json:"documented"`
	Flags                    []string `json:"flags"`
	// ProjectCallerCount (serve --project only) counts the calls of other
	// members linked to the route by the stored link pass.
	ProjectCallerCount *int `json:"project_caller_count,omitempty"`
	// ProjectPossibleCallerCount (serve --project only) counts the calls of
	// other members that may call the route without a link (ambiguous or
	// incomplete outcomes).
	ProjectPossibleCallerCount *int `json:"project_possible_caller_count,omitempty"`
	// Shape is the compact request/response shape (section states and
	// item counts, routeshape.Summary); absent when the route has no
	// stored shape, which means every section is not read.
	Shape *routeshape.Summary `json:"shape,omitempty"`
	// Service is the key of the service or folder the row belongs to
	// (the answer's services); absent when services are not shown.
	Service string `json:"service,omitempty"`
	// Place tells a route from another one with its method and path (row
	// RS-21): the application folder, or the file's name within one folder;
	// absent otherwise, and when services are shown.
	Place string `json:"place,omitempty"`
	// Uncalled is the verdict of a route without a caller here, in the
	// project or among project_possible_caller_count (ADR 0114); absent
	// otherwise.
	Uncalled *uncalled.Brief `json:"uncalled,omitempty"`
	// LoginCheck is the route's login check with the user's declarations
	// applied (ADR 0131).
	LoginCheck *access.Brief `json:"login_check,omitempty"`
}

// routePrefixView is the unknown-prefix path a route row shows (T033 rows
// UP-29, NX-R4 under decision U6): Path is its display form ("…" for the
// prefix the code does not fix, "…/api/hosts/{host}/logs/stream"), Reason
// the stored reason code with its wording, Hop the unresolved mount the
// entry comes from (null for a generated server or a Next.js basePath)
// and Count the route's unknown-prefix paths.
type routePrefixView struct {
	Path       string  `json:"path"`
	Reason     string  `json:"reason"`
	ReasonText string  `json:"reason_text"`
	Hop        *string `json:"hop"`
	Count      int     `json:"count"`
	// Assumptions are the ids the shown path rests on (NX-V4); the endpoint
	// list says their texts once, in path_assumptions.
	Assumptions []string `json:"assumptions,omitempty"`
}

// routePrefix is a route row's unknown-prefix view in scope, or nil when
// the row shows a full path or the route has no unknown-prefix path.
func routePrefix(n contract.Node, scope string) *routePrefixView {
	if routePath(n, scope) != nil {
		return nil
	}
	list := routepaths.PrefixUnknownPaths(n.Attributes)
	shown := routepaths.ShownPrefixPath(list, scope)
	if shown == nil {
		return nil
	}
	return &routePrefixView{Path: shown.Path, Reason: shown.Reason, ReasonText: shownPrefixReason(*shown), Hop: shown.Hop, Count: len(list), Assumptions: shown.Assumptions}
}

// shownPrefixReason is the reason text of a shown unknown-prefix path: the
// route's own, else the one of its reason code.
func shownPrefixReason(p routepaths.PrefixUnknownPath) string {
	if p.Text != "" {
		return "prefix unknown: " + p.Text
	}
	return prefixReasonText(p.Reason)
}

// prefixReasonText words an unknown-prefix reason, "prefix unknown: ...".
func prefixReasonText(code string) string {
	if text, ok := routepaths.PrefixReasonText[code]; ok {
		return "prefix unknown: " + text
	}
	return "prefix unknown"
}

// actionRow is one server action of the endpoint list (T024b).
type actionRow struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Action      *string  `json:"action"`
	ActionScope *string  `json:"action_scope"`
	Form        *string  `json:"form"`
	Handler     *string  `json:"handler"`
	Framework   *string  `json:"framework"`
	File        string   `json:"file"`
	Line        *int     `json:"line"`
	Scope       any      `json:"scope"`
	CallerCount int      `json:"caller_count"`
	Flags       []string `json:"flags"`
	// Service is as a route row's.
	Service string `json:"service,omitempty"`
	// LoginCheck is as a route row's.
	LoginCheck *access.Brief `json:"login_check,omitempty"`
}

// procedureRow is one remote procedure of the endpoint list (ADR 0104).
type procedureRow struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Path is the path a client calls it by; Paths lists every one when a
	// server has it at several.
	Path  *string  `json:"path"`
	Paths []string `json:"paths"`
	// ProcedureType is query, mutation or subscription.
	ProcedureType *string  `json:"procedure_type"`
	Status        *string  `json:"status"`
	Handler       *string  `json:"handler"`
	Framework     *string  `json:"framework"`
	File          string   `json:"file"`
	Line          *int     `json:"line"`
	Scope         any      `json:"scope"`
	CallerCount   int      `json:"caller_count"`
	Flags         []string `json:"flags"`
	// Service is as a route row's.
	Service string `json:"service,omitempty"`
	// LoginCheck is as a route row's.
	LoginCheck *access.Brief `json:"login_check,omitempty"`
}

type commandRow struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Command     *string  `json:"command"`
	Registry    *string  `json:"registry"`
	CfgGated    bool     `json:"cfg_gated"`
	TestOnly    bool     `json:"test_only"`
	Unreachable bool     `json:"unreachable"`
	Plugin      *string  `json:"plugin"`
	Handler     *string  `json:"handler"`
	Framework   *string  `json:"framework"`
	File        string   `json:"file"`
	Line        *int     `json:"line"`
	Scope       any      `json:"scope"`
	CallerCount int      `json:"caller_count"`
	Flags       []string `json:"flags"`
	// Service is as a route row's.
	Service string `json:"service,omitempty"`
}

func lineOf(n contract.Node) *int {
	if n.Span == nil {
		return nil
	}
	line := n.Span.StartLine
	return &line
}

func computeEndpoints(h *apiHandler, q url.Values) (readFunc, error) {
	scope, err := scopeParam(q)
	if err != nil {
		return nil, err
	}
	selected, name, err := transportParam(q, true)
	if err != nil {
		return nil, err
	}
	tier, err := tierParam(q, tierFact)
	if err != nil {
		return nil, err
	}
	root, err := rootParam(q)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		rd = rd.keepingKinds()
		languages, err := rd.languages()
		if err != nil {
			return nil, err
		}
		selected := selected
		if name == "all" {
			// Row EF-30: a transport no merged family reads for this
			// repository's languages is not in "all".
			selected = slices.DeleteFunc(slices.Clone(selected), func(t transport) bool {
				read, _ := transportExtracted(t, languages)
				return !read
			})
		}
		hashes, err := rd.fileHashes()
		if err != nil {
			return nil, err
		}
		roots := newRootFinder(hashes)
		out := endpointsResponse{Repository: h.opt.Repository, Index: indexOf(runs), Scope: scope, Root: root, Transports: []transportSummary{}}
		rules := testscope.Rules{}
		if cfg, err := h.opt.loadConfig(); err == nil {
			rules = cfg.Tests
		}
		if rules, err = rd.testRules(rules); err != nil {
			return nil, err
		}
		registrations, err := registrationsIn(rd, scope, rules)
		if err != nil {
			return nil, err
		}
		var notRead *archNotRead
		var assumed []string
		for _, t := range selected {
			read, unread := transportExtracted(t, languages)
			if !read {
				out.Transports = append(out.Transports, notExtractedSummary(runs, t))
				continue
			}
			if t.NoCalls {
				out.Tier = tier
				out.Premise = premiseDoc()
			}
			summary, ids, err := summarize(rd, t, scope, root, roots, tier)
			if err == nil && t.NoCalls {
				summary.RegistrationsNotRead = registrationsOf(registrations, t.Name)
			}
			if areas := notReadIn[t.Name]; err == nil && areas != nil && (t.NoCalls || summary.EndpointCount != nil && *summary.EndpointCount == 0) {
				if notRead == nil {
					n, readErr := readNotRead(rd, out.Index, rules, scope)
					if readErr != nil {
						return nil, readErr
					}
					notRead = &n
				}
				here := *notRead
				if root != nil && !t.NoCalls {
					here = here.inService(func(file string) bool { return roots.find(file).root == *root })
				}
				if t.Name == httpTransport.Name && summary.Calls.Total == 0 {
					areas = append(slices.Clone(areas), notread.AreaRequests)
				}
				summary.NotRead = here.of(areas...)
			}
			if len(unread) > 0 {
				text := partialText(t, unread)
				summary.LanguagesNotRead, summary.Partial = unread, &text
				summary.LanguagesRead = entrypoint.TransportFamilies(t.Name)
			}
			assumed = append(assumed, ids...)
			if err != nil {
				return nil, err
			}
			endpoints, err := rd.nodes(t.EndpointKind)
			if err != nil {
				return nil, err
			}
			summary.Precision, summary.CallersPrecision = endpointLabels(runs, t, endpoints)
			if rows, ok := summary.Endpoints.([]routeRow); ok && h.opt.project != nil {
				counts, err := h.opt.project.projectCallerCounts(ctx, h.opt.Repository)
				if err != nil {
					return nil, err
				}
				ids := make([]string, 0, len(rows))
				for _, r := range rows {
					ids = append(ids, r.ID)
				}
				possible, err := h.opt.project.projectPossibleCounts(ctx, h.opt.Repository, ids)
				if err != nil {
					return nil, err
				}
				never, maybe := 0, 0
				for i := range rows {
					n, m := counts[rows[i].ID], possible[rows[i].ID]
					rows[i].ProjectCallerCount = &n
					rows[i].ProjectPossibleCallerCount = &m
					switch {
					case n > 0 || rows[i].CallerCount > 0:
					case m > 0:
						// T022 review: a route only ambiguous or incomplete
						// calls may reach is not "never called".
						maybe++
					default:
						never++
					}
				}
				summary.NeverCalledInProject = &never
				summary.PossiblyCalledInProject = &maybe
			}
			if h.opt.project != nil && t.Name == httpTransport.Name {
				// T022 B9: the calls of this scope and root that the project
				// links into another member's route, so a view does not
				// read the repository's "unmatched" as the project's.
				linked, err := h.opt.project.projectLinkedCalls(ctx, h.opt.Repository)
				if err != nil {
					return nil, err
				}
				calls, err := rd.nodes(t.CallKind)
				if err != nil {
					return nil, err
				}
				n := 0
				for _, c := range calls {
					if linked[c.Identity] && inScope(c, scope) && (root == nil || roots.find(c.File).root == *root) {
						n++
					}
				}
				summary.ProjectLinkedCalls = &n
				status, err := h.opt.project.projectStatusFunc(ctx, h.opt.Repository)
				if err != nil {
					return nil, err
				}
				addProjectCounts(&summary, calls, scope, root, roots, status)
			}
			checked, err := h.addLoginChecks(ctx, rd, summary.Endpoints, endpoints)
			if err != nil {
				return nil, err
			}
			out.LoginChecks = checked.With(out.LoginChecks)
			if rows, ok := summary.Endpoints.([]routeRow); ok {
				if err := h.addUncalled(rd, runs, &summary, rows, endpoints, scope, root); err != nil {
					return nil, err
				}
			}
			out.Transports = append(out.Transports, summary)
		}
		if err := addServices(rd, &out, h.opt.serviceFolders()); err != nil {
			return nil, err
		}
		out.Assumptions = assumptionDocs(assumed, nil)
		return out, nil
	}, nil
}

// summarize counts one transport and lists its endpoints. For a CLI or
// MCP transport it lists the rows of the requested tier and returns the
// assumption ids its inferred rows name.
func summarize(rd *reader, t transport, scope string, root *string, roots *rootFinder, tier string) (transportSummary, []string, error) {
	endpoints, err := rd.nodes(t.EndpointKind)
	if err != nil {
		return transportSummary{}, nil, err
	}
	if t.NoCalls {
		summary, assumed := summarizeEntry(t, endpoints, scope, roots, tier)
		return summary, assumed, nil
	}
	summary, err := summarizeCalls(rd, t, endpoints, scope, root, roots)
	return summary, nil, err
}

// summarizeCalls is summarize for a transport whose calls are modelled.
func summarizeCalls(rd *reader, t transport, endpoints []contract.Node, scope string, root *string, roots *rootFinder) (transportSummary, error) {
	calls, err := rd.nodes(t.CallKind)
	if err != nil {
		return transportSummary{}, err
	}
	edges, err := rd.edges(identities(endpoints), t.CallEdge, store.Incoming)
	if err != nil {
		return transportSummary{}, err
	}
	cov := countCoverage(endpoints, calls, edges, scope, root, roots)
	out := transportSummary{
		Transport:     t.Name,
		Frameworks:    frameworksOf(cov.Endpoints, t.FrameworkAttr),
		EndpointCount: newPtr(len(cov.Endpoints)),
		CallsModelled: true,
		NeverCalled:   &cov.NeverCalled,
		Calls:         cov.Calls,
		Roots:         cov.Roots,
		// Row DS-A1: what production scope left out, said.
		DocumentationLeftOut: leftOutOf(cov),
	}
	if t.Name == actionTransport.Name {
		rows := make([]actionRow, 0, len(cov.Endpoints))
		for _, n := range cov.Endpoints {
			if cov.Callers[n.Identity] == 0 && unreadUses(n) {
				// May be called through an unread use: not never called.
				*out.NeverCalled--
			}
			rows = append(rows, actionRow{
				ID: n.Identity, Name: n.Name, Action: stringAttr(n, "action"), ActionScope: stringAttr(n, "action_scope"), Form: stringAttr(n, "form"),
				Handler: stringAttr(n, "handler"), Framework: stringAttr(n, "framework"), File: n.File, Line: lineOf(n), Scope: n.Attributes["scope"],
				CallerCount: cov.Callers[n.Identity], Flags: actionFlags(n),
			})
		}
		sortActions(rows)
		out.Endpoints = rows
		return out, nil
	}
	if t.Name == rpcTransport.Name {
		rows := make([]procedureRow, 0, len(cov.Endpoints))
		for _, n := range cov.Endpoints {
			rows = append(rows, procedureRow{
				ID: n.Identity, Name: n.Name, Path: stringAttr(n, "path"), Paths: stringList(n.Attributes["paths"]), ProcedureType: stringAttr(n, "procedure_type"),
				Status: stringAttr(n, "status"), Handler: stringAttr(n, "handler"), Framework: stringAttr(n, "framework"), File: n.File, Line: lineOf(n),
				Scope: n.Attributes["scope"], CallerCount: cov.Callers[n.Identity], Flags: procedureFlags(n),
			})
		}
		sortProcedures(rows)
		out.Endpoints = rows
		return out, nil
	}
	if t.Name != httpTransport.Name {
		rows := make([]commandRow, 0, len(cov.Endpoints))
		for _, n := range cov.Endpoints {
			rows = append(rows, commandRow{
				ID: n.Identity, Name: n.Name, Command: stringAttr(n, "command"), Registry: stringAttr(n, "registry"),
				CfgGated: boolAttr(n.Attributes, "cfg_gated"), TestOnly: boolAttr(n.Attributes, "test_only"),
				Unreachable: boolAttr(n.Attributes, "unreachable"), Plugin: stringAttr(n, "plugin"), Handler: stringAttr(n, "handler"),
				Framework: stringAttr(n, "framework"), File: n.File, Line: lineOf(n), Scope: n.Attributes["scope"],
				CallerCount: cov.Callers[n.Identity], Flags: commandFlags(n),
			})
		}
		sortCommands(rows)
		out.Endpoints = rows
		return out, nil
	}
	specs, err := rd.nodes("api_spec")
	if err != nil {
		return transportSummary{}, err
	}
	docs, err := rd.edges(identities(cov.Endpoints), "documents_route", store.Incoming)
	if err != nil {
		return transportSummary{}, err
	}
	documented := map[string]bool{}
	for _, e := range docs {
		documented[e.Target] = true
	}
	out.OpenAPI = &openAPISummary{Specs: len(specs)}
	withheld, err := rd.withheldSites()
	if err != nil {
		return transportSummary{}, err
	}
	rows := make([]routeRow, 0, len(cov.Endpoints))
	for _, n := range cov.Endpoints {
		paths := fullPaths(objects(n.Attributes["paths"]))
		if documented[n.Identity] {
			out.OpenAPI.DocumentedEndpoints++
		}
		rows = append(rows, routeRow{
			ID: n.Identity, Name: n.Name, Method: stringAttr(n, "method"), Path: routePath(n, scope), PathCount: len(paths), PrefixUnknown: routePrefix(n, scope),
			Pattern: stringAttr(n, "pattern"), Framework: stringAttr(n, "framework"), File: n.File, Line: lineOf(n),
			Scope: n.Attributes["scope"], CallerCount: cov.Callers[n.Identity], Documented: documented[n.Identity], Flags: routeFlags(n, withheld),
			Shape: routeShapeSummary(n), DocumentationCallerCount: cov.DocumentationCallers[n.Identity],
		})
	}
	for i, row := range rows {
		if row.PrefixUnknown == nil {
			continue
		}
		for _, p := range routepaths.PrefixUnknownPaths(cov.Endpoints[i].Attributes) {
			for _, id := range p.Assumptions {
				if doc := (assumptionDoc{id, p.AssumptionText(id)}); !slices.Contains(out.PathAssumptions, doc) {
					out.PathAssumptions = append(out.PathAssumptions, doc)
				}
			}
		}
	}
	sortRoutes(rows)
	out.Endpoints = rows
	return out, nil
}

// transportExtracted reports whether the transport's records are
// extracted by this version for a repository whose files have the given
// languages: every call transport is, a CLI or MCP transport only when a
// merged language family reads it in one of those languages
// (entrypoint.TransportReadIn). unread names the families of the
// repository's other languages that do not read it (row EF-36).
func transportExtracted(t transport, languages map[string]bool) (read bool, unread []string) {
	if !t.NoCalls {
		return true, nil
	}
	return entrypoint.TransportReadIn(t.Name, languages)
}

// notExtractedText is row EF-30's reason, per transport: no merged family
// reads it at all, or none reads a language of this repository.
func notExtractedText(t transport) string {
	what, lib := "CLI commands", "CLI framework"
	if t.Name == mcpTransport.Name {
		what, lib = "MCP tools", "MCP SDK"
	}
	var read []string
	if entrypoint.TransportRead(t.Name) {
		for _, f := range entrypoint.TransportFamilies(t.Name) {
			if n, ok := familyLanguageName[f]; ok {
				read = append(read, n)
			}
		}
	}
	if len(read) == 0 {
		return fmt.Sprintf("%s are not extracted: no %s is read by this version of Graphvein, so an empty list is not \"no %s\"", what, lib, what)
	}
	return fmt.Sprintf("%s are not extracted for this repository: this version of Graphvein reads them in %s code only and the repository has none, so an empty list is not \"no %s\"", what, strings.Join(read, " and "), what)
}

// familyLanguageName is the language a family's name stands for, as the
// partial text names it.
var familyLanguageName = map[string]string{"go": "Go", "python": "Python", "rust": "Rust", "typescript": "TypeScript and JavaScript"}

// partialText is row EF-36's text: which of the repository's languages the
// transport's list leaves out.
func partialText(t transport, unread []string) string {
	names := make([]string, 0, len(unread))
	for _, f := range unread {
		if n, ok := familyLanguageName[f]; ok {
			names = append(names, n)
		} else {
			names = append(names, f)
		}
	}
	what := "CLI commands"
	if t.Name == mcpTransport.Name {
		what = "MCP tools"
	}
	read := make([]string, 0, 2)
	for _, f := range entrypoint.TransportFamilies(t.Name) {
		if n, ok := familyLanguageName[f]; ok {
			read = append(read, n)
		}
	}
	return fmt.Sprintf("%s are read in %s code only: this repository's %s code is not read for them, so the list may be incomplete", what, strings.Join(read, " and "), strings.Join(names, ", "))
}

// notExtractedSummary is row EF-30: the summary of a CLI or MCP transport
// no merged family reads. The count is null, the lists are empty and
// not_extracted says why; the precision labels are the family's.
func notExtractedSummary(runs []store.Run, t transport) transportSummary {
	reason := notExtractedText(t)
	out := transportSummary{
		Transport: t.Name, Frameworks: []string{}, NotExtracted: &reason,
		Calls: callCounts{ByStatus: map[string]int{}}, Roots: []rootCounts{}, Endpoints: []any{},
	}
	out.Precision, out.CallersPrecision = endpointLabels(runs, t, nil)
	return out
}

// summarizeEntry is the summary of a transport whose callers are not
// modelled (T104 rows EF-22..EF-26): the endpoints in scope and in the
// requested tier (row EF-31) as CLI or MCP rows, calls_modelled false,
// never_called null, no calls and no roots. The frameworks are those of
// the listed rows, so a fact answer names no framework only inferred
// records use. The root parameter restricts calls only, so it changes
// nothing here. It returns the assumption ids the listed rows name.
func summarizeEntry(t transport, endpoints []contract.Node, scope string, roots *rootFinder, tier string) (transportSummary, []string) {
	cov := countCoverage(endpoints, nil, nil, scope, nil, roots)
	facts, inferred, refined := 0, 0, 0
	listed := make([]contract.Node, 0, len(cov.Endpoints))
	var assumed []string
	for _, n := range cov.Endpoints {
		_, isRefined := refinementOf(n)
		switch {
		case nodeTier(n) != tierFact:
			inferred++
		case isRefined:
			facts++
			refined++
		default:
			facts++
		}
		if inTier(n, tier) {
			listed = append(listed, n)
			if tier != tierFact {
				ids, _ := edgeAssumes(n)
				assumed = append(assumed, ids...)
			}
		}
	}
	// The frameworks of the listed rows: a refinement states no framework
	// its fact record does not.
	out := transportSummary{
		Transport: t.Name, Frameworks: frameworksOf(listed, t.FrameworkAttr), EndpointCount: newPtr(len(listed)),
		Calls: cov.Calls, Roots: cov.Roots,
	}
	if tier != tierFact {
		out.FactCount, out.InferredCount, out.RefinedCount = &facts, &inferred, &refined
	}
	if t.Name == cliTransport.Name {
		rows := make([]cliRow, 0, len(listed))
		programs := 0
		for _, n := range listed {
			row := newCLIRow(n, tier)
			if len(row.Path) == 0 {
				programs++
			}
			rows = append(rows, row)
		}
		sortCLI(rows)
		out.Endpoints = rows
		out.ProgramCount = &programs
		return out, assumed
	}
	rows := make([]mcpRow, 0, len(listed))
	for _, n := range listed {
		rows = append(rows, newMCPRow(n, tier))
	}
	sortMCP(rows)
	out.Endpoints = rows
	return out, assumed
}

// sortRoutes orders routes by display path (null last, then pattern),
// method order, then identity.
func sortRoutes(rows []routeRow) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if less, equal := lessNullLast(a.Path, b.Path); !equal {
			return less
		}
		if a.Path == nil {
			// A path whose prefix is unknown is never sorted as a full
			// path (UP-29): those rows follow every full path, by their
			// known part, before the rows with no path at all.
			if less, equal := lessNullLast(prefixOf(a), prefixOf(b)); !equal {
				return less
			}
			if less, equal := lessNullLast(a.Pattern, b.Pattern); !equal {
				return less
			}
		}
		if ra, rb := methodRank(a.Method), methodRank(b.Method); ra != rb {
			return ra < rb
		}
		if less, equal := lessNullLast(a.Method, b.Method); !equal {
			return less
		}
		return a.ID < b.ID
	})
}

// prefixOf is a row's unknown-prefix path without its leading "…", or nil.
func prefixOf(r routeRow) *string {
	if r.PrefixUnknown == nil {
		return nil
	}
	s := strings.TrimPrefix(r.PrefixUnknown.Path, "…")
	return &s
}

// sortActions orders server actions by file, then line, then identity.
func sortActions(rows []actionRow) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.File != b.File {
			return a.File < b.File
		}
		al, bl := -1, -1
		if a.Line != nil {
			al = *a.Line
		}
		if b.Line != nil {
			bl = *b.Line
		}
		if al != bl {
			return al < bl
		}
		return a.ID < b.ID
	})
}

// procedureFlags are the flags of a remote procedure: unrooted when no
// client, caller or adapter that serves it was found, handler_inline when
// its function is written in place.
func procedureFlags(n contract.Node) []string {
	flags := []string{}
	if status, _ := n.Attributes["status"].(string); status == rpc.Unrooted {
		flags = append(flags, "unrooted")
	}
	if boolAttr(n.Attributes, "handler_inline") {
		flags = append(flags, "handler_inline")
	}
	return flags
}

// sortProcedures orders procedures by path (null last), then identity.
func sortProcedures(rows []procedureRow) {
	sort.Slice(rows, func(i, j int) bool {
		if less, equal := lessNullLast(rows[i].Path, rows[j].Path); !equal {
			return less
		}
		return rows[i].ID < rows[j].ID
	})
}

// sortCommands orders commands by name (null last), then identity.
func sortCommands(rows []commandRow) {
	sort.Slice(rows, func(i, j int) bool {
		if less, equal := lessNullLast(rows[i].Command, rows[j].Command); !equal {
			return less
		}
		return rows[i].ID < rows[j].ID
	})
}

// GET /api/v0/api/endpoint

type endpointResponse struct {
	APIVersion int       `json:"api_version"`
	Repository string    `json:"repository"`
	Index      *lastRun  `json:"index"`
	Scope      string    `json:"scope"`
	Root       *string   `json:"root"`
	IDE        ideStatus `json:"ide"`
	// RecordTier (CLI commands and MCP tools, row EF-33) comes before the
	// endpoint: its tier and, when inferred, the assumptions it holds
	// under, with their texts. Absent for the call transports.
	*RecordTier
	Endpoint presentedNode `json:"endpoint"`
	// Service is the service the endpoint's file belongs to, or its
	// application folder when the service is not known (ADR 0116); absent
	// unless two known services own production routes.
	Service *routeservice.Owner `json:"service,omitempty"`
	// NameableService is that owner while the routes are not split by
	// service but lie in two or more application folders: only the detail
	// states it, to offer "Name this service" (row RS-17).
	NameableService *routeservice.Owner `json:"nameable_service,omitempty"`
	Transport       string              `json:"transport"`
	// CallsModelled is false for a CLI command or MCP tool (T104 row
	// EF-27): callers and near misses are empty because they are not
	// modelled, never because none was found.
	CallsModelled bool        `json:"calls_modelled"`
	Handler       handlerInfo `json:"handler"`
	// InferredHandler is, for a refined fact record whose refinement
	// adds a handler (row EF-18), that handler as the inferred tier
	// states it, with its inferred edge; absent in a fact answer and for
	// every other record. Handler stays the fact record's.
	InferredHandler *handlerInfo `json:"inferred_handler,omitempty"`
	// SharesCode lists the other entry points whose handlers reach the
	// same repository functions within the chain depth (rows EF-34,
	// EF-35): routes, Tauri commands, server actions, CLI commands and
	// MCP tools, each with the first shared function.
	SharesCode *sharesCode    `json:"shares_code"`
	OpenAPI    *openAPIDetail `json:"openapi"`
	Callers    []callerEntry  `json:"callers"`
	// CallerAssumptions (HTTP routes) states once each assumption the
	// callers' links rest on; a caller names them in assumes.
	CallerAssumptions []callerAssumption `json:"caller_assumptions,omitempty"`
	// DocumentationCallers (production scope, row DS-A1) counts the
	// callers in documentation examples Callers leaves out; absent when
	// there is none.
	DocumentationCallers *documentationCallers `json:"documentation_callers,omitempty"`
	NearMisses           []nearMissEntry       `json:"near_misses"`
	NearMissesIncomplete int                   `json:"near_misses_incomplete"`
	// Precision is the scope label of the endpoint's family (routes or IPC
	// commands) and CallersPrecision that of its calls (client calls or
	// IPC calls); both fall to the default branch today (T020).
	Precision        scopeLabel `json:"precision"`
	CallersPrecision scopeLabel `json:"callers_precision"`
	// Project (serve --project only) lists the cross-repository links
	// into the endpoint: callers in other members, each with its
	// assumption, inferred provenance and freshness.
	Project *projectEndpointDoc `json:"project,omitempty"`
	// Shape (HTTP routes) is the route's validated request/response shape
	// (docs/contract/claims/route-shape.md); absent when none is stored,
	// which means every section is not read. ShapeError is set instead
	// when a stored shape is invalid.
	Shape      *routeshape.Shape `json:"shape,omitempty"`
	ShapeError *string           `json:"shape_error,omitempty"`
	// BeforeHandler (HTTP routes) lists the middleware registered before
	// the handler: what runs, and what may run with why; absent when none
	// is stored (route-shape.md, row SM-35).
	BeforeHandler *routeshape.Before `json:"before_handler,omitempty"`
	// LoginCheck is the route's login check (ADR 0131).
	LoginCheck *access.Row `json:"login_check,omitempty"`
	// Outside are the calls to outside systems that the route leads to (ADR
	// 0142, row SV-12); absent when none was seen.
	Outside []routeOutside `json:"outside_systems,omitempty"`
	// ShapeLinks (HTTP routes) maps each "file:line" a shape chip shows
	// (the route's registration, its security dependencies' declarations
	// and every provenance of the shape) to its editor link, built like a
	// node's; absent when there is none, such as when editor links are
	// unavailable (shapelinks.go).
	ShapeLinks map[string]*query.IDELink `json:"shape_links,omitempty"`
	// ModelTables (HTTP routes with a valid stored shape; T029 row MT-28)
	// lists the shape's models that are also database tables, the same
	// declaration node; empty when none is, absent without a shape.
	ModelTables *[]routeModelTable `json:"model_tables,omitempty"`
	// PathWithheld (HTTP routes) marks a route registration whose path the
	// Go linker withholds (couldn't-read row CR-44; the endpoint list's
	// flag path_withheld): the header says "path withheld" rather than
	// "path not known". Absent otherwise.
	PathWithheld bool `json:"path_withheld,omitempty"`
	// Uncalled (HTTP routes without a linked caller, ADR 0114) is the
	// verdict with its evidence: the calls that may still reach the route,
	// the client code that is not read and the calls whose address is not
	// known. Nothing in it is a link.
	Uncalled *uncalled.Result `json:"uncalled,omitempty"`
}

type handlerInfo struct {
	State      string         `json:"state"`
	Expression *string        `json:"expression"`
	Node       *presentedNode `json:"node"`
	Edge       *edgeRef       `json:"edge"`
	// Place is where the function of a remote procedure is written that has
	// no node of its own and stands apart from the procedure (Effect RPC,
	// ADR 0137); absent for any other handler.
	Place *handlerPlace `json:"place,omitempty"`
}

// handlerPlace is a line of a file.
type handlerPlace struct {
	File string `json:"file"`
	Line int    `json:"line"`
}

// placeOfHandler reads the attributes handler_file and handler_line.
func placeOfHandler(endpoint contract.Node) *handlerPlace {
	file, _ := endpoint.Attributes["handler_file"].(string)
	line, ok := numberOf(endpoint.Attributes["handler_line"])
	if file == "" || !ok {
		return nil
	}
	return &handlerPlace{File: file, Line: int(line)}
}

type openAPIDetail struct {
	Specs      int             `json:"specs"`
	Operations []operationLink `json:"operations"`
}

type operationLink struct {
	Node presentedNode `json:"node"`
	Edge edgeRef       `json:"edge"`
}

type callerEntry struct {
	Node    presentedNode `json:"node"`
	Owner   *ownerRef     `json:"owner"`
	Edges   []any         `json:"edges"`
	Reasons []reason      `json:"reasons"`
	// ShapeDifferences (HTTP, additive; T029 W4) compares what the call
	// sends with what the route reads; absent when nothing is compared.
	ShapeDifferences *shapeDifferencesDoc `json:"shape_differences,omitempty"`
	// Assumes names the assumptions of caller_assumptions the link rests
	// on.
	Assumes []string `json:"assumes,omitempty"`
}

type nearMissEntry struct {
	Node           presentedNode `json:"node"`
	Owner          *ownerRef     `json:"owner"`
	Relation       string        `json:"relation"`
	CandidateCount int           `json:"candidate_count"`
	// CandidateCountExact is false when candidate_count is only a lower
	// bound: the candidate list was cut at its cap and no full count is
	// stored, so a UI says "at least".
	CandidateCountExact bool     `json:"candidate_count_exact"`
	Reasons             []reason `json:"reasons"`
}

// Handler states.
const (
	handlerResolved   = "resolved"
	handlerMissing    = "missing"
	handlerInline     = "inline"
	handlerUnresolved = "unresolved"
	// handlerNone and handlerExecutable (T104 row EF-27): the framework
	// runs no function for the CLI command, or a separate program runs it.
	handlerNone       = "none"
	handlerExecutable = "executable"
)

// endpointParams parses the parameters /endpoint and /flow share: id (a
// route, ipc_command, server_action, rpc_procedure, cli_command or mcp_tool
// identity),
// scope and root.
func endpointParams(q url.Values) (id string, t transport, scope string, root *string, err error) {
	id, present, err := param(q, "id")
	if err != nil {
		return "", t, "", nil, err
	}
	if !present || id == "" {
		return "", t, "", nil, badRequest("parameter id is required")
	}
	kind, _, _, err := contract.ParseIdentity(id)
	if err != nil {
		return "", t, "", nil, badRequest("id %q is not a canonical node identity", id)
	}
	t, ok := transportFor(kind)
	if !ok {
		return "", t, "", nil, badRequest("id %q is a %s, not a route, ipc_command, server_action, rpc_procedure, cli_command or mcp_tool", id, kind)
	}
	if scope, err = scopeParam(q); err != nil {
		return "", t, "", nil, err
	}
	if root, err = rootParam(q); err != nil {
		return "", t, "", nil, err
	}
	return id, t, scope, root, nil
}

func computeEndpoint(h *apiHandler, q url.Values) (readFunc, error) {
	id, t, scope, root, err := endpointParams(q)
	if err != nil {
		return nil, err
	}
	tier, err := tierParam(q, tierAll)
	if err != nil {
		return nil, err
	}
	editor, err := editorParam(q)
	if err != nil {
		return nil, err
	}
	depth, err := intParam(q, "depth", 1, traverse.MaxDepth)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		found, err := rd.byIdentity([]string{id})
		if err != nil {
			return nil, err
		}
		endpoint, ok := found[id]
		if !ok {
			return nil, &apiError{http.StatusNotFound, "not_found", "no API endpoint with identity " + id}
		}
		depth := depth
		if depth == 0 {
			// Row EF-34: the configured chain depth (graphvein.yaml
			// ui.chain_depth), else the built-in one.
			depth = traverse.ChainDefaultDepth
			if cfg, err := h.opt.loadConfig(); err == nil && cfg.UI.ChainDepth != 0 {
				depth = cfg.UI.ChainDepth
			}
		}
		hashes, err := rd.fileHashes()
		if err != nil {
			return nil, err
		}
		head, err := recordTier(t, endpoint, tier)
		if err != nil {
			return nil, err
		}
		p := h.newPresenter(hashes, editor)
		out := endpointResponse{
			Repository: h.opt.Repository, Index: indexOf(runs), Scope: scope, Root: root, IDE: p.ide, RecordTier: head,
			Endpoint: p.node(tierNode(endpoint, tier)), Transport: t.Name, CallsModelled: !t.NoCalls, Callers: []callerEntry{}, NearMisses: []nearMissEntry{},
		}
		if services, err := h.services.of(ctx, h.opt, runs, false); err != nil {
			return nil, err
		} else if services.several {
			out.Service = newPtr(services.m.Of(endpoint.File))
		} else if services.folders && endpoint.Kind == httpTransport.EndpointKind {
			out.NameableService = newPtr(services.m.Of(endpoint.File))
		}
		out.Precision, out.CallersPrecision = endpointLabels(runs, t, []contract.Node{endpoint})
		if out.Handler, err = handlerOf(rd, p, t, endpoint); err != nil {
			return nil, err
		}
		if out.InferredHandler, err = inferredHandlerOf(rd, p, t, endpoint, tier); err != nil {
			return nil, err
		}
		if out.SharesCode, err = computeShares(rd, t, endpoint, depth, scope, tier); err != nil {
			return nil, err
		}
		if slices.Contains(access.Kinds, endpoint.Kind) {
			cfg, cfgErr := h.opt.loadConfig()
			if cfgErr != nil {
				cfg = config.Config{}
			}
			if cfg.Tests, err = rd.testRules(cfg.Tests); err != nil {
				return nil, err
			}
			opt, err := h.opt.accessOptions(ctx, cfg.Access)
			if err != nil {
				return nil, err
			}
			opt.Tables, opt.Front = true, true
			check, err := access.One(ctx, rd.s, h.opt.Repository, endpoint, opt)
			if err != nil {
				return nil, err
			}
			out.LoginCheck = &check
			if out.Outside, err = outsideOfRoute(ctx, rd, securityInput{present: p, tests: cfg.Tests, docs: cfg.Docs}, endpoint); err != nil {
				return nil, err
			}
		}
		if t.Name == httpTransport.Name {
			if out.OpenAPI, err = operationsOf(rd, p, id); err != nil {
				return nil, err
			}
			out.Shape, out.ShapeError = routeShape(endpoint)
			out.Shape = routeshape.Served(out.Shape)
			out.BeforeHandler = routeshape.BeforeHandler(endpoint)
			out.ShapeLinks = shapeLinks(p, endpoint, out.Shape)
			if out.ModelTables, err = routeModelTables(rd, out.Shape); err != nil {
				return nil, err
			}
			if routepaths.MayBeWithheld(endpoint) {
				withheld, err := rd.withheldSites()
				if err != nil {
					return nil, err
				}
				out.PathWithheld = routepaths.PathWithheld(endpoint, withheld)
			}
		}
		sel, err := selectCalls(rd, p.roots, t, id, scope, root)
		if err != nil {
			return nil, err
		}
		callers, misses, missOf, edgesFrom := sel.callers, sel.misses, sel.missOf, sel.edgesFrom
		out.NearMissesIncomplete = sel.incomplete
		if sel.documentation > 0 {
			out.DocumentationCallers = &documentationCallers{Count: sel.documentation, How: documentationHow}
		}
		owners, err := rd.owners(append(identities(callers), identities(misses)...))
		if err != nil {
			return nil, err
		}
		var assumed callerAssumptions
		for _, c := range callers {
			entry := callerEntry{Node: p.call(c), Owner: owners[c.Identity], Edges: []any{}, Reasons: callReasons(t, c, true)}
			if t.Name == httpTransport.Name {
				entry.ShapeDifferences = shapeDifferences(endpoint, c, presenterLinker(p), presenterLinker(p), false)
				entry.Assumes = assumed.of(c, id)
			}
			if t.Name == rpcTransport.Name || t.Name == tauriTransport.Name {
				entry.Assumes = assumed.add(rpc.Assumptions(c.Attributes))
			}
			sorted := edgesFrom[c.Identity]
			sort.Slice(sorted, func(i, j int) bool { return sorted[i].Kind < sorted[j].Kind })
			for _, e := range sorted {
				if t.Name == httpTransport.Name {
					entry.Edges = append(entry.Edges, routeEdgeRef{edgeRef: refOf(e), Match: linkedMatch(c, id)})
				} else {
					entry.Edges = append(entry.Edges, refOf(e))
				}
			}
			out.Callers = append(out.Callers, entry)
		}
		out.CallerAssumptions = assumed.list
		out.ShapeLinks = assumed.placeLinks(p, out.ShapeLinks)
		if out.LoginCheck != nil {
			out.ShapeLinks = placeLinks(p, out.ShapeLinks, out.LoginCheck.Places())
		}
		// A near miss may still link elsewhere through another alternative;
		// its reasons say so only when such an edge is stored.
		missEdges, err := rd.edges(identities(misses), t.CallEdge, store.Outgoing)
		if err != nil {
			return nil, err
		}
		linksElsewhere := map[string]bool{}
		for _, e := range missEdges {
			linksElsewhere[e.Source] = true
		}
		for _, c := range misses {
			out.NearMisses = append(out.NearMisses, nearMissEntry{
				Node: p.call(c), Owner: owners[c.Identity], Relation: missOf[c.Identity].relation,
				CandidateCount: missOf[c.Identity].count, CandidateCountExact: missOf[c.Identity].exact,
				Reasons: callReasons(t, c, linksElsewhere[c.Identity]),
			})
		}
		if h.opt.project != nil && t.Name == httpTransport.Name {
			if out.Project, err = h.opt.project.projectEndpoint(ctx, h.opt.Repository, endpoint, p, editor); err != nil {
				return nil, err
			}
		}
		if t.Name == httpTransport.Name && len(callers) == 0 && (out.Project == nil || len(out.Project.Callers) == 0 && len(out.Project.PossibleCallers) == 0) {
			facts, ok, err := h.uncalledFacts(rd, runs, sel.calls, scope)
			if err != nil {
				return nil, err
			}
			if ok {
				linked, err := linkedCallers(rd, []string{id}, sel.calls, scope, root)
				if err != nil {
					return nil, err
				}
				r := uncalled.InOtherRoot(linked[id])
				if linked[id] == 0 {
					r = facts.Route(uncalled.RouteOf(endpoint))
				}
				out.Uncalled = &r
			}
		}
		out.ShapeLinks = placeLinks(p, out.ShapeLinks, listedPlaces(out.SharesCode, out.Uncalled))
		return out, nil
	}, nil
}

// endpointCalls is the caller and near-miss selection of one endpoint. It
// is shared by /api/v0/api/endpoint and /api/v0/api/flow (ADR 0045), so the
// Callers table and the Flow tab count the same calls by construction.
type endpointCalls struct {
	// calls are every call of the transport, as read.
	calls   []contract.Node
	callers []contract.Node // calls with a stored call edge to the endpoint, by site
	misses  []contract.Node // near misses, by site
	missOf  map[string]nearMissResult
	// incomplete counts the calls whose cut candidate list may hide the
	// endpoint (near_misses_incomplete).
	incomplete int
	// edgesFrom holds the stored call edges to the endpoint by caller.
	edgesFrom map[string][]contract.Edge
	// documentation counts, in production scope, the callers in
	// documentation examples left out (row DS-A1).
	documentation int
}

// selectCalls reads the calls of t and selects, in scope and root, the
// callers and near misses of endpoint id.
func selectCalls(rd *reader, roots *rootFinder, t transport, id, scope string, root *string) (endpointCalls, error) {
	out := endpointCalls{missOf: map[string]nearMissResult{}, edgesFrom: map[string][]contract.Edge{}}
	if t.NoCalls {
		// Callers are not modelled (row EF-27): nothing to select.
		return out, nil
	}
	calls, err := rd.nodes(t.CallKind)
	if err != nil {
		return out, err
	}
	edges, err := rd.edges([]string{id}, t.CallEdge, store.Incoming)
	if err != nil {
		return out, err
	}
	out.calls = calls
	for _, e := range edges {
		if e.Target == id {
			out.edgesFrom[e.Source] = append(out.edgesFrom[e.Source], e)
		}
	}
	for _, c := range calls {
		if scope == scopeProduction && documentationScoped(c) && len(out.edgesFrom[c.Identity]) > 0 && (root == nil || roots.find(c.File).root == *root) {
			// Row DS-A1: a documentation caller production scope leaves
			// out, counted.
			out.documentation++
		}
		if !inScope(c, scope) || root != nil && roots.find(c.File).root != *root {
			continue
		}
		if len(out.edgesFrom[c.Identity]) > 0 {
			out.callers = append(out.callers, c)
			continue
		}
		miss := nearMiss(t, c, id)
		if miss.listed {
			out.misses = append(out.misses, c)
			out.missOf[c.Identity] = miss
		} else if miss.capped {
			out.incomplete++
		}
	}
	sort.Slice(out.callers, func(i, j int) bool { return lessBySite(out.callers[i], out.callers[j]) })
	sort.Slice(out.misses, func(i, j int) bool { return lessBySite(out.misses[i], out.misses[j]) })
	return out, nil
}

// nearMissResult is how one call relates to an endpoint it has no edge to.
type nearMissResult struct {
	relation string
	count    int
	exact    bool // count is the tie size, not a lower bound
	listed   bool // the call lists the endpoint as a candidate
	capped   bool // unlisted, but a cut candidate list may hide it
}

// nearMiss decides whether call c records endpoint id as a candidate of an
// ambiguous or test-only choice. Only those statuses record candidates;
// dynamic and unmatched choices never do, so they are never near misses.
// For http the status is the path entry's: a call whose node status is,
// for example, dynamic can still hold an ambiguous entry. A tauri call
// records candidates on the node only, so its node status decides.
func nearMiss(t transport, c contract.Node, id string) nearMissResult {
	var r nearMissResult
	if t.Name == httpTransport.Name {
		capped := false
		for _, p := range objects(c.Attributes["paths"]) {
			entryStatus, _ := p["status"].(string)
			if entryStatus != "ambiguous" && entryStatus != "test_only" {
				continue
			}
			candidates := stringList(p["candidates"])
			count, exact := candidateTie(p)
			if count > len(candidates) || !exact {
				capped = true
			}
			if !r.listed && contains(candidates, id) {
				r = nearMissResult{relation: entryStatus + "_candidate", count: count, exact: exact, listed: true}
			}
		}
		r.capped = capped && !r.listed
		return r
	}
	status := statusOf(c)
	if status != "ambiguous" && status != "test_only" {
		return r
	}
	candidates := stringList(c.Attributes["candidates"])
	exact := len(candidates) < maxCandidates
	if contains(candidates, id) {
		return nearMissResult{relation: status + "_candidate", count: len(candidates), exact: exact, listed: true}
	}
	r.capped = !exact
	return r
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// linkedMatch is the match tier of the call's linked path entry whose
// candidates are exactly [id]; exact wins over suffix. Nil when no entry
// says so.
func linkedMatch(c contract.Node, id string) *string {
	var best *string
	for _, p := range objects(c.Attributes["paths"]) {
		candidates := stringList(p["candidates"])
		if p["status"] != "linked" || len(candidates) != 1 || candidates[0] != id {
			continue
		}
		m, ok := p["match"].(string)
		if !ok {
			continue
		}
		if best == nil || *best != "exact" && m == "exact" {
			best = &m
		}
	}
	return best
}

// handlerOf reports how the endpoint's handler is known, from its stored
// attributes and the exposes edge from that handler.
// inferredHandlerOf is the handler a refined fact record's refinement
// adds (row EF-18), read from the record as the inferred tier states it;
// nil in a fact answer, for a record without a refinement and for a
// refinement that leaves the handler as the fact record states it.
func inferredHandlerOf(rd *reader, p *presenter, t transport, endpoint contract.Node, tier string) (*handlerInfo, error) {
	r, ok := refinementOf(endpoint)
	if !ok || tier == tierFact {
		return nil, nil
	}
	adds, _ := r[entrypoint.RefinementAdds].(map[string]any)
	if _, changed := adds["handler"]; !changed {
		if _, changed := adds["handler_identity"]; !changed {
			return nil, nil
		}
	}
	view, _ := entrypoint.InferredView(endpoint)
	info, err := handlerOf(rd, p, t, view)
	if err != nil {
		return nil, err
	}
	return &info, nil
}

func handlerOf(rd *reader, p *presenter, t transport, endpoint contract.Node) (handlerInfo, error) {
	info, _, _, err := handlerWithEdge(rd, p, t, endpoint)
	return info, err
}

// handlerWithEdge is handlerOf that also returns the stored handler node
// and the full exposes edge (nil when absent), which /flow draws.
func handlerWithEdge(rd *reader, p *presenter, t transport, endpoint contract.Node) (handlerInfo, *contract.Node, *contract.Edge, error) {
	handler := stringAttr(endpoint, t.HandlerAttr)
	if handler == nil && t.NoCalls {
		// Row EF-27: the stored handler kind of a CLI command or MCP
		// tool without a handler function.
		switch endpoint.Attributes["handler"] {
		case entrypoint.HandlerInline:
			return handlerInfo{State: handlerInline}, nil, nil, nil
		case entrypoint.HandlerNone:
			return handlerInfo{State: handlerNone}, nil, nil, nil
		case entrypoint.HandlerExecutable:
			return handlerInfo{State: handlerExecutable}, nil, nil, nil
		}
		return handlerInfo{State: handlerUnresolved}, nil, nil, nil
	}
	if handler == nil {
		if (t.Name == httpTransport.Name || t.Name == rpcTransport.Name || t.Name == tauriTransport.Name) && boolAttr(endpoint.Attributes, "handler_inline") {
			return handlerInfo{State: handlerInline, Place: placeOfHandler(endpoint)}, nil, nil, nil
		}
		info := handlerInfo{State: handlerUnresolved, Place: placeOfHandler(endpoint)}
		if t.Name == httpTransport.Name {
			info.Expression = stringAttr(endpoint, "handler_expression")
		}
		return info, nil, nil, nil
	}
	found, err := rd.byIdentity([]string{*handler})
	if err != nil {
		return handlerInfo{}, nil, nil, err
	}
	info := handlerInfo{State: handlerMissing}
	var node *contract.Node
	if n, ok := found[*handler]; ok {
		presented := p.node(n)
		info.State, info.Node, node = handlerResolved, &presented, &n
	}
	edges, err := rd.edges([]string{endpoint.Identity}, t.ExposeEdge, store.Incoming)
	if err != nil {
		return handlerInfo{}, nil, nil, err
	}
	var edge *contract.Edge
	for _, e := range edges {
		if e.Source == *handler && e.Target == endpoint.Identity {
			ref := refOf(e)
			info.Edge, edge = &ref, &e
			break
		}
	}
	return info, node, edge, nil
}

// operationsOf lists the OpenAPI operations documenting a route.
func operationsOf(rd *reader, p *presenter, id string) (*openAPIDetail, error) {
	specs, err := rd.nodes("api_spec")
	if err != nil {
		return nil, err
	}
	edges, err := rd.edges([]string{id}, "documents_route", store.Incoming)
	if err != nil {
		return nil, err
	}
	sources := make([]string, 0, len(edges))
	for _, e := range edges {
		sources = append(sources, e.Source)
	}
	nodes, err := rd.byIdentity(sources)
	if err != nil {
		return nil, err
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].Source < edges[j].Source })
	out := &openAPIDetail{Specs: len(specs), Operations: []operationLink{}}
	for _, e := range edges {
		if n, ok := nodes[e.Source]; ok && e.Target == id {
			out.Operations = append(out.Operations, operationLink{Node: p.node(n), Edge: refOf(e)})
		}
	}
	return out, nil
}

// GET /api/v0/api/calls

type callsResponse struct {
	APIVersion int      `json:"api_version"`
	Repository string   `json:"repository"`
	Index      *lastRun `json:"index"`
	Scope      string   `json:"scope"`
	Transport  string   `json:"transport"`
	Statuses   []string `json:"statuses"`
	// StatusScope is "project" when the statuses matched the calls'
	// project-scope status (status_scope=project), absent otherwise.
	StatusScope string      `json:"status_scope,omitempty"`
	Root        *string     `json:"root"`
	IDE         ideStatus   `json:"ide"`
	Total       int         `json:"total"`
	Calls       []callEntry `json:"calls"`
}

type callEntry struct {
	Node    presentedNode `json:"node"`
	Owner   *ownerRef     `json:"owner"`
	Targets []string      `json:"targets"`
	Reasons []reason      `json:"reasons"`
	// PossibleRoutes are the routes that fit the part of the address that is
	// read (reason possible_route_*), at most ten; none is linked.
	PossibleRoutes []clients.PossibleRoute `json:"possible_routes,omitempty"`
	// Project (serve --project only, HTTP calls) is what the stored link
	// pass says about the call: its links into other members' routes and
	// its outcomes (T022 B9). Targets and Reasons keep their
	// single-repository meaning.
	Project *callProjectDoc `json:"project,omitempty"`
}

func computeCalls(h *apiHandler, q url.Values) (readFunc, error) {
	selected, _, err := transportParam(q, false)
	if err != nil {
		return nil, err
	}
	t := selected[0]
	if t.NoCalls {
		// Row EF-22: the transport has no calls to list.
		return nil, badRequest("transport %s has no calls: its callers are not modelled (invoked from outside the repository)", t.Name)
	}
	raw, present, err := param(q, "status")
	if err != nil {
		return nil, err
	}
	if !present {
		return nil, badRequest("parameter status is required: comma-separated raw statuses")
	}
	statuses := distinct(strings.Split(raw, ","))
	wanted := setOf(statuses...)
	scope, err := scopeParam(q)
	if err != nil {
		return nil, err
	}
	root, err := rootParam(q)
	if err != nil {
		return nil, err
	}
	editor, err := editorParam(q)
	if err != nil {
		return nil, err
	}
	// status_scope=project (serve --project, HTTP; T022 MR-UI) matches the
	// statuses against each call's project-scope status, the one the
	// coverage counts use there.
	statusScope, _, err := param(q, "status_scope")
	if err != nil {
		return nil, err
	}
	switch {
	case statusScope == "" || statusScope == "repository":
		statusScope = "repository"
	case statusScope != "project":
		return nil, badRequest("status_scope must be repository or project, not %q", statusScope)
	case h.opt.project == nil:
		return nil, badRequest("status_scope=project needs graphvein serve --project")
	case t.Name != httpTransport.Name:
		return nil, badRequest("status_scope=project is for transport http")
	}
	return func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		hashes, err := rd.fileHashes()
		if err != nil {
			return nil, err
		}
		p := h.newPresenter(hashes, editor)
		all, err := rd.nodes(t.CallKind)
		if err != nil {
			return nil, err
		}
		status := statusOf
		if statusScope == "project" {
			if status, err = h.opt.project.projectStatusFunc(ctx, h.opt.Repository); err != nil {
				return nil, err
			}
		}
		var calls []contract.Node
		for _, c := range all {
			if inScope(c, scope) && wanted[status(c)] && (root == nil || p.roots.find(c.File).root == *root) {
				calls = append(calls, c)
			}
		}
		sort.Slice(calls, func(i, j int) bool { return lessBySite(calls[i], calls[j]) })
		ids := identities(calls)
		edges, err := rd.edges(ids, t.CallEdge, store.Outgoing)
		if err != nil {
			return nil, err
		}
		targets := map[string][]string{}
		for _, e := range edges {
			targets[e.Source] = append(targets[e.Source], e.Target)
		}
		owners, err := rd.owners(ids)
		if err != nil {
			return nil, err
		}
		out := callsResponse{
			Repository: h.opt.Repository, Index: indexOf(runs), Scope: scope, Transport: t.Name, Statuses: statuses,
			Root: root, IDE: p.ide, Total: len(calls), Calls: make([]callEntry, 0, len(calls)),
		}
		if statusScope == "project" {
			out.StatusScope = statusScope
		}
		var project map[string]*callProjectDoc
		if h.opt.project != nil && t.Name == httpTransport.Name {
			if project, err = h.opt.project.callLinks(ctx, h.opt.Repository, ids); err != nil {
				return nil, err
			}
		}
		for _, c := range calls {
			ts := distinct(targets[c.Identity])
			entry := callEntry{Node: p.call(c), Owner: owners[c.Identity], Targets: ts, Reasons: callReasons(t, c, len(ts) > 0), PossibleRoutes: possibleRoutesOf(c)}
			if project != nil {
				entry.Project = project[c.Identity]
			}
			out.Calls = append(out.Calls, entry)
		}
		return out, nil
	}, nil
}

// newAPIRoutes returns the API section handlers, the source endpoint
// (ADR 0044), the editor preset list (ADR 0050), the UI defaults (T025b),
// the precision rule table (ADR 0066) and the schema endpoints (ADR 0048)
// by path.
func newAPIRoutes(opt Options) map[string]http.Handler {
	cfg := newConfigHandler(opt)
	return map[string]http.Handler{
		"/api/v0/api/endpoints": &apiHandler{opt: opt, compute: computeEndpoints},
		"/api/v0/api/endpoint":  &apiHandler{opt: opt, compute: computeEndpoint},
		// The login check of each route (ADR 0131, access.go).
		accessPath:          &apiHandler{opt: opt, compute: computeAccess},
		accessPreviewPath:   accessPreviewHandler{opt: opt},
		"/api/v0/api/calls": &apiHandler{opt: opt, compute: computeCalls},
		"/api/v0/api/flow":  &apiHandler{opt: opt, compute: computeFlow},
		"/api/v0/source":    newSourceHandler(opt),
		"/api/v0/ide":       ideHandler{opt: opt},
		"/api/v0/ui":        uiHandler{opt: opt},
		"/api/v0/precision": &apiHandler{opt: opt, compute: computePrecision},
		// Schema endpoints (ADR 0048, schema.go).
		"/api/v0/schema/summary":     &apiHandler{opt: opt, compute: computeSchemaSummary},
		"/api/v0/schema/sets":        &apiHandler{opt: opt, compute: computeSchemaSets},
		"/api/v0/schema/table":       &apiHandler{opt: opt, compute: computeSchemaTable},
		"/api/v0/schema/migration":   &apiHandler{opt: opt, compute: computeSchemaMigration},
		"/api/v0/schema/assumptions": &apiHandler{opt: opt, compute: computeSchemaAssumptions},
		"/api/v0/schema/objects":     &apiHandler{opt: opt, compute: computeSchemaObjects},
		// Architecture endpoints (T026, ADR 0079, architecture.go).
		"/api/v0/architecture":           &apiHandler{opt: opt, compute: computeArchitecture},
		"/api/v0/architecture/component": &apiHandler{opt: opt, compute: computeArchitectureComponent},
		"/api/v0/architecture/chain":     &apiHandler{opt: opt, compute: computeArchitectureChain},
		// The frameworks found, not read, on their own (T124 row FN-S6).
		frameworksNotReadPath: &apiHandler{opt: opt, compute: computeFrameworksNotRead},
		// The security overview (ADR 0142, securityview.go).
		securityPath: &apiHandler{opt: opt, compute: computeSecurity},
		// The files a user hands on (ADR 0143, export.go).
		exportPath: exportHandler{opt: opt},
		// The folders left out because of their name (ADR 0144).
		leftOutFoldersPath: &apiHandler{opt: opt, compute: computeLeftOutFolders},
		// The generated OpenAPI document and the explorer's path values
		// (T029, openapi.go).
		openapiPath:        openapiHandler{opt: opt},
		explorerValuesPath: newExplorerValuesHandler(opt),
		// The services the routes belong to (ADR 0116, services.go).
		servicesPath:       &apiHandler{opt: opt, compute: computeServices},
		serviceNamePath:    serviceNameHandler{opt: opt},
		serviceAddressPath: serviceAddressHandler{opt: opt},
		// Decision records (ADR 0138, decisions.go).
		decisionsPath:      &apiHandler{opt: opt, compute: computeDecisions},
		decisionPath:       &apiHandler{opt: opt, compute: computeDecision},
		decisionsNamedPath: &apiHandler{opt: opt, compute: computeDecisionsNamed},
		// The overview page of the user's agent (ADR 0132, pages.go).
		overviewPagePath: newOverviewPageHandler(opt),
		// The Settings page's keys and guarded edit (T039, settings.go).
		configPath: cfg,
		// Jump-to search and the couldn't-read page (T040, ADR 0089).
		searchPath: searchHandler{opt: opt},
		// The text search of the same palette (ADR 0127).
		searchTextPath: searchTextHandler{opt: opt},
		unreadPath:     unreadHandler{opt: opt},
		// The same gaps by cause, in words (ADR 0145, unread_causes.go).
		unreadCausesPath: unreadCausesHandler{opt: opt},
		// Help Graphvein read more (ADR 0108, questions.go): the questions,
		// an answer's preview, and the guarded edit of .graphveinignore
		// (the configuration handler's token).
		questionsPath:        questionsHandler{opt: opt},
		questionsPreviewPath: questionsPreviewHandler{opt: opt},
		helpersPath:          helpersHandler{opt: opt, kept: &helperLists{}},
		ignorePath:           ignoreHandler{cfg: cfg},
	}
}

// latestStoreRun is the run with the greatest parsed finish time, as
// latestRun picks it; nil when no finish time parses.
func latestStoreRun(runs []store.Run) *store.Run {
	var best *store.Run
	var bestAt time.Time
	for i := range runs {
		at, err := time.Parse(time.RFC3339Nano, runs[i].FinishedAt)
		if err != nil {
			continue
		}
		if best == nil || at.After(bestAt) {
			best, bestAt = &runs[i], at
		}
	}
	return best
}
