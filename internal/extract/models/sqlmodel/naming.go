package sqlmodel

import (
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/testscope"
)

// conventionWritten reports whether a production Python file of the
// repository sets or changes SQLModel.metadata's naming_convention after
// it is made (T101 review finding F19; langflow's Alembic env.py assigns
// `target_metadata.naming_convention` with `target_metadata =
// SQLModel.metadata`). SQLAlchemy then applies the convention to the
// constraints and indexes, so a name written without conv(...) may not
// be the database's: TA1-TA3 leave such names unknown. A write whose
// receiver is proven to be another metadata (a module-level MetaData()
// binding, the metadata of an external class outside sqlmodel) does not
// count; one that does not resolve does. Test files are not read.
func (l *linker) conventionWritten() bool {
	files := make([]string, 0, len(l.in.Sources))
	for f := range l.in.Sources {
		if strings.HasSuffix(f, ".py") && testscope.Classify(f, l.in.Tests) != testscope.Test {
			files = append(files, f)
		}
	}
	sort.Strings(files)
	for _, f := range files {
		for _, w := range python.NamingConventionWrites(l.in.Sources[f]) {
			if l.conventionReaches(f, w.Receiver, 0) {
				return true
			}
		}
	}
	return false
}

func (l *linker) conventionReaches(file, recv string, depth int) bool {
	if recv == "" || l.in.Python[file].Python == nil {
		return true
	}
	r := l.resolve(file, 0, recv)
	if callee, bfile, ok := l.callBinding(r); ok {
		return l.resolve(bfile, 0, callee).canonical != "sqlalchemy.MetaData"
	}
	if r.canonical != "" {
		return strings.HasPrefix(r.canonical, "sqlmodel.")
	}
	if head, ok := strings.CutSuffix(recv, ".metadata"); ok {
		if c := l.resolve(file, 0, head).canonical; c != "" {
			return strings.HasPrefix(c, "sqlmodel.")
		}
		return true
	}
	b := r.binding
	if depth == 0 && b.File != "" && !b.External && b.Syntax.Import == nil && b.Syntax.Count == 1 && b.Scope == 0 &&
		(b.Syntax.Value.Kind == "attribute" || b.Syntax.Value.Kind == "identifier") {
		if text := dottedAt(l.in.Sources[b.File], b.Syntax.Value.Offset); text != "" {
			return l.conventionReaches(b.File, text, 1)
		}
	}
	return true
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
