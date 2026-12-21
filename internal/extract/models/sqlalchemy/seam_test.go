package sqlalchemy

import (
	"testing"
)

// TestColumnReader reads the Column calls of a Core table through the
// shared reader, as the Alembic front end will.
func TestColumnReader(t *testing.T) {
	src := map[string]string{"m.py": "import sqlalchemy as sa\nt = sa.Table('t', sa.MetaData(), sa.Column('id', sa.Integer(), primary_key=True), sa.Column('name', sa.String(length=20), nullable=True), sa.Column('owner_id', sa.Integer(), sa.ForeignKey('owner.id', ondelete='CASCADE')), sa.Column(sa.Integer()))\n"}
	files, raw := parseSources(t, src)
	r := NewColumnReader(Input{Python: files, Resolver: newResolver(files, raw), Sources: raw}, "2.1")
	calls := files["m.py"].Python.Models.Tables[0].Call.Args[2:]
	type want struct {
		name, pgType string
		nullable     any
	}
	for i, w := range []want{{"id", "INTEGER", false}, {"name", "VARCHAR(20)", true}, {"owner_id", "INTEGER", true}} {
		c, why := r.Column("m.py", 0, calls[i])
		if c == nil {
			t.Fatalf("%d: %s", i, why)
		}
		if c.Name != w.name || c.ByDialect["postgresql"]["type"] != w.pgType || c.Attributes["nullable"] != w.nullable {
			t.Errorf("%d: %s %v %v", i, c.Name, c.ByDialect["postgresql"]["type"], c.Attributes["nullable"])
		}
	}
	c, _ := r.Column("m.py", 0, calls[2])
	if len(c.ForeignKeys) != 1 || c.ForeignKeys[0].Table != "owner" || c.ForeignKeys[0].OnDelete != "CASCADE" {
		t.Errorf("foreign key %+v", c.ForeignKeys)
	}
	if c, why := r.Column("m.py", 0, calls[3]); c != nil || why == "" {
		t.Errorf("a Column without a name was read")
	}
}

// TestPartialConstraintNotClaimed checks row SA-X1's partial index
// refusal for UniqueConstraint: a <dialect>_where keyword is not claimed
// as a plain unique constraint (the oracle fixture covers Index, which
// SQLAlchemy accepts the keyword on).
func TestPartialConstraintNotClaimed(t *testing.T) {
	src := "from sqlalchemy import Integer, String, UniqueConstraint, text\n" +
		"from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column\n" +
		"class Base(DeclarativeBase):\n    pass\n" +
		"class Live(Base):\n    __tablename__ = \"live\"\n    __table_args__ = (UniqueConstraint(\"email\", sqlite_where=text(\"gone IS NULL\")),)\n" +
		"    id: Mapped[int] = mapped_column(primary_key=True)\n    email: Mapped[str] = mapped_column(String(80))\n"
	r := linkSources(t, map[string]string{"m.py": src, "requirements.txt": "SQLAlchemy==2.0.59\n"})
	for _, n := range r.Nodes {
		if n.Kind != "table" {
			continue
		}
		if u, _ := n.Attributes["unique_constraints"].([]map[string]any); len(u) != 0 || n.Attributes["constraint_set"] != "partial" {
			t.Fatalf("%s: unique %v, constraint_set %v", n.Identity, n.Attributes["unique_constraints"], n.Attributes["constraint_set"])
		}
		return
	}
	t.Fatal("no table")
}
