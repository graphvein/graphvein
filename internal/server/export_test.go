package server

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/access"
	"github.com/graphvein/graphvein/internal/export"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/secretclass"
	"github.com/graphvein/graphvein/internal/store"
)

func askExport(t *testing.T, opt Options, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, exportPath, strings.NewReader(body))
	req.Host = testHost
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	NewHandler(opt, testHosts).ServeHTTP(rec, req)
	return rec
}

// exportedBook reads a workbook as JSON: its rows by sheet.
func exportedBook(t *testing.T, opt Options, body string) map[string][]map[string]any {
	t.Helper()
	rec := askExport(t, opt, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
	}
	var out map[string][]map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	return out
}

func fixtureCopy(t *testing.T, dir string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	return root
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// aboutText is the first sheet's explanation of a name.
func aboutText(rows []map[string]any, part, name string) string {
	for _, r := range rows {
		if r["part"] == part && r["name"] == name {
			return r["text"].(string)
		}
	}
	return ""
}

// TestExportContract keeps exportRows and the document's table 1:1.
func TestExportContract(t *testing.T) {
	data, err := os.ReadFile("../../docs/contract/claims/export.md")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("export_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	for _, m := range regexp.MustCompile(`(?m)^\| (XL-\w+) \| ([^|]+) \|`).FindAllStringSubmatch(string(data), -1) {
		got = append(got, m[1]+" "+m[2])
	}
	for _, r := range exportRows {
		want = append(want, r.ID+" "+r.Topic)
		if !strings.Contains(string(source), "func "+r.Test+"(") {
			t.Errorf("%s names no test: %s", r.ID, r.Test)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("document rows\n%q\ncode rows\n%q", got, want)
	}
}

// TestExportWorkbooks checks every sheet of every workbook against a golden, on
// both backends.
func TestExportWorkbooks(t *testing.T) {
	for _, c := range []struct {
		workbook string
		root     func(t *testing.T) string
	}{
		{"security", securityRoot},
		{"routes", func(t *testing.T) string { return fixtureCopy(t, "../../testdata/fixtures/api-section") }},
		{"links", func(t *testing.T) string { return fixtureCopy(t, "../../testdata/fixtures/api-section") }},
		{"tables", func(t *testing.T) string { return fixtureCopy(t, "../../testdata/fixtures/table-access-prisma") }},
		{"decisions", func(t *testing.T) string { return fixtureCopy(t, "../decision/testdata/records") }},
	} {
		t.Run(c.workbook, func(t *testing.T) {
			backends(t, func(t *testing.T, write, read store.Store) {
				root := c.root(t)
				indexRoot(t, root, write)
				opt := testOptions(root, read)
				book := exportedBook(t, opt, `{"workbook":"`+c.workbook+`","format":"json"}`)
				for _, r := range book["about"] {
					if r["name"] == "Code read at" {
						r["text"] = "TIME"
					}
				}
				golden.Check(t, filepath.Join("testdata", "export-"+c.workbook+".golden.json"), book)
				// Row XL-1: another format holds the same rows, and the same
				// request gives the same bytes.
				first := askExport(t, opt, `{"workbook":"`+c.workbook+`","format":"xlsx"}`)
				if again := askExport(t, opt, `{"workbook":"`+c.workbook+`","format":"xlsx"}`); first.Code != http.StatusOK || !bytes.Equal(first.Body.Bytes(), again.Body.Bytes()) {
					t.Errorf("xlsx: %d, or other bytes the second time", first.Code)
				}
				files := unzipped(t, askExport(t, opt, `{"workbook":"`+c.workbook+`","format":"csv"}`).Body.Bytes())
				if len(files) != len(book) {
					t.Errorf("%d CSV files for %d sheets", len(files), len(book))
				}
				for name, data := range files {
					text, marked := bytes.CutPrefix(data, []byte(export.BOM))
					if !marked || bytes.Contains(text, []byte(export.BOM)) {
						t.Errorf("%s does not start with one byte order mark", name)
					}
					rows, err := csv.NewReader(bytes.NewReader(text)).ReadAll()
					if err != nil {
						t.Fatal(err)
					}
					_, sheet, _ := strings.Cut(strings.TrimSuffix(name, ".csv"), "-")
					if len(rows) != len(book[sheet])+1 {
						t.Errorf("%s has %d rows, the sheet %d", name, len(rows)-1, len(book[sheet]))
					}
				}
			})
		})
	}
}

func unzipped(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		if out[f.Name], err = io.ReadAll(r); err != nil {
			t.Fatal(err)
		}
		r.Close()
	}
	return out
}

// everyFile makes every workbook in every format, unpacked, by name.
func everyFile(t *testing.T, opt Options, more string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, w := range ExportWorkbooks {
		for _, f := range []string{"xlsx", "csv", "json", formatPreview} {
			rec := askExport(t, opt, `{"workbook":"`+w+`","format":"`+f+`"`+more+`}`)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s as %s: %d %s", w, f, rec.Code, rec.Body)
			}
			out[w+" "+f+" header"] = rec.Header().Get("Content-Disposition")
			if f == "json" || f == formatPreview {
				out[w+" "+f] = rec.Body.String()
				continue
			}
			for name, data := range unzipped(t, rec.Body.Bytes()) {
				out[w+" "+f+" "+name] = string(data)
			}
		}
	}
	return out
}

