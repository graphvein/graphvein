package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/access"
	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/extract/secretplaces"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// securityRoot copies the security-overview fixture and restores the names it
// is not stored under.
func securityRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/security-overview")); err != nil {
		t.Fatal(err)
	}
	for from, to := range map[string]string{"_compose.yml": "compose.yml", "_compose.override.yml": "compose.override.yml", "tests/_compose.yml": "tests/compose.yml",
		"stack/_compose.yml": "stack/compose.yml", "stack/_compose.override.yml": "stack/compose.override.yml", "stack/_compose.bound.yml": "stack/compose.bound.yml",
		"_env": ".env", "_env.example": ".env.example", "judged/_env.docker": "judged/.env.docker", "_Dockerfile": "Dockerfile", "_github": ".github"} {
		if err := os.Rename(filepath.Join(root, filepath.FromSlash(from)), filepath.Join(root, filepath.FromSlash(to))); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestSecurityOverview checks rows SV-1 to SV-5 on both backends: the whole
// answer against the golden, no value in it, and the rows of tests.
func TestSecurityOverview(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := securityRoot(t)
		opt := testOptions(root, read)
		answer := func(query string) (map[string]any, string) {
			t.Helper()
			rec := get(t, opt, http.MethodGet, securityPath+query, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			var out map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			return out, rec.Body.String()
		}
		before, _ := answer("")
		if before["known"] != false || before["reason"] != reasonNotIndexed || len(before["kinds"].([]any)) != 0 {
			t.Errorf("without an index: %v", before)
		}
		indexRoot(t, root, write)
		body, text := answer("")
		if strings.Contains(text, "planted") {
			t.Error("the answer holds a value")
		}
		delete(body, "index")
		withoutLinks(t, body)
		golden.Check(t, filepath.Join("testdata", "security.golden.json"), body)
		if strings.Contains(text, `"group":"test"`) {
			t.Error("rows of tests are listed without tests=true")
		}
		sharedNotes(t, body)
		if _, text = answer("?tests=true"); !strings.Contains(text, `"group":"test"`) {
			t.Error("tests=true lists no row of a test")
		}
		// No other answer made from the index holds a value of the fixture.
		// The source view shows the files themselves and has its own rules.
		for _, path := range []string{securityPath + "?tests=true",
			"/api/v0/architecture", "/api/v0/unread", "/api/v0/search?q=password", "/api/v0/api/endpoints", "/api/v0/services", "/api/v0/questions", "/api/v0/precision",
			"/api/v0/schema/summary", "/api/v0/openapi", "/api/v0/frameworks-not-read", "/api/v0/tryit/environments", "/api/v0/tryit/suggestions", "/api/v0/status"} {
			if rec := get(t, opt, http.MethodGet, path, nil); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "planted") {
				t.Errorf("%s: %d, or the answer holds a value", path, rec.Code)
			}
		}
		if rec := get(t, opt, http.MethodGet, securityPath+"?tests=x", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("tests=x: %d", rec.Code)
		}
	})
}

// withoutLinks checks that every row has a link to its line and takes the
// links out: they hold the temporary folder.
func withoutLinks(t *testing.T, body map[string]any) {
	t.Helper()
	for _, k := range objects(body["kinds"]) {
		for _, r := range objects(k["rows"]) {
			link, _ := r["ide"].(map[string]any)
			if link == nil || intOf(link["line"]) != intOf(r["line"]) {
				t.Errorf("%v has the link %v", r["key"], link)
			}
			delete(r, "ide")
			for _, p := range objects(r["places"]) {
				delete(p, "ide")
			}
		}
		for _, c := range objects(k["calls_not_known"]) {
			delete(c, "ide")
		}
	}
}

