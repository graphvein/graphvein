package golang

import (
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestEntryFlowGo checks the control-flow graph of captured bodies
// (GoEntryFunc.Flow; grammar rows GG-56..GG-97): every call of live()
// must be reached from the entry, every call of dead() must not.
// Exits that depend on names (panic, os.Exit) are decided at link time
// and are not part of the graph.
func TestEntryFlowGo(t *testing.T) {
	cases := map[string]string{
		"goto": `goto L
	dead()
L:
	live()`,
		"goto back over a return": `goto R
F:
	live()
	return
	dead()
R:
	live()
	goto F`,
		"return in both branches": `if c {
		return
	} else {
		return
	}
	dead()`,
		"labeled break from a switch": `O:
	for {
		switch {
		default:
			break O
		}
		dead()
	}
	live()`,
		"labeled continue": `O:
	for i := 0; i < 2; i++ {
		for {
			continue O
		}
		dead()
	}
	live()`,
		"loop without condition": `for {
		live()
	}
	dead()`,
		"loop with break": `for {
		break
	}
	live()`,
		"fallthrough": `switch x {
	case 1:
		live()
		fallthrough
	case 2:
		live()
	}
	live()`,
		"switch with a default, every clause returns": `switch x {
	case 1:
		return
	default:
		return
	}
	dead()`,
		"switch without a default": `switch x {
	case 1:
		return
	}
	live()`,
		"select without clauses": `select {}
	dead()`,
		"select, every clause returns": `select {
	case <-ch:
		return
	default:
		return
	}
	dead()`,
		"select with a clause that goes on": `select {
	case <-ch:
	}
	live()`,
		"continue": `for i := 0; i < 2; i++ {
		continue
		dead()
	}
	live()`,
	}
	for name, body := range cases {
		src := "package p\n\nfunc f() {\n\t" + body + "\n}\n"
		f := parseGo(t, "p.go", src)
		if f.Go.Entry == nil || len(f.Go.Entry.Funcs) == 0 {
			t.Fatalf("%s: no record", name)
		}
		rec := f.Go.Entry.Funcs[0]
		reached := make([]bool, len(rec.Flow))
		reached[0] = true
		work := []int{0}
		for len(work) > 0 {
			n := work[len(work)-1]
			work = work[:len(work)-1]
			for _, m := range rec.Flow[n].Next {
				if !reached[m] {
					reached[m] = true
					work = append(work, m)
				}
			}
		}
		lines := strings.Split(src, "\n")
		for _, c := range rec.Calls {
			cl := c.Call.Callee
			if cl == nil || cl.Kind != facts.GoIdentifier || cl.Name != "live" && cl.Name != "dead" {
				continue
			}
			node := -1
			for i, n := range rec.Flow {
				s := n.Span
				if s.StartLine == c.Span.StartLine && s.StartColumn <= c.Span.StartColumn && (s.EndLine > c.Span.StartLine || s.EndColumn > c.Span.StartColumn) {
					node = i
				}
			}
			if node < 0 {
				t.Errorf("%s: no flow node holds %q", name, strings.TrimSpace(lines[c.Span.StartLine-1]))
				continue
			}
			if want := cl.Name == "live"; reached[node] != want {
				t.Errorf("%s: line %d (%s) reached %v, want %v", name, c.Span.StartLine, cl.Name, reached[node], want)
			}
		}
	}
	// Block spans: a name declared in a nested block is in scope only
	// there.
	f := parseGo(t, "p.go", "package p\n\nfunc f() {\n\tif c {\n\t\tx := 1\n\t\t_ = x\n\t}\n}\n")
	rec := f.Go.Entry.Funcs[0]
	if len(rec.BlockSpans) != len(rec.Blocks) {
		t.Fatalf("%d block spans for %d blocks", len(rec.BlockSpans), len(rec.Blocks))
	}
	var kinds []string
	for i, b := range rec.Blocks {
		kinds = append(kinds, b.Kind)
		if rec.BlockSpans[i].StartLine == 0 {
			t.Errorf("block %d (%s) has no span", i, b.Kind)
		}
	}
	if !slices.Equal(kinds, []string{facts.GoBlockBody, facts.GoBlockIf, facts.GoBlockThen}) {
		t.Errorf("blocks %v", kinds)
	}
}