// TestExportPlanted plants what a file never holds wherever a cell reads from,
// and looks for it in every workbook and format (row XL-4).
func TestExportPlanted(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := securityRoot(t)
		// Made here, so that no committed file holds a token.
		token := "ghp_" + "PlantedA1b2C3d4E5f6G7h8I9j0K1l2M3n4"
		writeFiles(t, root, map[string]string{
			"package.json":         `{"name":"shop","dependencies":{"express":"4.19.2","@prisma/client":"6.0.0","prisma":"6.0.0"}}`,
			"prisma/schema.prisma": "datasource db {\n  provider = \"postgresql\"\n  url = \"postgresql://plantinguser:planted-db@db/shop\"\n}\ngenerator client {\n  provider = \"prisma-client-js\"\n}\nmodel Account {\n  id Int @id\n  apiToken String @default(\"planted-default\")\n  home String @default(\"/home/plantinguser/shop\")\n}\n",
			"server/app.js": "const express = require('express');\nconst { PrismaClient } = require('@prisma/client');\nconst prisma = new PrismaClient();\nconst app = express();\n" +
				"app.post('/accounts', requireToken('planted-argument'), async (req, res) => { await prisma.account.create({ data: req.body }); res.json({}); });\n" +
				"app.get('/home/settings', (req, res) => res.json({}));\napp.listen(3000);\n",
			"web/client.js":              "export const save = () => fetch('http://plantinguser:planted-url@localhost:3000/accounts?token=planted-query', { method: 'POST' });\nexport const open = () => fetch('vscode://file/home/plantinguser/shop/a.ts');\n",
			"docs/adr/0001-keep-it.md":   "# 1. Keep it in " + root + "/data and /home/plantinguser/shop\n\n**Status:** Accepted, see vscode://file/home/plantinguser/a.ts and C:\\Users\\plantinguser\\a.ts\n\n**Date:** 2026-01-02\n\nThe token " + token + " is in `server/app.js`, and `/home/plantinguser/shop/a.ts` is not.\n",
			"docs/adr/0002-" + "send.md": "# 2. Send " + token + " to file:///C:/Users/plantinguser/a\n\n**Status:** Replaced by postgres://plantinguser:planted-status@db/x\n",
			"graphvein.yaml":             "version: 1\naccess:\n  open:\n    - route: GET /home/settings\n      reason: plantinguser said so in /home/plantinguser/notes with planted-reason\n",
		})
		indexRoot(t, root, write)
		opt := testOptions(root, read)
		files := everyFile(t, opt, `,"tests":true,"docs":true`)
		home, _ := os.UserHomeDir()
		never := []string{"planted", "Planted", "plantinguser", token, root, filepath.ToSlash(root), "vscode:", "file:/", "editor"}
		if strings.Count(filepath.ToSlash(home), "/") > 1 {
			never = append(never, home)
		}
		for name, text := range files {
			for _, no := range never {
				if i := strings.Index(text, no); i >= 0 {
					t.Errorf("%s holds %q: ...%s...", name, no, text[max(0, i-80):min(len(text), i+80)])
				}
			}
		}
		// The files hold the entries themselves: a planted value left out with
		// its whole row would prove nothing.
		for _, w := range []struct{ file, want string }{
			{"routes json", "/home/settings"}, {"routes json", "/accounts"}, {"tables json", "apiToken"}, {"decisions json", leftOutPath}, {"decisions json", leftOutLink},
			{"decisions json", "0002-send.md"}, {"security json", "/home/settings"},
		} {
			if !strings.Contains(files[w.file], w.want) {
				t.Errorf("%s has no %q", w.file, w.want)
			}
		}
		if t.Failed() {
			return
		}
		note := "It does not contain"
		if !strings.Contains(files["security preview"], note) || strings.Contains(files["routes preview"], note) {
			t.Error("only the file that lists passwords says so")
		}
	})
}