// sharedNotes checks row SV-6: every explanation stands once in its kind with
// the number of rows that name it, and no id is without a text.
func sharedNotes(t *testing.T, body map[string]any) {
	t.Helper()
	text := map[string]bool{}
	for _, k := range objects(body["kinds"]) {
		named := map[string]int{}
		for _, r := range objects(k["rows"]) {
			if intOf(r["line"]) < 1 {
				t.Errorf("%v has no line", r["key"])
			}
			ids, _ := r["notes"].([]any)
			for _, id := range ids {
				named[id.(string)]++
			}
		}
		for _, n := range objects(k["notes"]) {
			id := n["id"].(string)
			if text[id] || n["text"] == "" || intOf(n["count"]) != named[id] {
				t.Errorf("note %v is named by %d rows", n, named[id])
			}
			text[id] = true
			delete(named, id)
		}
		if len(named) > 0 {
			t.Errorf("rows name notes without a text: %v", named)
		}
	}
	for _, k := range objects(body["kinds"]) {
		// Row SV-9: every place of a password names its assumption, no port does.
		// A call to an outside system does when its address is not written out.
		named, held := map[any]int{}, objects(k["assumptions"])
		for _, r := range objects(k["rows"]) {
			if inferred := r["provenance"] == "inferred"; inferred != (k["kind"] == "passwords") && k["kind"] != outsideKind {
				t.Errorf("%v: provenance %v", r["key"], r["provenance"])
			} else if inferred {
				named[r["assumption"]]++
			}
		}
		for _, a := range held {
			if a["text"] == "" || intOf(a["count"]) != named[a["id"]] {
				t.Errorf("assumption %v covers %d rows", a, named[a["id"]])
			}
			delete(named, a["id"])
		}
		if len(named) > 0 {
			t.Errorf("rows name assumptions without a text: %v", named)
		}
	}
	for _, e := range objects(body["first"]) {
		if inferred := e["provenance"] == "inferred"; inferred != (e["kind"] == "passwords") && e["kind"] != outsideKind {
			t.Errorf("%v: provenance %v", e["title"], e["provenance"])
		}
		ids, _ := e["notes"].([]any)
		for _, id := range ids {
			if !text[id.(string)] {
				t.Errorf("the first list names %v, which has no text", id)
			}
		}
	}
}

