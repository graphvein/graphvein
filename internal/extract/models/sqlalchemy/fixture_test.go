package sqlalchemy

import (
	"sort"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/models/modeltest"
	"github.com/graphvein/graphvein/internal/golden"
)

// TestSQLAlchemyLinkFixture links the oracle fixture (pinned to 2.0.59)
// and the contract fixture and checks their records, edges and
// diagnostics against the goldens beside them.
func TestSQLAlchemyLinkFixture(t *testing.T) {
	for _, c := range []struct{ dir, golden, pins string }{
		{fixtureDir, fixtureDir + ".link.golden.json", "SQLAlchemy==2.0.59\nFlask-SQLAlchemy==3.1.1\nFlask-Login==0.6.3\nSQLAlchemy-Utils==0.42.1\n"},
		{contractFixture, contractFixture + ".golden.json", ""},
	} {
		src := dirSources(t, c.dir)
		if c.pins != "" {
			src["requirements.txt"] = c.pins
		}
		r := linkSources(t, src)
		modeltest.CheckClaims(t, r.Nodes, claimFacts)
		edges := append([]contract.Edge(nil), r.Edges...)
		sort.Slice(edges, func(i, j int) bool {
			if edges[i].Source != edges[j].Source {
				return edges[i].Source < edges[j].Source
			}
			if edges[i].Kind != edges[j].Kind {
				return edges[i].Kind < edges[j].Kind
			}
			return edges[i].Target < edges[j].Target
		})
		golden.Check(t, c.golden, struct {
			Nodes       []contract.Node
			Edges       []contract.Edge
			Diagnostics []contract.Diagnostic
		}{r.Nodes, edges, r.Diagnostics})
	}
}
