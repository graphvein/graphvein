package index_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/golden"
)

// TestExpressCommonJSGolden indexes the express-commonjs fixture (T036): a
// router a module exports with CommonJS (`module.exports = router`,
// `module.exports = { router }`, `exports.router = router`) and another
// module mounts with `app.use(p, require("./m"))` composes its paths as
// through an ESM import; every write of the exports object the rows do not
// read, and every require that does not name one module, keeps no path.
func TestExpressCommonJSGolden(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/express-commonjs")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, "../../testdata/fixtures/express-commonjs.golden.json", goRoutesSnapshot(t, snapshot))
}

// TestExpressCommonJSUnscannedGolden indexes the express-commonjs-unscanned
// fixture (T033 review) with its inert names restored (its
// README): a relative require whose earlier candidate in Node's loader
// order exists on disk but was not scanned (ignored by .gitignore or
// .graphveinignore, or a name the scanner always skips) gives no value,
// and the mount's route_mount_unresolved diagnostic names that entry; a
// scanned first candidate still composes.
func TestExpressCommonJSUnscannedGolden(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/express-commonjs-unscanned")); err != nil {
		t.Fatal(err)
	}
	for from, to := range map[string]string{"_graphveinignore": ".graphveinignore", "web/_gitignore": "web/.gitignore", "web/_vendor": "web/vendor"} {
		if err := os.Rename(filepath.Join(root, filepath.FromSlash(from)), filepath.Join(root, filepath.FromSlash(to))); err != nil {
			t.Fatal(err)
		}
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	var mounts []string
	for _, d := range snapshot.Diagnostics {
		if d.Code == "route_mount_unresolved" {
			mounts = append(mounts, d.Message)
		}
	}
	want := []string{
		`require("./routes/u1") (loads web/routes/u1.js, not scanned) at 7:0-7:38`,
		`require("./routes/u2") (loads web/routes/u2.js, not scanned) at 9:0-9:38`,
		`require("./vendor") (loads web/vendor, not scanned) at 12:0-12:35`,
	}
	sort.Strings(mounts)
	if !reflect.DeepEqual(mounts, want) {
		t.Errorf("route_mount_unresolved %q, want %q", mounts, want)
	}
	golden.Check(t, "../../testdata/fixtures/express-commonjs-unscanned.golden.json", goRoutesSnapshot(t, snapshot))
}

// TestExpressCommonJSAliasGolden indexes the express-commonjs-alias fixture
// (rows CJ-U5 and CJ-E5): a router required through a module-alias
// specifier composes as through a relative one, and a module that writes
// `module.exports = router` and then a member onto it gives the router,
// unless the member may replace a property Express reads.
func TestExpressCommonJSAliasGolden(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/express-commonjs-alias")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, "../../testdata/fixtures/express-commonjs-alias.golden.json", goRoutesSnapshot(t, snapshot))
	// Row CJ-U5: a path composed through the alias rests on row MA-3's
	// assumption; one composed through relative requires does not.
	assumed := map[string]bool{"route:web/routes/a1.js#GET%20%2Fx": true, "route:web/routes/a2.js#POST%20%2Fupload": true, "route:web/routes/m1.js#GET%20%2Fy": false}
	for _, n := range snapshot.Nodes {
		want, ok := assumed[n.Identity]
		if !ok {
			continue
		}
		delete(assumed, n.Identity)
		list := routes.PathAssumptions(n.Attributes)
		if want != (len(list) == 1 && reflect.DeepEqual(list[0].Assumptions, []string{"MA-3"}) && reflect.DeepEqual(list[0].AliasRegistrations, []string{"web/app.js"})) || !want && len(list) != 0 {
			t.Errorf("%s: assumptions %+v", n.Identity, list)
		}
	}
	if len(assumed) != 0 {
		t.Errorf("routes missing: %v", assumed)
	}
	if text := routes.PathAssumptionText["MA-3"]; text != "the module-alias registration of the file that registers it runs before this module is loaded" || routes.CapPendingPathConfidence(0.9, []string{"MA-3"}) != 0.3 {
		t.Errorf("MA-3: %q", text)
	}
}

