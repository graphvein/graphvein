package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/pages"
	"github.com/graphvein/graphvein/internal/storeloc"
	"github.com/graphvein/graphvein/internal/workspace"
)

// shopFolder is a copy of the overview page's fixture.
func shopFolder(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "shop")
	if err := os.CopyFS(dir, os.DirFS("../../internal/pages/testdata/shop")); err != nil {
		t.Fatal(err)
	}
	resolved, err := workspace.Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// answerFile writes an answer to the package text holds.
func answerFile(t *testing.T, text, statement string) string {
	t.Helper()
	m := regexp.MustCompile(`package ([0-9a-f]{8})\n`).FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("no package number in %.200s", text)
	}
	p := filepath.Join(t.TempDir(), "answer.json")
	data := fmt.Sprintf("```json\n{\"form\": 1, \"package\": %q, \"sections\": [{\"id\": \"purpose\", \"statements\": [{\"text\": %q, \"refs\": [\"p1\"]}]}]}\n```\n", m[1], statement)
	if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestTaskRound: show, submit and list as an agent runs them, with every
// message.
func TestTaskRound(t *testing.T) {
	stores := storeEnv(t)
	root := shopFolder(t)
	file := filepath.Join(stores, storeloc.Key(root), storeloc.PageFile)
	expect := func(code int, out, errOut string, args ...string) string {
		t.Helper()
		gotCode, gotOut, gotErr := runCLI(args...)
		if gotCode != code || out != "*" && gotOut != out || gotErr != errOut {
			t.Fatalf("%q = %d\n%s\n%s\nwant %d\n%s\n%s", args, gotCode, gotOut, gotErr, code, out, errOut)
		}
		return gotOut
	}
	expect(1, "", "shop is not indexed yet. Run: graphvein index "+pages.Folder(root)+"\n", "task", "show", "overview", root)
	expect(0, "overview: not written yet\n", "", "task", "list", root)
	expect(0, "*", "", "index", root)
	text := expect(0, "*", "", "task", "show", "overview", root)
	if !strings.HasPrefix(text, `TASK overview of "shop", form 1, package `) {
		t.Fatalf("%.200s", text)
	}
	if _, err := os.Stat(filepath.Join(root, ".graphvein")); !os.IsNotExist(err) {
		t.Error("the command wrote into the repository")
	}
	expect(1, "1 problem, nothing was stored:\n- purpose, statement 1: the number 99 does not stand in p1, the only place this statement names\nCorrect them and send the whole answer again.\n", "", "task", "submit", "overview", root, "--file", answerFile(t, text, "It has 99 routes."))
	good := answerFile(t, text, "`orders-service` has 3 routes.")
	expect(0, "The answer has no problems: 1 statement, 1 reference. Nothing was stored (--check).\n", "", "task", "submit", "overview", root, "--check", "--file", good)
	expect(0, "overview: not written yet\n", "", "task", "list", root)
	expect(0, "Stored the overview page of shop: 1 statement, 1 reference. Open Overview in graphvein serve to read it.\n", "", "task", "submit", "overview", root, "--agent", "Codex", "--model", "gpt-5", "--file", good)
	if got := expect(0, "*", "", "task", "list", root); !regexp.MustCompile(`^overview: written by Codex on \d+ \w{3} \d{4}; model, as Codex named it: gpt-5\n$`).MatchString(got) {
		t.Errorf("%q", got)
	}
	app := filepath.Join(root, "services", "orders", "src", "app.ts")
	source, err := os.ReadFile(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(app, append(source, "\napp.delete('/api/orders/:id', showOrder);\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI("task", "show", "overview", root); code != 0 || errOut != "The index is older than 1 changed file. Run graphvein index first for a page about the current code.\n" {
		t.Errorf("%d %q", code, errOut)
	}
	expect(0, "*", "", "index", root)
	if got := expect(0, "*", "", "task", "list", root); !strings.HasSuffix(got, "; 1 of 1 statements refer to changed code\n") {
		t.Errorf("%q", got)
	}
	var list struct {
		Tasks []taskState `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(expect(0, "*", "", "task", "list", root, "--json")), &list); err != nil || len(list.Tasks) != 1 || *list.Tasks[0].Changed != 1 || *list.Tasks[0].Agent != "Codex" {
		t.Errorf("%+v %v", list, err)
	}
	if got := expect(0, "*", "", "store", "list"); !strings.Contains(got, "PAGE FILE") {
		t.Errorf("%s", got)
	}
	moved := filepath.Join(t.TempDir(), "elsewhere")
	expect(0, "*", "", "store", "move", root, moved, "--yes")
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("the page stayed at the old place: %v", err)
	}
	if got := expect(0, "*", "", "task", "list", root); !strings.HasPrefix(got, "overview: written by Codex") {
		t.Errorf("%q", got)
	}
	expect(0, "Removed the overview page of shop.\n", "", "task", "submit", "overview", root, "--remove")
	expect(0, "shop has no overview page.\n", "", "task", "submit", "overview", root, "--remove")
}

// TestTaskRuledOut: understanding.allow: off.
func TestTaskRuledOut(t *testing.T) {
	storeEnv(t)
	root := shopFolder(t)
	if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), []byte("version: 1\nrepository: shop\nunderstanding:\n  allow: off\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const says = "graphvein.yaml line 4 rules out text written by a model for this repository (understanding.allow: off).\n"
	for _, args := range [][]string{{"task", "show", "overview", root}, {"task", "submit", "overview", root, "--file", "-"}} {
		if code, out, errOut := runCLI(args...); code != 1 || out != "" || errOut != says {
			t.Errorf("%q = %d %q %q", args, code, out, errOut)
		}
	}
	if code, out, _ := runCLI("task", "list", root); code != 0 || out != "overview: "+says {
		t.Errorf("%d %q", code, out)
	}
}

func TestTaskUsage(t *testing.T) {
	storeEnv(t)
	for _, args := range [][]string{
		{}, {"write"}, {"show"}, {"show", "services"}, {"show", "overview", "a", "b"}, {"submit", "overview"},
		{"submit", "overview", "--file", "x", "--remove"}, {"submit", "overview", "--remove", "--check"},
		{"submit", "overview", "--file", "x", "--agent", "<b>"}, {"show", "overview", "--project", "."}, {"list", "--nope"},
	} {
		if code, out, errOut := runCLI(append([]string{"task"}, args...)...); code != 2 || out != "" || !strings.Contains(errOut, "usage: graphvein task show overview") {
			t.Errorf("%q = %d %q %q", args, code, out, errOut)
		}
	}
}

// TestTaskProjectMember: two members of one project store keep their own
// pages.
func TestTaskProjectMember(t *testing.T) {
	stores := storeEnv(t)
	root := copyProjectFixture(t, twoManifest)
	if code, _, errOut := runCLI("task", "show", "overview", "--project", root, "--repository", "backend"); code != 1 || !strings.HasPrefix(errOut, "backend is not indexed yet. Run: graphvein index --project ") {
		t.Errorf("%d %q", code, errOut)
	}
	if code, _, errOut := runCLI("index", "--project", root); code != 0 {
		t.Fatal(errOut)
	}
	for _, member := range []string{"backend", "frontend"} {
		code, text, errOut := runCLI("task", "show", "overview", "--project", root, "--repository", member)
		if code != 0 || !strings.HasPrefix(text, `TASK overview of "`+member+`"`) {
			t.Fatalf("%d %.100s %s", code, text, errOut)
		}
		if code, out, errOut := runCLI("task", "submit", "overview", "--project", root, "--repository", member, "--file", answerFile(t, text, "The "+member+".")); code != 0 {
			t.Fatal(out, errOut)
		}
	}
	for _, member := range []string{"backend", "frontend"} {
		files, err := filepath.Glob(filepath.Join(stores, "*", "overview-page."+member+".json"))
		if err != nil || len(files) != 1 {
			t.Fatalf("%v %v", files, err)
		}
		if data, _ := os.ReadFile(files[0]); !strings.Contains(string(data), "The "+member+".") {
			t.Errorf("%s", data)
		}
		if code, out, errOut := runCLI("task", "list", "--project", root, "--repository", member); code != 0 || !strings.HasPrefix(out, "overview: written by your agent on ") {
			t.Errorf("%d %q %q", code, out, errOut)
		}
	}
	if code, _, errOut := runCLI("task", "show", "overview", "--project", root, "--repository", "other"); code != 2 || !strings.HasPrefix(errOut, "other is not a member of project ") {
		t.Errorf("%d %q", code, errOut)
	}
}

// TestTaskShippedPage: an index and a page inside the repository: the page is
// left aside, and a new one is kept outside (F-3).
func TestTaskShippedPage(t *testing.T) {
	storeEnv(t)
	root := shopFolder(t)
	db := filepath.Join(root, ".graphvein", "index.db")
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GRAPHVEIN_SQLITE_PATH", db)
	if code, _, errOut := runCLI("index", root); code != 0 {
		t.Fatal(errOut)
	}
	t.Setenv("GRAPHVEIN_SQLITE_PATH", "")
	shipped := filepath.Join(root, ".graphvein", "overview-page.json")
	const text = `{"format": 1, "repository": "shop", "page": {"agent": "Codex", "sections": []}}`
	if err := os.WriteFile(shipped, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	const aside = ".graphvein/overview-page.json was left aside: Graphvein shows only pages that were handed in on this computer.\n"
	if code, out, errOut := runCLI("task", "list", root); code != 0 || out != "overview: not written yet\n"+aside {
		t.Errorf("%d %q %q", code, out, errOut)
	}
	_, pkg, _ := runCLI("task", "show", "overview", root)
	if code, out, errOut := runCLI("task", "submit", "overview", root, "--file", answerFile(t, pkg, "A shop.")); code != 0 {
		t.Fatal(out, errOut)
	}
	if code, out, _ := runCLI("task", "list", root); code != 0 || !strings.HasPrefix(out, "overview: written by your agent on ") || !strings.HasSuffix(out, aside) {
		t.Errorf("%d %q", code, out)
	}
	if got, _ := os.ReadFile(shipped); string(got) != text {
		t.Errorf("the shipped page changed: %s", got)
	}
}
