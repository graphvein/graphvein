package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

const notReadTable = "../../docs/extract/frameworks-not-read.md"

// TestNotReadServerContract keeps notReadRows equal to the server rows of
// the claim table, in order, and checks that each names a test that
// exists in this package.
func TestNotReadServerContract(t *testing.T) {
	data, err := os.ReadFile(notReadTable)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "\n## Server rows\n")
	if start < 0 {
		t.Fatal("no server rows")
	}
	var doc []string
	for _, line := range strings.Split(text[start:], "\n") {
		if strings.HasPrefix(line, "| FN-S") {
			doc = append(doc, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	var code []string
	for _, r := range notReadRows {
		code = append(code, r.ID)
	}
	if !reflect.DeepEqual(doc, code) {
		t.Errorf("table rows %v, code rows %v", doc, code)
	}
	src, err := os.ReadFile("notread_test.go")
	if err != nil {
		t.Fatal(err)
	}
	lines, err := os.ReadFile("notread_lines_test.go")
	if err != nil {
		t.Fatal(err)
	}
	src = append(src, lines...)
	for _, r := range notReadRows {
		if !strings.Contains(string(src), "func "+r.Test+"(") {
			t.Errorf("row %s names test %s, which does not exist", r.ID, r.Test)
		}
	}
}

// TestNotReadServerKnown is row FN-S1.
func TestNotReadServerKnown(t *testing.T) {
	run := func(name, version string) *lastRun {
		return &lastRun{Indexer: contract.Indexer{Name: name, Version: version}}
	}
	for _, c := range []struct {
		last   *lastRun
		known  bool
		reason string
	}{
		{nil, false, reasonNotIndexed},
		{run("other", "extractors-72"), false, reasonExternalIndexer},
		{run(builtinIndexer, "dev"), false, reasonVersionUnreadable},
		{run(builtinIndexer, "extractors-064"), false, reasonVersionUnreadable},
		{run(builtinIndexer, "extractors-64"), false, reasonBeforePass},
		// A run of extractors-72 looked for no jobs and at no import.
		{run(builtinIndexer, "extractors-72"), false, reasonBeforePass},
		{run(builtinIndexer, "extractors-73"), true, ""},
		{run(builtinIndexer, "extractors-120"), true, ""},
	} {
		known, reason := notReadKnown(c.last)
		if known != c.known || reason != c.reason {
			t.Errorf("%+v: known %v reason %q", c.last, known, reason)
		}
	}
	// Malformed entries are not shown (row FN-SD).
	got := notReadEntries([]any{
		map[string]any{"package": "hono", "framework": "Hono", "area": "http_routes"},
		map[string]any{"package": "x", "framework": "X", "area": "graphql"},
		map[string]any{"package": "", "framework": "Y", "area": "orm"},
		map[string]any{"package": "z", "framework": 3, "area": "orm"},
		"text",
	})
	if len(got) != 1 || got[0].Package != "hono" {
		t.Errorf("entries %v", got)
	}
	if notReadEntries("not a list") != nil {
		t.Error("a non-list value has entries")
	}
}

// TestNotReadServerItems indexes the frameworks-not-read fixture and
// checks the architecture answer's frameworks_not_read in both scopes
// against the golden (rows FN-S2..FN-S5): grouped per framework, the
// test-scope manifest only under scope=all, no import or use claimed.
func TestNotReadServerItems(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/frameworks-not-read")); err != nil {
			t.Fatal(err)
		}
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		out := map[string]any{}
		for _, scope := range []string{"production", "all"} {
			rec := get(t, opt, http.MethodGet, "/api/v0/architecture?scope="+scope, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", scope, rec.Code, rec.Body.String())
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			out[scope] = body["frameworks_not_read"]
		}
		golden.Check(t, "testdata/architecture-frameworks-not-read.golden.json", out)
		raw, _ := json.Marshal(out)
		for _, word := range []string{"import", "used", "uses"} {
			if strings.Contains(string(raw), `"`+word) {
				t.Errorf("the answer has a key or value starting with %q", word)
			}
		}
	})
}

// TestNotReadServerView checks row FN-S6: the frameworks-not-read view
// answers the architecture's list, in both scopes, without the
// architecture.
func TestNotReadServerView(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/frameworks-not-read")); err != nil {
			t.Fatal(err)
		}
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		for _, scope := range []string{"production", "all"} {
			read := func(path string) any {
				rec := get(t, opt, http.MethodGet, path+"?scope="+scope, nil)
				if rec.Code != http.StatusOK {
					t.Fatalf("%s %s: %d %s", path, scope, rec.Code, rec.Body.String())
				}
				var body map[string]any
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				return body["frameworks_not_read"]
			}
			arch, view := read("/api/v0/architecture"), read(frameworksNotReadPath)
			if !reflect.DeepEqual(arch, view) {
				t.Errorf("%s: the view answers %v, the architecture %v", scope, view, arch)
			}
		}
		if rec := get(t, opt, http.MethodGet, frameworksNotReadPath+"?scope=test", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("scope test: %d", rec.Code)
		}
	})
}