// TestExportCells checks the last look at every text (row XL-4).
func TestExportCells(t *testing.T) {
	// Not a temporary folder: on Windows that lies in the user's own folder,
	// which is always left out.
	root := "/srv/work/shop"
	if runtime.GOOS == "windows" {
		root = `D:\work\shop`
	}
	clean := cellCleaner(root)
	for in, want := range map[string]string{
		"see " + root + "/a.ts, line 3":              "see " + leftOutPath + ", line 3",
		root + "-old/a":                              root + "-old/a",
		"/home/bob/shop":                             leftOutPath,
		`C:\Users\bob\shop\a.ts is gone`:             leftOutPath + " is gone",
		"/mnt/c/Users/bob/x":                         leftOutPath,
		"in src/home/page.tsx":                       "in src/home/page.tsx",
		"open vscode://file/a/b:3 now":               "open " + leftOutLink + " now",
		"(file:///etc/passwd)":                       "(" + leftOutLink + ")",
		"postgres://bob:hunter2@db/x":                "postgres://db/x",
		"idea: use https://example.com/adr/7#status": "idea: use https://example.com/adr/7#status",
	} {
		if got := clean(export.Column{}, in); got != want {
			t.Errorf("%q gives %q, want %q", in, got, want)
		}
	}
	// A folder whose name looks like a token, as it is and as the index holds it.
	hashed := filepath.Join(root, "lhh6k5f533nfshpqxfwsbm7r0000gn", "shop")
	for _, folder := range []string{hashed, filepath.ToSlash(hashed), secretclass.StoredText(hashed)} {
		if got, want := cellCleaner(hashed)(export.Column{}, "Keep it in "+folder+"/data now"), "Keep it in "+leftOutPath+" now"; got != want {
			t.Errorf("%q gives %q, want %q", folder, got, want)
		}
	}
	if got := clean(export.Column{Exact: true}, "/home/settings"); got != "/home/settings" {
		t.Errorf("a route gives %q", got)
	}
	if got := foundCells("agent_proposed", 0.4, "A1"); !slices.Equal(got, []any{"proposed", 0.4, "A1", "an AI agent"}) {
		t.Errorf("a link that an agent proposed: %v", got)
	}
	if got := clean(export.Column{Exact: true}, "vscode://file/a"); got != leftOutLink {
		t.Errorf("an editor link among names gives %q", got)
	}
}

