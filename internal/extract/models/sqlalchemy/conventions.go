package sqlalchemy

import (
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file reads the naming conventions a metadata may carry, for the
// Alembic front end (docs/extract/schema-alembic.md, "Constraint names"):
// Alembic builds every operation's constraints on a metadata with the
// naming convention of env.py's target_metadata, and SQLAlchemy rewrites a
// written name when the convention's template for its kind names
// %(constraint_name)s. The rules that find a metadata's convention are
// SA-K1's (naming.go); here its text is read as well.

// ConventionReader reads the naming conventions of the repository's
// metadata objects.
type ConventionReader struct {
	l *linker
	// writes are the naming_convention writes of the production files, each
	// with the metadata it reaches ("" for one that does not resolve, which
	// may be any).
	writes []conventionSite
}

type conventionSite struct {
	key       string
	templates map[string]string
	read      bool
}

// NewConventionReader returns a reader over the repository's Python facts.
func NewConventionReader(in Input) *ConventionReader {
	r := &ConventionReader{l: NewColumnReader(in, "").l}
	r.l.conventionKeys = map[string]bool{}
	files := make([]string, 0, len(in.Sources))
	for f := range in.Sources {
		if strings.HasSuffix(f, ".py") {
			files = append(files, f)
		}
	}
	sort.Strings(files)
	for _, f := range files {
		r.l.addClasses(f)
	}
	for _, f := range files {
		if testscope.Classify(f, in.Tests) == testscope.Test {
			continue
		}
		for _, w := range python.NamingConventionWrites(in.Sources[f]) {
			site := conventionSite{}
			if m, ok := r.metadata(f, w.Receiver, 0); ok {
				site.key = m.key
			}
			site.templates, site.read = r.written(f, w)
			r.writes = append(r.writes, site)
		}
	}
	return r
}

// Templates lists the naming conventions the metadata a dotted name refers
// to in file (at module scope) may carry: the constructor's and every
// write's that may reach it, each kind -> template. ok is false when the
// name does not resolve to one metadata or a convention is not a literal.
func (r *ConventionReader) Templates(file, dotted string) (out []map[string]string, ok bool) {
	m, ok := r.metadata(file, dotted, 0)
	if !ok {
		return nil, false
	}
	if m.convention != "" {
		t, ok := r.dict(m.file, m.convention)
		if !ok {
			return nil, false
		}
		out = append(out, t)
	}
	for _, w := range r.writes {
		if w.key != "" && w.key != m.key {
			continue
		}
		if !w.read {
			return nil, false
		}
		out = append(out, w.templates)
	}
	return out, true
}

// metadataRef is one metadata object: its key, and the text and file of its
// constructor's naming_convention=.
type metadataRef struct {
	key, convention, file string
}

// metadata resolves a dotted name to a metadata: a module-level MetaData()
// binding, the metadata of a declarative base or mapped class, of a
// Flask-SQLAlchemy instance or of SQLModel, or a name bound once to one of
// them.
func (r *ConventionReader) metadata(file, dotted string, depth int) (metadataRef, bool) {
	l := r.l
	if dotted == "" || depth > 3 || l.in.Python[file].Python == nil {
		return metadataRef{}, false
	}
	ref := l.resolveName(file, 0, dotted)
	if callee, call, bfile, ok := l.callBinding(ref.binding); ok {
		if callee != "sqlalchemy.MetaData" || call.splat || call.positional > 2 {
			return metadataRef{}, false
		}
		return metadataRef{key: "md:" + bfile + "#" + ref.binding.Name, convention: call.values["naming_convention"], file: bfile}, true
	}
	if ref.canonical == "sqlmodel.SQLModel.metadata" || ref.canonical == "sqlmodel.main.SQLModel.metadata" {
		return metadataRef{key: "sqlmodel"}, true
	}
	if head, ok := strings.CutSuffix(dotted, ".metadata"); ok {
		if g := l.dbInstance(file, 0, head); g != nil {
			return metadataOf(g)
		}
		hr := l.resolveName(file, 0, head)
		switch {
		case hr.canonical == "sqlmodel.SQLModel" || hr.canonical == "sqlmodel.main.SQLModel":
			return metadataRef{key: "sqlmodel"}, true
		case hr.class != nil:
			ci := l.classify(*hr.class)
			if ci.g == nil || ci.state != stRoot && ci.state != stAbstract && ci.state != stMapped || ci.state != stRoot && r.ownMetadata(*hr.class, 0) {
				return metadataRef{}, false
			}
			return metadataOf(ci.g)
		}
		if callee, call, bfile, ok := l.callBinding(hr.binding); ok && declarativeBaseCallee(callee) {
			// Base = declarative_base(): the group a subclass would join.
			return metadataOf(l.declarativeBase(hr.binding, bfile, call))
		}
		return metadataRef{}, false
	}
	b := ref.binding
	if b.File != "" && !b.External && b.Syntax.Import == nil && b.Syntax.Count == 1 && b.Syntax.Stable && b.Scope == 0 &&
		(b.Syntax.Value.Kind == "attribute" || b.Syntax.Value.Kind == "identifier") {
		return r.metadata(b.File, dottedAt(l.in.Sources[b.File], b.Syntax.Value.Offset), depth+1)
	}
	return metadataRef{}, false
}

// metadataOf is the metadata of a declarative group; a group SA-K1
// refuses may use another one.
func metadataOf(g *group) (metadataRef, bool) {
	if g.refusedWhy != "" {
		return metadataRef{}, false
	}
	key := g.metadata
	if key == "" {
		key = g.key
	}
	return metadataRef{key: key, convention: g.convention, file: g.conventionFile}, true
}

// ownMetadata reports a class (or a repository base below the declarative
// base) that binds metadata itself.
func (r *ConventionReader) ownMetadata(k classKey, depth int) bool {
	cr := r.l.classes[k]
	if cr == nil || depth > 30 {
		return true
	}
	if r.l.classify(k).state == stRoot {
		return false
	}
	for _, m := range cr.rec.Members {
		if m.Name == "metadata" {
			return true
		}
	}
	for _, b := range cr.rec.Bases {
		if br := r.l.baseOf(cr, b); br.kind == bkRepo && r.l.classify(br.key).g != nil && r.ownMetadata(br.key, depth+1) {
			return true
		}
	}
	return false
}

// written reads the convention a write assigns: a plain assignment of a
// literal dict, None or a module dict constant.
func (r *ConventionReader) written(file string, w python.NamingConventionWrite) (map[string]string, bool) {
	if w.Receiver == "" {
		return nil, false
	}
	lines := strings.SplitAfterN(string(r.l.in.Sources[file]), "\n", w.Line+1)
	if w.Line > len(lines) {
		return nil, false
	}
	first := strings.TrimLeft(lines[w.Line-1], " \t")
	rest, ok := strings.CutPrefix(first, w.Receiver+".naming_convention")
	if !ok {
		return nil, false
	}
	rest = strings.TrimLeft(rest, " \t")
	if !strings.HasPrefix(rest, "=") || strings.HasPrefix(rest, "==") {
		return nil, false
	}
	text := rest[1:]
	if w.Line < len(lines) {
		text += lines[w.Line]
	}
	return r.dict(file, text)
}

// conventionKinds are the string keys of a naming convention
// (sqlalchemy/sql/naming.py _prefix_dict).
var conventionKinds = map[string]bool{"ix": true, "uq": true, "ck": true, "fk": true, "pk": true}

// dict reads the convention at the start of a text of file: a dict literal
// of str kinds to str templates, None, or the name of a module constant
// bound once to such a dict and not changed in its module.
func (r *ConventionReader) dict(file, text string) (map[string]string, bool) {
	text = strings.TrimLeft(text, " \t\r\n")
	if strings.HasPrefix(text, "{") {
		out, end, ok := templateDict(text)
		after := strings.TrimLeft(text[end:], " \t")
		return out, ok && (after == "" || strings.ContainsAny(after[:1], "\r\n#"))
	}
	end := 0
	for end < len(text) && isIdent(text[end], end == 0) {
		end++
	}
	name := text[:end]
	if after := strings.TrimLeft(text[end:], " \t"); name == "" || after != "" && !strings.ContainsAny(after[:1], "\r\n#,)") {
		return nil, false
	}
	if name == "None" {
		return map[string]string{}, true
	}
	b := r.l.in.Resolver.Callable(file, 0, name)
	if b.File == "" || b.External || b.Scope != 0 || b.Syntax.Import != nil || b.Syntax.Count != 1 || !b.Syntax.Stable || b.Syntax.Guarded || b.Syntax.Value.Kind != "dictionary" {
		return nil, false
	}
	changed := regexp.MustCompile(`\b` + regexp.QuoteMeta(b.Name) + `\s*(\[|\.|\|=)`)
	for _, f := range []string{file, b.File} {
		if changed.Match(r.l.in.Sources[f]) {
			return nil, false
		}
	}
	src := r.l.in.Sources[b.File]
	if off := b.Syntax.Value.Offset; off >= 0 && off < len(src) && src[off] == '{' {
		out, _, ok := templateDict(string(src[off:]))
		return out, ok
	}
	return nil, false
}

// templateDict parses `{"<kind>": "<template>", ...}`: plain str literals
// only; ok is false for any other key, value or form. end is the offset
// after the closing brace.
func templateDict(text string) (out map[string]string, end int, ok bool) {
	out = map[string]string{}
	i := 1
	space := func() {
		for i < len(text) {
			switch {
			case strings.IndexByte(" \t\r\n", text[i]) >= 0:
				i++
			case text[i] == '#':
				for i < len(text) && text[i] != '\n' {
					i++
				}
			default:
				return
			}
		}
	}
	str := func() (string, bool) {
		if i >= len(text) || text[i] != '"' && text[i] != '\'' {
			return "", false
		}
		q := text[i]
		end := strings.IndexByte(text[i+1:], q)
		if end <= 0 {
			return "", false
		}
		v := text[i+1 : i+1+end]
		if strings.ContainsAny(v, "\\\n") {
			return "", false
		}
		i += end + 2
		return v, true
	}
	for {
		space()
		if i < len(text) && text[i] == '}' {
			return out, i + 1, true
		}
		k, ok := str()
		if !ok || !conventionKinds[k] {
			return nil, i, false
		}
		space()
		if i >= len(text) || text[i] != ':' {
			return nil, i, false
		}
		i++
		space()
		v, ok := str()
		if !ok {
			return nil, i, false
		}
		out[k] = v
		space()
		if i < len(text) && text[i] == ',' {
			i++
		} else if i >= len(text) || text[i] != '}' {
			return nil, i, false
		}
	}
}
