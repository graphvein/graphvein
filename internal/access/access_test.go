package access

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/store"
)

// TestCSV writes one row and keeps a spreadsheet from running a value.
func TestCSV(t *testing.T) {
	check := logincheck.Check{Step: logincheck.Step{Name: "=cmd()", File: "a.go", Line: 3, Place: logincheck.PlaceHandler}, Answers: []string{"401"}, Further: []logincheck.Condition{{Text: "isAdmin(user)", File: "a.go", Line: 5}}}
	r := Report{Run: "r1", Extractor: "x", Rows: []Row{{Kind: "route", Method: "GET", Path: "/a", State: logincheck.Seen, Checks: []logincheck.Check{check}, Handler: "h", File: "a.go", Line: 1,
		Tables: []Table{{Name: "Share", Operations: []string{"delete", "insert"}}}, TablesByCheck: []Table{{Name: "ApiKey"}}}}}
	var buf bytes.Buffer
	if err := r.WriteCSV(&buf); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	want := `GET,/a,seen,'=cmd(),in the handler,a.go:3,401,isAdmin(user) (a.go:5),,"Share (delete, insert)",ApiKey,false,,h,a.go,1,r1,x,,,,,,route,,`
	if len(lines) != 2 || lines[1] != want {
		t.Errorf("got  %s\nwant %s", lines[len(lines)-1], want)
	}
	if strings.Count(lines[0], ",") != len(Columns)-1 {
		t.Errorf("header %s", lines[0])
	}
}

func TestParseState(t *testing.T) {
	for in, want := range map[string]logincheck.State{"seen": logincheck.Seen, "none-seen": logincheck.NoneSeen, "none seen": logincheck.NoneSeen, "not_known": logincheck.NotKnown, "declared": logincheck.Declared} {
		if got, ok := ParseState(in); !ok || got != want {
			t.Errorf("%q: %s, %v", in, got, ok)
		}
	}
	if _, ok := ParseState("protected"); ok {
		t.Error("an unknown word is a state")
	}
	for _, s := range logincheck.States {
		if StateWords[s] == "" {
			t.Errorf("%s has no word", s)
		}
	}
}

// TestStatedOnce: an assumption or reason that several routes share is one
// entry with an id and its number of routes, and the export writes its text
// once.
func TestStatedOnce(t *testing.T) {
	key := logincheck.Assume(logincheck.AssumesSetting, "settings.apiKey")
	check := logincheck.Check{Step: logincheck.Step{Name: "auth", File: "a.ts", Line: 3}, Assumptions: []logincheck.Assumption{key}}
	why := logincheck.Reason{Cause: logincheck.CauseFunction, Name: "load", File: "a.ts", Line: 9, Text: "load is not read."}
	r := Report{Counts: map[logincheck.State]int{}, Rows: []Row{
		{Method: "GET", Path: "/a", State: logincheck.Seen, Checks: []logincheck.Check{check}},
		{Method: "GET", Path: "/b", State: logincheck.Seen, Checks: []logincheck.Check{check, check}},
		{Method: "GET", Path: "/c", State: logincheck.NotKnown, Reasons: []logincheck.Reason{why}},
		{Method: "GET", Path: "/d", State: logincheck.NotKnown, Reasons: []logincheck.Reason{why}},
	}}
	finish(&r)
	if len(r.Assumptions) != 1 || r.Assumptions[0].Routes != 2 || r.Assumptions[0].Text != key.Text || len(r.Causes) != 1 || r.Causes[0].Routes != 2 {
		t.Fatalf("assumptions %+v, causes %+v", r.Assumptions, r.Causes)
	}
	for i, row := range r.Rows {
		if i < 2 && (len(row.AssumptionIDs) != 1 || row.AssumptionIDs[0] != r.Assumptions[0].ID) || i >= 2 && (len(row.ReasonIDs) != 1 || row.ReasonIDs[0] != r.Causes[0].ID) {
			t.Errorf("%s refers to %v and %v", row.Path, row.AssumptionIDs, row.ReasonIDs)
		}
	}
	var buf bytes.Buffer
	if err := r.WriteCSV(&buf); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(buf.String(), key.Text); n != 1 || strings.Count(buf.String(), r.Assumptions[0].ID) != 2 {
		t.Errorf("the export writes the assumption %d times:\n%s", n, buf.String())
	}
}

