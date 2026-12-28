package routes_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

const (
	expressShapeFixture  = "../../../testdata/fixtures/express-shape"
	expressFormsFixture  = "../../../testdata/fixtures/express-forms"
	expressMWFixture     = "../../../testdata/fixtures/express-middleware"
	expressShapeContract = "../../../docs/contract/claims/route-shape-express.md"
)

// expressIndexShapeFixture indexes a copy of the fixture with the given shape
// depth (cold, then a warm replay that must parse nothing and emit the
// same stream) and returns the snapshot and the rows reached.
func expressIndexShapeFixture(t *testing.T, fixture string, depth int) (store.Snapshot, map[string]bool) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	tags := map[string]bool{}
	routes.SetShapeTag(func(row string) {
		mu.Lock()
		tags[row] = true
		mu.Unlock()
	})
	t.Cleanup(func() { routes.SetShapeTag(nil) })
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-11-20T00:00:00Z", ShapeDepth: depth, Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
	var first []byte
	var snapshot store.Snapshot
	for run := 0; run < 2; run++ {
		var stream bytes.Buffer
		summary, err := index.Emit(ctx, root, s, &stream, opt)
		if err != nil {
			t.Fatal(err)
		}
		data := append([]byte(nil), stream.Bytes()...)
		if _, err := ingest.StreamWithWrites(ctx, &stream, s); err != nil {
			t.Fatal(err)
		}
		if run == 1 && (!bytes.Equal(first, data) || summary.Parsed != 0) {
			t.Fatalf("replay parsed %d files or changed the stream", summary.Parsed)
		}
		first = data
		if run == 0 {
			if snapshot, err = s.Dump(ctx, "fixture"); err != nil {
				t.Fatal(err)
			}
		}
	}
	return snapshot, tags
}

type expressShapeRoute struct {
	Identity string `json:"identity"`
	Shape    any    `json:"shape"`
}

type expressShapeGolden struct {
	Routes      []expressShapeRoute `json:"routes"`
	Diagnostics []string            `json:"diagnostics"`
}

func expressShapeView(s store.Snapshot) expressShapeGolden {
	out := expressShapeGolden{Routes: []expressShapeRoute{}, Diagnostics: []string{}}
	for _, n := range s.Nodes {
		if n.Kind == "route" {
			out.Routes = append(out.Routes, expressShapeRoute{n.Identity, storedShape(n)})
		}
	}
	sort.Slice(out.Routes, func(i, j int) bool { return out.Routes[i].Identity < out.Routes[j].Identity })
	for _, d := range s.Diagnostics {
		if strings.HasPrefix(d.Code, "route_shape") {
			out.Diagnostics = append(out.Diagnostics, d.File+" "+d.Code+": "+d.Message)
		}
	}
	sort.Strings(out.Diagnostics)
	return out
}

// shapeLines writes each route's shape as one line: the state of every
// request section with its names, the responses, and the causes for which
// a section may be incomplete.
func shapeLines(t *testing.T, s store.Snapshot) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, n := range s.Nodes {
		if n.Kind != "route" {
			continue
		}
		shape, err := routeshape.FromAttribute(storedShape(n))
		if err != nil {
			t.Fatalf("%s: %v", n.Identity, err)
		}
		var parts []string
		gaps := func(sec routeshape.Section) string {
			var causes []string
			for _, g := range sec.Gaps {
				c := string(g.Cause)
				if len(g.Names) > 0 {
					c += "=" + strings.Join(g.Names, ",")
				}
				causes = append(causes, c)
			}
			return strings.TrimRight(" "+string(sec.State)+" ["+strings.Join(causes, "; ")+"]", " ")
		}
		for _, sec := range []struct {
			name string
			sec  routeshape.ParamSection
		}{{"query", shape.Query}, {"header", shape.Header}, {"cookie", shape.Cookie}} {
			names := ""
			for _, it := range sec.sec.Items {
				names += " " + it.Name
			}
			parts = append(parts, sec.name+gaps(sec.sec.Section)+names)
		}
		body := "body" + gaps(shape.Body.Section)
		for _, it := range shape.Body.Items {
			body += " " + bodyText(it.Schema)
		}
		parts = append(parts, body)
		responses := "responses" + gaps(shape.Responses.Section)
		for _, it := range shape.Responses.Items {
			responses += " " + it.Status
			if it.ContentType != nil {
				responses += " " + *it.ContentType
			}
			responses += " " + bodyText(it.Schema)
			if it.Provenance.Kind != routeshape.ReadInHandler {
				responses += " " + string(it.Provenance.Kind)
			}
			if it.Provenance.Condition != "" {
				responses += " (" + it.Provenance.Condition + ")"
			}
			if len(it.Provenance.Assumes) > 0 {
				responses += fmt.Sprintf(" %v %s", it.Provenance.Confidence, strings.Join(it.Provenance.Assumes, ","))
			}
			if n := len(it.Provenance.Also); n > 0 {
				responses += fmt.Sprintf(" +%d places", n)
			}
			responses += ","
		}
		for _, a := range shape.Assumptions {
			responses += " " + a.ID + ": " + a.Text + ","
		}
		parts = append(parts, strings.TrimSuffix(responses, ","))
		out[n.File+" "+n.QualifiedName] = strings.Join(parts, " | ")
	}
	return out
}

