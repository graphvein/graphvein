package tableaccess

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/models/modeltest"
	"github.com/graphvein/graphvein/internal/extract/supabase"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

const (
	callsClaimsPath = "../../../docs/contract/claims/supabase-calls.md"
	callsDocsPath   = "../../../docs/extract/supabase.md"
)

// callRow is one row of the contract with where its branch lives.
type callRow struct {
	id, file, branch string
	forms            []string
	assumptions      []string
}

// callRows are the contract's rows in table order.
func callRows() []callRow {
	in := func(id string) callRow {
		for _, r := range SupabaseCallContract {
			if r.ID == id {
				file := "supabase_calls.go"
				if slices.Contains([]string{"SB-K4", "SB-K5", "SB-K6", "SB-K7", "SB-K8"}, id) {
					file = "supabase_clients.go"
				}
				return callRow{id, file, r.Branch, r.Forms, r.Assumptions}
			}
		}
		for _, r := range supabase.Contract {
			if r.ID == id {
				return callRow{id: id, file: "../supabase/supabase.go", branch: r.Branch, forms: r.Forms}
			}
		}
		return callRow{id: id}
	}
	return []callRow{in("SB-K2"), in("SB-K3"), in("SB-K4"), in("SB-K5"), in("SB-K6"), in("SB-K7"), in("SB-K8"), in("SB-P1"),
		{id: "SB-F1", file: "../schema/functions.go", branch: "functionStatement"},
		in("SB-R1"), in("SB-R2"), in("SB-R3"), in("SB-R4"), in("SB-E1"), in("SB-E2"), in("SB-E3"), in("SB-E4"), in("SB-E5"), in("SB-S1"), in("SB-S2"), in("SB-S3"), {id: "D"}}
}

func contractRows(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "| SB-") || strings.HasPrefix(line, "| D |") {
			rows = append(rows, line)
		}
	}
	return rows
}

// TestSupabaseCallContract keeps the claims table, the docs copy and the
// code tables 1:1: the same rows in the same order, the same assumptions,
// every form named in its row, every branch a function, every assumption
// text the docs' and every reason code listed.
func TestSupabaseCallContract(t *testing.T) {
	claims, docs := contractRows(t, callsClaimsPath), contractRows(t, callsDocsPath)
	if !reflect.DeepEqual(claims, docs) {
		t.Errorf("the docs' rows differ from the claims table:\n%q\n%q", claims, docs)
	}
	rows := callRows()
	if len(claims) != len(rows) {
		t.Fatalf("%d rows in the claims table, %d in the code", len(claims), len(rows))
	}
	if len(SupabaseCallContract)+len(supabase.Contract)+2 != len(rows) {
		t.Errorf("a code row is not in callRows")
	}
	for i, r := range rows {
		cells := strings.Split(strings.ReplaceAll(claims[i], `\|`, "\x00"), "|")
		if len(cells) != 7 {
			t.Fatalf("row %s: %d cells", r.id, len(cells)-2)
		}
		if got := strings.TrimSpace(cells[1]); got != r.id {
			t.Errorf("row %d is %s in the table, %s in the code", i, got, r.id)
		}
		if got := supabaseAssumptionID.FindAllString(cells[5], -1); !reflect.DeepEqual(got, r.assumptions) && len(got)+len(r.assumptions) > 0 {
			t.Errorf("row %s: assumptions %v in the table, %v in the code", r.id, got, r.assumptions)
		}
		for _, f := range r.forms {
			if !strings.Contains(claims[i], f) {
				t.Errorf("row %s: form %q is not named in the row", r.id, f)
			}
		}
		if r.branch == "" {
			continue
		}
		code, err := os.ReadFile(r.file)
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(`\nfunc (\([^)]*\) )?` + r.branch + `\(`).Match(code) {
			t.Errorf("row %s: branch %s is no function of %s", r.id, r.branch, r.file)
		}
	}
	data, err := os.ReadFile(callsDocsPath)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	for _, a := range SupabaseCallAssumptionTexts {
		if !strings.Contains(text, "- **"+a.ID+"** "+a.Text) {
			t.Errorf("%s: %q is not the docs' text", a.ID, a.Text)
		}
	}
	for _, r := range SupabaseReasons {
		if !strings.Contains(text, "`"+r+"`") {
			t.Errorf("reason %s is not in the docs", r)
		}
	}
}

