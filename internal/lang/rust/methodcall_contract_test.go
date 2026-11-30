package rust

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

const (
	methodDoc     = "../../../docs/lang/rust-method-calls.md"
	methodFixture = "../../../testdata/fixtures/rust-method-calls"
)

var methodRowID = regexp.MustCompile(`^\|\s*(RM-[A-Z0-9]+)\s*\|`)

// runMethodFixture links a copy of the method-call fixture and returns the
// run and the rows its branches reported.
func runMethodFixture(t *testing.T) (*structureRun, map[string]bool) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(methodFixture)); err != nil {
		t.Fatal(err)
	}
	restoreIgnoreFiles(t, root)
	var mu sync.Mutex
	reached := map[string]bool{}
	methodTagHook = func(row string) {
		mu.Lock()
		defer mu.Unlock()
		reached[row] = true
	}
	defer func() { methodTagHook = nil }()
	return runStructure(t, root), reached
}

// TestRustMethodCallContract keeps the method-call claim contract 1:1: the
// row ids of docs/lang/rust-method-calls.md and methodRows in the same
// order, every row and the default branch D reached by the fixture, no
// branch reporting an id outside the table.
func TestRustMethodCallContract(t *testing.T) {
	data, err := os.ReadFile(methodDoc)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if m := methodRowID.FindStringSubmatch(line); m != nil {
			ids = append(ids, m[1])
		}
	}
	rows := map[string]bool{}
	var code []string
	for _, row := range methodRows {
		rows[row.ID] = true
		if row.ID != "D" {
			code = append(code, row.ID)
		}
	}
	if strings.Join(ids, " ") != strings.Join(code, " ") {
		t.Errorf("document rows %v, methodRows %v", ids, code)
	}
	if !strings.Contains(string(data), "\n## Default branch D\n") {
		t.Error("the document has no \"## Default branch D\" section")
	}
	_, reached := runMethodFixture(t)
	for _, row := range methodRows {
		if !reached[row.ID] {
			t.Errorf("row %s: no fixture case reaches it", row.ID)
		}
	}
	for id := range reached {
		if !rows[id] {
			t.Errorf("a branch reports %s, which is not a contract row", id)
		}
	}
}

