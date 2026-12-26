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
// review_glob.rs, and T109 Revisions 1 to 4's review_macros.rs, crates app2 to app12 and w8 to w31, T113's app13 and app14, and
// T113 Revision 1's app15 to app17, Revision 2's app16 and app18 and
// Revision 4's app19, Revision 5's app19 `p1.rs` and `p2.rs`, Revision
// 6's app20 and Revision 7's app21 to app23, k7u and k7r: every call marked
// D there).
var methodFixtureEdges = []string{
	"Doc.cover_number -> Page.number_ref @app/src/model.rs:0038",
	"Doc.twice -> Doc.title_len @app/src/model.rs:0025",
	"K6.owned -> K6.k6r @app21/src/k6.rs:0063",
	"K6.same -> K6.k6r @app21/src/k6.rs:0057",
	"annotated -> Doc.new @app/src/lib.rs:0024",
	"annotated -> Doc.title_len @app/src/lib.rs:0025",
	"autoref -> Cli.c1 @app13/src/clean.rs:0006",
	"bare -> Mu.mu @app2/src/via_macro_use.rs:0012",
	"borrowed_area -> Square.area @app/src/shapes.rs:0037",
	"borrowed_area -> Square.secret @app/src/shapes.rs:0037",
	"call -> Inner.go @app16/src/df1.rs:0011",
	"call -> Inner.go @app16/src/g1_direct.rs:0013",
	"call -> Inner.go @app17/src/a.rs:0012",
	"call -> Inner.go @app17/src/g1.rs:0022",
	"call -> Inner.go @app19/src/c3.rs:0011",
	"call -> Inner.go @app19/src/c9.rs:0013",
	"chain -> Doc.cover @app/src/lib.rs:0035",
	"chain -> Doc.first_page @app/src/lib.rs:0035",
	"chain -> Doc.new @app/src/lib.rs:0035",
	"chain -> Page.into_number @app/src/lib.rs:0035",
	"chain -> Page.number_ref @app/src/lib.rs:0035",
	"control -> Foo9.kept @app19/src/r9.rs:0033",
	"control.autoref -> control.C.c @app2/src/attrs.rs:0136",
	"control_clap -> Ra2.m3 @app15/src/user.rs:0020",
	"control_serde -> Ra2.m3 @app15/src/user.rs:0025",
	"d.W7.j7q -> d.W7.j7p @app20/src/j7.rs:0069",
	"derive_type.exact -> derive_type.P.p @app2/src/attrs.rs:0034",
	"e6.control -> e6.Foo.kept @app19/src/p1.rs:0101",
	"exact -> Cli.c1 @app13/src/cli.rs:0078",
	"exact -> Cmd.c3 @app13/src/cli.rs:0078",
	"exact -> Extra.c4 @app13/src/cli.rs:0078",
	"exact -> L.own @app/src/review_macro.rs:0036",
	"exact -> L.tk @app3/src/lib.rs:0036",
	"exact -> Mode.c5 @app13/src/cli.rs:0078",
	"exact -> Old.c6 @app13/src/cli.rs:0078",
	"exempt_bare -> Mx.mx @app/src/review_macros.rs:0019",
	"exempt_path -> Mx.mx @app/src/review_macros.rs:0027",
	"fields -> Counter.peek @app/src/lib.rs:0040",
	"fields -> Page.number_ref @app/src/lib.rs:0040",
	"first -> Other.u @app11/src/prelude_first.rs:0014",
	"g.Q6.j6q2@TrF6 -> g.Q6.j6q1@TrF6 @app20/src/j6.rs:0128",
	"generic -> Page.number_ref @app/src/refusals.rs:0029",
	"kept -> C3.k3m@TrK3 @app21/src/k3.rs:0061",
	"kept -> Gg.k4 @app/src/review.rs:0335",
	"kept -> L2.tk2 @app/src/review.rs:0335",
	"kept -> Ra.m @app/src/review.rs:0331",
	"kept -> S8.k8go @app21/src/k8.rs:0052",
	"kept -> a.P1.k1keep@TrK1k @app21/src/k1.rs:0094",
	"kept -> b.T7.j7n @app20/src/j7.rs:0041",
	"kept -> c.K6.j6k@TrC6 @app20/src/j6.rs:0074",
	"kept_anon -> d.K7.j6k7@TrD6 @app20/src/j6.rs:0095",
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
	"prelude -> P6.default@Default @app20/src/j6.rs:0108",
	"read_scripts -> S.s @w24/src/lib.rs:0014",
	"restricted -> c.U7.j7o @app20/src/j7.rs:0056",
	"right_path -> A.new @app24/src/lib.rs:0113",
	"rm1.exact -> rm1.R.r @app2/src/derives.rs:0017",
	"run -> Job.new @app/src/blanket.rs:0016",
	"same_trait_blanket -> H6.j6h@TrH6 @app20/src/j6.rs:0156",
	"several -> Twice.go @app/src/refusals.rs:0060",
	"shadowed -> Doc.new @app/src/refusals.rs:0038",
	"tests.inside -> tests.Foo11.tested @app19/src/r11.rs:0034",
	"tokio_main -> T1.t @app2/src/fn_attrs.rs:0023",
	"tokio_test -> T1.t @app2/src/fn_attrs.rs:0017",
	"tool.f -> Ra2.m3 @app2/src/rev4_tools.rs:0047",
	"traced -> T1.t @app2/src/fn_attrs.rs:0036",
	"trait_name_exact -> Cli.command @app13/src/cli.rs:0083",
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

var listedDeriveRow = regexp.MustCompile("^\\| `([a-z_]+)` \\| ((?:`[a-z_]+` ?)+) \\| ([0-9., ]+) \\| ([^|]+) \\| ((?:`[a-z_]+` ?)+) \\|")

var listedDeriveItem = regexp.MustCompile("`([A-Za-z]+)` \\(((?:`[a-z_]+` ?)+)\\)")

// TestRustListedDerivesContract keeps the listed derive table of
// docs/lang/rust-method-calls.md (T109 Revision 1, T113) 1:1 with
// listedDerives: defining crate, crates, versions read, derives with their
// helper attributes, and trait method names.
func TestRustListedDerivesContract(t *testing.T) {
	data, err := os.ReadFile(methodDoc)
	if err != nil {
		t.Fatal(err)
	}
	ticks := func(s string) string { return strings.ReplaceAll(strings.TrimSpace(s), "`", "") }
	doc := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		m := listedDeriveRow.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		var ds []string
		for _, d := range listedDeriveItem.FindAllStringSubmatch(m[4], -1) {
			ds = append(ds, d[1]+"("+ticks(d[2])+")")
		}
		sort.Strings(ds)
		doc[m[1]] = ticks(m[2]) + " | " + strings.Join(strings.Split(strings.TrimSpace(m[3]), ", "), " ") + " | " + strings.Join(ds, " ") + " | " + ticks(m[5])
	}
	code := map[string]string{}
	for lock, r := range listedDerives {
		var ds []string
		for d, hs := range r.derives {
			ds = append(ds, d+"("+strings.Join(hs, " ")+")")
		}
		sort.Strings(ds)
		code[lock] = strings.Join(r.crates, " ") + " | " + strings.Join(r.versions, " ") + " | " + strings.Join(ds, " ") + " | " + strings.Join(r.methods, " ")
	}
	if len(doc) != 2 || fmt.Sprint(doc) != fmt.Sprint(code) {
		t.Errorf("document table %v\nlistedDerives %v", doc, code)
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

var configuredRowID = regexp.MustCompile(`^\|\s*(CF-[0-9D]+)\s*\|`)

// TestRustConfiguredContract keeps the rows of the section "Configured
// code" of docs/lang/rust-method-calls.md (T113 Revision 4) 1:1 with
// configuredRows, in order, and checks that the fixture reaches every row
// but CF-D and that no branch reports another id.
func TestRustConfiguredContract(t *testing.T) {
	data, err := os.ReadFile(methodDoc)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if m := configuredRowID.FindStringSubmatch(line); m != nil {
			ids = append(ids, m[1])
		}
	}
	rows := map[string]bool{}
	var code []string
	for _, row := range configuredRows {
		rows[row.ID] = true
		code = append(code, row.ID)
	}
	if strings.Join(ids, " ") != strings.Join(code, " ") {
		t.Errorf("document rows %v, configuredRows %v", ids, code)
	}
	var mu sync.Mutex
	reached := map[string]bool{}
	configuredTagHook = func(row string) {
		mu.Lock()
		defer mu.Unlock()
		reached[row] = true
	}
	defer func() { configuredTagHook = nil }()
	runMethodFixture(t)
	for _, row := range configuredRows {
		if row.ID != "CF-D" && !reached[row.ID] {
			t.Errorf("row %s: no fixture case reaches it", row.ID)
		}
	}
	for id := range reached {
		if !rows[id] {
			t.Errorf("a branch reports %s, which is not a row", id)
		}
	}
}
