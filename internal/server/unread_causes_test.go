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

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/helpkind"
	"github.com/graphvein/graphvein/internal/scan/scantest"
	"github.com/graphvein/graphvein/internal/store"
)

func causesGet(t *testing.T, opt Options, path string) unreadCausesResponse {
	t.Helper()
	rec := get(t, opt, http.MethodGet, path, nil)
	var out unreadCausesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %v %s", path, rec.Code, err, rec.Body)
	}
	return out
}

// TestUnreadCausesNotIndexed: a repository that was never indexed answers an
// empty list, which the page reads, and never null.
func TestUnreadCausesNotIndexed(t *testing.T) {
	read, _ := sqliteStores(t)
	body := get(t, testOptions(t.TempDir(), read), http.MethodGet, unreadCausesPath, nil).Body.String()
	if !strings.Contains(body, `"causes":[]`) || !strings.Contains(body, "is not indexed") {
		t.Errorf("%s", body)
	}
}

func causeTitles(list []pageCause) []string {
	out := []string{}
	for _, c := range list {
		also := ""
		if c.Also {
			also = "also: "
		}
		out = append(out, also+c.Title)
	}
	return out
}

func causeByID(t *testing.T, list []pageCause, id string) pageCause {
	t.Helper()
	for _, c := range list {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no cause %s in %v", id, causeTitles(list))
	return pageCause{}
}

// TestUnreadCauses: rows CR-53 and CR-55 to CR-59 on the crafted snapshot of
// TestUnreadSynthetic: the order and the words, each route and file counted
// once, and what is not available said instead of counted as zero.
func TestUnreadCauses(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		graph := func(indexer string) []byte {
			id, err := contract.Identity("client_call", "src/app.go", "run.GET start")
			if err != nil {
				t.Fatal(err)
			}
			start := contract.Node{Type: "node", Identity: id, Kind: "client_call", Level: 4, Name: "GET start", QualifiedName: "run.GET start", File: "src/app.go", Span: &contract.Span{StartLine: 9, EndLine: 9, EndColumn: 1}, ContentHash: contract.ContentHash(nil),
				Attributes: map[string]any{"status": "unplaced", "unplaced_reason": "base_not_read"}}
			return unreadGraphWith(t, "causes", indexer, []any{start})
		}
		ingestGraph(t, w, graph("graphvein"))
		opt := testOptions(root, s)
		opt.Repository = "causes"
		page := causesGet(t, opt, unreadCausesPath)
		want := []string{
			"7 places may add routes that aren't listed",
			"2 source files aren't read",
			"1 Vue file isn't read",
			"2 paths could not be opened",
			"2 routes show only part of their path",
			"2 client calls have an unknown address",
			"All 3 routes have gaps in request or response",
			"1 source file is read only in part",
			"Function calls in 1 Java file aren't read",
			"also: 2 files are in formats Graphvein doesn't read",
			"also: 1 call uses a name that no function here has",
		}
		if got := causeTitles(page.Causes); !reflect.DeepEqual(got, want) {
			t.Errorf("titles\n got %q\nwant %q", got, want)
		}
		if page.Lead != "9 gaps. Other views show what depends on them as unknown." {
			t.Errorf("lead %q", page.Lead)
		}
		for id, n := range map[string]int{countUnplacedCalls: 1, countRoutesWithGaps: 3, countSourceFilesWithGaps: 3, countFilesWithoutCalls: 1} {
			if v := page.Counts[id]; v == nil || *v != n {
				t.Errorf("%s = %v, want %d", id, v, n)
			}
		}
		if g := causeByID(t, page.Causes, alsoFormats).First.Groups; !slices.ContainsFunc(g, func(g causeGroup) bool { return g.Title == "1 symbolic link isn't followed" }) {
			t.Errorf("the link is not listed with the formats: %+v", g)
		}
		calls := causeByID(t, page.Causes, causeClientCalls)
		var groups []string
		for _, g := range calls.First.Groups {
			groups = append(groups, g.Title+" ["+g.Code+"]")
		}
		if want := []string{"1 call whose address Graphvein can't read from the code [dynamic]", "1 call whose address starts with a value Graphvein can't read [base_not_read]", "1 request inside a helper function [wrapper_inner]"}; !reflect.DeepEqual(groups, want) {
			t.Errorf("groups of the client calls %q", groups)
		}
		for _, c := range page.Causes {
			if c.Title == "" || c.About == "" || !c.Also && c.Meaning == "" {
				t.Errorf("%s has no words: %+v", c.ID, c)
			}
			for _, g := range c.First.Groups {
				if !c.Also && len(g.Items) > causesFirst {
					t.Errorf("%s shows %d items first", c.ID, len(g.Items))
				}
			}
		}
		if small := causesGet(t, opt, unreadCausesPath+"?limit=1"); !reflect.DeepEqual(causeTitles(small.Causes), causeTitles(page.Causes)) {
			t.Errorf("the limit changes the counts: %q", causeTitles(small.Causes))
		}

		ingestGraph(t, w, graph("other"))
		foreign := causesGet(t, opt, unreadCausesPath)
		if c := causeByID(t, foreign.Causes, alsoFormats); !strings.Contains(c.About, "Another indexer") {
			t.Errorf("formats of another indexer's run: %+v", c)
		}
		if got := strings.Join(causeTitles(foreign.Causes), "|"); strings.Contains(got, "Java") || strings.Contains(got, "a name that no function") {
			t.Errorf("another indexer's run is judged by the built-in readers: %s", got)
		}
		if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), []byte("nonsense: ["), 0o644); err != nil {
			t.Fatal(err)
		}
		if c := causeByID(t, causesGet(t, opt, unreadCausesPath).Causes, causeRoutePaths); c.Title != "Route paths are not checked" {
			t.Errorf("an unreadable graphvein.yaml: %+v", c)
		}
	})
	t.Run("not indexed", func(t *testing.T) {
		if got := leadOf(&unreadResponse{Repository: "app"}, nil); got != "app is not indexed, so there is nothing to list or count yet." {
			t.Error(got)
		}
		if got := leadOf(&unreadResponse{Index: &lastRun{}, Shapes: unreadShapes{Routes: 3}}, nil); got != "Nothing is missing in routes, client calls, requests or responses." {
			t.Error(got)
		}
	})
}

