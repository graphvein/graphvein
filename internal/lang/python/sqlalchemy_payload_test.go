package python

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

const sqlalchemyFixture = "../../../testdata/fixtures/sqlalchemy-models"

// TestSQLAlchemyPayloadFixture checks the model payload version 3 of the
// SQLAlchemy fixture (ADR 0110): declarative classes captured with their
// members under G3's widening, Core Table calls with reduced arguments (G4),
// declared_attr returns and if conditions. The golden lives beside the
// fixture so that indexing the fixture does not see it.
func TestSQLAlchemyPayloadFixture(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join(sqlalchemyFixture, "*.py"))
	if err != nil || len(paths) == 0 {
		t.Fatal("no fixture modules", err)
	}
	sources := map[string]string{}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		sources[filepath.Base(p)] = string(data)
	}
	files, _ := syntaxFiles(t, sources)
	payload := map[string]*facts.PythonModels{}
	for file, f := range files {
		if f.Python == nil || !f.Python.ModelsValid() {
			t.Fatalf("%s: invalid model payload", file)
		}
		payload[file] = f.Python.Models
		for _, c := range f.Python.Models.Classes {
			// Every class of the fixture is a model class, a base, a mixin
			// or (f2's enum.Enum subclasses) a header-only class.
			if enum := len(c.Bases) == 1 && c.Bases[0].Name == "enum.Enum"; c.MembersCaptured == enum {
				t.Errorf("%s: class %s: members captured %v", file, c.Name, c.MembersCaptured)
			}
		}
	}
	golden.Check(t, sqlalchemyFixture+".payload.golden.json", payload)
}
