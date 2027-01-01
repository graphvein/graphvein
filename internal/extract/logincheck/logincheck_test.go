package logincheck

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

const contractDoc = "../../../docs/contract/claims/login-checks.md"

// TestContractTable keeps Rows and the document 1:1 (ids, order, forms,
// built) and gives every constant of the model exactly one row.
func TestContractTable(t *testing.T) {
	data, err := os.ReadFile(contractDoc)
	if err != nil {
		t.Fatal(err)
	}
	_, table, ok := strings.Cut(string(data), "\n## Claim contract\n")
	if !ok {
		t.Fatal("no Claim contract section")
	}
	var docs []Row
	for _, line := range strings.Split(table, "\n") {
		if !strings.HasPrefix(line, "| LC-") {
			continue
		}
		cells := strings.Split(line, "|")
		r := Row{ID: strings.TrimSpace(cells[1]), Built: strings.TrimSpace(cells[4]) == "yes"}
		for _, f := range strings.Split(cells[3], ",") {
			if f = strings.Trim(strings.TrimSpace(f), "`"); f != "" {
				r.Forms = append(r.Forms, f)
			}
		}
		docs = append(docs, r)
	}
	if len(docs) != len(Rows) {
		t.Fatalf("document has %d rows, code %d", len(docs), len(Rows))
	}
	owner := map[string]string{}
	for i, r := range Rows {
		d := docs[i]
		if d.ID != r.ID || d.Built != r.Built || !reflect.DeepEqual(d.Forms, r.Forms) {
			t.Errorf("row %d: document %s %v %v, code %s %v %v", i, d.ID, d.Built, d.Forms, r.ID, r.Built, r.Forms)
		}
		for _, f := range r.Forms {
			if prev, dup := owner[f]; dup {
				t.Errorf("form %s in %s and %s", f, prev, r.ID)
			}
			owner[f] = r.ID
		}
	}
	for _, s := range States {
		if owner["state:"+string(s)] == "" {
			t.Errorf("state %s has no row", s)
		}
	}
	for _, id := range AssumptionIDs {
		if owner["assumption:"+id] != id || AssumptionText(id, "x") == "" {
			t.Errorf("assumption %s has no row or no text", id)
		}
	}
}

func step(name string) Step { return Step{Name: name, File: "a.go", Line: 3, Place: PlaceRouter} }

func TestStates(t *testing.T) {
	cases := []struct {
		name  string
		build func(w *Way)
		want  State
	}{
		{"nothing reported is never none seen", func(w *Way) {}, NotKnown},
		{"all read, no check", func(w *Way) { w.AddStep(step("Logger")); w.ReadToEnd() }, NoneSeen},
		{"an optional check is none", func(w *Way) { w.AddRead(step("OptionalUser")); w.ReadToEnd() }, NoneSeen},
		{"a check wins over unread code", func(w *Way) {
			w.AddReason(CauseFunction, step("audit"), "")
			w.AddCheck(Check{Step: step("RequireUser")})
		}, Seen},
		{"unread code", func(w *Way) { w.AddReason(CauseFunction, step("audit"), ""); w.ReadToEnd() }, NotKnown},
		{"opened on purpose is none seen", func(w *Way) { w.Open(Opening{Text: "permitAll()"}); w.ReadToEnd() }, NoneSeen},
	}
	for _, c := range cases {
		w := &Way{}
		c.build(w)
		r := w.Result()
		if r.State != c.want {
			t.Errorf("%s: %s, want %s", c.name, r.State, c.want)
		}
		if r.State == NotKnown && len(r.Reasons) == 0 {
			t.Errorf("%s: not known without a reason", c.name)
		}
	}
}