// TestUnreadCauseViews: row CR-53. What is missing most comes first between
// folders and languages, and a short list has one view with its codes.
func TestUnreadCauseViews(t *testing.T) {
	build := func(vue, inFolder int) []pageCause {
		var files []unreadWithoutFact
		for i := range vue {
			files = append(files, unreadWithoutFact{File: fmt.Sprintf("a/%d.vue", i), Extension: ".vue"})
		}
		line := "!/dist/"
		text := "1 folder"
		all := &unreadAll{withoutFacts: files, folders: []leftOutFolder{{Path: "dist", Reason: "name", Text: "Left out.", Counted: true, SourceFiles: &inFolder, Include: &line}}}
		page := &unreadResponse{Index: &lastRun{}}
		page.RoutePaths.Document, page.Files.WithoutFacts.unreadPart, page.LeftOutFolders.Text = availablePart(), availablePart(), &text
		out, err := causesOf(page, all, 100)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	many := build(7, 3)
	if many[0].ID != causeLanguages || many[1].ID != causeLeftOut {
		t.Errorf("7 files stand behind 3: %q", causeTitles(many))
	}
	if few := build(3, 3); few[0].ID != causeLeftOut {
		t.Errorf("as many files: the folder comes first: %q", causeTitles(few))
	}
	if many[0].All == nil {
		t.Error("7 files have no whole list")
	}
	folder := many[1]
	if folder.All != nil || len(folder.First.Groups) != 1 || folder.First.Groups[0].Code != "folder_left_out_by_name" || folder.First.Groups[0].Items[0].Mark != "name" {
		t.Errorf("one folder has a switch, or its codes are missing: %+v", folder)
	}
}

// TestUnreadKnownFunctions: row CR-54. A mounted function the login check
// reader follows or knows is no place that may add routes; one it does not
// read stays, and so does the same name in another file.
func TestUnreadKnownFunctions(t *testing.T) {
	step := func(name string, line int, defined string) map[string]any {
		m := map[string]any{"name": name, "file": "app.ts", "line": float64(line), "place": "router"}
		if defined != "" {
			m["defined_file"] = defined
		}
		return m
	}
	route := contract.Node{Attributes: map[string]any{"login_check": map[string]any{
		"steps": []any{step("requireLogin()", 10, "auth.ts"), step("express.json({limit:…})", 11, ""), step("<inline middleware>", 12, "app.ts"), step("validator()", 13, ""), step("halfRead", 14, "auth.ts")},
		"reasons": []any{
			map[string]any{"cause": "library", "name": "validator()", "file": "app.ts", "line": float64(13)},
			map[string]any{"cause": "path", "name": "halfRead", "file": "app.ts", "line": float64(14)},
		}}}}
	known := readKnown([]contract.Node{route})
	for _, c := range []struct {
		file, code string
		line       int
		want       bool
	}{
		{"app.ts", "requireLogin()", 10, true},
		{"app.ts", "requireLogin()", 40, true},
		{"other.ts", "requireLogin()", 10, false},
		{"app.ts", "express.json({ limit: '1mb' })", 11, true},
		{"app.ts", "express.json({ limit: '1mb' })", 50, false},
		{"app.ts", "(req, res, next) => {\n  next();\n}", 12, true},
		{"app.ts", "(req, res, next) => {\n  next();\n}", 60, false},
		{"app.ts", "validator()", 13, false},
		{"app.ts", "halfRead", 14, true},
		{"app.ts", "otherRouter", 10, false},
	} {
		if got := known.has(dynamicPattern{File: c.file, Line: &c.line, Expression: &c.code}); got != c.want {
			t.Errorf("%s:%d %s: known %v, want %v", c.file, c.line, c.code, got, c.want)
		}
	}
	// A wrapped router that a mount of the file names is one place, not two.
	line, code := 5, "wrap(router)"
	n := 3
	all := &unreadAll{mountsUnresolved: []dynamicPattern{{File: "main.go", Line: &line, Expression: &code}}, forms: []routerFormsFile{{File: "main.go", Forms: &n, ByForm: map[string]int{"wrapped_router": 1, "dynamic_method": 2}}}}
	if mounts, _, places := mayAddRoutes(all); len(mounts) != 1 || places != 2 {
		t.Errorf("%d mounts and %d places of router code", len(mounts), places)
	}
	all.hops = []unreadMount{{}}
	all.hops[0].File, all.hops[0].Line = "main.go", 5
	if mounts, _, places := mayAddRoutes(all); len(mounts) != 0 || places != 2 {
		t.Errorf("a place that route paths name is counted twice: %d, %d", len(mounts), places)
	}
}

// TestQuestionsIncludeFolder: row HR-53. A folder left out because of its
// name is brought in by an answer, read by the next index run, and the
// answer can be removed again.
func TestQuestionsIncludeFolder(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := scantest.Checkout(t, leftOutFixture)
		hs := newHelpServerAt(t, root, w, s)
		find := func(key string) *helpkind.Question {
			for _, q := range hs.questions("?kind=include_folder").Questions.Items {
				if q.Key == key {
					return &q
				}
			}
			return nil
		}
		before := unreadGet(t, testOptions(root, s), "/api/v0/unread?scope=all").LeftOutFolders
		folder := ""
		for _, f := range before.Folders.Items {
			if f.Counted && f.Include != nil {
				folder = f.Path
				break
			}
		}
		q := find(folder + "/")
		if q == nil || q.Declared != nil || len(q.Presets) != 1 || q.Presets[0].Value != "!/"+folder+"/" {
			t.Fatalf("question about %s: %+v", folder, q)
		}
		asked := hs.questions("?kind=include_folder")
		files := asked.FolderFiles[folder+"/"]
		if len(files) == 0 || len(files) > folderFilesMax || !strings.HasPrefix(files[0], folder+"/") {
			t.Fatalf("the first files of %s: %q", folder, files)
		}
		if p, ok := asked.Places[files[0]]; !ok || p.Source != "" || p.IDE == nil {
			t.Errorf("a file that is not indexed has an editor link and no source: %+v", p)
		}
		body := `{"kind":"include_folder","key":"` + folder + `/","preset":"yes"}`
		_, p, text := hs.preview(body)
		if p.Text == nil || p.File != ignoreFile || p.Class != helpkind.PreviewEstimated || !strings.Contains(p.Diff, "+!/"+folder+"/") || p.Summary["files_read"] != q.Records {
			t.Fatalf("preview %s", text)
		}
		if len(p.Checks) != 1 || !strings.HasPrefix(p.Checks[0], "Git tracks "+amount(q.Records, "source file", "source files")+" in this folder") || len(p.NotRun) != 0 || p.Next != "The next index run shows which routes, calls and functions it holds." {
			t.Errorf("what the preview says it checked: %q, %q, %q", p.Checks, p.NotRun, p.Next)
		}
		hs.confirm(p)
		if q := find(folder + "/"); q == nil || q.Declared == nil || !q.Declared.Used {
			t.Errorf("written, not indexed: %+v", q)
		}
		for _, c := range hs.questions("").Causes {
			if c.ID == causeLeftOut && c.Help != "Index again to apply your answer" {
				t.Errorf("the page does not say what is left to do: %+v", c)
			}
		}
		if _, again, _ := hs.preview(body); again.Refused == nil {
			t.Error("the line can be written twice")
		}
		indexRoot(t, root, w)
		q = find(folder + "/")
		if q == nil || q.Declared == nil || !q.Declared.Used || q.Evidence[0].File != ignoreFile {
			t.Fatalf("after the index run: %+v", q)
		}
		after := unreadGet(t, testOptions(root, s), "/api/v0/unread?scope=all").LeftOutFolders
		if *after.Count != *before.Count-1 {
			t.Errorf("%d folders left out, %d before", *after.Count, *before.Count)
		}
		causes := hs.questions("").Causes
		if i := slices.IndexFunc(causes, func(c questionCause) bool { return c.ID == causeLeftOut }); i < 0 || len(causes[i].Answered) != 1 {
			t.Errorf("causes %+v", causes)
		}
		_, rm, text := hs.preview(`{"kind":"include_folder","key":"` + folder + `/","action":"remove"}`)
		if rm.Text == nil || strings.Contains(*rm.Text, folder) {
			t.Fatalf("removal %s", text)
		}
		if !reflect.DeepEqual(rm.Checks, []string{".graphveinignore has this line"}) || len(rm.NotRun) != 0 || rm.Next == "" {
			t.Errorf("what the removal says it checked: %q, %q, %q", rm.Checks, rm.NotRun, rm.Next)
		}
		hs.confirm(rm)
		indexRoot(t, root, w)
		if q := find(folder + "/"); q == nil || q.Declared != nil {
			t.Errorf("after the removal: %+v", q)
		}
	})
	n := 3
	for _, c := range []struct {
		folder leftOutFolder
		want   []string
	}{
		{leftOutFolder{SourceFiles: &n, Languages: []string{"go", "typescript"}}, []string{"Git tracks 3 source files in this folder that Graphvein can read"}},
		{leftOutFolder{SourceFiles: &n, Languages: []string{"go", "shell"}}, []string{"Git tracks 3 source files in this folder"}},
		{leftOutFolder{}, []string{}},
	} {
		if got := includeChecks(c.folder); !reflect.DeepEqual(got, c.want) {
			t.Errorf("checks of %+v: %q", c.folder, got)
		}
	}
	for line, want := range map[string]string{"!/a/build/": "a/build", `!/a\*b/dist/`: "a*b/dist", "!/a*/dist/": "", "!build/": "", "/a/build/": "", "!//": ""} {
		if got := includeLine(line); got != want {
			t.Errorf("includeLine(%s) = %q, want %q", line, got, want)
		}
	}
}

