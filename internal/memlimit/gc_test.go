package memlimit

import (
	"io"
	"log/slog"
	"reflect"
	"sync"
	"testing"
)

func envOf(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

func TestIndexGCTarget(t *testing.T) {
	cases := []struct {
		name   string
		env    map[string]string
		set    bool
		source string
	}{
		{"nothing set", nil, true, GCSourceIndex},
		{"empty values are unset", map[string]string{"GOGC": "", "GOMEMLIMIT": ""}, true, GCSourceIndex},
		{"GOGC wins", map[string]string{"GOGC": "200"}, false, GCSourceGOGC},
		{"GOGC off wins", map[string]string{"GOGC": "off"}, false, GCSourceGOGC},
		{"GOGC equal to the default wins", map[string]string{"GOGC": "100"}, false, GCSourceGOGC},
		{"GOMEMLIMIT wins", map[string]string{"GOMEMLIMIT": "6GiB"}, false, GCSourceGOMEMLIMIT},
		{"GOMEMLIMIT off wins", map[string]string{"GOMEMLIMIT": "off"}, false, GCSourceGOMEMLIMIT},
		{"both set: GOGC named", map[string]string{"GOGC": "80", "GOMEMLIMIT": "6GiB"}, false, GCSourceGOGC},
		{"unrelated variables ignored", map[string]string{"GODEBUG": "gctrace=1"}, true, GCSourceIndex},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			set, source := IndexGCTarget(envOf(c.env))
			if set != c.set || source != c.source {
				t.Fatalf("IndexGCTarget = (%v, %q), want (%v, %q)", set, source, c.set, c.source)
			}
		})
	}
}

func TestIndexGCPercentRange(t *testing.T) {
	// ADR 0094 revision 1 chooses between 25 and 100, below the runtime
	// default; a first index never uses a higher target than a re-index.
	for _, p := range []int{IndexGCPercent, FirstIndexGCPercent} {
		if p < 25 || p >= 100 {
			t.Fatalf("GC target %d, want 25..99", p)
		}
	}
	if FirstIndexGCPercent > IndexGCPercent {
		t.Fatalf("FirstIndexGCPercent %d above IndexGCPercent %d", FirstIndexGCPercent, IndexGCPercent)
	}
}

func TestFirstIndex(t *testing.T) {
	cases := []struct {
		files, scanned int
		want           bool
	}{
		{0, 0, false},
		{0, 10233, false},    // unchanged re-index
		{1, 10233, false},    // one changed file
		{5116, 10233, false}, // just under half
		{5117, 10233, true},  // half, rounded up
		{7339, 10233, true},  // langflow, first index
		{2187, 2436, true},   // opencollective-api, first index
		{1, 1, true},         // a one-file repository
		{1, 2, true},         // exactly half
	}
	for _, c := range cases {
		if got := FirstIndex(c.files, c.scanned); got != c.want {
			t.Errorf("FirstIndex(%d, %d) = %v, want %v", c.files, c.scanned, got, c.want)
		}
	}
}

// fakeGC records the targets set and returns the previous one, as
// debug.SetGCPercent does.
type fakeGC struct {
	mu      sync.Mutex
	current int
	calls   []int
}

func (f *fakeGC) set(p int) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	prev := f.current
	f.current = p
	f.calls = append(f.calls, p)
	return prev
}

func (f *fakeGC) expect(t *testing.T, step string, current int, calls ...int) {
	t.Helper()
	if calls == nil {
		calls = []int{}
	}
	got := append([]int{}, f.calls...)
	if f.current != current || !reflect.DeepEqual(got, calls) {
		t.Fatalf("%s: current %d calls %v, want %d calls %v", step, f.current, got, current, calls)
	}
}

func TestBeginIndexRun(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("first index: lower target to the end, then restored", func(t *testing.T) {
		f := &fakeGC{current: 100}
		g := &gcState{set: f.set}
		r := g.begin(logger, envOf(nil))
		f.expect(t, "start", IndexGCPercent, IndexGCPercent)
		r.Parsing(7339, 10233)
		f.expect(t, "parsing", FirstIndexGCPercent, IndexGCPercent, FirstIndexGCPercent)
		r.Parsing(7339, 10233) // repeated reports change nothing
		r.Parsing(0, 10233)    // nor do reports that would raise it
		f.expect(t, "reports", FirstIndexGCPercent, IndexGCPercent, FirstIndexGCPercent)
		r.End()
		r.End() // a second call is harmless
		f.expect(t, "end", 100, IndexGCPercent, FirstIndexGCPercent, 100)
	})

	t.Run("re-index keeps the re-index target", func(t *testing.T) {
		for _, files := range []int{0, 12, 5116} {
			f := &fakeGC{current: 100}
			g := &gcState{set: f.set}
			r := g.begin(logger, envOf(nil))
			r.Parsing(files, 10233)
			r.End()
			f.expect(t, "end", 100, IndexGCPercent, 100)
		}
	})

	t.Run("environment wins: nothing set", func(t *testing.T) {
		for _, env := range []map[string]string{{"GOGC": "200"}, {"GOMEMLIMIT": "4GiB"}, {"GOGC": "off", "GOMEMLIMIT": "off"}} {
			f := &fakeGC{current: 200}
			g := &gcState{set: f.set}
			r := g.begin(logger, envOf(env))
			if r != nil {
				t.Fatalf("env %v: got a claim", env)
			}
			r.Parsing(10, 10) // nil claims do nothing
			r.End()
			f.expect(t, "env", 200)
		}
	})

	t.Run("overlapping runs: lowest target applies, restored after the last", func(t *testing.T) {
		f := &fakeGC{current: 100}
		g := &gcState{set: f.set}
		a := g.begin(logger, envOf(nil))
		b := g.begin(logger, envOf(nil))
		a.Parsing(10, 10)
		b.Parsing(0, 10)
		f.expect(t, "a first index", FirstIndexGCPercent, IndexGCPercent, FirstIndexGCPercent)
		a.End()
		f.expect(t, "a ended", IndexGCPercent, IndexGCPercent, FirstIndexGCPercent, IndexGCPercent)
		a.End() // a repeated end does not end the other run
		f.expect(t, "a ended twice", IndexGCPercent, IndexGCPercent, FirstIndexGCPercent, IndexGCPercent)
		b.End()
		f.expect(t, "both ended", 100, IndexGCPercent, FirstIndexGCPercent, IndexGCPercent, 100)
		// A later run starts from the restored target again.
		c := g.begin(logger, envOf(nil))
		c.End()
		f.expect(t, "later run", 100, IndexGCPercent, FirstIndexGCPercent, IndexGCPercent, 100, IndexGCPercent, 100)
	})
}
