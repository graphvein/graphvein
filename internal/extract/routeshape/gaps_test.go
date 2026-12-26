package routeshape

import (
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

func step(file string, line int, fn string) Step { return Step{File: file, Line: line, Function: fn} }

// assumed is a shape whose handler response rests on two middleware and
// whose middleware response rests on the first alone.
func assumed(t *testing.T) *Shape {
	t.Helper()
	s := New(DefaultDepth)
	mw := []Step{step("app.js", 3, "guard"), step("app.js", 4, "limit()")}
	s.Assumptions = []Assumption{{ID: "SH-V1", Rule: AssumptionRuleMiddleware, Text: MiddlewareAssumption(mw), Middleware: mw},
		{ID: "SH-V1.2", Rule: AssumptionRuleMiddleware, Text: MiddlewareAssumption(mw[:1]), Middleware: mw[:1]}}
	s.Responses.State = Partial
	s.Responses.AddGap(Gap{Cause: CauseMiddlewareAnswers, Names: []string{"guard"}, Places: mw[:1]})
	s.Responses.AddGap(Gap{Cause: CauseMiddlewareAnswers, Names: []string{"limit()"}, Places: mw[1:]})
	s.Responses.AddGap(Gap{Cause: CauseStatusNotRead, Places: []Step{step("b.js", 9, "h"), step("a.js", 7, "h")}})
	s.Responses.Items = []Response{
		{Status: "200", Provenance: Provenance{Kind: ReadInHandler, Rule: "R", File: "a.js", Line: 5, Confidence: AssumptionConfidence, Assumes: []string{"SH-V1"}, Also: []Step{step("a.js", 6, "h")}}},
		{Status: "401", Provenance: Provenance{Kind: ReadInMiddleware, Rule: "R", File: "b.js", Line: 2, Chain: mw[1:], Confidence: AssumptionConfidence, Assumes: []string{"SH-V1.2"}}}}
	return s
}

// TestAssumedShapeRoundTrip stores a shape with gaps and assumptions: the
// sentences and repeated lists are not stored, and come back.
func TestAssumedShapeRoundTrip(t *testing.T) {
	s := assumed(t)
	v, err := ToAttribute(s)
	if err != nil {
		t.Fatal(err)
	}
	attrs := map[string]any{}
	Store(attrs, v)
	if got := attrs[AttributeKey].(map[string]any); len(got) != 1 || intOf(got["version"]) != ModelVersion {
		t.Errorf("shape holds %v, want the version alone", got)
	}
	second := v["assumptions"].([]any)[1].(map[string]any)
	if second["first"] == nil || second["middleware"] != nil || second["text"] != nil {
		t.Errorf("stored assumption %v", second)
	}
	stored, _ := Stored(attrs)
	back, err := FromAttribute(stored)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Assumptions, s.Assumptions) {
		t.Errorf("assumptions %+v, want %+v", back.Assumptions, s.Assumptions)
	}
	var texts []string
	for _, g := range back.Responses.Gaps {
		texts = append(texts, g.Text+" "+PlacesText(g.Places))
	}
	want := []string{"Graphvein couldn't read the status sent at two places a.js:7; b.js:9", "Middleware may send other responses: guard and limit() app.js:3, 4"}
	if !reflect.DeepEqual(texts, want) {
		t.Errorf("gaps %q, want %q", texts, want)
	}
	if again, err := ToAttribute(back); err != nil || !reflect.DeepEqual(again, v) {
		t.Errorf("stored again: %v %v", err, again)
	}
}

// TestFirstVersionStays stores a shape that uses nothing newer in the
// first format, whole under the one attribute.
func TestFirstVersionStays(t *testing.T) {
	v, err := ToAttribute(New(DefaultDepth))
	if err != nil {
		t.Fatal(err)
	}
	attrs := map[string]any{FullKey: "old"}
	Store(attrs, v)
	if _, ok := attrs[FullKey]; ok || intOf(attrs[AttributeKey].(map[string]any)["version"]) != FirstVersion {
		t.Errorf("attributes %v", attrs)
	}
}