// TestExportAbout checks what the first sheet says (rows XL-2, XL-3, XL-5).
func TestExportAbout(t *testing.T) {
	read, write := sqliteStores(t)
	root := fixtureCopy(t, "../../testdata/fixtures/login-checks")
	indexRoot(t, root, write)
	opt := testOptions(root, read)
	book := exportedBook(t, opt, `{"workbook":"security","format":"json"}`)
	about, checks := book["about"], book["login_checks"]
	if aboutText(about, "This file", "Project") != "fixture" || aboutText(about, "This file", "Commit") != "Not recorded." || !strings.Contains(aboutText(about, "This file", "Made by"), "Graphvein test.") {
		t.Errorf("about %v", about[:4])
	}
	if s := aboutText(about, "This file", "What a missing entry means"); !strings.Contains(s, "“None seen” is no proof that a route is open.") {
		t.Errorf("what a missing entry means: %q", s)
	}
	states := map[string]bool{}
	ids := map[string]int{}
	for _, r := range checks {
		states[r["login_check"].(string)] = true
	}
	for _, r := range append(slices.Clone(checks), book["passwords"]...) {
		for _, id := range strings.Split(r["assumptions"].(string), ", ") {
			ids[id]++
		}
	}
	for _, state := range loginWords {
		if said := aboutText(about, "What the words mean", "Login check: "+state) != ""; said != states[state] {
			t.Errorf("%q is explained: %v, and used: %v", state, said, states[state])
		}
	}
	delete(ids, "")
	stated := 0
	for _, r := range about {
		if r["part"] == "Assumptions" {
			stated++
			if n := ids[r["name"].(string)]; float64(n) != r["number"] {
				t.Errorf("assumption %v covers %v rows, %d name it", r["name"], r["number"], n)
			}
		}
	}
	if stated != len(ids) {
		t.Errorf("%d assumptions are stated, the rows name %d", stated, len(ids))
	}
	if aboutText(about, "What was not read", "Passwords and tokens") == "" {
		t.Errorf("nothing is said to be unread: %v", about)
	}
}

// TestExportWhy: "Why" gives the reasons of a login check that is not known, and
// of no other state (row XL-10): beside a check that was seen, a part that was
// not read changes nothing.
func TestExportWhy(t *testing.T) {
	reasons := []logincheck.Reason{{Text: "a (a.py:1) may answer 403."}}
	at := slices.IndexFunc(loginColumns, func(c export.Column) bool { return c.Key == "why" })
	for state, want := range map[logincheck.State]string{logincheck.Seen: "", logincheck.Declared: "", logincheck.NotKnown: "a (a.py:1) may answer 403.\n1 more reason not listed here."} {
		b := &bookBuilder{}
		if got := b.loginCells(&access.Report{}, access.Row{Kind: "route", State: state, Reasons: reasons, ReasonCount: 2}, "", "", nil)[at]; got != want {
			t.Errorf("%s: %q, want %q", state, got, want)
		}
	}
}

// TestExportAboutNames: every row of the first sheet says which part of the
// file it belongs to, what it is about and what it means, so that a filter on
// "Name" shows no empty entry. The fixtures are a Go program with GORM, an
// Express and Next.js program with routes and calls that are not read, one
// with migrations, and an empty one with nothing to report.
func TestExportAboutNames(t *testing.T) {
	named := map[string]bool{}
	for _, fixture := range []string{"gorm-models", "login-checks", "api-section", "unknown-prefix", "security-overview", "security-outside", "table-access-prisma", "supabase-calls", "typeorm-models", ""} {
		read, write := sqliteStores(t)
		root := t.TempDir()
		if fixture != "" {
			root = fixtureCopy(t, "../../testdata/fixtures/"+fixture)
		}
		writeFiles(t, root, map[string]string{"empty/a.js": "// nothing\n"})
		indexRoot(t, root, write)
		opt := testOptions(root, read)
		for _, w := range ExportWorkbooks {
			rows := exportedBook(t, opt, `{"workbook":"`+w+`","format":"json","tests":true}`)["about"]
			if len(rows) < 6 {
				t.Errorf("%s of %q: %d rows", w, fixture, len(rows))
			}
			for _, r := range rows {
				for _, column := range []string{"part", "name", "text"} {
					if s, _ := r[column].(string); strings.TrimSpace(s) == "" {
						t.Errorf("%s of %q: no %s in %v", w, fixture, column, r)
					}
				}
				if r["part"] == "What was not read" {
					named[r["name"].(string)] = true
				}
			}
		}
	}
	for _, name := range []string{"All sheets", "Addresses of calls", "Calls without a route", "Paths of routes", "Use of tables"} {
		if !named[name] {
			t.Errorf("no fixture has the cause %q, so it is not tested: %v", name, named)
		}
	}
}

