package pages

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// place makes a place as a package holds it.
func place(kind, word, name, file string, line int, facts ...string) Place {
	return Place{Kind: kind, Key: kind + ":" + name, Word: word, Name: name, File: file, Line: line, Facts: facts}
}

// examplePlaces are the places the answers of testdata/answers.json name.
func examplePlaces() map[string]Place {
	c4 := place(KindCode, "function", "handle_message", "services/mailer/worker.py", 39, "calls Outbox")
	c4.Note = "Sends a mail for every order."
	d1 := place(KindDocument, "", "docs/topics.md", "docs/topics.md", 3)
	d1.Excerpt = &Excerpt{Lines: 1, Text: "The orders service publishes `orders.created`."}
	return map[string]Place{
		"p1": place(KindPart, "", "orders-service", "services/orders/package.json", 1, "server", "express", "folder services/orders", "5 files", "2 routes"),
		"p2": place(KindPart, "", "mailer", "services/mailer/pyproject.toml", 1, "package", "folder services/mailer", "2 files"),
		"r1": place(KindRoute, "", "POST /orders", "services/orders/src/app.ts", 9),
		"r2": place(KindRoute, "", "GET /orders/{id}", "services/orders/src/app.ts", 15, "handled by showOrder"),
		"c1": place(KindCode, "function", "save", "services/orders/src/store.ts", 1, "calls query"),
		"c2": place(KindCode, "function", "settle", "services/orders/src/store.ts", 5, "calls query"),
		"c4": c4, "d1": d1,
		"p3": place(KindPart, "", "web", "web/package.json", 1, "client", "1,200 files"),
	}
}

type example struct{ Name, Row, Message, Answer string }

func examples(t *testing.T) []example {
	t.Helper()
	data, err := os.ReadFile("testdata/answers.json")
	if err != nil {
		t.Fatal(err)
	}
	var out []example
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func fileWith(t *testing.T, places map[string]Place) File {
	t.Helper()
	f := File{Path: filepath.Join(t.TempDir(), "overview-page.json"), Repository: "shop", Now: func() time.Time { return time.Date(2026, 12, 27, 10, 5, 0, 0, time.UTC) }}
	if err := f.HandOut(&Package{ID: "5f0c1a2b", Places: places}); err != nil {
		t.Fatal(err)
	}
	return f
}

// run checks the examples of the given rows: exactly the row's message, and
// nothing stored.
func run(t *testing.T, rows ...string) {
	t.Helper()
	n := 0
	for _, x := range examples(t) {
		if !slices.Contains(rows, x.Row) {
			continue
		}
		n++
		f := fileWith(t, examplePlaces())
		_, err := f.Submit([]byte(x.Answer), "", "")
		var refused *Refused
		if !errors.As(err, &refused) {
			t.Errorf("%s: %v, want a refusal", x.Name, err)
			continue
		}
		if !slices.Contains(refused.Problems, Problem{x.Row, x.Message}) || len(refused.Problems) != 1 {
			t.Errorf("%s: %+v\nwant %s %s", x.Name, refused.Problems, x.Row, x.Message)
		}
		if c, err := f.Read(); err != nil || c.Page != nil || len(c.HandedOut) != 1 {
			t.Errorf("%s: something was stored: %+v %v", x.Name, c.Page, err)
		}
	}
	if n < len(rows) {
		t.Errorf("%d examples for %v", n, rows)
	}
}

func TestForm(t *testing.T)           { run(t, "OP-1") }
func TestUnknownPackage(t *testing.T) { run(t, "OP-2") }
func TestStatements(t *testing.T) {
	for _, row := range []string{"OP-3", "OP-4", "OP-5", "OP-6", "OP-7", "OP-8", "OP-9", "OP-10"} {
		run(t, row)
	}
}

// TestAccepted: row OP-D. One of the accepted answers is wrong with true
// places: no row can know that.
func TestAccepted(t *testing.T) {
	n := 0
	for _, x := range examples(t) {
		if x.Row != "" {
			continue
		}
		n++
		f := fileWith(t, examplePlaces())
		if _, err := f.Review([]byte(x.Answer)); err != nil {
			t.Errorf("%s: --check: %v", x.Name, err)
		}
		page, err := f.Submit([]byte(x.Answer), "Codex", "gpt")
		if err != nil {
			var refused *Refused
			errors.As(err, &refused)
			t.Errorf("%s: %+v", x.Name, refused)
			continue
		}
		c, err := f.Read()
		if err != nil || !reflect.DeepEqual(c.Page, page) || len(c.HandedOut) != 0 {
			t.Errorf("%s: %+v %v", x.Name, c, err)
		}
		for id, p := range page.Places {
			if p.Excerpt != nil && p.Excerpt.Text != "" {
				t.Errorf("%s: %s keeps the text of a document", x.Name, id)
			}
		}
	}
	if n != 3 {
		t.Errorf("%d accepted examples", n)
	}
}

// TestAllProblemsAtOnce: an agent needs one more round and not five.
func TestAllProblemsAtOnce(t *testing.T) {
	f := fileWith(t, examplePlaces())
	_, err := f.Submit([]byte(`{"form": 1, "package": "5f0c1a2b", "note": "x", "sections": [
		{"id": "parts", "statements": [{"text": "`+"`Nothing`"+` calls 77 of https://x.example.", "refs": ["p1", "zz"]}]}]}`), "", "")
	var refused *Refused
	if !errors.As(err, &refused) {
		t.Fatal(err)
	}
	var rows []string
	for _, p := range refused.Problems {
		rows = append(rows, p.Row)
	}
	if got := strings.Join(rows, " "); got != "OP-1 OP-1 OP-4 OP-5 OP-6 OP-8" {
		t.Errorf("%s: %+v", got, refused.Problems)
	}
}

func TestNumbersIn(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"It has 2 routes and 1,200 users.", "2 1,200"}, {"version 3.5, HTTP/2, v2, 2nd, S3 and utf8", "3.5 2"}, {"30s, 50MB, 3x, 20k, 1st", "30 50 3 20"}, {"½ of ²", "½ ²"}, {"in 2026.", "2026"},
	} {
		if got := strings.Join(numbersIn(c.text), " "); got != c.want {
			t.Errorf("%q: %q, want %q", c.text, got, c.want)
		}
	}
}

