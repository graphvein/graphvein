package entry

import "testing"

// A graph whose nodes all refer to each other is read once per node and
// question, a finite path graph once for good, and one refusal reaches every
// node that leads to it.
func TestGraphQueryReadsEachNodeOnce(t *testing.T) {
	const n = 40
	reads := 0
	q := newGraphQuery[int, bool]()
	var closed func(k int) bool
	refuse := -1
	closed = func(k int) bool {
		return q.ask(k, true, func(v bool) bool { return !v }, func() bool {
			reads++
			if k == refuse {
				return false
			}
			for i := range n {
				if i != k && !closed(i) {
					return false
				}
			}
			return true
		})
	}
	for k := range n {
		if !closed(k) {
			t.Fatalf("node %d: no refusal is in the graph", k)
		}
	}
	if reads > n*n {
		t.Errorf("%d reads for %d questions about %d nodes", reads, n, n)
	}
	q, refuse, reads = newGraphQuery[int, bool](), n-1, 0
	for k := range n {
		if closed(k) {
			t.Errorf("node %d leads to the refusal", k)
		}
	}
	if reads > n {
		t.Errorf("%d reads, want one per node: a refusal is kept", reads)
	}
}

func TestCommandTreeCounts(t *testing.T) {
	defer OverrideTree(100, nil)()
	// Two objects per level that both hold both of the level below.
	kids := func(o int) []int {
		if o < 2 {
			return nil
		}
		below := o/2*2 - 2
		return []int{below, below + 1}
	}
	tree := newCommandTree(kids)
	var list func(o int)
	list = func(o int) {
		tree.visit(o, func() {
			tree.add()
			for _, k := range kids(o) {
				list(k)
			}
		})
	}
	list(2 * 19) // 20 levels: 2^20 - 1 commands
	if tree.listed < 100 || tree.listed > 140 || tree.listed+tree.missing != 1<<20-1 || tree.more {
		t.Errorf("listed %d, missing %d", tree.listed, tree.missing)
	}
	small := newCommandTree(kids)
	small.visit(3, small.add)
	if got := small.notice("app"); got != "" {
		t.Errorf("a tree listed whole: %q", got)
	}
	if got := groupDigits(1234567); got != "1,234,567" {
		t.Errorf("got %q", got)
	}
}
