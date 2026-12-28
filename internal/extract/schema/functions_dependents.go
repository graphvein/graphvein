package schema

import (
	"regexp"
	"slices"
	"strings"
)

// What a DROP ... CASCADE takes with it, and what a rename changes, for the
// functions of a Supabase set (row SB-F1). Postgres records that a function
// depends on its types, on the names in its parameter defaults and on
// everything a SQL-standard body names; a type may in turn be a view, a
// domain or a composite type that depends on others.

// identWords lists the names in a piece of a statement.
func identWords(toks []token) []string {
	var out []string
	for _, t := range toks {
		if t.kind == tokIdent || t.kind == tokQuoted {
			out = append(out, t.value)
		}
	}
	return out
}

// defaultWords lists the names in the defaults of a parameter list.
func defaultWords(c *cursor, from, to int) []string {
	var out []string
	for _, r := range c.splitList(from, to) {
		for j := r[0]; j < r[1]; j++ {
			if t := c.toks[j]; t.kind == tokIdent && t.value == "default" || t.kind == tokOp && t.value == "=" {
				out = append(out, identWords(c.toks[j+1:r[1]])...)
				break
			}
		}
	}
	return out
}

// types are the types of the function's parameters and result, as written.
func (f *setFunction) types() []string {
	out := slices.Concat(f.columns, f.outs)
	for _, p := range f.params {
		out = append(out, p.typ)
	}
	if f.columns == nil && f.returns != "" {
		out = append(out, f.returns)
	}
	return out
}

// ownTypes reports a function with a type that is not one of Postgres's.
func (f *setFunction) ownTypes() bool {
	return !f.read || slices.ContainsFunc(f.types(), func(t string) bool { return ownTypeName(t) != "" })
}

// ownTypeName is the name of a type without schema, modifiers and brackets, ""
// for a type of Postgres.
func ownTypeName(written string) string {
	norm, catalog := functionType(written)
	if catalog {
		return ""
	}
	return lastPart(strings.TrimSuffix(norm, "[]"))
}

// recordObject keeps the names a type, table or view of the set is written
// with, and the schema it is created in.
func (s *state) recordObject(toks []token) {
	c := &cursor{toks: toks, src: s.m.source}
	if !c.acceptKw("create") {
		return
	}
	c.acceptKw("or", "replace")
	for c.acceptKw("temporary") || c.acceptKw("temp") || c.acceptKw("unlogged") || c.acceptKw("recursive") || c.acceptKw("materialized") || c.acceptKw("foreign") {
	}
	table := c.acceptKw("table")
	if !table && !c.acceptKw("view") && !c.acceptKw("type") && !c.acceptKw("domain") {
		return
	}
	c.acceptKw("if", "not", "exists")
	q, err := c.name()
	if err != nil {
		return
	}
	var words []string
	if schema, known := s.functionSchema(q); known {
		words = append(words, schema)
	}
	switch {
	case !table && !c.peekKw("as", "enum"):
		words = append(words, identWords(c.toks[c.i:])...)
	case table:
		// Only a parent takes a table with it.
		for j := c.i; j+1 < len(c.toks); j++ {
			if t := c.toks[j]; t.kind == tokIdent && (t.value == "inherits" || t.value == "of") {
				words = append(words, identWords(c.toks[j+1:])...)
				break
			}
		}
	}
	if s.functions.objects == nil {
		s.functions.objects = map[string][]string{}
	}
	s.functions.objects[q.name] = append(s.functions.objects[q.name], words...)
}

// dropCascade applies DROP ... CASCADE, and ALTER ... DROP ... CASCADE of a
// part of a table or type: a function that depends on what is dropped may be
// gone.
func (s *state) dropCascade(toks []token) {
	c := &cursor{toks: toks, src: s.m.source}
	cascade := false
	for j, t := range toks {
		cascade = cascade || t.kind == tokIdent && t.value == "cascade" && !(j > 0 && (toks[j-1].value == "delete" || toks[j-1].value == "update"))
	}
	if !cascade || !c.peekKw("drop") && !c.peekKw("alter") {
		return
	}
	const why = "a DROP ... CASCADE may have dropped it with something it uses"
	part := c.acceptKw("alter")
	if !part {
		c.acceptKw("drop")
	}
	extension, listed := false, true
	switch {
	case c.acceptKw("extension"):
		extension = true
	case c.acceptKw("type"), c.acceptKw("domain"), c.acceptKw("table"), c.acceptKw("view"), c.acceptKw("materialized", "view"), c.acceptKw("foreign", "table"),
		c.acceptKw("schema"), c.acceptKw("function"), c.acceptKw("routine"), c.acceptKw("sequence"):
	default:
		listed = false
	}
	dropped := map[string]bool{}
	if part {
		c.acceptKw("if", "exists")
		c.acceptKw("only")
		if q, err := c.name(); err == nil {
			dropped[q.name] = true
		} else {
			listed = false
		}
	} else if listed {
		for _, q := range dropNames(c) {
			dropped[q.name] = true
			if extension {
				for _, o := range supabaseExtensionObjects[q.name] {
					dropped[o] = true
				}
			}
		}
	}
	s.uncertainFunctions(why, func(f *setFunction) bool {
		if !f.read || !listed && (f.ownTypes() || len(f.words) > 0) {
			return true
		}
		if extension {
			for _, t := range f.types() {
				if n := ownTypeName(t); n != "" && (s.names.created[n] == 0 || len(s.functions.objects[n]) > 1) {
					return true
				}
			}
		}
		return s.dependsOn(f, dropped, part)
	})
}