// supabaseCallTag reports a tag of the rows of supabase-calls.md.
func supabaseCallTag(tag string) bool {
	id, _, _ := strings.Cut(tag, "/")
	return slices.ContainsFunc(callRows(), func(r callRow) bool { return r.id == id && id != "D" })
}

// TestSupabaseCallTags checks that the fixtures reach every row and form,
// and that every unknown entry's reason is a listed code.
func TestSupabaseCallTags(t *testing.T) {
	tags := modeltest.NewTags()
	tag := func(s string) {
		if supabaseCallTag(s) {
			tags.Tag(s)
		}
	}
	for _, root := range []string{supabaseCallsRoot, supabaseNoneRoot, supabaseLimitsRoot, supabaseClientsRoot} {
		in := loadRoot(t, root)
		in.Tag = tag
		supabase.Link(supabase.Input{Sources: in.Sources, TypeScript: in.TypeScript, Modules: in.Modules, Schema: in.Schema, Tag: tag})
		a := analyze(in)
		for _, u := range a.callUnknowns {
			code, _, _ := strings.Cut(u.entry.Reason, ":")
			known := false
			for _, r := range SupabaseReasons {
				known = known || r == code
			}
			if !known {
				t.Errorf("%s: reason %q is no listed code", u.owner, u.entry.Reason)
			}
		}
	}
	branches, forms := map[string]string{}, map[string][]string{}
	for _, r := range callRows() {
		if r.id == "D" || r.id == "SB-F1" {
			continue
		}
		branches[r.id] = r.branch
		if len(r.forms) > 0 {
			forms[r.id] = r.forms
		}
	}
	modeltest.CheckTags(t, tags, branches, forms)
}

func dbFunction(id string, params ...[3]any) contract.Node {
	list := []any{}
	for _, p := range params {
		list = append(list, map[string]any{"name": p[0], "type": p[1], "default": p[2]})
	}
	return contract.Node{Identity: id, Attributes: map[string]any{"arguments": list}}
}

// TestSelectOverload compares the overload rule with PostgREST's findProc
// on the cases the fixture does not hold.
func TestSelectOverload(t *testing.T) {
	expr := func(kind string) facts.RouteExpr { return facts.RouteExpr{Kind: kind} }
	call := func(args map[string]facts.RouteExpr) chainLink {
		o := facts.RouteExpr{Kind: "object"}
		o.SetProperties(args)
		return chainLink{args: []facts.RouteExpr{expr("literal"), o}}
	}
	none := chainLink{args: []facts.RouteExpr{expr("literal")}}
	req := dbFunction("req", [3]any{"a", "text", false})
	opt := dbFunction("opt", [3]any{"a", "text", false}, [3]any{"b", "text", true})
	both := dbFunction("both", [3]any{"a", "text", false}, [3]any{"b", "text", false})
	empty := dbFunction("empty")
	body := dbFunction("body", [3]any{"", "json", false})
	text := dbFunction("text", [3]any{"", "text", false})
	lit, ref := expr("literal"), expr("identifier")
	for _, c := range []struct {
		name string
		held []contract.Node
		call chainLink
		want string
	}{
		{"required names", []contract.Node{req, both}, call(map[string]facts.RouteExpr{"a": lit, "b": lit}), "both"},
		{"a default leaves two", []contract.Node{req, opt}, call(map[string]facts.RouteExpr{"a": lit}), ""},
		{"a default takes the extra name", []contract.Node{req, opt}, call(map[string]facts.RouteExpr{"a": lit, "b": lit}), "opt"},
		{"no arguments", []contract.Node{empty, req}, none, "empty"},
		{"an argument that may be undefined", []contract.Node{empty, req}, call(map[string]facts.RouteExpr{"a": ref}), ""},
		{"whole body", []contract.Node{req, body}, call(map[string]facts.RouteExpr{"x": lit}), "body"},
		{"a text parameter takes no JSON body", []contract.Node{req, text}, call(map[string]facts.RouteExpr{"x": lit}), ""},
		{"nothing fits", []contract.Node{req, both}, call(map[string]facts.RouteExpr{"x": lit}), ""},
		{"arguments not written out", []contract.Node{req, both}, chainLink{args: []facts.RouteExpr{lit, ref}}, ""},
	} {
		got := ""
		sent, read := supabaseCalls{}.readArguments(c.call)
		if one, _, _ := selectOverload(c.held, sent, read); one != nil {
			got = one.Identity
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
