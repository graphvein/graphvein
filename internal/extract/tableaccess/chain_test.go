package tableaccess

import (
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestCallChain reads a long chain in source order, with one allocation: a
// link holds its call, so building the list again for every link grew with
// the square of the chain, once per call of it.
func TestCallChain(t *testing.T) {
	const n = 1000
	receiver := facts.RouteExpr{Kind: "identifier", Name: "m", Offset: 7}
	e := receiver
	for i := range n {
		object := e
		e = facts.RouteExpr{Kind: "call_expression", Offset: 7, Object: &facts.RouteExpr{Kind: "member_expression", Name: string(rune('a' + i%26)), Object: &object}}
	}
	recv, links := callChain(e)
	if recv.Kind != receiver.Kind || recv.Name != receiver.Name || len(links) != n || links[0].name != "a" || links[27].name != "b" || keyOf(e) != (chainKey{7, n}) {
		t.Fatalf("receiver %+v, %d links from %q, key %v", recv, len(links), links[0].name, keyOf(e))
	}
	if got := testing.AllocsPerRun(10, func() { callChain(e) }); got > 1 {
		t.Errorf("%v allocations", got)
	}
}
