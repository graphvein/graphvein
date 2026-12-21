package sqlalchemy

import (
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file holds SA-K1's run-time naming convention form (T101 review
// finding F19): a statement that sets or changes `<metadata>.
// naming_convention` after `MetaData()` (an assignment, a subscript, a
// method call such as `.update(...)`, or setattr), in any production
// Python file of the repository (an Alembic env.py included), makes the
// constraint and index names of the metadata it reaches unknown, as
// `MetaData(naming_convention=...)` does: SQLAlchemy applies the
// convention when the constraints are attached or created, so a written
// name may not be the database's. A write whose receiver does not resolve
// to one metadata reaches every group. Writes in test files are not read
// (they change the metadata of a test run only).

// namingConventions reads every naming-convention write before the groups
// decide their constraints.
func (l *linker) namingConventions() {
	files := make([]string, 0, len(l.in.Sources))
	for f := range l.in.Sources {
		if strings.HasSuffix(f, ".py") && testscope.Classify(f, l.in.Tests) != testscope.Test {
			files = append(files, f)
		}
	}
	sort.Strings(files)
	for _, f := range files {
		for _, w := range python.NamingConventionWrites(l.in.Sources[f]) {
			l.conventionWrite(f, w.Receiver, 0)
		}
	}
	if l.conventionAll {
		for _, g := range l.order {
			g.namesUnknown = true
		}
	}
}

// conventionWrite marks the metadata a write's receiver names: a
// module-level MetaData() binding (its group, now or when it is made),
// `<declarative base or mapped class>.metadata` or `db.metadata` (that
// class's or instance's group), a module-level name bound once to such a
// dotted name (followed one level); SQLModel.metadata is the SQLModel
// front end's. Anything else reaches every group.
func (l *linker) conventionWrite(file, recv string, depth int) {
	if recv == "" || l.in.Python[file].Python == nil {
		l.conventionAll = true
		return
	}
	r := l.resolveName(file, 0, recv)
	if callee, _, bfile, ok := l.callBinding(r.binding); ok {
		if callee == "sqlalchemy.MetaData" {
			key := "md:" + bfile + "#" + r.binding.Name
			l.conventionKeys[key] = true
			if g := l.groups[key]; g != nil {
				g.namesUnknown = true
			}
			return
		}
		l.conventionAll = true
		return
	}
	if strings.HasPrefix(r.canonical, "sqlmodel.") {
		return
	}
	if head, ok := strings.CutSuffix(recv, ".metadata"); ok {
		if g := l.dbInstance(file, 0, head); g != nil {
			g.namesUnknown = true
			return
		}
		hr := l.resolveName(file, 0, head)
		switch {
		case hr.canonical == "sqlmodel.SQLModel" || hr.canonical == "sqlmodel.main.SQLModel":
			return
		case hr.class != nil:
			if ci := l.classify(*hr.class); ci.g != nil && ci.state != stUnknown && ci.state != stPlain {
				ci.g.namesUnknown = true
				return
			}
		}
		l.conventionAll = true
		return
	}
	b := r.binding
	if depth == 0 && b.File != "" && !b.External && b.Syntax.Import == nil && b.Syntax.Count == 1 && b.Scope == 0 &&
		(b.Syntax.Value.Kind == "attribute" || b.Syntax.Value.Kind == "identifier") {
		if text := dottedAt(l.in.Sources[b.File], b.Syntax.Value.Offset); text != "" {
			l.conventionWrite(b.File, text, 1)
			return
		}
	}
	l.conventionAll = true
}

// dottedAt reads the dotted name that starts at a source offset.
func dottedAt(src []byte, off int) string {
	if off <= 0 || off >= len(src) {
		return ""
	}
	end := off
	for end < len(src) && (isIdent(src[end], end == off) || src[end] == '.' && end > off) {
		end++
	}
	if end < len(src) && (src[end] == '(' || src[end] == '[') {
		return ""
	}
	return strings.TrimSuffix(string(src[off:end]), ".")
}
