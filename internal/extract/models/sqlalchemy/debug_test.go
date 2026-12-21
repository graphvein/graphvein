package sqlalchemy

import (
	"encoding/json"
	"os"
	"testing"
)

func TestDebugFixture(t *testing.T) {
	if os.Getenv("SA_DEBUG") == "" {
		t.Skip()
	}
	src := dirSources(t, fixtureDir)
	src["requirements.txt"] = "SQLAlchemy==2.0.59\nFlask-SQLAlchemy==3.1.1\nFlask-Login==0.6.3\nSQLAlchemy-Utils==0.42.1\n"
	debugPanics = true
	r := linkSources(t, src)
	for _, n := range r.Nodes {
		b, _ := json.Marshal(n.Attributes)
		t.Logf("%s %s %s", n.Kind, n.Identity, b)
	}
	for _, d := range r.Diagnostics {
		t.Logf("DIAG %s %s %s", d.Code, d.File, d.Message)
	}
}
