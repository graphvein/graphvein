package sqlmodel

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestNamingConventionWrite checks the F19 rule (T101 review): a naming
// convention assigned to SQLModel.metadata after it is made, here through
// an Alembic env.py alias, leaves the written constraint and index names
// unknown; conv(...) names and a write to another MetaData do not change.
func TestNamingConventionWrite(t *testing.T) {
	model := header + "from sqlalchemy import CheckConstraint, Index, UniqueConstraint\nfrom sqlalchemy.sql.elements import conv\n" +
		"class Item(SQLModel, table=True):\n" +
		"    __table_args__ = (UniqueConstraint(\"a\", name=\"uq_written\"), Index(\"ix_written\", \"b\"), CheckConstraint(\"a > 0\", name=conv(\"ck_final\")))\n" +
		"    id: int = Field(primary_key=True)\n    a: int\n    b: int\n"
	names := func(sources map[string]string) string {
		nodes, _, _ := linkSources(t, sources)
		item, ok := nodeByID(nodes, "table:m.py#Item")
		if !ok {
			t.Fatalf("no table: %v", nodes)
		}
		b, _ := json.Marshal([]any{item.Attributes["unique_constraints"], item.Attributes["indexes"], item.Attributes["check_constraints"]})
		return string(b)
	}
	plain := names(map[string]string{"m.py": model})
	if !strings.Contains(plain, `"uq_written"`) || !strings.Contains(plain, `"ix_written"`) {
		t.Fatalf("written names not claimed without a convention: %s", plain)
	}
	env := "from sqlmodel import SQLModel\nNAMING = {\"uq\": \"uq_%(table_name)s_%(constraint_name)s\"}\n" +
		"target_metadata = SQLModel.metadata\ntarget_metadata.naming_convention = NAMING\n"
	written := names(map[string]string{"m.py": model, "alembic/env.py": env})
	if strings.Contains(written, `"uq_written"`) || strings.Contains(written, `"ix_written"`) || !strings.Contains(written, `"ck_final"`) {
		t.Fatalf("names under a convention assigned in env.py: %s", written)
	}
	other := "import sqlalchemy as sa\nmeta = sa.MetaData()\nmeta.naming_convention = {}\n"
	if got := names(map[string]string{"m.py": model, "other.py": other}); got != plain {
		t.Fatalf("a convention on another MetaData changed the names: %s", got)
	}
}