// dependsOn reports whether a function may depend on one of the dropped names,
// itself or through a type, view or function of the set. When only a part of a
// table or type is dropped, its row type stays, so a type of that name is no
// reason by itself.
func (s *state) dependsOn(f *setFunction, dropped map[string]bool, part bool) bool {
	seen := map[string]bool{}
	var queue []string
	add := func(words []string) bool {
		for _, w := range words {
			if dropped[w] {
				return true
			}
			if !seen[w] {
				seen[w] = true
				queue = append(queue, w)
			}
		}
		return false
	}
	own := func(f *setFunction) bool {
		for _, t := range f.types() {
			name := ownTypeName(t)
			if name == "" {
				continue
			}
			norm, _ := functionType(t)
			if schema, _, ok := strings.Cut(norm, "."); ok && add([]string{strings.Trim(schema, `"`)}) {
				return true
			}
			if part && dropped[name] {
				if !seen[name] {
					seen[name] = true
					queue = append(queue, name)
				}
			} else if add([]string{name}) {
				return true
			}
		}
		return add(f.words)
	}
	if own(f) {
		return true
	}
	for len(queue) > 0 {
		w := queue[0]
		queue = queue[1:]
		if add(s.functions.objects[w]) {
			return true
		}
		for _, g := range s.functions.held {
			if g != f && g.name == w && own(g) {
				return true
			}
		}
	}
	return false
}

// renameObject applies ALTER TYPE, DOMAIN, TABLE or VIEW ... RENAME TO and SET
// SCHEMA to the types of the held functions: Postgres keeps the type, so the
// function has the new name in its signature.
func (s *state) renameObject(c *cursor) {
	if !c.acceptKw("alter") {
		return
	}
	switch {
	case c.acceptKw("type"), c.acceptKw("domain"), c.acceptKw("table"), c.acceptKw("view"), c.acceptKw("materialized", "view"), c.acceptKw("foreign", "table"):
	default:
		return
	}
	c.acceptKw("if", "exists")
	c.acceptKw("only")
	q, err := c.name()
	if err != nil {
		return
	}
	name, schema := "", ""
	switch {
	case c.acceptKw("rename", "to"):
		name, err = c.ident()
	case c.acceptKw("set", "schema"):
		schema, err = c.ident()
	default:
		return
	}
	if err != nil {
		return
	}
	s.renameWord(q.name, name, schema)
	s.renameTypes(func(typeSchema, typeName string) (string, string, bool) {
		if typeName != q.name || typeSchema != "" && q.schema != nil && typeSchema != *q.schema {
			return "", "", true
		}
		if (typeSchema == "") != (q.schema == nil) {
			// One of the two names the schema: one type where that schema is
			// in the platform's path.
			named := typeSchema
			if q.schema != nil {
				named = *q.schema
			}
			if !platformPath[named] {
				return "", "", false
			}
		}
		if schema == "" {
			return typeSchema, name, true
		}
		return schema, typeName, true
	})
}

// renameTypeSchema applies ALTER SCHEMA ... RENAME TO to the types of the
// held functions.
func (s *state) renameTypeSchema(from, to string) {
	s.renameWord(from, to, "")
	s.renameTypes(func(schema, name string) (string, string, bool) {
		if schema != from {
			return "", "", true
		}
		return to, name, true
	})
}

// renameWord makes everything that was written with the old name depend on the
// new one too.
func (s *state) renameWord(old, name, schema string) {
	objects := s.functions.objects
	add := name
	if name == "" {
		add = schema
		if _, ok := objects[old]; ok {
			objects[old] = append(objects[old], schema)
		}
	} else if words, ok := objects[old]; ok {
		objects[name] = append(objects[name], words...)
	}
	for k, words := range objects {
		if slices.Contains(words, old) && !slices.Contains(words, add) {
			objects[k] = append(words, add)
		}
	}
	for _, f := range s.functions.held {
		if slices.Contains(f.words, old) {
			f.words = append(f.words, add)
		}
	}
}

// typeParts splits a type's schema, name and array brackets.
var typeParts = regexp.MustCompile(`^(?:("[^"]+"|[\pL_][\pL\pN_$]*)\.)?("[^"]+"|[\pL_][\pL\pN_$]*)((?:\s*\[\d*\])*)$`)

// renameTypes gives the types of the held functions their new names. rename
// returns "" for a type that keeps its name, and ok false when the pass cannot
// tell whether it is the renamed one.
func (s *state) renameTypes(rename func(schema, name string) (string, string, bool)) {
	for _, f := range s.functions.held {
		unclear := false
		renamed := func(written string) string {
			if ownTypeName(written) == "" {
				return written
			}
			m := typeParts.FindStringSubmatch(written)
			if m == nil {
				return written
			}
			part := func(x string) string {
				if strings.HasPrefix(x, `"`) {
					return strings.Trim(x, `"`)
				}
				return strings.ToLower(x)
			}
			schema, name, ok := rename(part(m[1]), part(m[2]))
			unclear = unclear || !ok
			if !ok || name == "" {
				return written
			}
			out := writtenName(name) + m[3]
			if schema != "" {
				out = writtenName(schema) + "." + out
			}
			return out
		}
		for i := range f.params {
			p := &f.params[i]
			p.typ = renamed(p.typ)
			p.norm, p.catalog = functionType(p.typ)
		}
		for i := range f.columns {
			f.columns[i] = renamed(f.columns[i])
		}
		for i := range f.outs {
			f.outs[i] = renamed(f.outs[i])
		}
		f.returns = renamed(f.returns)
		if unclear {
			f.uncertain = true
			f.reasons = append(f.reasons, reason{migration: s.m, span: s.at, text: "a type it uses may have been renamed or moved", row: "SB-F1"})
		}
	}
}

var plainName = regexp.MustCompile(`^[a-z_][a-z0-9_$]*$`)

// writtenName writes a name as SQL needs it.
func writtenName(name string) string {
	if plainName.MatchString(name) {
		return name
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
