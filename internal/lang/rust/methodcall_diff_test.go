package rust

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestRustMethodCallCorpusDiff links each checkout with and without the
// method-call rows (T099) and reports the new calls edges by row; any
// edge the rows remove or change fails. Opt-in, never run by CI:
//
//	GRAPHVEIN_RUST_METHOD_DIFF=dir[:dir]
func TestRustMethodCallCorpusDiff(t *testing.T) {
	dirs := filepath.SplitList(os.Getenv("GRAPHVEIN_RUST_METHOD_DIFF"))
	if len(dirs) == 0 {
		t.Skip("opt-in: set GRAPHVEIN_RUST_METHOD_DIFF")
	}
	key := func(e contract.Edge) string {
		return fmt.Sprint(e.Kind, " ", e.Source, " ", e.Target, " ", e.Evidence)
	}
	for _, dir := range dirs {
		methodCallsOff = true
		start := time.Now()
		before := runStructure(t, dir)
		off := time.Since(start)
		methodCallsOff = false
		var mu sync.Mutex
		rows := map[string]int{}
		lookups := map[string]int{}
		dirs := map[string]int{}
		methodClaimHook = func(file string, span contract.Span, r, target string) {
			mu.Lock()
			defer mu.Unlock()
			rows[r]++
			lookups[strings.Fields(r)[0]]++
			parts := strings.SplitN(file, "/", 3)
			if len(parts) == 3 {
				parts = parts[:2]
			}
			dirs[strings.Fields(r)[0]+" "+strings.Join(parts, "/")]++
		}
		start = time.Now()
		after := runStructure(t, dir)
		on := time.Since(start)
		methodClaimHook = nil
		was := map[string]bool{}
		for _, e := range before.edges {
			was[key(e)] = true
		}
		now := map[string]bool{}
		added := map[string]int{}
		for _, e := range after.edges {
			now[key(e)] = true
			if !was[key(e)] {
				added[e.Kind]++
			}
		}
		// An edge whose source and target a new call shares keeps its
		// evidence and gains the new site's (facts.Finish merges them).
		evidence := map[string]map[string]bool{}
		for _, e := range after.edges {
			k := fmt.Sprint(e.Kind, " ", e.Source, " ", e.Target)
			if evidence[k] == nil {
				evidence[k] = map[string]bool{}
			}
			for _, ev := range e.Evidence {
				evidence[k][fmt.Sprint(ev)] = true
			}
		}
		kept := func(e contract.Edge) bool {
			for _, ev := range e.Evidence {
				if !evidence[fmt.Sprint(e.Kind, " ", e.Source, " ", e.Target)][fmt.Sprint(ev)] {
					return false
				}
			}
			return true
		}
		lost, merged := 0, 0
		for _, e := range before.edges {
			if !now[key(e)] && kept(e) {
				merged++
				continue
			}
			if !now[key(e)] {
				lost++
				if lost <= 10 {
					t.Errorf("%s: edge lost or changed: %s", dir, key(e))
				}
			}
		}
		calls := 0
		for _, e := range before.edges {
			if e.Kind == "calls" {
				calls++
			}
		}
		var rs []string
		for r, n := range rows {
			rs = append(rs, fmt.Sprintf("%6d  %s", n, r))
		}
		for d, n := range dirs {
			rs = append(rs, fmt.Sprintf("%6d  dir %s", n, d))
		}
		sort.Strings(rs)
		t.Logf("%s: calls edges before %d, new edge records %v, claimed sites %v, lost %d, existing edges with added evidence %d; link+extract %s off, %s on\n%s", filepath.Base(dir), calls, added, lookups, lost, merged, off.Round(time.Second), on.Round(time.Second), strings.Join(rs, "\n"))
	}
}