// TestExportSelection checks the rows a view asks for (row XL-6).
func TestExportSelection(t *testing.T) {
	read, write := sqliteStores(t)
	root := securityRoot(t)
	indexRoot(t, root, write)
	opt := testOptions(root, read)
	all := passwordPlaces(t, opt)
	body := func(v any) string {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	keys := []string{all[1].Key, "no such row"}
	book := exportedBook(t, opt, body(ExportRequest{Workbook: "security", Format: "json", Rows: map[string][]string{"passwords": keys}}))
	if len(book) != 2 || len(book["passwords"]) != 1 || book["passwords"][0]["file"] != all[1].File || book["passwords"][0]["line"] != float64(all[1].Line) {
		t.Errorf("the chosen row: %v", book["passwords"])
	}
	if aboutText(book["about"], "This file", "Selection") == "" || aboutText(book["about"], "This file", "Before you pass it on") != "This file lists where 1 password or token stands. It does not contain its value." {
		t.Errorf("about %v", book["about"])
	}
	// The callers and columns follow the rows they belong to.
	api := fixtureCopy(t, "../../testdata/fixtures/api-section")
	read, write = sqliteStores(t)
	indexRoot(t, api, write)
	opt = testOptions(api, read)
	routes := exportedBook(t, opt, `{"workbook":"routes","format":"json"}`)
	var called map[string]any
	id := ""
	for _, r := range apiRoutes(t, opt) {
		if r.CallerCount > 0 {
			id = r.ID
			break
		}
	}
	one := exportedBook(t, opt, body(ExportRequest{Workbook: "routes", Format: "json", Rows: map[string][]string{"routes": {id}}}))
	if len(one["routes"]) == 1 {
		called = one["routes"][0]
	}
	if called == nil || float64(len(one["callers"])) != called["callers"] || len(one["callers"]) == 0 || len(one["callers"]) >= len(routes["callers"]) {
		t.Errorf("one route %v with %d callers of %d", called, len(one["callers"]), len(routes["callers"]))
	}
	total := 0.0
	for _, r := range routes["routes"] {
		total += r["callers"].(float64)
	}
	if total != float64(len(routes["callers"])) {
		t.Errorf("the routes count %v callers, the sheet lists %d", total, len(routes["callers"]))
	}
	if n := len(apiRoutes(t, opt)); n == 0 || len(routes["routes"]) < n {
		t.Errorf("%d routes in the file, %d in the view", len(routes["routes"]), n)
	}
}

type passwordPlace struct {
	Key  string `json:"key"`
	File string `json:"file"`
	Line int    `json:"line"`
}

func passwordPlaces(t *testing.T, opt Options) []passwordPlace {
	t.Helper()
	rec := get(t, opt, http.MethodGet, securityPath, nil)
	var body struct {
		Kinds []struct {
			Kind string          `json:"kind"`
			Rows json.RawMessage `json:"rows"`
		} `json:"kinds"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	var out []passwordPlace
	for _, k := range body.Kinds {
		if k.Kind == "passwords" {
			if err := json.Unmarshal(k.Rows, &out); err != nil {
				t.Fatal(err)
			}
		}
	}
	return out
}

func apiRoutes(t *testing.T, opt Options) []routeRow {
	t.Helper()
	rec := get(t, opt, http.MethodGet, "/api/v0/api/endpoints?transport=http", nil)
	var body struct {
		Transports []struct {
			Endpoints []routeRow `json:"endpoints"`
		} `json:"transports"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Transports[0].Endpoints
}

// TestExportDatabaseNotRead checks that a file never says that nothing uses a
// table, or that a route writes nothing, where that is not read (rows XL-11 and
// XL-30).
func TestExportDatabaseNotRead(t *testing.T) {
	read, write := sqliteStores(t)
	root := fixtureCopy(t, "../../testdata/fixtures/gorm-models")
	writeFiles(t, root, map[string]string{"web/app.js": "const express = require('express');\nconst app = express();\napp.post('/a', (req, res) => { res.json({}); });\napp.listen(1);\n"})
	indexRoot(t, root, write)
	opt := testOptions(root, read)
	tables := exportedBook(t, opt, `{"workbook":"tables","format":"json"}`)
	if len(tables["tables"]) == 0 {
		t.Fatal("no tables")
	}
	for _, r := range tables["tables"] {
		if r["read_by"] != nil || r["written_by"] != nil {
			t.Errorf("%v is said to be used by %v and %v functions", r["table"], r["read_by"], r["written_by"])
		}
	}
	if s := aboutText(tables["about"], "What was not read", "Used by"); !strings.Contains(s, "GORM") {
		t.Errorf("what was not read: %q", s)
	}
	for _, r := range exportedBook(t, opt, `{"workbook":"security","format":"json"}`)["login_checks"] {
		if r["all_writes_read"] == "yes" {
			t.Errorf("%v %v: all writes are said to be read", r["method"], r["path"])
		}
	}
}

// TestAssumptionTexts keeps the sentences of the tables' assumptions, which the
// Schema view, the API, the MCP tools and the files share, complete and free of
// what only a developer of Graphvein reads (row XL-5).
func TestAssumptionTexts(t *testing.T) {
	catalogueOnce.Do(buildCatalogue)
	internal := regexp.MustCompile(`\b[A-Z]{1,3}-[A-Z]*\d|\b[A-Z]{2}\d|\b(claimed|proven|oracle|pin|pins|pinned|D|seerr|gotify|langflow|Gladys|opencollective|nest-admin)\b|open point|[<{]|\d+\.\d+\.\d+|\.(js|ts|py|rs):?\d*\b`)
	known := map[string]bool{}
	for _, a := range catalogue.Assumptions {
		known[a.ID] = true
		for _, text := range []string{a.Title, a.Text} {
			if m := internal.FindString(text); m != "" {
				t.Errorf("%s: %q holds %q", a.ID, text, m)
			}
		}
		if sentence(a.Text) != a.Text || assumptionText(a.ID) != a.Text {
			t.Errorf("%s: %q", a.ID, a.Text)
		}
	}
	for _, m := range []map[string]string{assumptionTexts, assumptionTitles} {
		for id := range m {
			if !known[id] {
				t.Errorf("%s is no assumption of the catalogue", id)
			}
		}
	}
	if assumptionText("ZZ-V1") != assumeOther {
		t.Error("an unknown id has no sentence")
	}
}

// TestExportRequests checks the names of the files, the preview and what is
// refused (rows XL-7 and XL-D).
func TestExportRequests(t *testing.T) {
	read, write := sqliteStores(t)
	root := securityRoot(t)
	opt := testOptions(root, read)
	if rec := askExport(t, opt, `{"workbook":"security","format":"xlsx"}`); rec.Code != http.StatusConflict {
		t.Errorf("without an index: %d", rec.Code)
	}
	indexRoot(t, root, write)
	for format, want := range map[string][2]string{
		"xlsx": {`attachment; filename=fixture-security.xlsx`, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		"csv":  {`attachment; filename=fixture-security-csv.zip`, "application/zip"},
		"json": {`attachment; filename=fixture-security.json`, "application/json"},
	} {
		rec := askExport(t, opt, `{"workbook":"security","format":"`+format+`"}`)
		if got := rec.Header(); rec.Code != http.StatusOK || got.Get("Content-Disposition") != want[0] || got.Get("Content-Type") != want[1] {
			t.Errorf("%s: %d %v", format, rec.Code, got)
		}
	}
	rec := askExport(t, opt, `{"workbook":"security","format":"csv","sheet":"ports"}`)
	// Row XL-7: a saved CSV file starts with one byte order mark.
	one, marked := strings.CutPrefix(rec.Body.String(), export.BOM)
	if rows, err := csv.NewReader(strings.NewReader(one)).ReadAll(); !marked || strings.Contains(one, export.BOM) || err != nil || len(rows) < 2 || rows[0][0] != "service" || rec.Header().Get("Content-Disposition") != "attachment; filename=fixture-ports.csv" {
		t.Errorf("one sheet: %v %v %v", rec.Header(), rows, err)
	}
	var p exportPreview
	if err := json.Unmarshal(askExport(t, opt, `{"workbook":"security","format":"preview"}`).Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, s := range p.Sheets {
		keys = append(keys, s.Key)
		if len(s.Rows) != min(s.Total, previewRows) || len(s.Rows) > 0 && len(s.Rows[0]) != len(s.Columns) {
			t.Errorf("%s: %d of %d rows", s.Key, len(s.Rows), s.Total)
		}
	}
	if !slices.Equal(keys, []string{"about", "login_checks", "passwords", "outside_systems", "ports", "uncalled_routes"}) || p.Names[export.XLSX] != "fixture-security.xlsx" {
		t.Errorf("preview %v %v", keys, p.Names)
	}
	for body, code := range map[string]int{
		`{"workbook":"money","format":"xlsx"}`:                        http.StatusBadRequest,
		`{"workbook":"security","format":"pdf"}`:                      http.StatusBadRequest,
		`{"workbook":"security","format":"json","sheet":"ports"}`:     http.StatusBadRequest,
		`{"workbook":"security","format":"csv","sheet":"money"}`:      http.StatusBadRequest,
		`{"workbook":"security","format":"json","rows":{"money":[]}}`: http.StatusBadRequest,
		`{"workbook":"security","format":"json","value":true}`:        http.StatusBadRequest,
		`[]`: http.StatusBadRequest,
	} {
		if rec := askExport(t, opt, body); rec.Code != code {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	if rec := get(t, opt, http.MethodGet, exportPath, nil); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", rec.Code)
	}
}

// TestExportOutside checks rows XL-22 and XL-23: a call per row, those without a
// known address behind them, no part of an address that may hold a secret, and
// the verdicts in words that "About" explains.
func TestExportOutside(t *testing.T) {
	read, write := sqliteStores(t)
	root := outsideRoot(t)
	indexRoot(t, root, write)
	opt := testOptions(root, read)
	text := askExport(t, opt, `{"workbook":"security","format":"json","tests":true}`).Body.String()
	if strings.Contains(text, "planted-query") || strings.Contains(text, "planted-password") {
		t.Error("the file holds a query or a password")
	}
	book := exportedBook(t, opt, `{"workbook":"security","format":"json"}`)
	found := map[string][]any{}
	for _, r := range book["outside_systems"] {
		found[r["system"].(string)] = append(found[r["system"].(string)], r["encryption"])
	}
	if want := map[string][]any{"ads.planted-banner.com": {"not encrypted"}, "pay.planted-billing.com": {"not encrypted"}, "weather.planted-sky.com": {"not encrypted"},
		"status.planted-page.com": {"not encrypted", "encrypted"}, "mail.planted-post.com": {"encrypted"}, "maps.planted-tiles.com": {"encrypted"},
		"chat.planted-relay.com": {"encrypted", "encrypted", "encrypted"}, "discover.planted-films.com": {"encrypted", "encrypted"}, "library.planted-films.com": {"encrypted"},
		"not known": slices.Repeat([]any{"not known"}, 10)}; !reflect.DeepEqual(found, want) {
		t.Errorf("systems %v", found)
	}
	for _, r := range book["uncalled_routes"] {
		if r["callers"] != "not known" || r["remarks"] == "" {
			t.Errorf("route %v", r)
		}
	}
	if len(book["uncalled_routes"]) != 4 || aboutText(book["about"], "What the words mean", "Callers: not known") == "" || aboutText(book["about"], "What the words mean", "Encryption") == "" {
		t.Errorf("about %v", book["about"])
	}
	chosen := exportedBook(t, opt, `{"workbook":"security","format":"json","rows":{"outside_systems":["SO-9:code:status.planted-page.com"]}}`)
	if len(chosen) != 2 || len(chosen["outside_systems"]) != 2 {
		t.Errorf("the chosen system: %v", chosen["outside_systems"])
	}
}

// TestExportPaths: both sheets of login checks have one line per path of a
// route, each with the check of its own path, and the calls stand once.
func TestExportPaths(t *testing.T) {
	read, write := sqliteStores(t)
	root := fixtureCopy(t, "../../testdata/fixtures/login-check-programs/z1")
	writeFiles(t, root, map[string]string{"call.js": "fetch(\"/shut/x\");\n", "lost.js": "const express = require(\"express\");\nconst r = express.Router();\nr.get(\"/lost\", (req, res) => res.json([]));\nmodule.exports = r;\n"})
	indexRoot(t, root, write)
	opt := testOptions(root, read)
	want := map[string]string{"/loose/x": "none seen", "/open/x": "none seen", "/shut/x": "seen", "/deep2/y": "seen", "/loose/deep/y": "none seen", "/open/deep/y": "none seen", "/shut/deep/y": "seen", "…/lost": "not known"}
	for sheet, book := range map[string]string{"login_checks": "security", "routes": "routes"} {
		got := map[string]string{}
		all := exportedBook(t, opt, `{"workbook":"`+book+`","format":"json"}`)
		for _, r := range all[sheet] {
			got[r["path"].(string)] = r["login_check"].(string)
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: %v", sheet, got)
		}
		if calls := all["callers"]; sheet == "routes" && (len(calls) != 1 || calls[0]["path"] != "/loose/x; /open/x; /shut/x") {
			t.Errorf("callers: %v", calls)
		}
	}
}

// TestExportPathAssumptions: a route behind an unknown prefix names in every
// table what the known part of its path rests on; the login check of a route is
// no part of it.
func TestExportPathAssumptions(t *testing.T) {
	read, write := sqliteStores(t)
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"package.json":    `{"name":"shop","dependencies":{"next":"15.0.0"}}`,
		"next.config.mjs": "export default (phase) => ({ reactStrictMode: true });\n",
		"pages/api/a.ts":  "export default function handler(req, res) { res.json(1); }\n",
		"pages/api/b.ts":  "export default function handler(req, res) { res.json(1); }\n",
	})
	indexRoot(t, root, write)
	opt := testOptions(root, read)
	const text = "no unread Next.js setting changes pageExtensions"
	for sheet, book := range map[string]string{"login_checks": "security", "routes": "routes"} {
		all := exportedBook(t, opt, `{"workbook":"`+book+`","format":"json"}`)
		if len(all[sheet]) != 2 {
			t.Fatalf("%s: %v", sheet, all[sheet])
		}
		for _, r := range all[sheet] {
			if id, _ := r["assumptions"].(string); id == "" || !strings.HasPrefix(r["path"].(string), "…/api/") {
				t.Errorf("%s: %v rests on %q", sheet, r["path"], id)
			}
		}
		about, _ := json.Marshal(all["about"])
		if !strings.Contains(string(about), "The path rests on an assumption: "+text) {
			t.Errorf("%s: %s", sheet, about)
		}
	}
	rep, err := access.Read(t.Context(), read, opt.Repository, access.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var csv strings.Builder
	if err := rep.WriteCSV(&csv); err != nil {
		t.Fatal(err)
	}
	if got := csv.String(); strings.Count(got, "The paths of 2 routes rest on an assumption: "+text+".") != 1 || strings.Count(got, rep.PathAssumptions[0].ID) != 2 {
		t.Errorf("csv: %s", got)
	}
}