func bodyText(s *routeshape.Schema) string {
	if s == nil {
		return "-"
	}
	if s.Type != routeshape.TypeObject {
		return string(s.Type)
	}
	names := make([]string, len(s.Fields))
	for i, f := range s.Fields {
		names[i] = f.Name
	}
	return "{" + strings.Join(names, ",") + "}"
}

// expressShapeDocRows reads the claim table of the contract document.
func expressShapeDocRows(t *testing.T) []routes.ExpressShapeRow {
	t.Helper()
	data, err := os.ReadFile(expressShapeContract)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "\n## Claim contract\n")
	if start < 0 {
		t.Fatal("no Claim contract section")
	}
	var rows []routes.ExpressShapeRow
	for _, line := range strings.Split(text[start:], "\n") {
		if !strings.HasPrefix(line, "| SH-E") && !strings.HasPrefix(line, "| SH-V1 |") && !strings.HasPrefix(line, "| D |") {
			continue
		}
		cells := strings.Split(line, "|")
		rows = append(rows, routes.ExpressShapeRow{ID: strings.TrimSpace(cells[1]), Title: strings.TrimSpace(cells[2])})
	}
	return rows
}

// TestExpressShapeContract indexes the fixture, checks every route's shape
// against the golden and the model rules, keeps the code table equal to
// the document's, and checks that the fixture reaches every row.
func TestExpressShapeContract(t *testing.T) {
	tags := map[string]bool{}
	for _, fixture := range []string{expressShapeFixture, expressMWFixture} {
		snapshot, reached := expressIndexShapeFixture(t, fixture, routeshape.DefaultDepth)
		for tag := range reached {
			tags[tag] = true
		}
		view := expressShapeView(snapshot)
		golden.Check(t, fixture+".golden.json", view)
		for _, r := range view.Routes {
			if r.Shape == nil {
				t.Errorf("%s: no shape", r.Identity)
				continue
			}
			if _, err := routeshape.FromAttribute(r.Shape); err != nil {
				t.Errorf("%s: %v", r.Identity, err)
			}
		}
	}
	forms := map[string]map[string]string{}
	for _, root := range []string{"main", "patched", "called", "built", "replacer", "onepatched", "tested", "spec"} {
		snapshot, reached := expressIndexShapeFixture(t, expressFormsFixture+"/"+root, routeshape.DefaultDepth)
		for tag := range reached {
			tags[tag] = true
		}
		forms[root] = shapeLines(t, snapshot)
	}
	golden.Check(t, expressFormsFixture+".golden.json", forms)
	if docs := expressShapeDocRows(t); !reflect.DeepEqual(docs, routes.ExpressShapeRows) {
		t.Errorf("code rows %v\ndocument rows %v", routes.ExpressShapeRows, docs)
	}
	known := map[string]bool{}
	for _, r := range routes.ExpressShapeRows {
		known[r.ID] = true
		if !tags[r.ID] {
			t.Errorf("row %s is not reached by the fixture", r.ID)
		}
	}
	for tag := range tags {
		// The security rows (SH-S) share the hook; their own test checks
		// them (TestSecurityShapeFixtureRows).
		if !known[tag] && !strings.HasPrefix(tag, "SH-S") {
			t.Errorf("tag %s names no row", tag)
		}
	}
}

