package typescript_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

const (
	callersDoc     = "../../../docs/lang/callers.md"
	callersFixture = "../../../testdata/fixtures/ts-callers"
)

var callerRowID = regexp.MustCompile(`(?m)^\|\s*((?:CW|NX)-[0-9U]+)\s*\|`)

// indexCallers indexes the fixture as the application does and returns its
// calls edges, its unresolved sites and the calls it does not read, by file.
func indexCallers(t *testing.T) callersGolden {
	t.Helper()
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	var stream bytes.Buffer
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-12-30T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
	if _, err := index.Emit(ctx, callersFixture, s, &stream, opt); err != nil {
		t.Fatal(err)
	}
	out := callersGolden{NotRead: map[string]any{}, Unresolved: map[string]any{}}
	for _, line := range bytes.Split(stream.Bytes(), []byte("\n")) {
		var e contract.Edge
		if json.Unmarshal(line, &e) == nil && e.Type == "edge" && e.Kind == "calls" {
			for _, v := range e.Evidence {
				out.Calls = append(out.Calls, callerSite{File: v.File, Span: v.Span, Source: e.Source, Target: e.Target})
			}
			continue
		}
		var n contract.Node
		if json.Unmarshal(line, &n) == nil && n.Type == "node" && n.Kind == "file" {
			if v, ok := n.Attributes["calls_not_read"]; ok {
				out.NotRead[n.File] = v
			}
			if v, _ := n.Attributes["unresolved_unknown_call_sites"].([]any); len(v) > 0 {
				out.Unresolved[n.File] = v
			}
		}
	}
	slices.SortFunc(out.Calls, func(a, b callerSite) int {
		return strings.Compare(a.key()+a.Source, b.key()+b.Source)
	})
	return out
}

type callersGolden struct {
	Calls      []callerSite   `json:"calls"`
	Unresolved map[string]any `json:"unresolved"`
	NotRead    map[string]any `json:"not_read"`
}

type callerSite struct {
	File   string        `json:"file"`
	Span   contract.Span `json:"span"`
	Source string        `json:"source"`
	Target string        `json:"target"`
}

func (s callerSite) key() string {
	data, _ := json.Marshal([]any{s.File, 10000 + s.Span.StartLine, 10000 + s.Span.StartColumn, s.Span.EndLine, s.Span.EndColumn})
	return string(data)
}

// TestCallerContract keeps rows CW and NX of docs/lang/callers.md 1:1 with
// CallerRows and with the branches that report them: the fixture reaches
// every row, and its records are those of the golden file.
func TestCallerContract(t *testing.T) {
	doc, err := os.ReadFile(callersDoc)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range callerRowID.FindAllStringSubmatch(strings.ReplaceAll(string(doc), "\r\n", "\n"), -1) {
		ids = append(ids, m[1])
	}
	if !slices.Equal(ids, typescript.CallerRows) {
		t.Errorf("document rows %v, CallerRows %v", ids, typescript.CallerRows)
	}
	var mu sync.Mutex
	reached := map[string]bool{}
	typescript.SetCallerTagHook(func(row string) {
		mu.Lock()
		defer mu.Unlock()
		reached[row] = true
	})
	defer typescript.SetCallerTagHook(nil)
	golden.Check(t, callersFixture+".golden.json", indexCallers(t))
	for _, row := range typescript.CallerRows {
		if !reached[row] {
			t.Errorf("row %s: no fixture case reaches it", row)
		}
		delete(reached, row)
	}
	for row := range reached {
		t.Errorf("a branch reports %s, which is not a contract row", row)
	}
}

// TestCallerOracle compares every calls edge of the fixture with the
// declaration the TypeScript compiler resolves the callee to, and lists the
// calls of a declared function, method or class that have no edge. It needs
// Node and GRAPHVEIN_TS_ORACLE_DIR, a directory whose node_modules holds
// typescript 6.0.3.
func TestCallerOracle(t *testing.T) {
	dir := os.Getenv("GRAPHVEIN_TS_ORACLE_DIR")
	if dir == "" {
		t.Skip("GRAPHVEIN_TS_ORACLE_DIR is not set")
	}
	root, err := filepath.Abs(callersFixture)
	if err != nil {
		t.Fatal(err)
	}
	script, err := filepath.Abs("../../../scripts/oracle/ts_callers/oracle.cjs")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", script, dir, root)
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var truth []callerSite
	if err := json.Unmarshal(data, &truth); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for _, s := range truth {
		want[s.key()] = s.Target
	}
	compared := 0
	claimed := map[string]bool{}
	for _, c := range indexCallers(t).Calls {
		claimed[c.key()] = true
		if got := want[c.key()]; got != c.Target {
			t.Errorf("%s:%d: claims %s, the compiler says %q", c.File, c.Span.StartLine, c.Target, got)
		}
		compared++
	}
	var missing []string
	for _, s := range truth {
		if !claimed[s.key()] {
			missing = append(missing, s.File+":"+string(rune('0'+s.Span.StartLine/10))+string(rune('0'+s.Span.StartLine%10))+" "+s.Target)
		}
	}
	slices.Sort(missing)
	t.Logf("%d claims compared", compared)
	if got, want := strings.Join(missing, "\n"), strings.Join(callersNotClaimed, "\n"); got != want {
		t.Errorf("not claimed:\n%s\nwant:\n%s", got, want)
	}
}

// callersNotClaimed are the calls of the fixture that the compiler resolves
// and the rows refuse, each one named in the fixture.
var callersNotClaimed = []string{
	"src/classes.ts:23 function:src/helpers.ts#helper", // a function in a default value
	"src/classes.ts:46 function:src/helpers.ts#helper", // a class without a name
	"src/classes.ts:49 function:src/helpers.ts#helper", // a namespace
	"src/classes.ts:52 function:src/helpers.ts#helper", // an enum
	"src/created.ts:38 class:src/created.ts#Written",
	"src/private.js:07 method:src/private.js#Store.shown",
}