// TestQuestionCauses: rows HR-54 and HR-55. Questions about the same routes
// need one answer; the answer closes the others and stays listed itself; an
// answer that applies to nothing stands apart.
func TestQuestionCauses(t *testing.T) {
	route := func(id string, paths ...any) contract.Node {
		return contract.Node{Identity: id, Kind: "route", Attributes: map[string]any{"paths": paths}}
	}
	asked := func(key string, records int) helpkind.Question {
		return helpkind.Question{Kind: helpkind.RoutePrefix, Key: key, Records: records}
	}
	d := &helpData{below: map[string][]string{"wrap": {"a", "b"}, "pass": {"b", "a"}, "other": {"c"}}, routes: []contract.Node{route("a"), route("b"), route("c")}}
	open := []helpkind.Question{asked("wrap", 2), asked("pass", 2), asked("other", 1), {Kind: helpkind.EnvBase, Key: "base", Records: 3}, {Kind: helpkind.IgnoreFolder, Key: "out/"}}
	if got := d.withoutSettled(slices.Clone(open)); len(got) != len(open) {
		t.Errorf("a question is closed without an answer: %+v", got)
	}
	causes := d.questionCauses(open, nil)
	if len(causes) != 3 || causes[0].ID != causeRoutePaths || causes[0].Help != "2 answers help" || causes[1].Groups[0].Title != "1 answer places 3 other calls" || causes[2].Title != "1 folder looks like build output" {
		t.Fatalf("causes %+v", causes)
	}
	if g := causes[0].Groups; len(g) != 2 || g[0].Title != "Answer one of these 2 questions" || g[0].Note != "Both are about the same 2 routes, so one answer is enough." || g[1].Title != "1 answer places 1 route" {
		t.Errorf("groups %+v", g)
	}

	answered := slices.Clone(open)
	answered[0].Declared = &helpkind.Declared{Value: "/", Used: true}
	left := d.withoutSettled(slices.Clone(answered))
	if len(left) != len(open)-1 || slices.ContainsFunc(left, func(q helpkind.Question) bool { return q.Key == "pass" }) {
		t.Errorf("the second question about the same routes stays: %+v", left)
	}
	if c := d.questionCauses(left, nil)[0]; len(c.Answered) != 1 || c.Open != 1 {
		t.Errorf("the answer leaves its cause: %+v", c)
	}
	waiting := waitingCauses(&indexSettingsDoc{ChangedKeys: []string{"routes.prefixes"}}, left)
	if c := d.questionCauses(left, waiting)[0]; c.Help != "Index again to apply your answer" {
		t.Errorf("an answer the index has not read: %+v", c)
	}
	// An answer that is not used closes nothing and is listed first.
	answered[0].Declared.Used = false
	if left := d.withoutSettled(slices.Clone(answered)); len(left) != len(open) || d.questionCauses(left, nil)[0].Title != "1 answer is no longer used" {
		t.Errorf("an unused answer: %+v", left)
	}
	// Read by an index run: the stored paths name the answered hop.
	placed := map[string]any{"template": "/x", "declared_prefix": "wrap"}
	d.routes = []contract.Node{route("a", placed), route("b", placed), route("c")}
	if left := d.withoutSettled(slices.Clone(open)); len(left) != len(open)-2 {
		t.Errorf("after the index run: %+v", left)
	}
	can := helpkind.Question{Kind: helpkind.RoutePrefix, Answer: helpkind.Answer{Other: true}}
	gone, folder := helpkind.Question{Kind: helpkind.RoutePrefix}, helpkind.Question{Kind: helpkind.IncludeFolder, Presets: []helpkind.Preset{{}}}
	for want, given := range map[string][]helpkind.Question{
		"Change or remove it": {can}, "Remove it if you no longer need it": {gone}, "Remove them if you no longer need them": {gone, folder}, "Remove those you no longer need": {can, folder},
	} {
		if got := whatToDo(given, ""); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	for _, k := range helpkind.Kinds {
		if causeOfKind[k.ID] == "" {
			t.Errorf("kind %s belongs to no cause", k.ID)
		}
	}
}

// TestCallsNotLinked is the cause unknown_calls (rows CR-25 and CR-53): the
// calls that a function here may answer are counted, those in tests and those
// whose name no function here has are said apart.
func TestCallsNotLinked(t *testing.T) {
	yes, no := true, false
	page := func(scope string, notLinked, inTests, noName, external int) *unreadResponse {
		files, left := 3, 0
		out := &unreadResponse{Scope: scope}
		out.CodeCalls = unreadCodeCalls{unreadPart: availablePart(), NotLinked: &notLinked, NotLinkedTests: &inTests, NoName: &noName, External: &external, FilesCounted: &files, FilesNotCounted: &left}
		return out
	}
	all := &unreadAll{unresolved: []unresolvedFile{
		{File: "src/a.ts", External: 9, Unknown: 5, NotLinked: 1, Test: &no},
		{File: "src/b.ts", Unknown: 4, NotLinked: 3, Test: &no},
		{File: "src/b.test.ts", Unknown: 7, NotLinked: 7, Test: &yes},
	}}
	for _, c := range []struct {
		page               *unreadResponse
		title, about, note string
		files              string
	}{
		{page(scopeProduction, 51880, 25767, 150376, 2), "51,880 calls were not linked to a function of this repository", "Callers may be missing there.",
			"25,767 more are in tests. 150,376 calls use a name that no function here has, most of them from libraries. 2 calls go to code outside the repository. Counted in 3 files.", "src/b.ts 3 calls, src/a.ts 1 call"},
		{page(scopeProduction, 1, 1, 1, 0), "1 call was not linked to a function of this repository", "Callers may be missing there.",
			"1 more is in tests. 1 call uses a name that no function here has. Counted in 3 files.", "src/b.ts 3 calls, src/a.ts 1 call"},
		{page(scopeTest, 7, 0, 0, 0), "7 calls were not linked to a function of this repository", "Callers may be missing there.",
			"Counted in 3 files.", "src/b.test.ts 7 calls, src/b.ts 3 calls, src/a.ts 1 call"},
		{page(scopeProduction, 0, 0, 5, 0), "5 calls use a name that no function here has", "Call paths may stop there.",
			"Counted in 3 files.", "src/a.ts 4 calls, src/b.ts 1 call"},
		{page(scopeProduction, 0, 0, 0, 9), "9 function calls go to code outside the repository", "Call paths end there.",
			"Counted in 3 files.", "src/a.ts 9 calls"},
	} {
		files := all
		if *c.page.CodeCalls.NoName == 0 {
			files = &unreadAll{unresolved: []unresolvedFile{{File: "src/a.ts", External: 9, NotLinked: 0, Test: &no}}}
			if *c.page.CodeCalls.NotLinked > 0 {
				files = all
			}
		}
		b := causeBuilder{page: c.page, all: files, limit: 10}
		b.unknownCalls()
		if len(b.out) != 1 {
			t.Fatalf("%d causes for %q", len(b.out), c.title)
		}
		got, group := b.out[0], b.out[0].All.Groups[0]
		var shown []string
		for _, it := range group.Items {
			shown = append(shown, it.File+" "+it.Right)
		}
		if got.Title != c.title || got.About != c.about || group.Note != c.note || strings.Join(shown, ", ") != c.files {
			t.Errorf("%q\n%q\n%q\n%q\nwant\n%q\n%q\n%q\n%q", got.Title, got.About, group.Note, shown, c.title, c.about, c.note, c.files)
		}
	}
	b := causeBuilder{page: page(scopeProduction, 0, 3, 2, 0), all: &unreadAll{}, limit: 10}
	if b.unknownCalls(); len(b.out) != 0 {
		t.Errorf("calls in tests only: %+v", b.out)
	}
}

// TestUnknownAddressBesideMissingRoutes: a call whose address is not known is
// said to reach any of the routes only while no routes are known to be missing.
func TestUnknownAddressBesideMissingRoutes(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		for name, more := range map[string]string{"The addresses of these 5 calls aren't known": "import Koa from \"koa\";\nexport const app = new Koa();\n", "Each of these 5 calls may reach any of the 2 routes": "export const a = 1;\n"} {
			root := t.TempDir()
			writeFiles(t, root, map[string]string{
				"package.json": `{"name":"a","dependencies":{"express":"5","koa":"3"}}`,
				"src/app.js":   "const express = require(\"express\");\nconst app = express();\napp.get(\"/a\", (req, res) => res.end());\napp.get(\"/b\", (req, res) => res.end());\napp.listen(80);\n",
				"src/get.ts":   strings.Join([]string{"", "", "", "", "", "", ""}, "export const get = () => fetch(process.env.URL as string);\n"),
				"src/more.ts":  more,
			})
			if !strings.Contains(more, "koa") {
				writeFiles(t, root, map[string]string{"package.json": `{"name":"a","dependencies":{"express":"5"}}`})
			}
			indexRoot(t, root, w)
			page := notReadBody[unreadCausesResponse](t, testOptions(root, s), unreadCausesPath)
			at := slices.IndexFunc(page.Causes, func(c pageCause) bool { return c.ID == causeClientCalls })
			if at < 0 || page.Causes[at].First.Groups[0].Title != name {
				t.Errorf("want %q: %+v", name, page.Causes)
			}
		}
	})
}