// TestContractTable keeps Rows and the document 1:1, every row's test present
// and every refusal with an example.
func TestContractTable(t *testing.T) {
	data, err := os.ReadFile("../../docs/contract/claims/overview-page.md")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("answer_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	for _, m := range regexp.MustCompile(`(?m)^\| (OP-[0-9D]+) \| ([^|]+) \|`).FindAllStringSubmatch(string(data), -1) {
		got = append(got, m[1]+" "+m[2])
	}
	have := map[string]bool{}
	for _, x := range examples(t) {
		have[x.Row] = true
	}
	for _, r := range Rows {
		want = append(want, r.ID+" "+r.Topic)
		if !strings.Contains(string(source), "func "+r.Test+"(") {
			t.Errorf("%s names no test: %s", r.ID, r.Test)
		}
		if r.ID != "OP-D" && !have[r.ID] {
			t.Errorf("%s has no refused example", r.ID)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("document rows\n%q\ncode rows\n%q", got, want)
	}
}

// TestIsDocument: which files may stand in the package.
func TestIsDocument(t *testing.T) {
	f := &facts{}
	for file, want := range map[string]bool{
		"README.md": true, "README": true, "docs/orders.rst": true, "docs/requirements.md": true, "docs/architecture.adoc": true, "services/api/README.md": true, "docs/agents-and-teams.md": true,
		"AGENTS.md": false, "web/CLAUDE.md": false, "docs/GEMINI.local.md": false, "llms-full.txt": false, ".cursor/rules/a.md": false, ".github/copilot-instructions.md": false, "x.prompt.md": false,
		"CHANGELOG.md": false, "LICENSE": false, "docs/LICENSE-MIT.txt": false, "RELEASE_NOTES.md": false, "requirements-dev.txt": false, "CMakeLists.txt": false,
		"README.zh-CN.md": false, "README_ja.md": false, "docs/fr/orders.md": false, "docs/adr/template.md": false,
		"examples/README.md": false, "vendor/x/README.md": false, "tests/README.md": false, "api/generated/README.md": false, "src/app.ts": false,
	} {
		if got := f.isDocument(file); got != want {
			t.Errorf("%s: %v", file, got)
		}
	}
}

// TestSentences: a paragraph longer than its share ends with a sentence.
func TestSentences(t *testing.T) {
	for _, c := range []struct {
		text, want string
		limit      int
	}{
		{"One. Two is here. Three", "One. Two is here.", 20}, {"One two three", "One two", 9}, {"Short.", "Short.", 9},
	} {
		if got := sentences(c.text, c.limit); got != c.want {
			t.Errorf("%q: %q", c.text, got)
		}
	}
}

// TestTrueUses: words of row OP-9 that describe what the code does pass, and
// so do names that only look like addresses or code.
func TestTrueUses(t *testing.T) {
	for _, text := range []string{
		"It removes unused Docker images.", "It reports dead code in a project.", "The route signs a user in and starts a session.",
		"It runs the tests of a project.", "It scans containers for vulnerabilities.", "The login page takes a name and a password.",
		"Tokens are stored in a secure cookie.", "A message can be deleted.", "It is written with Node.js and GitHub Actions, e.g. for releases.",
		"It takes orders and/or returns.", "It checks the login of a user against LDAP.",
	} {
		a := &Answer{Package: "5f0c1a2b", Sections: []Written{{ID: "purpose", Statements: []Statement{{Text: text, Refs: []string{"p2"}}}}}}
		if got := Check(a, examplePlaces()); len(got) != 0 {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

func TestHasNumber(t *testing.T) {
	for _, c := range []struct {
		text, n string
		want    bool
	}{{"1,200 files", "200", false}, {"1,200 files", "1,200", true}, {"1,200 files", "1", false}, {"version 3.5", "3", false}, {"S3", "3", true}, {"2, 3", "2", true}, {"port 80.", "80", true}} {
		if got := hasNumber(c.text, c.n); got != c.want {
			t.Errorf("%q in %q: %v", c.n, c.text, got)
		}
	}
}

// TestDifferent: the sentence for a place whose line changed.
func TestDifferent(t *testing.T) {
	const reads = "What Graphvein reads about orders changed since this was written."
	for _, c := range []struct {
		was, now []string
		want     string
	}{
		{[]string{"2 columns: id and total"}, []string{"3 columns: id, total and paid"}, "orders now has 3 columns; it had 2 when this was written."},
		{[]string{"2 columns: id and total"}, []string{"2 columns: id and sum"}, reads},
		{[]string{"used at 3 places", "2 columns: id and total", "used at 3 places"}, []string{"2 columns: id and total", "used at 4 places"}, reads},
		{[]string{"4 routes"}, []string{"server"}, "orders had 4 routes when this was written; it has none now."},
		{[]string{"server"}, []string{"server", "1 route"}, "orders now has 1 route; it had none when this was written."},
	} {
		if got := different(place(KindTable, "", "orders", "", 0, c.was...), place(KindTable, "", "orders", "", 0, c.now...)); got != c.want {
			t.Errorf("%q to %q: %s", c.was, c.now, got)
		}
	}
}