// TestExpressShapeDepth indexes the fixture with depth limits 2 and 10:
// the order chain (three calls) hits the cap at 2 and ends at 10, and the
// eight-call chain hits the cap at both 6 (golden) and 2 but not at 10.
func TestExpressShapeDepth(t *testing.T) {
	caps := func(depth int) map[string]int {
		snapshot, _ := expressIndexShapeFixture(t, expressShapeFixture, depth)
		out := map[string]int{}
		for _, n := range snapshot.Nodes {
			if n.Kind != "route" {
				continue
			}
			s, err := routeshape.FromAttribute(storedShape(n))
			if err != nil {
				t.Fatalf("%s: %v", n.Identity, err)
			}
			if s.Follow.DepthLimit != depth {
				t.Errorf("%s: depth limit %d, want %d", n.Identity, s.Follow.DepthLimit, depth)
			}
			out[n.QualifiedName] = routeshape.Summarize(s).DepthCap
		}
		return out
	}
	low, high := caps(2), caps(routeshape.MaxDepthLimit)
	if low["POST /orders"] == 0 || high["POST /orders"] != 0 {
		t.Errorf("POST /orders depth caps: %d at 2, %d at 10", low["POST /orders"], high["POST /orders"])
	}
	if low["POST /deep"] == 0 || high["POST /deep"] != 0 {
		t.Errorf("POST /deep depth caps: %d at 2, %d at 10", low["POST /deep"], high["POST /deep"])
	}
}

// middlewareLibraryRows reads the library table of the contract document.
func middlewareLibraryRows(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(expressShapeContract)
	if err != nil {
		t.Fatal(err)
	}
	_, text, ok := strings.Cut(string(data), "\n## Library middleware\n")
	if !ok {
		t.Fatal("no Library middleware section")
	}
	text, _, _ = strings.Cut(text, "\n## ")
	var rows []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "| `") {
			rows = append(rows, line)
		}
	}
	return rows
}

// TestMiddlewareLibraries keeps the closed table of library middleware
// equal to the document's, and checks that the fixture mounts every entry.
func TestMiddlewareLibraries(t *testing.T) {
	code := func(list []string) string {
		out := make([]string, len(list))
		for i, s := range list {
			if out[i] = "`" + s + "`"; s == "" {
				out[i] = "the argument"
			}
		}
		return strings.Join(out, ", ")
	}
	libs, err := os.ReadFile(expressMWFixture + "/src/libs.js")
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, m := range routes.MiddlewareLibraries {
		var notes []string
		if m.Note != "" {
			notes = append(notes, m.Note)
		}
		if m.StatusOption != "" {
			notes = append(notes, "the option `"+m.StatusOption+"` replaces the status")
		}
		if m.Express4 {
			notes = append(notes, "Express 4 only")
		}
		rows = append(rows, "| `"+m.Module+"` | `"+m.Export+"` | "+m.Audited+" | "+m.Effect+" | "+strings.Join(m.Statuses, ", ")+" | "+strings.Join(m.Reads, ", ")+" | "+code(m.Options)+" | "+code(m.Refuse)+" | "+strings.Join(notes, "; ")+" |")
		if !strings.Contains(string(libs), "'"+m.Module+"'") && m.Module != "express" {
			t.Errorf("the fixture does not use %s", m.Module)
		}
	}
	if docs := middlewareLibraryRows(t); !reflect.DeepEqual(docs, rows) {
		for i := 0; i < len(docs) || i < len(rows); i++ {
			var d, c string
			if i < len(docs) {
				d = docs[i]
			}
			if i < len(rows) {
				c = rows[i]
			}
			if d != c {
				t.Errorf("row %d\ndocument %s\ncode     %s", i, d, c)
			}
		}
	}
}
