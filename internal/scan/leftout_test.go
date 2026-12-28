package scan

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// checkout writes files into a new Git checkout and tracks those not named
// in untracked.
func checkout(t *testing.T, files map[string]string, untracked ...string) string {
	t.Helper()
	root := t.TempDir()
	git(t, root, "init", "-q")
	var paths []string
	for p, source := range files {
		write(t, root, p, source)
		if !strings.Contains("\n"+strings.Join(untracked, "\n")+"\n", "\n"+p+"\n") {
			paths = append(paths, p)
		}
	}
	git(t, root, append([]string{"add", "-f", "--"}, paths...)...)
	return root
}

func git(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func walked(t *testing.T, root string) (files string, leftOut string) {
	t.Helper()
	result, err := Walk(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	var read, out []string
	for _, f := range result.Files {
		if !strings.HasPrefix(f.Record.Path, ".") {
			read = append(read, f.Record.Path)
		}
	}
	records := 0
	for _, f := range result.LeftOut {
		s := fmt.Sprintf("%s %s %d", f.Path, f.Reason, f.SourceFiles)
		if f.Detail != "" {
			s += " " + f.Detail
		}
		if f.Generated != "" {
			s += " generated:" + f.Generated
		}
		out = append(out, s)
	}
	if len(result.NotChecked) > 0 {
		out = append(out, "not checked: "+strings.Join(result.NotChecked, " "))
		records++
	}
	// Every folder has one record that reads back to it, and no record
	// makes a freshness check incomplete.
	for _, d := range result.Diagnostics {
		if !DeliberateSkip(d.Code) {
			t.Errorf("record %+v leaves the scan incomplete", d)
		}
	}
	if len(result.AddsNothing) > 0 {
		out = append(out, "adds nothing: "+strings.Join(result.AddsNothing, " "))
		records += len(result.AddsNothing)
	}
	if len(result.Diagnostics) != len(result.LeftOut)+records {
		t.Errorf("%d records for %v", len(result.Diagnostics), out)
	}
	for i, f := range result.LeftOut {
		if back, ok := ParseLeftOut(result.Diagnostics[i]); !ok || fmt.Sprint(back) != fmt.Sprint(f) {
			t.Errorf("record %q reads back as %+v, want %+v", result.Diagnostics[i].Message, back, f)
		}
	}
	return strings.Join(read, " "), strings.Join(out, "; ")
}

const (
	page = "export const show = () => fetch('/api/items');\n"
	edit = "export const edit = 1;\n"
)

// source is a `build` folder inside a source folder, with more or changed
// files.
func source(more map[string]string) map[string]string {
	files := map[string]string{"app/screens/edit.ts": edit, "app/screens/build/show.tsx": page}
	for p, s := range more {
		if s == "" {
			delete(files, p)
		} else {
			files[p] = s
		}
	}
	return files
}

// TestBuildFolders checks rows CR-48 and CR-49: which folders named build
// are read, and the reason of each that is not.
func TestBuildFolders(t *testing.T) {
	const inside = "app/screens/build/show.tsx app/screens/edit.ts"
	generatedBy := func(file, content string) map[string]string {
		return source(map[string]string{"app/screens/build/" + file: content})
	}
	for _, c := range []struct {
		name          string
		files         map[string]string
		untracked     []string
		read, leftOut string
	}{
		{"inside a source folder", source(nil), nil, inside, ""},
		{"top folder", map[string]string{"build/gen.mjs": edit}, nil, "", "build top_folder 1"},
		{"top folder beside a package file", map[string]string{"go.mod": "module x\n", "build/gen.mjs": edit}, nil, "go.mod", "build beside_package_file 1 go.mod"},
		{"beside package.json", map[string]string{"pkg/package.json": "{}", "pkg/a.ts": edit, "pkg/build/a.ts": edit}, nil, "pkg/a.ts pkg/package.json", "pkg/build beside_package_file 1 package.json"},
		{"beside a project file", map[string]string{"pkg/App.csproj": "<Project/>", "pkg/a.cs": "class A {}", "pkg/build/B.cs": "class B {}"}, nil, "pkg/App.csproj pkg/a.cs", "pkg/build beside_package_file 1 App.csproj"},
		{"no source file beside it", map[string]string{"deploy/notes.md": "x", "deploy/build/run.sh": "ls\n"}, nil, "deploy/notes.md", "deploy/build no_source_beside 1"},
		{"the source file beside it is not tracked", source(nil), []string{"app/screens/edit.ts"}, "app/screens/edit.ts", "app/screens/build no_source_beside 1"},
		{"no source file in it", map[string]string{"app/a.ts": edit, "app/build/notes.md": "x"}, nil, "app/a.ts", ""},
		{"not tracked", source(nil), []string{"app/screens/build/show.tsx"}, "app/screens/edit.ts", ""},
		{"an untracked file in it", source(map[string]string{"app/screens/build/out.js": "x()", "app/screens/build/sub/out.js": "x()"}), []string{"app/screens/build/out.js", "app/screens/build/sub/out.js"}, inside, ""},
		{"ignored by Git", source(map[string]string{".gitignore": "build/\n"}), nil, "app/screens/edit.ts", ""},
		{"ignored by the user", source(map[string]string{".graphveinignore": "/app/screens/build/\n"}), nil, "app/screens/edit.ts", ""},
		{"packages in it", source(map[string]string{"app/screens/build/node_modules/x/index.min.js": "x()"}), nil, inside, "app/screens/build/node_modules installed_packages 1"},
		{"build in build", source(map[string]string{"app/screens/build/build/a.ts": edit}), nil, "app/screens/build/build/a.ts " + inside, ""},
		{"another case", map[string]string{"Build/gen.ts": edit}, nil, "Build/gen.ts", ""},
		{"a generator's note", generatedBy("api.go", "// Code generated by x. DO NOT EDIT.\npackage build\n"), nil, "app/screens/edit.ts", "app/screens/build generated 2 generated:api.go"},
		{"a minified name", generatedBy("lib/a.min.js", "x()"), nil, "app/screens/edit.ts", "app/screens/build generated 2 generated:lib/a.min.js"},
		{"minified text", generatedBy("a.js", strings.Repeat("a();b={c};", 200)), nil, "app/screens/edit.ts", "app/screens/build generated 2 generated:a.js"},
		{"a source map comment", generatedBy("a.js", "x()\n//# sourceMappingURL=a.js.map\n"), nil, "app/screens/edit.ts", "app/screens/build generated 2 generated:a.js"},
		{"a source map in a text", generatedBy("a.js", "add('//# sourceMappingURL=a.js.map')\n"), nil, "app/screens/build/a.js " + inside, ""},
		{"compiled TypeScript", generatedBy("a.js", "\"use strict\";\nObject.defineProperty(exports, \"__esModule\", { value: true });\n"), nil, "app/screens/edit.ts", "app/screens/build generated 2 generated:a.js"},
		{"webpack", generatedBy("a.js", "/******/ (() => { // webpackBootstrap\n"), nil, "app/screens/edit.ts", "app/screens/build generated 2 generated:a.js"},
	} {
		t.Run(c.name, func(t *testing.T) {
			read, leftOut := walked(t, checkout(t, c.files, c.untracked...))
			if read != c.read || leftOut != c.leftOut {
				t.Errorf("read %q, left out %q\nwant %q, %q", read, leftOut, c.read, c.leftOut)
			}
		})
	}
	t.Run("a folder of the checkout", func(t *testing.T) {
		root := checkout(t, map[string]string{"web/app/edit.ts": edit, "web/app/build/show.tsx": page, "web/build/a.ts": edit})
		if read, leftOut := walked(t, filepath.Join(root, "web")); read != "app/build/show.tsx app/edit.ts" || leftOut != "build top_folder 1" {
			t.Errorf("read %q, left out %q", read, leftOut)
		}
	})
}

// TestLeftOutNames checks row CR-48 for the other names, their order, and
// what the reader is told.
func TestLeftOutNames(t *testing.T) {
	files := map[string]string{"src/vendor/mod.rs": "fn a() {}\n", "static/dist/a.js": edit, "static/dist/b.min.js": "x()", "target/a.go": "package a\n", "target/sub/dist/b.go": "package b\n",
		".agents/skills/a.py": "x = 1\n", "node_modules/x/index.js": edit, "docs/vendor/readme.md": "x", ".graphvein/a.ts": edit}
	read, leftOut := walked(t, checkout(t, files))
	want := "target name 2; src/vendor name 1; static/dist name 2 generated:b.min.js; .agents agent_folder 1; node_modules installed_packages 1"
	if read != "" || leftOut != want {
		t.Errorf("read %q, left out %q", read, leftOut)
	}
	result, err := Walk(context.Background(), checkout(t, files))
	if err != nil {
		t.Fatal(err)
	}
	if got := LeftOutSummary(result.LeftOut, nil); got != "3 folders with source code were left out because of their names. Calls and routes in them are not on the map." {
		t.Error(got)
	}
	texts := map[string][2]string{}
	for _, f := range result.LeftOut {
		texts[f.Path] = [2]string{f.Text(), f.IncludeLine()}
	}
	wantTexts := map[string][2]string{
		"target":       {"Graphvein leaves out folders named `target` because they usually hold build output.", "!/target/"},
		"src/vendor":   {"Graphvein leaves out folders named `vendor` because they usually hold copied libraries.", "!/src/vendor/"},
		"static/dist":  {"Graphvein leaves out folders named `dist` because they usually hold build output. `b.min.js` in it is a generated file.", "!/static/dist/"},
		".agents":      {"Graphvein never reads `.agents`. It holds files for coding agents, not program code.", ""},
		"node_modules": {"Graphvein never reads `node_modules`. It holds installed packages, not the project's own code.", ""},
	}
	if !reflect.DeepEqual(texts, wantTexts) {
		t.Errorf("texts %q", texts)
	}
	for f, want := range map[*LeftOutFolder]string{
		{Path: "build", Reason: ReasonBesidePackage, Detail: "go.mod"}:        "`build` is next to `go.mod`. A folder in this place usually holds build output, so Graphvein left it out.",
		{Path: "build", Reason: ReasonTopFolder}:                              "`build` is at the top of the project. A folder in this place usually holds build output, so Graphvein left it out.",
		{Path: "deploy/build", Reason: ReasonNoSource}:                        "Graphvein left out `deploy/build` because `deploy` has no source files of its own.",
		{Path: "web/src/build", Reason: ReasonGenerated, Generated: "api.go"}: "Graphvein left out `web/src/build` because `api.go` in it is a generated file.",
		{Path: ".repos", Reason: ReasonCopies, Detail: "`alchemy`, `effect`"}: "Graphvein left out `.repos` because it holds whole copies of other repositories: `alchemy`, `effect`.",
		{Path: ".worktrees", Reason: ReasonAgentFolder}:                       "Graphvein never reads `.worktrees`. It holds further checkouts of the project.",
	} {
		if got := f.Text(); got != want {
			t.Errorf("%s\nwant %s", got, want)
		}
	}
}

// TestCopiedRepositories checks row CR-50.
func TestCopiedRepositories(t *testing.T) {
	repo := func(files map[string]string, dir string) {
		files[dir+"/package.json"], files[dir+"/LICENSE.md"], files[dir+"/src/a.ts"] = "{}", "x", edit
	}
	copies := map[string]string{"a.ts": edit, ".repos/README.md": "x"}
	repo(copies, ".repos/one")
	repo(copies, ".repos/two")
	if read, leftOut := walked(t, checkout(t, copies)); read != "a.ts" || leftOut != ".repos copied_repositories 2 `one`, `two`" {
		t.Errorf("read %q, left out %q", read, leftOut)
	}
	if result, err := Walk(context.Background(), checkout(t, copies)); err != nil || strings.Join(CopiesSummary(result.LeftOut), "") != "Copies of 2 other repositories in .repos were left out (7 files)." {
		t.Errorf("%q %v", CopiesSummary(result.LeftOut), err)
	}
	// Without Git the folder is named without a count.
	plain := t.TempDir()
	for p, s := range copies {
		write(t, plain, p, s)
	}
	if read, leftOut := walked(t, plain); read != "a.ts" || leftOut != ".repos copied_repositories -1 `one`, `two`" {
		t.Errorf("without Git: read %q, left out %q", read, leftOut)
	}
	repo(copies, ".repos/three")
	repo(copies, ".repos/four")
	if _, leftOut := walked(t, checkout(t, copies)); leftOut != ".repos copied_repositories 4 `four`, `one`, `three` and 1 more" {
		t.Errorf("left out %q", leftOut)
	}
	copies[".graphveinignore"] = "!/.repos/\n"
	if result, err := Walk(context.Background(), checkout(t, copies)); err != nil || len(result.LeftOut) != 0 || len(result.Files) != 15 {
		t.Errorf("included: %v %d %v", result.LeftOut, len(result.Files), err)
	}
	// One folder that is no repository, or a name without a dot, is read.
	for _, files := range []map[string]string{
		{".tools/one/package.json": "{}", ".tools/one/LICENSE": "x", ".tools/scripts/a.ts": edit},
		{".tools/one/package.json": "{}", ".tools/one/a.ts": edit},
		{"repos/one/package.json": "{}", "repos/one/LICENSE": "x", "repos/one/a.ts": edit},
		{".github/a.sh": "ls\n"},
	} {
		result, err := Walk(context.Background(), checkout(t, files))
		if err != nil || len(result.Files) != len(files) || len(result.LeftOut) != 0 {
			t.Errorf("%v: read %d, left out %v, %v", files, len(result.Files), result.LeftOut, err)
		}
	}
}

// TestIncludeLine checks row CR-51.
func TestIncludeLine(t *testing.T) {
	const out = "app/vendor name 1"
	for _, c := range []struct {
		name, ignore, read, leftOut string
	}{
		{"the folder's line", "!/app/vendor/\n", "app/vendor/a.ts", ""},
		{"by name", "!vendor/\n!/**/vendor/\n!*.ts\n!/app/ven*/\n", "", out},
		{"without the ending", "!/app/vendor\n", "", out},
		{"without the start", "!app/vendor/\n", "", out},
		{"excluded after", "!/app/vendor/\n/app/vendor/\n", "", ""},
		{"included after", "/app/vendor/\n!/app/vendor/\n", "app/vendor/a.ts", ""},
		{"a broad line after", "!/app/vendor/\n!vendor/\n", "app/vendor/a.ts", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			read, leftOut := walked(t, checkout(t, map[string]string{"app/vendor/a.ts": edit, "app/vendor/new.ts": edit, ".graphveinignore": c.ignore}, "app/vendor/new.ts"))
			if read != c.read || leftOut != c.leftOut {
				t.Errorf("read %q, left out %q\nwant %q, %q", read, leftOut, c.read, c.leftOut)
			}
		})
	}
	t.Run("names that are never read", func(t *testing.T) {
		read, _ := walked(t, checkout(t, map[string]string{"node_modules/x/a.js": edit, ".agents/a.ts": edit, "venv/a.py": "x = 1\n", ".graphveinignore": "!/node_modules/\n!/.agents/\n!/venv/\n"}))
		if read != "" {
			t.Errorf("read %q", read)
		}
	})
	t.Run("ignored by Git, generated, at the top", func(t *testing.T) {
		if read, leftOut := walked(t, checkout(t, map[string]string{"dist/a.min.js": "x()", ".gitignore": "dist/\n", ".graphveinignore": "!/dist/\n"})); read != "dist/a.min.js" || leftOut != "" {
			t.Errorf("read %q, left out %q", read, leftOut)
		}
	})
	t.Run("the line of a name with pattern characters", func(t *testing.T) {
		files := map[string]string{"app/[id]/a.ts": edit, "app/[id]/dist/b.ts": edit}
		result, err := Walk(context.Background(), checkout(t, files))
		if err != nil || len(result.LeftOut) != 1 {
			t.Fatal(result.LeftOut, err)
		}
		files[".graphveinignore"] = result.LeftOut[0].IncludeLine() + "\n"
		if read, leftOut := walked(t, checkout(t, files)); read != "app/[id]/a.ts app/[id]/dist/b.ts" || leftOut != "" {
			t.Errorf("line %q: read %q, left out %q", files[".graphveinignore"], read, leftOut)
		}
	})
}

// TestFolderNamesWithoutGit checks row CR-52.
func TestFolderNamesWithoutGit(t *testing.T) {
	root := t.TempDir()
	for p, s := range source(map[string]string{"dist/a.js": edit, "node_modules/a.js": edit}) {
		write(t, root, p, s)
	}
	if read, leftOut := walked(t, root); read != "app/screens/edit.ts" || leftOut != "not checked: build dist" {
		t.Errorf("read %q, left out %q", read, leftOut)
	}
	result, err := Walk(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if names, ok := ParseNotChecked(result.Diagnostics[0]); !ok || !reflect.DeepEqual(names, result.NotChecked) {
		t.Errorf("record %+v", result.Diagnostics[0])
	}
	if got := LeftOutSummary(nil, result.NotChecked); got != "Graphvein could not ask Git which files belong to this project, so it left out every folder named `build` or `dist` without checking for source code." {
		t.Error(got)
	}
	write(t, root, ".graphveinignore", "!/dist/\n")
	if read, _ := walked(t, root); read != "app/screens/edit.ts dist/a.js" {
		t.Errorf("included without Git: read %q", read)
	}
}

// TestFoldersThatAddNothing checks what rows CR-48 and CR-51 say where a line
// of .graphveinignore would add nothing, or adds nothing.
func TestFoldersThatAddNothing(t *testing.T) {
	const line = "!/ui/build/\n"
	for _, c := range []struct {
		name          string
		files         map[string]string
		untracked     []string
		read, leftOut string
	}{
		{"no reader", map[string]string{"ui/dist/A.vue": "x", "ui/dist/b.svelte": "x", "ui/dist/c.vue": "x"}, nil, "", "ui/dist language_not_read 3 Svelte and Vue"},
		{"a build folder beside source", map[string]string{"ui/a.ts": edit, "ui/build/A.vue": "x"}, nil, "ui/a.ts", "ui/build language_not_read 1 Vue"},
		{"with source that is read", map[string]string{"ui/dist/A.vue": "x", "ui/dist/b.ts": edit}, nil, "", "ui/dist name 1"},
		{"no source at all", map[string]string{"ui/dist/a.css": "x"}, nil, "", ""},
		{"packages", map[string]string{"node_modules/x/A.vue": "x"}, nil, "", "node_modules installed_packages 1"},
		{"included, nothing tracked", map[string]string{".graphveinignore": line, "ui/build/out.js": "x()"}, []string{"ui/build/out.js"}, "", "adds nothing: ui/build"},
		{"included, not there", map[string]string{".graphveinignore": line}, nil, "", "adds nothing: ui/build"},
		{"included, tracked", map[string]string{".graphveinignore": line, "ui/build/a.js": "x()"}, nil, "ui/build/a.js", ""},
		{"included and excluded again", map[string]string{".graphveinignore": line + "/ui/build/\n"}, nil, "", ""},
		{"an ordinary folder", map[string]string{".graphveinignore": "!/ui/.x/\n!/gen/\n"}, nil, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			read, leftOut := walked(t, checkout(t, c.files, c.untracked...))
			if read != c.read || leftOut != c.leftOut {
				t.Errorf("read %q, left out %q\nwant %q, %q", read, leftOut, c.read, c.leftOut)
			}
		})
	}
	f := LeftOutFolder{Path: "ui/dist", Reason: ReasonNotRead, Detail: "Svelte and Vue", SourceFiles: 3}
	if want := "Graphvein left out `ui/dist` because of its name. Its source files are Svelte and Vue, which Graphvein doesn't read yet, so a line in .graphveinignore would add nothing."; f.Text() != want || f.IncludeLine() != "" || !f.OwnCode() {
		t.Errorf("%q %q", f.Text(), f.IncludeLine())
	}
	if want := "Git tracks no file in `ui/build`, so its line in .graphveinignore adds nothing."; AddsNothingText("ui/build") != want {
		t.Error(AddsNothingText("ui/build"))
	}
}