func TestJoin(t *testing.T) {
	seen, none := &Way{}, &Way{}
	seen.AddCheck(Check{Step: step("RequireUser")})
	none.AddStep(step("Logger"))
	none.ReadToEnd()
	if r := Join(seen.Result(), seen.Result()); r.State != Seen || len(r.Checks) != 1 {
		t.Errorf("two ways with one check: %+v", r)
	}
	if r := Join(none.Result(), none.Result()); r.State != NoneSeen {
		t.Errorf("two ways without a check: %+v", r)
	}
	r := Join(seen.Result(), none.Result())
	if r.State != NotKnown || len(r.Checks) != 0 || len(r.Reasons) != 1 || r.Reasons[0].Cause != CauseSomeWays {
		t.Errorf("a check on one way only: %+v", r)
	}
	other := &Way{}
	other.AddCheck(Check{Step: step("RequireToken")})
	if r := Join(seen.Result(), other.Result()); r.State != Seen || len(r.Checks) != 2 || !r.SeveralWays {
		t.Errorf("another check on each way: %+v", r)
	}
	if r := Join(seen.Result(), seen.Result()); r.SeveralWays {
		t.Errorf("the same check on each way: %+v", r)
	}
	if r := Join(); r.State != NotKnown {
		t.Errorf("no way: %+v", r)
	}
}

// TestConfidence: the confidence is that of the weakest assumption, and claims
// of several assumptions are never added up. Two settings were confirmed for
// LC-V8, however many claims rest on them.
func TestConfidence(t *testing.T) {
	for _, c := range []struct {
		ids  []string
		want float64
	}{{nil, 1}, {[]string{AssumesMethod}, 0.3}, {[]string{AssumesFilter, AssumesMethod}, 0.3}, {[]string{AssumesEmpty}, 0.3}, {[]string{AssumesEmpty, AssumesSetting}, 0.3}, {[]string{AssumesReaches}, 0.3}} {
		var list []Assumption
		for _, id := range c.ids {
			list = append(list, Assume(id, "x"))
		}
		if got := ConfidenceOf(list); got != c.want {
			t.Errorf("%v: %v, want %v", c.ids, got, c.want)
		}
	}
}

func TestStoreAndRead(t *testing.T) {
	w := &Way{}
	w.AddCheck(Check{Step: step("PermissionService.hasPermi"), Rule: "LC-16", Answers: []string{"403"}, Assumptions: []Assumption{Assume(AssumesMethod, "PermissionService.hasPermi")}})
	w.AddReason(CauseLibrary, step("limiter"), "example.com/limit")
	attrs := map[string]any{}
	Store(attrs, w.Result())
	data, err := json.Marshal(attrs)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "doesn't know whether") {
		t.Error("the sentence of a reason is stored")
	}
	var back map[string]any
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	r, err := Read(back, "gin")
	if err != nil {
		t.Fatal(err)
	}
	if r.State != Seen || r.Checks[0].Confidence != UnjudgedConfidence || r.Reasons[0].Text != "limiter (a.go:3) is from the package example.com/limit. Graphvein doesn't know whether it refuses a request without a login." {
		t.Errorf("read back %+v", r)
	}
	r, err = Read(map[string]any{}, "Tauri")
	if err != nil || r.State != NotKnown || r.Reasons[0].Text != "Graphvein doesn't read the login checks of Tauri routes yet." {
		t.Errorf("route without a result: %+v, %v", r, err)
	}
	if _, err = Read(map[string]any{AttributeKey: map[string]any{"version": 99}}, ""); err == nil {
		t.Error("an unknown version is read")
	}
}