// TestBuildAssumption keeps an assumption of rule WS-V1 beside SH-V1: its
// text and places are stored as they are.
func TestBuildAssumption(t *testing.T) {
	s := assumed(t)
	build := Assumption{ID: "WS-V1", Rule: AssumptionRuleBuild, Text: "the build of package kit makes a from b, as c:4 says", Places: []Step{step("c", 4, "kit")}}
	s.Assumptions = append(s.Assumptions, build)
	s.Responses.Items[0].Provenance.Assumes = []string{"SH-V1", "WS-V1"}
	s.Query.State = NotRead
	s.Query.AddGap(Gap{Cause: CausePackageBuild, Names: []string{"kit"}, Places: build.Places})
	v, err := ToAttribute(s)
	if err != nil {
		t.Fatal(err)
	}
	back, err := FromAttribute(v)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Assumptions, s.Assumptions) {
		t.Errorf("assumptions %+v, want %+v", back.Assumptions, s.Assumptions)
	}
	if want := "Graphvein read kit from its source because its build isn't in the repository, so more may be used here"; back.Query.Gaps[0].Text != want {
		t.Errorf("text %q, want %q", back.Query.Gaps[0].Text, want)
	}
	for name, wreck := range map[string]func(*Assumption){
		"no text": func(a *Assumption) { a.Text = "" }, "no place": func(a *Assumption) { a.Places = nil }, "unknown rule": func(a *Assumption) { a.Rule = "X" },
	} {
		s := assumed(t)
		s.Assumptions = append(s.Assumptions, build)
		s.Responses.Items[0].Provenance.Assumes = []string{"SH-V1", "WS-V1"}
		wreck(&s.Assumptions[2])
		if Validate(s) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// TestAssumptionViolations breaks rows SM-32 to SM-34 one at a time.
func TestAssumptionViolations(t *testing.T) {
	for name, c := range map[string]struct {
		row   string
		wreck func(s *Shape)
	}{
		"unknown cause": {"SM-32", func(s *Shape) { s.Responses.Gaps[0].Cause = "x" }},
		"gaps of a full section": {"SM-32", func(s *Shape) {
			s.Query.State = NoneFound
			s.Query.Reason = NoneInHandler
			s.Query.Gaps = s.Responses.Gaps
		}},
		"assumes nothing stated": {"SM-33", func(s *Shape) { s.Responses.Items[0].Provenance.Assumes = []string{"SH-V9"} }},
		"assumed fact":           {"SM-33", func(s *Shape) { s.Responses.Items[0].Provenance.Kind = Fact }},
		"assumed at 1":           {"SM-33", func(s *Shape) { s.Responses.Items[0].Provenance.Confidence = 1 }},
		"below 1, no assumption": {"SM-11", func(s *Shape) { s.Responses.Items[0].Provenance.Assumes = nil }},
		"nobody rests on it":     {"SM-33", func(s *Shape) { s.Responses.Items = s.Responses.Items[:1] }},
		"other text":             {"SM-33", func(s *Shape) { s.Assumptions[0].Text = "trust me" }},
		"same id":                {"SM-33", func(s *Shape) { s.Assumptions[1].ID = "SH-V1" }},
		"place without line":     {"SM-34", func(s *Shape) { s.Responses.Items[0].Provenance.Also[0].Line = 0 }},
	} {
		s := assumed(t)
		s.normalize()
		if vs := Validate(s); vs != nil {
			t.Fatal(vs)
		}
		c.wreck(s)
		found := false
		for _, v := range Validate(s) {
			found = found || v.Row == c.row
		}
		if !found {
			t.Errorf("%s: no %s violation in %v", name, c.row, Validate(s))
		}
	}
}

// TestCauseTexts writes every cause for every section it can be in: a
// sentence that starts with a capital letter or a name, has no full stop
// and no internal term.
func TestCauseTexts(t *testing.T) {
	for _, c := range Causes {
		if c == CauseOther {
			continue
		}
		for _, sec := range SectionNames {
			text := CauseText(sec, Gap{Cause: c, Names: []string{"Auth.check"}, Places: []Step{step("a.js", 1, "f")}}, 6)
			if text == "" || strings.HasSuffix(text, ".") || strings.ToUpper(text[:1]) != text[:1] {
				t.Errorf("%s in %s: %q", c, sec, text)
			}
			for _, word := range []string{"proven", "claimed", "chain", "unread", "%!"} {
				if strings.Contains(text, word) {
					t.Errorf("%s in %s says %q: %q", c, sec, word, text)
				}
			}
		}
	}
}

// TestIncompleteOfReason reads the one reason other extractors write into
// causes with their places.
func TestIncompleteOfReason(t *testing.T) {
	s := Section{State: Partial, Reason: "read from the handler and the calls followed from it; middleware is not read; no header parameter read; a call was not followed (unresolved: x; y) at app/deps.py:45; the request value is used where its reads are not followed (app/a.py:3)"}
	var got []string
	for _, g := range s.Incomplete(SectionHeader, 6) {
		got = append(got, string(g.Cause)+": "+g.Text+" "+PlacesText(g.Places))
	}
	want := []string{"call_not_followed: Graphvein couldn't follow a call app/deps.py:45", "other: The request value is used where its reads are not followed app/a.py:3", "unread_code: Code Graphvein didn't read may use other headers "}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if none := (Section{State: NoneFound, Reason: NoneInHandler}).Incomplete(SectionQuery, 6); none != nil {
		t.Errorf("none_found has %v", none)
	}
}

// TestBeforeHandler lists what runs before a handler, and why the rest
// may not.
func TestBeforeHandler(t *testing.T) {
	span := func(line int) map[string]any { return map[string]any{"start_line": line} }
	n := contract.Node{File: "app.js", Span: &contract.Span{StartLine: 9}, Attributes: map[string]any{
		"mounted_middleware": []any{map[string]any{"name": "audit", "file": "app.js", "span": span(2)}},
		"param_callbacks":    []any{map[string]any{"name": "loadItem", "file": "app.js", "span": span(3)}},
		"middleware":         []any{"guard"},
		"mounted_middleware_unknown": []any{
			map[string]any{"reason": "route parameter :id may match admin", "expression": "admins", "file": "app.js", "span": span(4)},
			map[string]any{"reason": "passed to setup, which may register middleware", "expression": "setup", "file": "app.js", "span": span(5)},
			map[string]any{"reason": "not mounted from a proven app: middleware of the routers above is not read"},
			map[string]any{"reason": "a reason of a later version", "expression": "x", "file": "app.js", "span": span(6)}}}}
	b := BeforeHandler(n)
	if want := []Step{step("app.js", 2, "audit"), step("app.js", 3, "loadItem"), step("app.js", 9, "guard")}; !reflect.DeepEqual(b.Runs, want) {
		t.Errorf("runs %v, want %v", b.Runs, want)
	}
	var got []string
	for _, m := range b.MayRun {
		got = append(got, string(m.Cause)+": "+m.Text)
	}
	want := []string{`path: Runs only when :id is "admin"`, "receives_router: setup receives the app or router and may register middleware on it",
		"not_mounted: Graphvein couldn't find where the router is mounted, so middleware registered above it isn't listed", "other: a reason of a later version"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("may run %q\nwant %q", got, want)
	}
	if BeforeHandler(contract.Node{Attributes: map[string]any{"middleware": []any{}}}) != nil {
		t.Error("a route without middleware has a list")
	}
}

// TestAssumedModelUse: a declared type only an assumed response uses gives
// an inferred edge with the assumption's confidence; a use that rests on
// none makes it a fact again (rows MT-10, MT-11).
func TestAssumedModelUse(t *testing.T) {
	model := &Schema{Type: TypeRef, Ref: "Item"}
	s := assumed(t)
	s.Models = []Model{{Name: "Item", Schema: Schema{Type: TypeObject, Additional: AdditionalUnknown, Decls: []string{"interface:a.ts#Item"}}, Provenance: Provenance{Kind: Returned, Rule: "R", File: "a.ts", Line: 1, Confidence: 1}}}
	s.Responses.Items[0].Schema, s.Responses.Items[0].Provenance.Kind = model, Returned
	edge := func() contract.Edge {
		t.Helper()
		n := contract.Node{Identity: "route:a.js#GET%20%2F", Kind: "route", Attributes: map[string]any{}}
		SetModelUses(n.Attributes, s)
		edges := LinkModelUses([]contract.Node{n}, map[string]*contract.Node{"interface:a.ts#Item": {Kind: "interface", Name: "Item"}})
		if len(edges) != 1 {
			t.Fatalf("edges %v", edges)
		}
		return edges[0]
	}
	uses := UsesValue(ModelUses(s))
	if got := uses[0].(map[string]any); got["confidence"] != AssumptionConfidence || !reflect.DeepEqual(got["assumptions"], []any{"guard and limit() don't change what this route sends"}) {
		t.Errorf("use %v", got)
	}
	if e := edge(); e.Provenance != "inferred" || e.Confidence != AssumptionConfidence {
		t.Errorf("edge %s %v, want inferred at the assumption's confidence", e.Provenance, e.Confidence)
	}
	s.Body.Items = []Content{{Schema: model, Provenance: Provenance{Kind: Intended, Rule: "R", File: "a.js", Line: 4, Confidence: 1}}}
	if e := edge(); e.Provenance != "fact" || e.Confidence != 1 {
		t.Errorf("edge %s %v, want a fact", e.Provenance, e.Confidence)
	}
}