// TestRustMethodCallEdges pins the fixture's method-call edges: the calls
// the rows claim, and none of the refused ones.
func TestRustMethodCallEdges(t *testing.T) {
	run, _ := runMethodFixture(t)
	var got []string
	for _, e := range run.edges {
		if e.Kind != "calls" || !strings.HasPrefix(e.Target, "method:") {
			continue
		}
		_, _, from, _ := contract.ParseIdentity(e.Source)
		_, _, to, _ := contract.ParseIdentity(e.Target)
		got = append(got, from+" -> "+to+" @"+e.Evidence[0].File+":"+itoa(e.Evidence[0].Span.StartLine))
	}
	sort.Strings(got)
	if os.Getenv("GRAPHVEIN_METHOD_EDGES_PRINT") != "" {
		t.Log("\n" + strings.Join(got, "\n"))
	}
	want := methodFixtureEdges
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("method call edges:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func itoa(n int) string { return fmt.Sprintf("%04d", n) }

// methodFixtureEdges are the fixture's calls edges to methods: RM-E1/E2
// path calls (Doc.new, Job.new, self.title_len) and the RM-1/RM-2 claims.
// Refused on purpose: shapes.rs owned_area (a by-value trait method),
// blanket.rs run's instrument (an external crate import), refusals.rs
// again, secret, boxed, shadowed, pattern, items, closure_shadow,
// std_name, and the T109 review shapes (review.rs, review_macro.rs,
// review_glob.rs, and T109 Revisions 1 to 4's review_macros.rs, crates app2 to app12 and w8 to w31:
// every call marked D there).
var methodFixtureEdges = []string{
	"Doc.cover_number -> Page.number_ref @app/src/model.rs:0038",
	"Doc.twice -> Doc.title_len @app/src/model.rs:0025",
	"annotated -> Doc.new @app/src/lib.rs:0024",
	"annotated -> Doc.title_len @app/src/lib.rs:0025",
	"bare -> Mu.mu @app2/src/via_macro_use.rs:0012",
	"borrowed_area -> Square.area @app/src/shapes.rs:0037",
	"borrowed_area -> Square.secret @app/src/shapes.rs:0037",
	"chain -> Doc.cover @app/src/lib.rs:0035",
	"chain -> Doc.first_page @app/src/lib.rs:0035",
	"chain -> Doc.new @app/src/lib.rs:0035",
	"chain -> Page.into_number @app/src/lib.rs:0035",
	"chain -> Page.number_ref @app/src/lib.rs:0035",
	"control.autoref -> control.C.c @app2/src/attrs.rs:0136",
	"derive_type.exact -> derive_type.P.p @app2/src/attrs.rs:0034",
	"exact -> L.own @app/src/review_macro.rs:0036",
	"exact -> L.tk @app3/src/lib.rs:0036",
	"exempt_bare -> Mx.mx @app/src/review_macros.rs:0019",
	"exempt_path -> Mx.mx @app/src/review_macros.rs:0027",
	"fields -> Counter.peek @app/src/lib.rs:0040",
	"fields -> Page.number_ref @app/src/lib.rs:0040",
	"first -> Other.u @app11/src/prelude_first.rs:0014",
	"generic -> Page.number_ref @app/src/refusals.rs:0029",
	"kept -> Gg.k4 @app/src/review.rs:0335",
	"kept -> L2.tk2 @app/src/review.rs:0335",
	"kept -> Ra.m @app/src/review.rs:0331",
	"listed_derive -> Sd.sd @app/src/review_macros.rs:0056",
	"literal -> Page.into_number @app/src/lib.rs:0030",
	"local_ctor -> Doc.new @app/src/lib.rs:0017",
	"local_ctor -> Doc.title_len @app/src/lib.rs:0018",
	"m.f -> types.Ra2.m3 @w28/src/lib.rs:0028",
	"macro_use -> P8.p8 @app8/src/plain.rs:0012",
	"other_build_script -> S.s @w23/src/lib.rs:0022",
	"outside -> other.Z.z @app/src/review_glob.rs:0041",
	"params -> Counter.bump @app/src/lib.rs:0010",
	"params -> Doc.title_len @app/src/lib.rs:0012",
	"params -> Page.into_number @app/src/lib.rs:0011",
	"read_scripts -> S.s @w24/src/lib.rs:0014",
	"rm1.exact -> rm1.R.r @app2/src/derives.rs:0017",
	"run -> Job.new @app/src/blanket.rs:0016",
	"several -> Twice.go @app/src/refusals.rs:0060",
	"shadowed -> Doc.new @app/src/refusals.rs:0038",
	"tokio_main -> T1.t @app2/src/fn_attrs.rs:0023",
	"tokio_test -> T1.t @app2/src/fn_attrs.rs:0017",
	"tool.f -> Ra2.m3 @app2/src/rev4_tools.rs:0047",
	"traced -> T1.t @app2/src/fn_attrs.rs:0036",
	"trait_return -> Visit.make @app/src/review.rs:0145",
	"without_build_script -> S.s @w23/src/lib.rs:0028",
	"wrap.Outer.own -> wrap.Inner7.m7 @app/src/review.rs:0293",
}

var reviewedRow = regexp.MustCompile("^\\| `([a-z_]+)` \\| ([0-9., ]+) \\| ((?:`[a-z_]+` ?)+) \\|")

// TestRustReviewedMacrosContract keeps the reviewed external macro table of
// docs/lang/rust-method-calls.md (T109 Revision 1) 1:1 with reviewedMacros:
// crate, versions read and macros.
func TestRustReviewedMacrosContract(t *testing.T) {
	data, err := os.ReadFile(methodDoc)
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if m := reviewedRow.FindStringSubmatch(line); m != nil {
			doc[m[1]] = strings.Join(strings.Split(m[2], ", "), " ") + " | " + strings.ReplaceAll(strings.TrimSpace(m[3]), "`", "")
		}
	}
	code := map[string]string{}
	for c, r := range reviewedMacros {
		code[c] = strings.Join(r.versions, " ") + " | " + strings.Join(r.macros, " ")
	}
	if fmt.Sprint(doc) != fmt.Sprint(code) {
		t.Errorf("document table %v\nreviewedMacros %v", doc, code)
	}
}

var reviewedAttrRow = regexp.MustCompile("^\\| `([a-z_]+)` \\| `([a-z_-]+)` \\| ([0-9., ]+) \\| ((?:`[a-z_]+` ?)+) \\| [^|]+ \\| (yes|no)[^|]* \\|")

// TestRustReviewedAttrsContract keeps the reviewed attribute macro table of
// docs/lang/rust-method-calls.md (T109 Revision 2) 1:1 with reviewedAttrs:
// crate, defining crate, versions read, attributes, output.
func TestRustReviewedAttrsContract(t *testing.T) {
	data, err := os.ReadFile(methodDoc)
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if m := reviewedAttrRow.FindStringSubmatch(line); m != nil {
			doc[m[1]] = strings.ReplaceAll(m[2], "-", "_") + " | " + strings.Join(strings.Split(m[3], ", "), " ") + " | " + strings.ReplaceAll(strings.TrimSpace(m[4]), "`", "") + " | " + fmt.Sprint(m[5] == "yes")
		}
	}
	code := map[string]string{}
	for c, r := range reviewedAttrs {
		code[c] = r.lock + " | " + strings.Join(r.versions, " ") + " | " + strings.Join(r.names, " ") + " | " + fmt.Sprint(r.onlyFn)
	}
	if fmt.Sprint(doc) != fmt.Sprint(code) {
		t.Errorf("document table %v\nreviewedAttrs %v", doc, code)
	}
}

// TestRustMethodCallSubFixture checks the workspace-root rule of T109
// Revisions 5 and 6 on testdata/fixtures/rust-method-calls-sub: indexed
// without `.git`, or with a `.git` file (a submodule, whose superproject's
// workspace may own the package), the call through log's info claims
// nothing; with a `.git` directory (a repository root), the package's own
// lockfile is used and it is claimed.
func TestRustMethodCallSubFixture(t *testing.T) {
	for _, mode := range []string{"none", "file", "dir"} {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../../testdata/fixtures/rust-method-calls-sub")); err != nil {
			t.Fatal(err)
		}
		switch mode {
		case "dir":
			if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
				t.Fatal(err)
			}
		case "file":
			if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: ../.git/modules/sub\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		run := runStructure(t, root)
		claimed := false
		for _, e := range run.edges {
			claimed = claimed || e.Kind == "calls" && e.Target == "method:src/lib.rs#S.s"
		}
		if claimed != (mode == "dir") {
			t.Errorf(".git %s: claimed %v", mode, claimed)
		}
	}
}

// restoreIgnoreFiles renames the fixture's inert `_gitignore` files to
// `.gitignore` in a copy (T109 Revision 6: a cargo configuration the
// ignore rules hide).
func restoreIgnoreFiles(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "_gitignore" {
			return err
		}
		return os.Rename(p, filepath.Join(filepath.Dir(p), ".gitignore"))
	})
	if err != nil {
		t.Fatal(err)
	}
}