// TestNotReadComponentReason checks row FN-S7: a deploy-service component
// and the unassigned root name the build manifests they hold that the
// component reader does not read.
func TestNotReadComponentReason(t *testing.T) {
	cases := []struct {
		files []string
		want  string
	}{
		{nil, ""},
		{[]string{"shop/composer.json"}, " (found shop/composer.json, not read)"},
		{[]string{"d/composer.json", "a/composer.json", "c/composer.json", "b/composer.json"}, " (found a/composer.json, b/composer.json, c/composer.json and 1 more, not read)"},
	}
	for _, c := range cases {
		if got := foundNotRead(c.files); got != c.want {
			t.Errorf("%v: %q, want %q", c.files, got, c.want)
		}
	}
	for name, read := range map[string]bool{"pom.xml": true, "build.gradle": true, "build.gradle.kts": true, "composer.json": false} {
		if unreadManifestNames[name] == read || manifestBaseNames[name] != read {
			t.Errorf("%s: unread %v, read by the component reader %v", name, unreadManifestNames[name], manifestBaseNames[name])
		}
	}
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		files := map[string]string{
			"docker-compose.yml":    "services:\n  ratings:\n    build: ratings\n",
			"ratings/composer.json": "{\"require\":{\"symfony/routing\":\"^5.2\"}}\n",
			"shop/composer.json":    "{\"require\":{\"symfony/routing\":\"^5.2\"}}\n",
		}
		for name, text := range files {
			if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		indexRoot(t, root, w)
		rec := get(t, testOptions(root, s), http.MethodGet, "/api/v0/architecture", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		var body struct {
			Components []struct {
				Directory string  `json:"directory"`
				State     string  `json:"state"`
				Reason    *string `json:"reason"`
			} `json:"components"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{
			"ratings": "no package manifest Graphvein reads (found ratings/composer.json, not read); Compose service ratings (docker-compose.yml) builds from this folder",
			".":       "files under no package manifest Graphvein reads (found shop/composer.json, not read)",
		}
		for _, c := range body.Components {
			if w, ok := want[c.Directory]; ok {
				if c.Reason == nil || *c.Reason != w {
					t.Errorf("%s (%s): reason %v, want %q", c.Directory, c.State, c.Reason, w)
				}
				delete(want, c.Directory)
			}
		}
		if len(want) > 0 {
			t.Errorf("components not answered: %v (%s)", want, rec.Body.String())
		}
	})
}

// TestNotReadServerReadInPart checks row FN-S8 (review finding F6) on a
// repository whose only manifests are read in part: a Gradle Kotlin
// script whose dependencies are version catalog references, a pom.xml
// whose coordinate is a property reference and a pom.xml that is not
// well-formed. No framework is named, and the answer says it is not
// complete and which manifests it did not read, with the reason.
func TestNotReadServerReadInPart(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		files := map[string]string{
			"kt/build.gradle.kts": "dependencies {\n    implementation(libs.spring.boot.starter.web)\n}\n",
			"prop/pom.xml":        "<project><dependencies><dependency><groupId>${spring.group}</groupId><artifactId>spring-boot-starter-web</artifactId></dependency></dependencies></project>",
			"bad/pom.xml":         "<project><dependencies>",
			"ok/build.gradle":     "dependencies {\n    implementation 'com.google.guava:guava:33.0.0-jre'\n}\n",
		}
		for name, src := range files {
			if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		indexRoot(t, root, w)
		rec := get(t, testOptions(root, s), http.MethodGet, frameworksNotReadPath, nil)
		var body struct {
			FrameworksNotRead archNotRead `json:"frameworks_not_read"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		got := body.FrameworksNotRead
		if !got.Known || got.Complete || len(got.Frameworks) != 0 {
			t.Fatalf("known %v complete %v frameworks %v", got.Known, got.Complete, got.Frameworks)
		}
		var manifests []string
		for _, p := range got.ReadInPart {
			manifests = append(manifests, p.Manifest)
			if !strings.HasPrefix(p.Reason, "read in part") || len(p.Forms) != 1 {
				t.Errorf("%s: %+v", p.Manifest, p)
			}
		}
		if !reflect.DeepEqual(manifests, []string{"bad/pom.xml", "kt/build.gradle.kts", "prop/pom.xml"}) {
			t.Errorf("read in part: %v", manifests)
		}
		if p := got.ReadInPart[0]; p.DeclarationsNotRead != nil || p.Forms[0] != "malformed" {
			t.Errorf("malformed pom: %+v", p)
		}
		if p := got.ReadInPart[1]; p.DeclarationsNotRead == nil || *p.DeclarationsNotRead != 1 || p.Forms[0] != "version_catalog" {
			t.Errorf("catalog: %+v", p)
		}
	})
}

// TestNotReadServerCode checks row FN-S9: servlets and JSP pages are
// counted in files, no manifest is named, a servlet of the tests counts
// only under scope=all, and the listed files are bounded.
func TestNotReadServerCode(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/servlets")); err != nil {
			t.Fatal(err)
		}
		opt := testOptions(root, s)
		read := func(scope string) map[string]any {
			rec := get(t, opt, http.MethodGet, frameworksNotReadPath+"?scope="+scope, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", scope, rec.Code, rec.Body.String())
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			return body["frameworks_not_read"].(map[string]any)
		}
		indexRoot(t, root, w)
		golden.Check(t, "testdata/servlets-not-read.golden.json", map[string]any{"production": read("production"), "all": read("all")})
		for i := 0; i < maxNotReadFiles+5; i++ {
			if err := os.WriteFile(filepath.Join(root, "mapped/src/main/webapp", fmt.Sprintf("p%02d.jsp", i)), []byte("<p></p>\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		indexRoot(t, root, w)
		jsp := read("production")["frameworks"].([]any)[0].(map[string]any)
		if n := len(jsp["files"].([]any)); n != maxNotReadFiles || jsp["file_count"] != float64(maxNotReadFiles+7) {
			t.Errorf("%d files listed of %v", n, jsp["file_count"])
		}
	})
}
