package sqlalchemy

import (
	"github.com/graphvein/graphvein/internal/extract/models"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// ColumnReader is the shared Column(...) and type reader for other
// SQLAlchemy-shaped sources (the Alembic front end's create_table and
// add_column operations, rows AL-O1/AL-O3): one sqlalchemy.Column call
// read exactly as SC-1 reads a Core table's column (rows SA-C2..SA-C6,
// T1, T1b), resolved through the same module resolver and pinned to one
// SQLAlchemy major.
type ColumnReader struct {
	l *linker
	g *group
}

// NewColumnReader returns a reader over the repository's Python facts;
// major is the pinned SQLAlchemy major ("2.0", "2.1", or "" when not
// pinned: the cells that differ by major stay unknown).
func NewColumnReader(in Input, major string) *ColumnReader {
	l := &linker{in: in, strict: true, steps: &models.Steps{}, classes: map[classKey]*classRec{}, info: map[classKey]*cinfo{},
		groups: map[string]*group{}, notDB: map[string]bool{}, read: map[string]bool{}, built: map[classKey]*decision{}, coreBindings: map[string]*table{}}
	return &ColumnReader{l: l, g: &group{key: "reader", major: major}}
}

// Column reads one call in file at scope. It returns the kit's column
// record (name, per-dialect type facts, nullability, primary key, index,
// unique, defaults, foreign keys by string target, each with its claim
// row) and "", or nil and why the call is not read: not a Column call,
// no literal name, or a form the rows refuse (the column is D). Foreign
// keys naming column objects are left unknown (ForeignKeysUnknown).
func (r *ColumnReader) Column(file string, scope int, call facts.PythonModelExpr) (*models.Column, string) {
	l := r.l
	if call.Kind != "call" || l.canon(file, scope, &call) != "sqlalchemy.Column" {
		return nil, "not a sqlalchemy.Column call"
	}
	c := newColumn("", file, 0)
	c.nameRow = "SC-1"
	prev := l.scanning
	l.scanning = r.g
	l.readColumnCall(c, r.g, at{file, scope}, &call, nil, at{}, false)
	l.scanning = prev
	switch {
	case c.unknown:
		return nil, c.reasons[len(c.reasons)-1].Reason
	case c.name == "":
		return nil, "a Column without a literal name"
	}
	if len(c.objFKs) > 0 {
		c.fkUnknown = true
	}
	c.attr = c.name
	t := &table{g: r.g, consComplete: true, colsComplete: true}
	rc := c.record(t, map[string]map[string]bool{"unique": {}, "index": {}})
	return rc, ""
}