// TestWhy checks the short reasons against the agreed sentences.
func TestWhy(t *testing.T) {
	at := func(name string, line int) Step {
		return Step{Name: name, File: "app.ts", Line: line, Place: PlaceHandler}
	}
	cases := map[string]func(w *Way){
		"Line 77 calls parseRequest with skipAuth: true, which turns its login check off.":                                                     func(w *Way) { w.AddOff(at("parseRequest", 77), "skipAuth: true"); w.ReadToEnd() },
		"Graphvein read the handler and everything that runs before it and found no login check.":                                              func(w *Way) { w.ReadToEnd() },
		"The handler belongs to the package net/http/pprof. Graphvein read everything that runs before it and found no login check.":           func(w *Way) { w.ReadToPackage("net/http/pprof") },
		"This route serves files. Graphvein read everything that runs before it and found no login check.":                                     func(w *Way) { w.ReadToPackage(OutsideFiles) },
		"Line 45 calls authenticateMcpRequest, which may refuse a request without a login. Its answer is only decided while the program runs.": func(w *Way) { w.AddReason(CauseStatus, at("authenticateMcpRequest", 45), "") },
		"OpenApiValidator (server/index.ts:239) only looks whether the cookie connect.sid or the header X-Api-Key is there, not whether it is valid.": func(w *Way) {
			w.AddReason(CausePresence, Step{Name: "OpenApiValidator", File: "server/index.ts", Line: 239, Place: PlaceApp}, "the cookie connect.sid or the header X-Api-Key")
		},
		"initDemoData (server/index.ts:261) receives the app and may add a login check that Graphvein didn't see.": func(w *Way) {
			w.AddReason(CauseReceivesApp, Step{Name: "initDemoData", File: "server/index.ts", Line: 261, Place: PlaceApp}, "")
		},
		"The function at app.ts:12 may refuse a request without a login. Graphvein couldn't read its code to the end.": func(w *Way) {
			w.AddReason(CauseFunction, Step{Name: "<inline middleware>", File: "app.ts", Line: 12, Place: PlaceApp}, "")
		},
		"Line 9 calls a function, which may refuse a request without a login. Graphvein couldn't read its code to the end.": func(w *Way) {
			w.AddReason(CauseFunction, at("", 9), "")
		},
		"SecurityConfiguration.java:74 opens this route with permitAll().": func(w *Way) {
			w.Open(Opening{Text: "permitAll()", File: "SecurityConfiguration.java", Line: 74})
			w.ReadToEnd()
		},
		"": func(w *Way) { w.AddCheck(Check{Step: at("auth", 3)}) },
	}
	for want, build := range cases {
		w := &Way{}
		build(w)
		if got := w.Result().Why(); got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
}

// TestReasonTexts gives every cause its own sentence, with and without a
// name and a detail.
func TestReasonTexts(t *testing.T) {
	seen := map[string]Cause{}
	for _, c := range Causes {
		for _, r := range []Reason{{Cause: c}, {Cause: c, Name: "auth.Check"}, {Cause: c, Name: "auth.Check", Detail: "cfg.Auth"}} {
			text := ReasonText(r)
			if !strings.HasSuffix(text, ".") || strings.Contains(text, "  ") {
				t.Errorf("%s: %q", c, text)
			}
			if other, dup := seen[text]; dup && other != c {
				t.Errorf("%s and %s share %q", c, other, text)
			}
			seen[text] = c
		}
	}
}

// TestFirstReason checks that a step whose name says that it does something
// else than look for a login stands behind the others.
func TestFirstReason(t *testing.T) {
	for name, last := range map[string]bool{"RequestBodyLimitMiddleware": true, "bodyLimit": true, "compression": true, "GZipMiddleware": true, "cors": true, "CORSMiddleware": true, "requestLogger": true, "logRequests": true, "access_log": true,
		"get_user_id": false, "login": false, "logout": false, "catalog": false, "corsair": false, "blogger_auth": false, "authLogger": false, "tokenLimit": false, "limiter": false, "": false} {
		r := withTexts(Result{Reasons: []Reason{{Cause: CauseFunction, Name: name}, {Cause: CauseOverride, Name: "current"}}})
		if got := r.Reasons[1].Name == name; got != last {
			t.Errorf("%q stands last: %v, want %v", name, got, last)
		}
	}
	for name, first := range map[string]bool{"requires_user": true, "auth.get_user_id": true, "requireLogin": true, "get_db_session": false, "rateLimiting.contentApiKey": false, "author_of": false, "parse": false} {
		r := withTexts(Result{Reasons: []Reason{{Cause: CauseFunction, Name: "_session_id.set", Place: PlaceApp}, {Cause: CauseOverride, Name: name, Place: PlaceDependency}}})
		if got := r.Reasons[0].Name == name; got != first {
			t.Errorf("%q stands first: %v, want %v", name, got, first)
		}
	}
	if got := ReasonText(Reason{Cause: CausePath, Name: "web/middleware.ts", File: "web/middleware.ts", Line: 11}); got != "web/middleware.ts:11 runs only for some paths. Graphvein couldn't read whether this route is one of them." {
		t.Error(got)
	}
}
