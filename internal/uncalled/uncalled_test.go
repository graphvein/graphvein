package uncalled

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clientsnotread"
	"github.com/graphvein/graphvein/internal/store"
)

const claimsFile = "../../docs/contract/claims/uncalled-routes.md"

// tableRows returns the cells of the contract's rows with a prefix.
func tableRows(t *testing.T, prefix string) [][]string {
	t.Helper()
	data, err := os.ReadFile(claimsFile)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "| "+prefix) {
			continue
		}
		var cells []string
		for _, c := range strings.Split(strings.Trim(line, "|"), "|") {
			cells = append(cells, strings.TrimSpace(c))
		}
		out = append(out, cells)
	}
	return out
}

// TestClaimContract keeps the contract's verdict, reason and client
// tables equal to the code.
func TestClaimContract(t *testing.T) {
	var got, want []string
	for _, r := range tableRows(t, "UC-V") {
		got = append(got, r[0]+r[1]+r[2])
	}
	for _, v := range Verdicts {
		want = append(want, v.Row+"`"+v.Key+"`"+v.Text)
	}
	for _, r := range tableRows(t, "UC-R") {
		got = append(got, r[0]+r[1]+r[2])
	}
	for _, v := range Reasons {
		want = append(want, v.Row+"`"+v.Key+"`"+v.Text)
	}
	for _, r := range tableRows(t, "UC-C") {
		got = append(got, r[0]+r[1]+r[2])
	}
	for _, c := range clientsnotread.Clients {
		if c.Key == "" {
			want = append(want, c.Row+"--")
			continue
		}
		want = append(want, c.Row+"`"+c.Key+"`"+c.Label)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("contract\n%s\ncode\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, id := range []string{"UC-X1", "UC-X2", "UC-X3", "UC-X4", "UC-X5", "UC-X6", "UC-U", "UC-T1", "UC-H1", "UC-H2", "UC-H4", "UC-H3"} {
		if len(tableRows(t, id+" ")) != 1 {
			t.Errorf("row %s is not in the contract once", id)
		}
	}
}

// fakeStore answers the four reads Read makes.
type fakeStore struct {
	store.Store
	calls, files []contract.Node
	gateway      bool
	runs         []store.Run
	fileReads    int
}

func (f *fakeStore) Nodes(_ context.Context, _ string, q store.Query) ([]contract.Node, error) {
	switch {
	case q.Kind == "client_call":
		return f.calls, nil
	case q.Kind == "gateway_routes" && f.gateway:
		return []contract.Node{{Kind: "gateway_routes", Attributes: map[string]any{"table": map[string]any{"locations": []any{map[string]any{"pattern": "/svc/"}, map[string]any{"rule": "Host(`a`) && PathPrefix(`/shop/cart`)"}}}}}}, nil
	case q.Kind == "gateway_routes":
		return nil, nil
	}
	return nil, fmt.Errorf("unexpected read of %q", q.Kind)
}

func (f *fakeStore) NodesByIdentity(_ context.Context, _ string, ids []string) ([]contract.Node, error) {
	f.fileReads += len(ids)
	return f.files, nil
}

func (f *fakeStore) DiagnosticsWithCodes(context.Context, string, []string, []string) ([]contract.Diagnostic, error) {
	var out []contract.Diagnostic
	for _, n := range f.files {
		out = append(out, contract.Diagnostic{Code: clientsnotread.Code, File: n.File})
	}
	return out, nil
}

func (f *fakeStore) Runs(context.Context, string) ([]store.Run, error) { return f.runs, nil }

func runOf(version string) []store.Run {
	return []store.Run{{FinishedAt: "2026-01-02T00:00:00Z", Header: contract.Header{Indexer: contract.Indexer{Name: "graphvein", Version: version}}}}
}

// attributes decodes JSON as a store does.
func attributes(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	return m
}

func callNode(t *testing.T, attrs string) contract.Node {
	return contract.Node{Identity: "client_call:web/a.ts#f.x", Kind: "client_call", File: "web/a.ts", Span: &contract.Span{StartLine: 7}, Attributes: attributes(t, attrs)}
}

func routeNode(t *testing.T, method string, paths ...string) contract.Node {
	var list []any
	for _, p := range paths {
		list = append(list, map[string]any{"template": p})
	}
	return contract.Node{Identity: "route:api/r.py#r", Kind: "route", Attributes: map[string]any{"method": method, "paths": list}}
}

// evaluate reads the facts and returns the route's result and the rows the
// evaluation applied.
func evaluate(t *testing.T, s *fakeStore, n contract.Node) (Result, map[string]bool) {
	t.Helper()
	rows := map[string]bool{}
	claimTag = func(r string) { rows[r] = true }
	defer func() { claimTag = nil }()
	if s.runs == nil {
		s.runs = runOf("extractors-71")
	}
	f, err := Read(t.Context(), s, Options{Repository: "r", Runs: s.runs, Include: Production, IncludeFile: ProductionFile})
	if err != nil {
		t.Fatal(err)
	}
	return f.Route(RouteOf(n)), rows
}

// TestCallRows checks every reason and exclusion on one call and one route.
func TestCallRows(t *testing.T) {
	const memories = "/api/memories"
	get := func(paths ...string) contract.Node { return routeNode(t, "GET", paths...) }
	// The sources of the front end are in the repository.
	source := callNode(t, `{"status":"linked","method":"GET","paths":[{"template":"/z","status":"linked"}]}`)
	partial := get()
	partial.Attributes["unresolved_prefix_paths"] = []any{map[string]any{"template": "/users/{id}"}}
	for _, c := range []struct {
		name, row string
		call      string
		route     contract.Node
		gateway   bool
		verdict   string
		reason    string
	}{
		{"candidate", "UC-R1", `{"status":"ambiguous","method":"GET","paths":[{"template":"/x","status":"ambiguous","candidates":["route:api/r.py#r","route:o"],"candidate_count":2}]}`, get(memories), false, PossibleCallers, ReasonAmbiguous},
		{"not a candidate", "UC-X2", `{"status":"ambiguous","method":"GET","paths":[{"template":"/api/memories","status":"ambiguous","candidates":["route:o"],"candidate_count":1}]}`, get(memories), false, NoCaller, ""},
		{"candidate list cut", "UC-R2", `{"status":"ambiguous","base":"none","method":"GET","paths":[{"template":"/api/memories","status":"unmatched","candidates":["route:o"],"candidate_count":30}]}`, get(memories), false, PossibleCallers, ReasonSamePath},
		{"same path", "UC-R2", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/memories","status":"unmatched"}]}`, get("/other", memories), false, PossibleCallers, ReasonSamePath},
		{"unknown method", "UC-R2", `{"status":"dynamic","base":"none","method":null,"paths":[{"template":"/api/memories","status":"unmatched"}]}`, get(memories), false, PossibleCallers, ReasonSamePath},
		{"another method", "UC-X1", `{"status":"unmatched","base":"none","method":"POST","paths":[{"template":"/api/memories","status":"unmatched"}]}`, get(memories), false, NoCaller, ""},
		{"head", "UC-R2", `{"status":"unmatched","base":"none","method":"HEAD","paths":[{"template":"/api/memories","status":"unmatched"}]}`, get(memories), false, PossibleCallers, ReasonSamePath},
		{"another path", "UC-X2", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/files","status":"unmatched"}]}`, get(memories), false, NoCaller, ""},
		{"base not known", "UC-R3", `{"status":"unplaced","base":"unresolved","method":"GET","paths":[{"template":"/memories","status":"unplaced","unplaced_reason":"base_not_read"}]}`, get(memories), false, PossibleCallers, ReasonBaseNotKnown},
		{"base not known, another end", "UC-X2", `{"status":"unplaced","base":"unresolved","method":"GET","paths":[{"template":"/v1/files","status":"unplaced","unplaced_reason":"base_not_read"}]}`, get(memories), false, NoCaller, ""},
		{"base known, only the end fits", "UC-X2", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/memories","status":"unmatched"}]}`, get(memories), false, NoCaller, ""},
		{"route prefix", "UC-R4", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/users/{x}","status":"unmatched"}]}`, partial, false, PossibleCallers, ReasonPrefixNotKnown},
		{"gateway", "UC-R5", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/svc/api/memories","status":"unmatched"}]}`, get(memories), true, PossibleCallers, ReasonRewrite},
		{"rewrite no file describes", "UC-R5", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/svc/api/memories","status":"unmatched"}]}`, get(memories), false, PossibleCallers, ReasonRewrite},
		{"start removed and end not known", "UC-U", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/svc/users/{p}","status":"unmatched"}]}`, get("/users/{id}/list"), false, AddressNotKnown, ""},
		{"end not known, several segments", "UC-R8", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/{p}","status":"unmatched"}]}`, get("/api/users/list"), false, PossibleCallers, ReasonOpenEnd},
		{"end known by its start, the same segment", "UC-R2", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/{p}","status":"unmatched","segment_starts":[{"from_end":0,"start":"memories"}]}]}`, get(memories), false, PossibleCallers, ReasonSamePath},
		{"end known by its start, more segments", "UC-R8", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/{p}","status":"unmatched","segment_starts":[{"from_end":0,"start":"memories"}]}]}`, get("/api/memories/list"), false, PossibleCallers, ReasonOpenEnd},
		{"end known by its start, a parameter", "UC-R2", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/{p}","status":"unmatched","segment_starts":[{"from_end":0,"start":"memories"}]}]}`, get("/api/{collection}"), false, PossibleCallers, ReasonSamePath},
		{"end known by its start, another segment", "UC-X2", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/{p}","status":"unmatched","segment_starts":[{"from_end":0,"start":"memories"}]}]}`, get("/api/files"), false, NoCaller, ""},
		{"middle known by its start, another segment", "UC-X2", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/{p}/list","status":"unmatched","segment_starts":[{"from_end":1,"start":"mem"}]}]}`, get("/api/users/list"), false, NoCaller, ""},
		{"end not known, one segment", "UC-R2", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/{p}","status":"unmatched"}]}`, get("/api/users"), false, PossibleCallers, ReasonSamePath},
		{"end not known, no segment left", "UC-X2", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/users/{p}","status":"unmatched"}]}`, get("/api/users"), false, NoCaller, ""},
		{"start and end not known", "UC-R8", `{"status":"unplaced","base":"unresolved","method":"GET","paths":[{"template":"/users/{p}","status":"unplaced","unplaced_reason":"base_not_read"}]}`, get("/api/users/{id}/list"), false, PossibleCallers, ReasonOpenEnd},
		{"parameters only", "UC-R2", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/users/42","status":"unmatched"}]}`, get("/{collection}/{id}"), false, PossibleCallers, ReasonSamePath},
		{"catch-all", "UC-R2", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/users/42","status":"unmatched"}]}`, get("/{*rest}"), false, PossibleCallers, ReasonSamePath},
		{"base not known, parameters only", "UC-U", `{"status":"unplaced","base":"unresolved","method":"GET","paths":[{"template":"/users","status":"unplaced","unplaced_reason":"base_not_read"}]}`, get("/api/{id}"), false, AddressNotKnown, ""},
		{"end not known, part of a gateway rule", "UC-U", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/shop/{p}","status":"unmatched"}]}`, get(memories), true, AddressNotKnown, ""},
		{"end not known, no gateway path", "UC-X2", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/svc/history/{p}","status":"unmatched"}]}`, get(memories), true, NoCaller, ""},
		{"end not known behind a gateway", "UC-U", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/svc/{p}","status":"unmatched"}]}`, get(memories), true, AddressNotKnown, ""},
		{"open helper", "UC-T1", `{"status":"wrapper","method":"GET","helper_call_sites":"used_as_value","paths":[{"template":null,"status":"dynamic"}]}`, get(memories), false, AddressNotKnown, ""},
		{"open helper, another method", "UC-X1", `{"status":"wrapper","method":"PUT","helper_call_sites":"none_followed","paths":[{"template":null,"status":"dynamic"}]}`, get(memories), false, NoCaller, ""},
		{"helper that writes the start", "UC-R7", `{"status":"wrapper","base":"none","method":"GET","helper_call_sites":"none_followed","paths":[{"template":"/api/{path}","status":"dynamic"}]}`, get(memories), false, PossibleCallers, ReasonHelper},
		{"helper of another path", "UC-X2", `{"status":"wrapper","base":"none","method":"GET","helper_call_sites":"none_followed","paths":[{"template":"/api/servers/{id}","status":"dynamic"}]}`, get(memories), false, NoCaller, ""},
		{"helper of another path behind a gateway", "UC-T1", `{"status":"wrapper","base":"none","method":"GET","helper_call_sites":"none_followed","paths":[{"template":"/svc/{path}","status":"dynamic"}]}`, get(memories), true, AddressNotKnown, ""},
		{"helper with an unknown base", "UC-R7", `{"status":"wrapper","base":"unresolved","method":"GET","helper_call_sites":"none_followed","paths":[{"template":"/servers/{id}","status":"dynamic"}]}`, get("/api/servers/{id}"), false, PossibleCallers, ReasonHelper},
		{"covered helper", "UC-X4", `{"status":"wrapper","method":"GET","paths":[{"template":null,"status":"dynamic"}]}`, get(memories), false, NoCaller, ""},
		{"bundle without a path", "UC-X4", `{"status":"generated","method":"GET","paths":[{"template":null,"status":"dynamic"}]}`, get(memories), false, NoCaller, ""},
		{"external", "UC-X3", `{"status":"external","method":"GET","paths":[{"template":"/api/memories","status":"external","external_host":"a.example.org"}]}`, get(memories), false, NoCaller, ""},
		{"public host", "UC-X3", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/memories","status":"unmatched","origin":"https://api.github.com"}]}`, get(memories), false, NoCaller, ""},
		{"public host in the text", "UC-X3", `{"status":"dynamic","base":"none","method":"GET","url_expression":"'https://api.stripe.com/users/list'","paths":[{"template":null,"status":"dynamic"}]}`, get(memories), false, NoCaller, ""},
		{"host with an open end", "UC-U", `{"status":"dynamic","base":"none","method":"GET","url_expression":"'https://api.stripe.com' + x","paths":[{"template":null,"status":"dynamic"}]}`, get(memories), false, AddressNotKnown, ""},
		{"local host", "UC-R2", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/memories","status":"unmatched","origin":"http://127.0.0.1:80"}]}`, get(memories), false, PossibleCallers, ReasonSamePath},
		{"test routes only", "UC-X3", `{"status":"test_only","method":"GET","paths":[{"template":"/api/memories","status":"test_only"}]}`, get(memories), false, NoCaller, ""},
		{"address not known", "UC-U", `{"status":"dynamic","base":"none","method":"GET","paths":[{"template":null,"status":"dynamic"}]}`, get(memories), false, AddressNotKnown, ""},
		{"no literal segment", "UC-U", `{"status":"unplaced","base":"unresolved","method":"GET","paths":[{"template":"/{}","status":"unplaced","unplaced_reason":"base_not_read"}]}`, get("/api/{id}"), false, AddressNotKnown, ""},
		{"test call", "UC-V5", `{"status":"dynamic","scope":"test","method":"GET","paths":[{"template":null,"status":"dynamic"}]}`, get(memories), false, NoCaller, ""},
	} {
		t.Run(c.row+" "+c.name, func(t *testing.T) {
			r, rows := evaluate(t, &fakeStore{calls: []contract.Node{callNode(t, c.call), source}, gateway: c.gateway}, c.route)
			if r.Verdict != c.verdict || !rows[c.row] {
				t.Errorf("verdict %s (rows %v), want %s by %s", r.Verdict, rows, c.verdict, c.row)
			}
			got := ""
			if len(r.Possible) > 0 {
				got = r.Possible[0].Reason
				if r.Possible[0].Text != ReasonText(got) || r.Possible[0].Line != 7 || r.Possible[0].ID == "" {
					t.Errorf("entry %+v", r.Possible[0])
				}
			}
			if got != c.reason || r.PossibleCount != len(r.Possible) {
				t.Errorf("reason %q (%d counted), want %q", got, r.PossibleCount, c.reason)
			}
		})
	}
}

func fileNode(t *testing.T, file, records string) contract.Node {
	return contract.Node{Kind: "file", File: file, Attributes: attributes(t, `{"clients_not_read":`+records+`}`)}
}

// TestUnreadClients checks UC-V2 and UC-R6: a site with a known path is
// compared, a client without one leaves the route open, and one request
// without a path is a call whose address is not known (UC-V3).
func TestUnreadClients(t *testing.T) {
	const site = `[{"client":"angularjs_http","sites":[{"line":4,"method":"POST","path":"/api/user/login"},{"line":9,"method":"GET","path":"/api/user/uniqueid"}]}]`
	open := `[{"client":"javascript_library","library":"superagent","sites":[{"line":1,"method":null,"path":null}]}]`
	for _, c := range []struct {
		name, records, method, path string
		gateway                     bool
		verdict, text               string
	}{
		{"behind a gateway", site, "POST", "/login", true, PossibleCallers, "No linked caller found. 1 call could not be followed and may reach it."},
		{"no gateway described", site, "POST", "/login", false, PossibleCallers, "No linked caller found. 1 call could not be followed and may reach it."},
		{"path ruled out", site, "GET", "/health", true, NoCaller, "No caller found among the client calls Graphvein reads."},
		{"method ruled out", site, "GET", "/login", true, NoCaller, "No caller found among the client calls Graphvein reads."},
		{"path not known", open, "GET", "/health", false, ClientsNotRead, "No linked caller found. This repository also has a superagent HTTP client, which Graphvein does not read; it may call this route."},
		{"one request without a path", `[{"client":"event_source","sites":[{"line":4,"method":"GET","path":null}]}]`, "GET", "/health", false, AddressNotKnown, "No caller found among the calls whose path is known; the address of 1 other call is not known."},
		{"its method ruled out", `[{"client":"event_source","sites":[{"line":4,"method":"GET","path":null}]}]`, "POST", "/health", false, NoCaller, "No caller found among the client calls Graphvein reads."},
		{"documentation", `[{"client":"php","scope":"documentation","sites":[{"line":1}]}]`, "GET", "/health", false, NoCaller, "No caller found among the client calls Graphvein reads."},
		{"client of a later version", `[{"client":"later","sites":[{"line":1}]}]`, "GET", "/health", false, ClientsNotRead, "No linked caller found. This repository also has another HTTP client, which Graphvein does not read; it may call this route."},
		{"public host", `[{"client":"jquery","sites":[{"line":4,"method":"GET","path":"/health","origin":"https://api.github.com"}]}]`, "GET", "/health", false, NoCaller, "No caller found among the client calls Graphvein reads."},
		{"public host without a path", `[{"client":"jquery","sites":[{"line":4,"method":"GET","path":null,"origin":"https://api.github.com"}]}]`, "GET", "/health", false, NoCaller, "No caller found among the client calls Graphvein reads."},
		{"sites not listed", `[{"client":"jquery","sites":[],"sites_not_listed":2}]`, "GET", "/health", false, ClientsNotRead, "No linked caller found. This repository also has jQuery ajax, which Graphvein does not read; they may call it."},
	} {
		r, _ := evaluate(t, &fakeStore{files: []contract.Node{fileNode(t, "web/a.js", c.records)}, gateway: c.gateway}, routeNode(t, c.method, c.path))
		if r.Verdict != c.verdict || r.Text != c.text {
			t.Errorf("%s: %s %q, want %s %q", c.name, r.Verdict, r.Text, c.verdict, c.text)
		}
		if c.verdict == PossibleCallers && (r.Possible[0].Reason != ReasonCallNotRead || r.Possible[0].Line != 4 || r.Possible[0].Client != "AngularJS $http") {
			t.Errorf("%s: %+v", c.name, r.Possible[0])
		}
	}
}

// TestNotChecked is UC-V4, and its place between UC-V2 and UC-V3.
func TestNotChecked(t *testing.T) {
	unknown := callNode(t, `{"status":"dynamic","method":"GET","paths":[{"template":null,"status":"dynamic"}]}`)
	later := runOf("extractors-72")
	old := runOf("extractors-70")
	both := append(append([]store.Run{}, later...), old...)
	both[0].FinishedAt = "2026-01-03T00:00:00Z"
	other := runOf("extractors-71")
	other[0].Header.Indexer.Name = "other"
	for _, c := range []struct {
		runs []store.Run
		want string
	}{{later, AddressNotKnown}, {old, NotChecked}, {both, AddressNotKnown}, {runOf("dev"), NotChecked}, {other, NotChecked}, {[]store.Run{}, NotChecked}} {
		if r, _ := evaluate(t, &fakeStore{calls: []contract.Node{unknown}, runs: c.runs}, routeNode(t, "GET", "/a")); r.Verdict != c.want {
			t.Errorf("runs %+v: %s, want %s", c.runs, r.Verdict, c.want)
		}
	}
}

// TestOrderAndBounds checks the order by matching segments, the cut lists
// with their full counts, helpers and page scripts before server code among
// the addresses that are not known, and that only files with a record are
// read.
func TestOrderAndBounds(t *testing.T) {
	s := &fakeStore{files: []contract.Node{fileNode(t, "web/a.js", `[{"client":"jquery","sites":[{"line":1,"method":"GET","path":"/api/users/1"}]}]`)}}
	add := func(n int, file, attrs string) {
		for i := range n {
			c := callNode(t, attrs)
			c.File, c.Span = file, &contract.Span{StartLine: i + 1}
			s.calls = append(s.calls, c)
		}
	}
	add(MaxPossible+5, "web/b.ts", `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/api/{p}","status":"unmatched"}]}`)
	add(MaxUnknown, "api/a.py", `{"status":"dynamic","method":"GET","paths":[{"template":null}]}`)
	add(1, "web/page.js", `{"status":"dynamic","method":"GET","paths":[{"template":null}]}`)
	add(1, "web/request.ts", `{"status":"wrapper","method":"GET","helper_call_sites":"none_followed","paths":[{"template":null}]}`)
	r, _ := evaluate(t, s, routeNode(t, "GET", "/api/users/{id}"))
	if r.PossibleCount != MaxPossible+6 || len(r.Possible) != MaxPossible || r.Possible[0].Reason != ReasonClientNotRead {
		t.Errorf("%d possible, %d listed, first %+v", r.PossibleCount, len(r.Possible), r.Possible[0])
	}
	if r.UnknownAddressCount != MaxUnknown+2 || r.HelperCount != 1 || len(r.UnknownAddress) != MaxUnknown {
		t.Errorf("%d unknown, %d helpers, %d listed", r.UnknownAddressCount, r.HelperCount, len(r.UnknownAddress))
	}
	if a := r.UnknownAddress; a[0].File != "web/request.ts" || a[0].Reason != ReasonHelper || a[1].File != "web/page.js" || a[1].Reason != "" || a[2].File != "api/a.py" {
		t.Errorf("order %+v", a[:3])
	}
	if s.fileReads != 1 {
		t.Errorf("%d file nodes read, want 1", s.fileReads)
	}
}

// TestHelperSentence is the wording of row UC-T1: helpers are functions, so
// they are named beside the calls and never counted as calls.
func TestHelperSentence(t *testing.T) {
	helper := callNode(t, `{"status":"wrapper","method":"GET","helper_call_sites":"none_followed","paths":[{"template":null}]}`)
	call := callNode(t, `{"status":"dynamic","method":"GET","paths":[{"template":null}]}`)
	const superagent = `[{"client":"javascript_library","library":"superagent","sites":[{"line":1}]}]`
	for _, c := range []struct {
		name  string
		store fakeStore
		want  string
	}{
		{"one helper", fakeStore{calls: []contract.Node{helper}}, "No linked caller found. 1 helper function that sends requests could not be followed and may reach it."},
		{"helpers", fakeStore{calls: []contract.Node{helper, helper}}, "No linked caller found. 2 helper functions that send requests could not be followed and may reach it."},
		{"and a call", fakeStore{calls: []contract.Node{helper, helper, call}}, "No caller found among the calls whose path is known; the address of 1 other call is not known. 2 helper functions that send requests could not be followed and may reach it."},
		{"and a client", fakeStore{calls: []contract.Node{helper}, files: []contract.Node{fileNode(t, "a.js", superagent)}}, "No linked caller found. This repository also has a superagent HTTP client, which Graphvein does not read; it may call this route. 1 helper function that sends requests could not be followed and may reach it."},
	} {
		if r, _ := evaluate(t, &c.store, routeNode(t, "GET", "/a")); r.Text != c.want || r.PossibleCount != 0 {
			t.Errorf("%s: %q, want %q", c.name, r.Text, c.want)
		}
	}
	for n, want := range map[int]string{
		1: "No linked caller in this source root. 1 caller is linked in another source root of this repository.",
		3: "No linked caller in this source root. 3 callers are linked in another source root of this repository.",
	} {
		if r := InOtherRoot(n); r.Verdict != OtherRoot || r.Text != want {
			t.Errorf("%d: %+v", n, r)
		}
	}
}

// TestBundleWithoutSources: what a built bundle does counts when nothing in
// the repository makes its requests from source.
func TestBundleWithoutSources(t *testing.T) {
	bundle := callNode(t, `{"status":"generated","method":"GET","paths":[{"template":null,"status":"dynamic"}]}`)
	bundle.File = "static/_next/static/chunks/a.js"
	if r, _ := evaluate(t, &fakeStore{calls: []contract.Node{bundle}}, routeNode(t, "GET", "/a")); r.Verdict != AddressNotKnown {
		t.Errorf("%+v", r)
	}
}

// TestProject checks that a route's callers are looked for in every
// member, that a call a project link connects elsewhere is none, and that
// one unchecked member leaves the project unchecked.
func TestProject(t *testing.T) {
	call := callNode(t, `{"status":"unmatched","base":"none","method":"GET","paths":[{"template":"/a","status":"unmatched"}]}`)
	s := &memberStore{members: map[string]*fakeStore{"api": {runs: runOf("extractors-71")}, "web": {runs: runOf("extractors-71"), calls: []contract.Node{call}}}}
	route := RouteOf(routeNode(t, "GET", "/a"))
	read := func(links []store.ProjectLink) Result {
		f, err := ReadProject(t.Context(), s, []string{"api", "web"}, links, Options{Repository: "api"})
		if err != nil {
			t.Fatal(err)
		}
		return f.Route(route)
	}
	if r := read(nil); r.Verdict != PossibleCallers || r.Possible[0].Repository != "web" {
		t.Errorf("%+v", r)
	}
	linked := []store.ProjectLink{{Kind: "calls_route", Source: store.ProjectEndpoint{Repository: "web", Identity: call.Identity}}}
	if r := read(linked); r.Verdict != NoCaller || r.Text != "No caller found among the client calls Graphvein reads." {
		t.Errorf("%+v", r)
	}
	s.members["web"].runs = runOf("extractors-70")
	if r := read(linked); r.Verdict != NotChecked {
		t.Errorf("%+v", r)
	}
}

type memberStore struct {
	store.Store
	members map[string]*fakeStore
}

func (m *memberStore) Nodes(ctx context.Context, r string, q store.Query) ([]contract.Node, error) {
	return m.members[r].Nodes(ctx, r, q)
}
func (m *memberStore) DiagnosticsWithCodes(ctx context.Context, r string, c, p []string) ([]contract.Diagnostic, error) {
	return m.members[r].DiagnosticsWithCodes(ctx, r, c, p)
}
func (m *memberStore) Runs(ctx context.Context, r string) ([]store.Run, error) {
	return m.members[r].Runs(ctx, r)
}

// TestSummary counts verdicts in table order.
func TestSummary(t *testing.T) {
	f := Facts{members: []member{{calls: []call{{alternatives: []alternative{{}}}}}}, checked: true}
	s := f.Summary([]Brief{{NoCaller, 0}, {PossibleCallers, 2}, {NoCaller, 0}})
	if len(s.Verdicts) != 2 || s.Verdicts[0].Verdict != PossibleCallers || s.Verdicts[1].Count != 2 || s.UnknownAddressCount != 1 {
		t.Errorf("%+v", s)
	}
	doc, err := os.ReadFile("../../docs/contract/claims/uncalled-routes.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, key string
		helpers   int
	}{{"`possible_callers`", PossibleCallers, 0}, {"`clients_not_read`", ClientsNotRead, 0}, {"`clients_not_read`, with helpers", ClientsNotRead, 2}, {"`address_not_known`", AddressNotKnown, 0},
		{"`not_checked`", NotChecked, 0}, {"`no_caller`", NoCaller, 0}, {"`linked_in_another_root`", OtherRoot, 0}} {
		if row := "| " + c.name + " | " + severalText(c.key, 1, c.helpers) + " |\n"; !strings.Contains(strings.ReplaceAll(string(doc), "\r\n", "\n"), row) {
			t.Errorf("the contract has no row %q", row)
		}
	}
	if got := severalText(AddressNotKnown, 0, 1); got != "No linked caller found. Some helper functions that Graphvein couldn't follow may reach them." {
		t.Errorf("%q", got)
	}
	if many := f.Summary([]Brief{{PossibleCallers, 2}, {PossibleCallers, 1}}).Verdicts[0]; many.Text != "No linked caller found. Some calls that Graphvein couldn't follow may reach them." || many.One != s.Verdicts[0].Text {
		t.Errorf("%+v", many)
	}
	if want := "No linked caller found. Some calls could not be followed and may reach it."; s.Verdicts[0].Text != want {
		t.Errorf("%q", s.Verdicts[0].Text)
	}
}

// TestClientsText is the wording of UC-V2 per kind and number of clients.
func TestClientsText(t *testing.T) {
	java, php := Client{Client: "java", Label: "a Java or Kotlin HTTP client"}, Client{Client: "php", Label: "a PHP HTTP client"}
	form, golang := Client{Client: "html_form", Label: "HTML forms"}, Client{Client: "go_library", Label: "a Go HTTP library"}
	ruby := Client{Client: "ruby", Label: "a Ruby HTTP client"}
	many, one := ", which Graphvein does not read; they may call it.", ", which Graphvein does not read; it may call this route."
	for _, c := range []struct {
		list []Client
		want string
	}{
		{[]Client{java, php}, "Java or Kotlin and PHP HTTP clients" + many},
		{[]Client{php}, "a PHP HTTP client" + one},
		{[]Client{{Client: "javascript_library", Label: "eventsource"}}, "an eventsource HTTP client" + one},
		{[]Client{form}, "HTML forms" + many},
		{[]Client{php, golang, form}, "PHP and Go HTTP clients and HTML forms" + many},
		{[]Client{java, php, golang, ruby}, "Java or Kotlin, PHP and 2 other HTTP clients" + many},
	} {
		if got := clientsText(c.list); got != "No linked caller found. This repository also has "+c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}
