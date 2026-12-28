package access

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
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