// TestExpressFactoriesGolden indexes the express-factories fixture (T127,
// rows EF-1..EF-5): a router factory's call, awaited or not, is the router
// its body returns; a registration of the body that may not run is
// conditional; one made outside the body on a single call's router keeps
// no path; an async factory called without await and a generator give no
// value.
func TestExpressFactoriesGolden(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/express-factories")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, "../../testdata/fixtures/express-factories.golden.json", goRoutesSnapshot(t, snapshot))
}

// TestExpressOwnFactories indexes the express-own-factories fixture (rows
// CJ-E5, CJ-E6 and EF-1 to EF-5). The expected paths are those Express 4.21.1
// and 5.1.0 answer; the routes without one are mounted in a form that is not
// read, or hold only in a test.
func TestExpressOwnFactories(t *testing.T) {
	const fixture = "../../testdata/fixtures/express-own-factories"
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, fixture+".golden.json", goRoutesSnapshot(t, snapshot))
	want := map[string][]string{
		"by-path/server.js GET /items":            {"/closed/items", "/late/items", "/open/items"},
		"by-path/server.js GET /more":             {"/late/more"},
		"checks/create.js GET /tested":            {},
		"checks/test/one.test.js GET /only-one":   {},
		"checks/test/two.test.js GET /only-two":   {},
		"inline/app.js GET /health":               {"/health"},
		"inline/app.js GET /posts":                {"/api/posts"},
		"login/make.js GET /inside":               {"/inside"},
		"login/open.js GET /private":              {"/private"},
		"login/other.js GET /other":               {"/other"},
		"members/make.js GET /m":                  {"/made/m"},
		"nested/base.js GET /info":                {"/o/info", "/u/info"},
		"nested/base.js GET /up":                  {"/o/up", "/u/up", "/x/up"},
		"nested/server.js GET /extra":             {"/x/extra"},
		"nested/server.js GET /orders":            {"/o/orders"},
		"nested/server.js GET /users":             {"/u/users"},
		"one-app/a.js GET /one-a":                 {"/one-a"},
		"one-app/server.js GET /one":              {"/one"},
		"twice/a.js GET /a":                       {"/a"},
		"twice/b.js GET /b":                       {"/b"},
		"twice/make.js GET /both":                 {"/both"},
		"unread-mount/admin.js DELETE /db":        {},
		"unread-mount/server.js GET /":            {"/"},
		"wrapper/api/app.js GET /health":          {"/ghost/health"},
		"wrapper/api/routes.js DELETE /posts/:id": {"/ghost/v1/posts/{id}"},
		"wrapper/api/routes.js GET /posts/:id":    {"/ghost/v1/posts/{id}"},
		"wrapper/late.js GET /late":               {},
		"wrapper/server.js GET /":                 {"/"},
	}
	states := map[string]string{"by-path/server.js GET /more": "seen", "login/make.js GET /inside": "seen", "login/open.js GET /private": "not_known", "login/other.js GET /other": "not_known"}
	for _, n := range snapshot.Nodes {
		if n.Kind != "route" {
			continue
		}
		name := n.File + " " + n.Name
		paths := []string{}
		for _, p := range n.Attributes["paths"].([]any) {
			paths = append(paths, p.(map[string]any)["template"].(string))
		}
		expected, ok := want[name]
		if !ok || !reflect.DeepEqual(paths, expected) {
			t.Errorf("%s: paths %v, want %v", name, paths, expected)
		}
		delete(want, name)
		check, _ := n.Attributes["login_check"].(map[string]any)
		if name == "by-path/server.js GET /items" {
			// Row LC-53: the login state of each path is its own.
			by := map[string]any{}
			for _, e := range n.Attributes["login_check_by_path"].([]any) {
				p := e.(map[string]any)
				by[p["path"].(string)] = p["check"].(map[string]any)["state"]
			}
			if !reflect.DeepEqual(by, map[string]any{"/closed/items": "seen", "/late/items": "none_seen", "/open/items": "none_seen"}) {
				t.Errorf("%s: login by path %v", name, by)
			}
		}
		if state := states[name]; state != "" && check["state"] != state {
			t.Errorf("%s: login %v, want %s", name, check["state"], state)
		}
	}
	for name := range want {
		t.Errorf("%s: missing", name)
	}
}