// TestSecurityNothing checks the texts of a count of zero (row SV-3).
func TestSecurityNothing(t *testing.T) {
	for _, c := range []struct {
		read securityRead
		want string
	}{
		{securityRead{Files: 234}, "none seen outside tests, examples and documentation in 234 files"},
		{securityRead{Files: 2, NotRead: []string{"a"}}, "none seen outside tests, examples and documentation in 2 files · 1 file could not be read"},
	} {
		if got := noneSeen(c.read, "file", "files"); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

// TestSecurityFirst checks the order of the first list (row SV-5) and the
// texts of its entries.
func TestSecurityFirst(t *testing.T) {
	row := func(group, file, form, name string, line int, local bool) passwordRow {
		return passwordRow{Key: file + name, Group: group, File: file, Form: form, Name: name, Line: line, local: local, Service: map[bool]string{true: "GitHub token"}[form == "service_token"]}
	}
	webToken := func(group, file string, line int) passwordRow {
		return passwordRow{Key: file + "jwt", Group: group, File: file, Form: "service_token", Line: line, Service: secretplaces.WebToken}
	}
	entries, more := firstPasswords([]passwordRow{
		row("deployment", "Dockerfile", "address", "DATABASE_URL", 40, true),
		row("deployment", "compose.yml", "fixed_value", "DB_PASS", 8, false),
		row("deployment", "compose.yml", "fixed_value", "APP_SECRET", 9, false),
		row("deployment", ".env", "fixed_value", "SECRET_KEY", 6, false),
		row("code", "server/api/themoviedb/index.ts", "fixed_value", "api_key", 188, false),
		row("test", "tests/a.pem", "private_key", "", 1, false),
		row("ci", "ci.yml", "fixed_value", "PASSWORD", 1, false),
		row("example", "examples/a.ts", "service_token", "token", 3, false),
		webToken("example", "examples/a.ts", 4),
		webToken("documentation", "docs/authentication.mdx", 12),
		row("documentation", "docs/signing.md", "private_key", "", 7, false),
		row("code", "scripts/hooks/run.sh", "fixed_value", "", 4, false),
	})
	var got []string
	for _, e := range entries {
		got = append(got, e.Title+" / "+e.Detail)
	}
	want := []string{
		"The code may hold 2 passwords and tokens / `api_key` in themoviedb/index.ts:188, a password or token in hooks/run.sh:4",
		"examples/a.ts may hold a GitHub token / `token` line 3",
		"docs/signing.md may hold a private key / private key line 7",
		"compose.yml may hold 2 passwords and tokens / `DB_PASS` line 8, `APP_SECRET` line 9",
		".env may hold 1 password or token / `SECRET_KEY` line 6",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if more != 1 {
		t.Errorf("%d files are left out, want 1", more)
	}
	if entries[1].Step != stepServiceKeys {
		t.Error("a token of a known service is not step 1")
	}
}

// TestSecurityFirstRoutes checks which routes the first list names (row SV-5):
// none of examples and documentation, and the method only where every route of
// the entry has the same one. A route for every method has none.
func TestSecurityFirstRoutes(t *testing.T) {
	row := func(method, file string) access.Row {
		return access.Row{ID: method + file, Kind: "route", Method: method, Path: "/a", File: file, State: logincheck.NoneSeen}
	}
	for _, c := range []struct {
		rows []access.Row
		want string
	}{
		{[]access.Row{row("ANY", "a.go"), row("ANY", "b.go"), row("ANY", "c.go")}, "No login check was seen on 3 routes, and what they write isn't known"},
		{[]access.Row{row("ANY", "a.go")}, "No login check was seen on 1 route, and what it writes isn't known"},
		{[]access.Row{row("POST", "a.go"), row("POST", "b.go")}, "No login check was seen on 2 POST routes, and what they write isn't known"},
		{[]access.Row{row("POST", "a.go"), row("PUT", "b.go")}, "No login check was seen on 2 routes, and what they write isn't known"},
		{[]access.Row{row("POST", "a.go"), row("PUT", "examples/b.go"), row("PUT", "docs/c.go")}, "No login check was seen on 1 POST route, and what it writes isn't known"},
		{[]access.Row{row("PUT", "examples/b.go")}, ""},
	} {
		got := ""
		for _, e := range firstRoutes(c.rows, securityInput{}) {
			got += e.Title
		}
		if got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

// TestSecurityLoginChecks checks rows SV-5 and SV-10: the counts are those of
// GET /api/v0/access, a cause stands once, and the marks of graphvein.yaml apply.
func TestSecurityLoginChecks(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/login-checks")); err != nil {
			t.Fatal(err)
		}
		indexRoot(t, root, write)
		opt := testOptions(root, read)
		type entry struct {
			Step       int
			Kind       string
			Title      string
			Provenance string
			Keys       []string
		}
		type body struct {
			First     []entry
			FirstMore int `json:"first_more"`
			Kinds     []securityKind
		}
		answer := func() (body, securityKind) {
			t.Helper()
			rec := get(t, opt, http.MethodGet, securityPath, nil)
			var out body
			if err := json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != http.StatusOK || err != nil {
				t.Fatalf("%d %v", rec.Code, err)
			}
			if len(out.Kinds) == 0 || out.Kinds[0].Kind != loginChecksKind || out.Kinds[0].Login == nil {
				t.Fatal("the login checks are not the first kind")
			}
			return out, out.Kinds[0]
		}
		all := accessOf(t, opt, "")
		out, k := answer()
		if k.Count != all.Total || k.Login.NoneSeen != all.Counts[logincheck.NoneSeen] || k.Login.NotKnown != all.Counts[logincheck.NotKnown] ||
			k.Login.Seen != all.Counts[logincheck.Seen] || k.NotKnown != k.Login.NotKnown || k.Rows != nil || k.Groups != nil {
			t.Errorf("counts %+v of %d, want %v", *k.Login, k.Count, all.Counts)
		}
		if len(out.First) != maxFirst || out.FirstMore == 0 {
			t.Errorf("%d entries, %d more", len(out.First), out.FirstMore)
		}
		var step int
		for _, e := range out.First {
			if e.Step < step || (e.Provenance != "") != (e.Kind == "passwords") {
				t.Errorf("%q stands at step %d after %d", e.Title, e.Step, step)
			}
			step = e.Step
			for _, id := range e.Keys {
				if e.Kind == loginChecksKind && !slices.ContainsFunc(all.Rows, func(r access.Row) bool { return r.ID == id }) {
					t.Errorf("%q names %q, which GET %s does not list", e.Title, id, accessPath)
				}
			}
		}
		// A route the user opened stays in its count.
		i := slices.IndexFunc(all.Rows, func(r access.Row) bool {
			return r.State == logincheck.NoneSeen && r.Opened == nil && r.Kind == "route"
		})
		if i < 0 {
			t.Fatal("the fixture has no route without a login check")
		}
		if err := os.WriteFile(filepath.Join(root, config.File), []byte("version: 1\naccess:\n  open:\n    - route: "+all.Rows[i].Name()+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, marked := answer(); marked.Login.NoneSeen != k.Login.NoneSeen || marked.Login.OpenOnPurpose != k.Login.OpenOnPurpose+1 {
			t.Errorf("after the mark %+v", *marked.Login)
		}
	})
}

// TestFirstLoginEntries checks the texts of the entries about login checks.
func TestFirstLoginEntries(t *testing.T) {
	table := []access.Table{{Name: "orders"}}
	behind := &access.Front{OnlyChecked: true}
	guard := func(file string, line int) []logincheck.Reason {
		return []logincheck.Reason{{Cause: logincheck.CauseStatus, Name: "guard", Function: "function:src/auth.ts#guard", File: file, Line: line, Place: logincheck.PlaceHandler}}
	}
	mount := []logincheck.Reason{{Cause: logincheck.CauseMount}}
	rows := []access.Row{
		{ID: "a", Kind: "route", Method: "POST", Path: "/a", State: logincheck.NoneSeen, Tables: table, TablesComplete: true, Front: behind},
		{ID: "b", Kind: "route", Method: "PUT", Path: "/b", State: logincheck.NoneSeen, Tables: table},
		{ID: "c", Kind: "route", Method: "POST", Path: "/c", State: logincheck.NoneSeen, Tables: table, Opened: &logincheck.Opening{}},
		{ID: "d", Kind: "route", Method: "POST", Path: "/d", State: logincheck.NoneSeen},
		{ID: "e", Kind: "route", Method: "GET", Path: "/e", State: logincheck.NoneSeen},
		{ID: "f", Kind: "route", Method: "GET", Path: "/f", State: logincheck.NotKnown, Reasons: guard("src/f.ts", 4)},
		{ID: "g", Kind: "route", Method: "GET", Path: "/g", State: logincheck.NotKnown, Reasons: guard("src/g.ts", 9)},
		{ID: "h", Kind: "route", Method: "GET", Path: "/h", State: logincheck.NotKnown, Reasons: mount},
		{ID: "i", Kind: "route", Method: "GET", Path: "/i", State: logincheck.NotKnown, Reasons: mount},
		{ID: "j", Kind: "server_action", Path: "save", State: logincheck.NotKnown, Reasons: []logincheck.Reason{{Cause: logincheck.CauseUnread}}},
		{ID: "k", Kind: "route", Method: "GET", Path: "/k", State: logincheck.NotKnown, Reasons: []logincheck.Reason{{Cause: logincheck.CauseProcedures, Name: "appRouter"}}},
		{ID: "l", Kind: "route", Method: "GET", Path: "/l", State: logincheck.Seen, Tables: table},
	}
	var got []string
	for _, e := range append(firstWrites(rows), firstUndecided(rows)...) {
		got = append(got, fmt.Sprintf("%d %s | %s | %s", e.Step, e.Title, e.Detail, strings.Join(e.Keys, " ")))
	}
	want := []string{
		"2 2 routes write to a table, and no login check was seen | 1 called only behind a check · `PUT /b`, `POST /a` | b a",
		"2 No login check was seen on 1 POST route, and what it writes isn't known | `POST /d` | d",
		"7 Whether 2 routes ask for a login depends on guard | guard may refuse a request without a login. Its answer is only decided while the program runs. | f g",
		"7 Whether 2 routes ask for a login isn't known | Graphvein found no place that serves these routes' router. A login check there isn't listed. | h i",
		"7 Whether the server action save asks for a login isn't known | Graphvein couldn't read all code that runs before this server action. | j",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