// TestPortForms: every state of a port is a form of row LC-41, and has its
// own sentence.
func TestPortForms(t *testing.T) {
	var forms []string
	for _, r := range logincheck.Rows {
		if r.ID == "LC-41" {
			forms = r.Forms
		}
	}
	seen := map[string]bool{}
	for i, s := range PortStates {
		if i >= len(forms) || forms[i] != "port:"+s {
			t.Errorf("%s is not form %d of row LC-41: %v", s, i, forms)
		}
		p := Port{State: s, Service: "orders", File: "docker-compose.yml"}
		text := p.sentence("orchestrator")
		if seen[text] || !strings.Contains(text, "orders") || !strings.HasSuffix(text, ".") {
			t.Errorf("%s: %q", s, text)
		}
		seen[text] = true
	}
	p := Port{State: PortPublished, Service: "orders", File: "docker-compose.yml", Ports: []string{"8001"}}
	if got := p.sentence("orchestrator"); got != "docker-compose.yml publishes port 8001 of orders, so requests can also reach it without orchestrator." {
		t.Error(got)
	}
	for in, want := range map[string]string{"8001:8000": "8001", "127.0.0.1:8001:8000": "8001", "8000": "8000", "9000-9001:9000-9001/tcp": "9000-9001"} {
		if got := hostSide(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

// TestGatewayForms: every kind of a gateway is a form of row LC-42.
func TestGatewayForms(t *testing.T) {
	for _, r := range logincheck.Rows {
		if r.ID != "LC-42" {
			continue
		}
		for i, k := range GatewayKinds {
			if i >= len(r.Forms) || r.Forms[i] != "gateway:"+k {
				t.Errorf("%s is not form %d of row LC-42: %v", k, i, r.Forms)
			}
		}
	}
}

// TestRouteName: a route without a served path is named once by its method,
// also when the pattern holds it (net/http).
func TestRouteName(t *testing.T) {
	for _, c := range []struct{ method, pattern, want string }{
		{"POST", "POST /user/save", "POST /user/save"},
		{"POST", "/user/save", "POST /user/save"},
		{"POST", "", "POST "},
		{"GET", "/GET /x", "GET /GET /x"},
	} {
		n := contract.Node{Attributes: map[string]any{"method": c.method, "pattern": c.pattern}}
		if got := routeOf(&n).Name(); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.method, c.pattern, got, c.want)
		}
	}
}

// TestWordsOfAProcedure: a sentence about a procedure or an action never calls
// it a route.
func TestWordsOfAProcedure(t *testing.T) {
	for kind, want := range map[string]string{
		"route":         "Graphvein doesn't read the login checks of Effect RPC routes yet.",
		"rpc_procedure": "Graphvein doesn't read the login checks of Effect RPC procedures yet.",
		"server_action": "Graphvein doesn't read the login checks of Effect RPC actions yet.",
	} {
		n := contract.Node{Identity: kind + ":a.ts#x", Kind: kind, File: "a.ts", Attributes: map[string]any{"framework": "effect-rpc"}}
		row, err := newSettler(context.Background(), nil, Across{}).row("r", &n)
		if err != nil {
			t.Fatal(err)
		}
		if row.State != logincheck.NotKnown || len(row.Reasons) != 1 || row.Reasons[0].Text != want {
			t.Errorf("%s: %s %+v, want %q", kind, row.State, row.Reasons, want)
		}
	}
}

// pathNodes is a store with one route and one procedure, each with two paths
// whose login checks differ (row LC-53).
type pathNodes struct{ Reader }

func (pathNodes) Nodes(_ context.Context, _ string, q store.Query) ([]contract.Node, error) {
	seen := logincheck.Result{Version: logincheck.ModelVersion, State: logincheck.Seen, Checks: []logincheck.Check{{Step: logincheck.Step{Name: "auth", File: "a.ts", Line: 3}, Rule: "LC-3", Answers: []string{"401"}, Confidence: 1}}}
	none := logincheck.Result{Version: logincheck.ModelVersion, State: logincheck.NoneSeen}
	both := logincheck.Join(seen, none)
	node := func(kind, id string, paths any, open, closed string) contract.Node {
		n := contract.Node{Identity: id, Kind: kind, File: "a.ts", Attributes: map[string]any{"framework": "express", "method": "GET", "pattern": "/items", "status": "rooted", "path": closed, "paths": paths}}
		logincheck.Store(n.Attributes, both)
		logincheck.StoreByPath(n.Attributes, []logincheck.PathResult{{Path: closed, Check: seen}, {Path: open, Check: none}})
		return n
	}
	entry := func(path, scope string) map[string]any { return map[string]any{"template": path, "scope": scope} }
	switch q.Kind {
	case "route":
		return []contract.Node{node("route", "route:a.ts#GET%20%2Fitems", []any{entry("/admin/items", "production"), entry("/open/items", "production"), entry("/test/items", "test")}, "/open/items", "/admin/items")}, nil
	case "rpc_procedure":
		return []contract.Node{node("rpc_procedure", "rpc_procedure:a.ts#list", []string{"admin.list", "open.list"}, "open.list", "admin.list")}, nil
	}
	return nil, nil
}

func (pathNodes) Runs(context.Context, string) ([]store.Run, error) { return nil, nil }

func (pathNodes) Edges(context.Context, string, []string, []string, store.Direction) ([]contract.Edge, error) {
	return nil, nil
}

func (pathNodes) NodesByIdentity(context.Context, string, []string) ([]contract.Node, error) {
	return nil, nil
}

// TestOneRowPerPath: a route or procedure has a row for each path outside
// tests, with the login check of that path, and counts once, with what is known of
// its paths together.
func TestOneRowPerPath(t *testing.T) {
	rep, err := Read(context.Background(), pathNodes{}, "r", Options{})
	if err != nil {
		t.Fatal(err)
	}
	got, keys := map[string]logincheck.State{}, map[string]bool{}
	for _, r := range rep.Rows {
		got[r.Path] = r.State
		keys[r.Own()] = true
	}
	want := map[string]logincheck.State{"/admin/items": logincheck.Seen, "/open/items": logincheck.NoneSeen, "admin.list": logincheck.Seen, "open.list": logincheck.NoneSeen}
	if !maps.Equal(got, want) || len(keys) != 4 || rep.Counts[logincheck.NotKnown] != 2 || len(rep.EntryPoints()) != 2 {
		t.Errorf("rows %v, %d keys, counts %v", got, len(keys), rep.Counts)
	}
}

// slashNodes are routes of which some are served with a slash at the end.
type slashNodes struct{ pathNodes }

func (slashNodes) Nodes(_ context.Context, _ string, q store.Query) ([]contract.Node, error) {
	if q.Kind != "route" {
		return nil, nil
	}
	node := func(id string, paths ...any) contract.Node {
		return contract.Node{Kind: "route", Identity: "route:" + id, Attributes: map[string]any{"method": "GET", "pattern": "/", "framework": "fastapi", "paths": paths}}
	}
	path := func(template string, slash bool) any {
		return map[string]any{"template": template, "resolution": "literal", "trailing_slash": slash}
	}
	return []contract.Node{node("items", path("/items", true)), node("users", path("/users", false)), node("both", path("/both", false), path("/both", true)),
		node("a", path("/pair", false)), node("b", path("/pair", true)), node("root", path("/", true))}, nil
}

// TestSlashAtTheEnd: a row has the path the route is served at, and an entry of
// access.open may be written with or without its slash when one route fits.
func TestSlashAtTheEnd(t *testing.T) {
	for _, c := range []struct {
		entries []string
		open    []string
		unused  int
	}{
		{[]string{"/items/", "/users"}, []string{"/items/", "/users"}, 0},
		{[]string{"/items", "/users/", "/both/"}, []string{"/both", "/items/", "/users"}, 0},
		{[]string{"/items", "/items/"}, []string{"/items/"}, 0},
		{[]string{"/pair"}, []string{"/pair"}, 0},
		{[]string{"/gone/"}, nil, 1},
	} {
		var a config.Access
		for _, e := range c.entries {
			a.Open = append(a.Open, config.AccessOpen{Route: "GET " + e})
		}
		rep, err := Read(context.Background(), slashNodes{}, "r", Options{Access: a})
		if err != nil {
			t.Fatal(err)
		}
		var open, all []string
		for _, r := range rep.Rows {
			all = append(all, r.Path)
			if r.OpenByYou != nil {
				open = append(open, r.Path)
			}
		}
		slices.Sort(open)
		slices.Sort(all)
		if !slices.Equal(open, c.open) || len(rep.Unused) != c.unused {
			t.Errorf("%v: open %v, want %v; unused %+v", c.entries, open, c.open, rep.Unused)
		}
		if want := []string{"/", "/both", "/items/", "/pair", "/pair/", "/users"}; !slices.Equal(all, want) {
			t.Errorf("paths %v, want %v", all, want)
		}
	}
	// A page of one route alone does not take the entry of another.
	nodes, _ := slashNodes{}.Nodes(context.Background(), "r", store.Query{Kind: "route"})
	for _, n := range nodes {
		row, err := One(context.Background(), slashNodes{}, "r", n, Options{Access: config.Access{Open: []config.AccessOpen{{Route: "GET /pair"}}}})
		if err != nil {
			t.Fatal(err)
		}
		if (row.OpenByYou != nil) != (n.Identity == "route:a") {
			t.Errorf("%s: %v", n.Identity, row.OpenByYou)
		}
	}
}

// TestWholeRoute: a mark on one path of a route says nothing of its others, and
// a table writes "…" in front of a path that isn't complete.
func TestWholeRoute(t *testing.T) {
	nodes, err := pathNodes{}.Nodes(context.Background(), "r", store.Query{Kind: "route"})
	if err != nil {
		t.Fatal(err)
	}
	mark := func(paths ...string) *config.AccessOpen {
		var a config.Access
		for _, p := range paths {
			a.Open = append(a.Open, config.AccessOpen{Route: "GET " + p})
		}
		row, err := One(context.Background(), pathNodes{}, "r", nodes[0], Options{Access: a})
		if err != nil {
			t.Fatal(err)
		}
		return row.OpenByYou
	}
	if mark("/admin/items") != nil || mark("/open/items") != nil || mark("/admin/items", "/open/items") == nil {
		t.Error("the mark of one path stands for the route")
	}
	n := contract.Node{Kind: "route", Attributes: map[string]any{"method": "GET", "pattern": "GET /db"}}
	if row := routeOf(&n); row.Listed() != "…/db" || row.Path != "/db" {
		t.Errorf("listed as %q", row.Listed())
	}
}

// TestDecidingReason: the reason a route shows first is the one that decides,
// however many routes the others keep from being known.
func TestDecidingReason(t *testing.T) {
	step := func(cause logincheck.Cause, name string, place logincheck.Place) logincheck.Reason {
		return logincheck.Reason{Cause: cause, Name: name, File: "a.py", Line: 1, Place: place}
	}
	rep := &Report{Counts: map[logincheck.State]int{}}
	for range 3 {
		rep.Rows = append(rep.Rows, Row{State: logincheck.NotKnown, Reasons: []logincheck.Reason{
			step(logincheck.CauseStatus, "RequestBodyLimitMiddleware", logincheck.PlaceApp),
			step(logincheck.CauseFunction, "tracing", logincheck.PlaceApp),
		}})
	}
	rep.Rows[0].Reasons = append(rep.Rows[0].Reasons, step(logincheck.CauseOverride, "requires_user", logincheck.PlaceDependency))
	finish(rep)
	for i, want := range []string{"requires_user", "tracing", "tracing"} {
		if got := rep.Rows[i].Reasons[0].Name; got != want {
			t.Errorf("row %d: %s, want %s", i, got, want)
		}
	}
}
