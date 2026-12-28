package schema

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Functions of a Supabase migration set (row SB-F1 of
// docs/extract/supabase.md, ADR 0130). The client library calls a function by schema, name and argument
// names (`supabase.rpc('f', {...})`), so the pass keeps every function the
// set holds at its end: created by CREATE [OR REPLACE] FUNCTION, followed
// through ALTER FUNCTION ... RENAME TO and SET SCHEMA, ALTER SCHEMA ...
// RENAME TO, DROP FUNCTION and DROP SCHEMA. This record is separate from
// routineDefs (rows R6 and R1b), which decides whether later statements may
// fail and stays unchanged.
//
// What the pass cannot follow is never guessed: a statement that may have
// created functions it does not name leaves a gap in the list
// (functionGap), so a missing name is "not known", and a statement that may
// have dropped or renamed one leaves that function uncertain.

// functionParam is one input parameter.
type functionParam struct {
	name string
	// typ is the type as written; norm its normal form (integer for int4)
	// and catalog whether it is a pg_catalog type.
	typ, norm string
	catalog   bool
	hasDef    bool
	variadic  bool
}

// setFunction is one function the set holds.
type setFunction struct {
	// schema is the function's schema; schemaKnown is false when the name
	// was unqualified under a search_path the pass does not know.
	schema      string
	schemaKnown bool
	name        string
	params      []functionParam
	// read is false when the parameter list could not be read.
	read           bool
	returns        string
	setof, trigger bool
	// columns are the column types of RETURNS TABLE (...), outs the types of
	// OUT parameters.
	columns, outs []string
	// words are the names in its parameter defaults and in a SQL-standard
	// body, on which Postgres records that the function depends.
	words []string
	// outFirst is set when an OUT parameter stands before an input one.
	outFirst bool
	language string
	definer  bool
	// creator and created are the statement that created it; def and
	// defined the one that holds its current body.
	creator, def     *migration
	created, defined byteSpan
	alterations      []alteration
	previousNames    []string
	reasons          []reason
	// uncertain is set once a statement may have dropped, renamed or
	// moved it.
	uncertain bool
	opaque    int
}

// functionGap says why functions the pass does not list may exist: in one
// schema, or in any (schema ""), of one name, or of any (name "").
type functionGap struct {
	schema, name, why string
	at                *migration
	span              byteSpan
}

// functionList is the function part of the state.
type functionList struct {
	held []*setFunction
	gaps []functionGap
	// path is the search_path the file set: nil for the platform's.
	// session is the one a SET LOCAL covers until the transaction ends, and
	// begun says that the file opened a transaction itself.
	path, session *functionPath
	local, begun  bool
	// objects are the names each type, table and view of the set was
	// written with (functions_dependents.go), stored the views and event
	// triggers that run functions of the set (functions_code.go).
	objects map[string][]string
	stored  []storedCode
}

// functionPath is a search_path: the schema new functions are created in
// ("" when it is not known) and the schemas a name is looked up in.
type functionPath struct {
	create string
	lookup []string
}

func (s *state) functionGap(schema, name, why string) {
	for _, g := range s.functions.gaps {
		if g.schema == schema && g.name == name && g.why == why {
			return
		}
	}
	s.functions.gaps = append(s.functions.gaps, functionGap{schema: schema, name: name, why: why, at: s.m, span: s.at})
}

// functionStatement applies SB-F1 to one top-level statement of a Supabase
// set, after its class is known and before the state applies it.
func (s *state) functionStatement(st statement, a analysis) {
	if s.set.tool != toolSupabase || len(st.tokens) == 0 {
		return
	}
	c := &cursor{toks: st.tokens, src: s.m.source}
	if a.class == classError {
		if !createsNoFunction(st.tokens) {
			s.functionGap("", "", "a statement could not be read")
		}
		return
	}
	if a.searchPath {
		s.functionPath(a.path)
	}
	s.recordObject(st.tokens)
	switch {
	case c.peekKw("begin"), c.peekKw("start"):
		s.functions.begun = true
	case c.peekKw("commit"), c.peekKw("end"):
		s.endLocalPath()
	case c.peekKw("rollback"), c.peekKw("abort"):
		s.rolledBack()
	case c.acceptKw("create"):
		replace := c.acceptKw("or", "replace")
		if c.acceptKw("function") {
			s.createFunction(c, replace)
		} else if c.acceptKw("extension") {
			s.extensionFunctions(c)
		}
	case c.acceptKw("alter", "function"), c.acceptKw("alter", "routine"):
		s.alterFunction(c)
	case c.acceptKw("alter", "schema"):
		s.renameFunctionSchema(c)
	case c.peekKw("alter"):
		s.renameObject(c)
	case c.acceptKw("drop", "function"), c.acceptKw("drop", "routine"):
		s.dropFunctions(c)
	case c.acceptKw("drop", "schema"):
		c.acceptKw("if", "exists")
		for {
			n, err := c.ident()
			if err != nil {
				break
			}
			s.functions.held = slices.DeleteFunc(s.functions.held, func(f *setFunction) bool { return f.schemaKnown && f.schema == n })
			if !c.acceptPunct(",") {
				break
			}
		}
	case c.acceptKw("drop", "owned"):
		s.uncertainFunctions("DROP OWNED may have dropped it", func(*setFunction) bool { return true })
	}
	s.dropCascade(st.tokens)
}

// rolledBack applies a top-level ROLLBACK: it may undo what the file did
// before it, so every function and bucket the file created, renamed or moved
// is uncertain, and one it dropped may still be there.
func (s *state) rolledBack() {
	const why = "a ROLLBACK in the same migration may undo it"
	s.endLocalPath()
	if s.functions.path != nil {
		s.functions.path = &functionPath{}
	}
	s.uncertainFunctions(why, func(f *setFunction) bool {
		n := len(f.alterations)
		return f.creator == s.m || len(f.previousNames) > 0 && n > 0 && f.alterations[n-1].migration == s.m
	})
	s.uncertainBuckets(func(b *setBucket) bool { return b.creator == s.m })
	s.functionGap("", "", "a ROLLBACK in a migration may undo the statements before it")
	s.bucketGap("a ROLLBACK in a migration may undo the statements before it")
}

// functionSchema is the schema an unqualified function name is created in
// or looked up in. The Supabase CLI runs RESET ALL before each migration
// file (migration-apply.ts applyMigrationFile), so a file starts with the
// platform's search_path, whose creation schema is public; a change earlier
// in the same file applies.
func (s *state) functionSchema(q qname) (string, bool) {
	switch {
	case q.schema != nil:
		return *q.schema, true
	case s.functions.path == nil:
		return "public", true
	}
	return s.functions.path.create, s.functions.path.create != ""
}

// functionLookup lists the schemas an unqualified function name is looked up
// in, in order; it is empty when the path is not known.
func (s *state) functionLookup() []string {
	if s.functions.path == nil {
		return []string{"public", "extensions"}
	}
	return s.functions.path.lookup
}

// functionPath follows one statement's change of search_path within the
// file: an unread value leaves the schema of unqualified names unknown.
func (s *state) functionPath(p *pathChange) {
	fs := &s.functions
	next := &functionPath{}
	switch {
	case p == nil || p.unknown != "" || p.local && !fs.begun:
		// SET LOCAL outside a transaction block has no effect; whether the
		// file runs in one is not written there.
	case p.later || p.role:
		return
	default:
		for _, e := range p.entries {
			switch {
			case e == "$user":
				// The migrations run as postgres, which has no schema of its
				// name.
				continue
			case e == defaultEntry:
				next = nil
			case next.create != "":
				next.lookup = append(next.lookup, e)
				continue
			case e == "pg_catalog" || e == "" || !s.functionSchemaExists(e):
				// Postgres skips a schema that does not exist.
				next = &functionPath{}
			default:
				next.create, next.lookup = e, []string{e}
				continue
			}
			break
		}
	}
	if p != nil && p.local && !fs.local {
		fs.session, fs.local = fs.path, true
	}
	fs.path = next
}

// functionSchemaExists reports a schema of the platform or one the set
// created.
func (s *state) functionSchemaExists(name string) bool {
	return platformPath[name] || name == "auth" || name == "storage" || name == "realtime" || name == "vault" || s.names.created[name]&kindSchema != 0 || s.ledger[name]&kindSchema != 0
}

// endLocalPath ends what SET LOCAL set, at the end of a transaction.
func (s *state) endLocalPath() {
	if fs := &s.functions; fs.local {
		fs.path, fs.session, fs.local = fs.session, nil, false
	}
	s.functions.begun = false
}

// createsNoFunction reports a statement that could not be read but whose
// first words say that it neither creates nor drops a function.
func createsNoFunction(toks []token) bool {
	c := &cursor{toks: toks}
	if c.acceptKw("comment") || c.acceptKw("grant") || c.acceptKw("revoke") {
		return true
	}
	if !c.acceptKw("create") && !c.acceptKw("alter") {
		return false
	}
	c.acceptKw("or", "replace")
	for _, w := range []string{"table", "index", "unique", "policy", "trigger", "view", "materialized", "sequence", "type", "domain", "publication"} {
		if c.peekKw(w) {
			return true
		}
	}
	return false
}

// createFunction reads CREATE [OR REPLACE] FUNCTION after its keyword.
func (s *state) createFunction(c *cursor, replace bool) {
	q, err := c.name()
	if err != nil {
		s.functionGap("", "", "a CREATE FUNCTION whose name could not be read")
		return
	}
	f := &setFunction{name: q.name, creator: s.m, def: s.m, created: s.at, defined: s.at}
	f.schema, f.schemaKnown = s.functionSchema(q)
	if f.schemaKnown && (f.schema == "pg_temp" || strings.HasPrefix(f.schema, "pg_temp_")) {
		// Gone at the end of the session.
		return
	}
	if end, err := c.group(); c.isPunct("(") && err == nil {
		f.params, f.outs, f.read = functionParams(c, c.i+1, end-1)
		f.words = defaultWords(c, c.i+1, end-1)
		f.outFirst = outBeforeInput(c, c.i+1, end-1)
		c.i = end
	}
	f.header(c)
	for i, h := range s.functions.held {
		same, certain := sameFunction(h, f)
		if !same {
			continue
		}
		if !certain {
			h.reasons = append(h.reasons, reason{migration: s.m, span: s.at, text: "a later CREATE FUNCTION of this name may replace it: its argument types or schema are not certain", row: "SB-F1"})
			continue
		}
		if !replace {
			// Postgres refuses the second definition; the first one stays.
			h.reasons = append(h.reasons, reason{migration: s.m, span: s.at, text: "a later CREATE FUNCTION of the same name and argument types is refused by Postgres", row: "SB-F1"})
			return
		}
		f.creator, f.created, f.alterations, f.previousNames, f.reasons, f.uncertain, f.opaque = h.creator, h.created, h.alterations, h.previousNames, h.reasons, h.uncertain, h.opaque
		if h.uncertain {
			// Created again: it exists from here on.
			f.uncertain = false
		}
		s.functions.held[i] = f
		s.alteredFunction(f)
		return
	}
	s.functions.held = append(s.functions.held, f)
}

// functionParams reads the input parameters between two tokens.
func functionParams(c *cursor, from, to int) (params []functionParam, outs []string, ok bool) {
	params = []functionParam{}
	for _, r := range c.splitList(from, to) {
		if r[0] >= r[1] {
			continue
		}
		p, ok := routineParameter(c, r[0], r[1])
		if !ok {
			return nil, nil, false
		}
		if p.mode == "out" {
			outs = append(outs, p.typ)
			continue
		}
		x := functionParam{name: p.name, typ: p.typ, hasDef: p.hasDefault, variadic: p.mode == "variadic"}
		x.norm, x.catalog = functionType(p.typ)
		params = append(params, x)
	}
	return params, outs, true
}

// outBeforeInput reports an OUT parameter with an input parameter after it.
func outBeforeInput(c *cursor, from, to int) bool {
	out := false
	for _, r := range c.splitList(from, to) {
		if r[0] >= r[1] {
			continue
		}
		p, ok := routineParameter(c, r[0], r[1])
		if ok && p.mode != "out" && out {
			return true
		}
		out = out || ok && p.mode == "out"
	}
	return false
}

// functionType is a type's name without modifiers, as Postgres's
// format_type writes it (integer for int4), and whether it is a pg_catalog
// type.
func functionType(written string) (string, bool) {
	norm, catalog := catalogArgType(written)
	if norm == "" {
		norm = strings.ToLower(written)
	}
	base := strings.TrimSuffix(norm, "[]")
	if long, ok := formatTypes[base]; ok && catalog {
		norm = long + norm[len(base):]
	}
	return norm, catalog
}

// formatTypes are the pg_catalog types whose format_type name differs from
// their catalog name.
var formatTypes = map[string]string{
	"int2": "smallint", "int4": "integer", "int8": "bigint", "bool": "boolean", "float4": "real", "float8": "double precision",
	"varchar": "character varying", "bpchar": "character", "varbit": "bit varying", "timestamptz": "timestamp with time zone",
	"timestamp": "timestamp without time zone", "timetz": "time with time zone", "time": "time without time zone",
}

// header reads what follows the parameters: the result type, the language
// and the security option.
func (f *setFunction) header(c *cursor) {
	if c.acceptKw("returns") {
		start := c.i
		if c.acceptKw("table") {
			if end, err := c.group(); c.isPunct("(") && err == nil {
				f.columns = []string{}
				for _, r := range c.splitList(c.i+1, end-1) {
					if r[1] > r[0]+1 {
						f.columns = append(f.columns, c.text(r[0]+1, r[1]))
					}
				}
				c.i = end
				f.setof = true
			}
		} else {
			f.setof = c.acceptKw("setof")
			start = c.i
			if columnType(c) != nil {
				c.i = start
			}
		}
		f.returns = c.text(start, c.i)
		norm, _ := functionType(strings.ReplaceAll(f.returns, `"`, ""))
		f.trigger = norm == "trigger"
	}
	for ; !c.done(); c.i++ {
		if c.isPunct("(") {
			if end, err := c.group(); err == nil {
				c.i = end - 1
			}
			continue
		}
		if c.peekKw("begin", "atomic") || c.peekKw("return") {
			f.words = append(f.words, identWords(c.toks[c.i+1:])...)
			return
		}
		if c.peekKw("language") && c.i+1 < len(c.toks) && f.language == "" {
			f.language = strings.ToLower(c.toks[c.i+1].value)
			c.i++
		}
		if c.peekKw("security", "definer") {
			f.definer = true
		}
	}
}

// sameFunction compares two functions' identities: schema, name and input
// types. certain is false when they may be one function.
func sameFunction(a, b *setFunction) (same, certain bool) {
	if a.name != b.name {
		return false, true
	}
	if !a.schemaKnown || !b.schemaKnown {
		return true, false
	}
	if a.schema != b.schema {
		return false, true
	}
	if !a.read || !b.read {
		return true, false
	}
	return sameParams(a.params, b.params)
}

func sameParams(a, b []functionParam) (same, certain bool) {
	if len(a) != len(b) {
		return false, true
	}
	certain = true
	for i := range a {
		x, y := a[i], b[i]
		if x.norm == y.norm {
			continue
		}
		if x.catalog && y.catalog || lastPart(x.norm) != lastPart(y.norm) {
			return false, true
		}
		if strings.Contains(x.norm, ".") && strings.Contains(y.norm, ".") {
			return false, true
		}
		// One spelling names the schema, the other leaves it to the
		// search_path: one type where that path is the platform's.
		for _, n := range []string{x.norm, y.norm} {
			if i := strings.LastIndex(n, "."); i >= 0 && !platformPath[strings.Trim(n[:i], `"`)] {
				certain = false
			}
		}
	}
	return true, certain
}

// platformPath are the schemas of the platform's search_path (SB-V2).
var platformPath = map[string]bool{"public": true, "extensions": true}

func lastPart(name string) string {
	name = name[strings.LastIndex(name, ".")+1:]
	return strings.Trim(name, `"`)
}

// alteredFunction records the current statement on a function.
func (s *state) alteredFunction(f *setFunction) {
	if s.m == f.creator && s.at == f.created {
		return
	}
	if n := len(f.alterations); n > 0 && f.alterations[n-1].migration == s.m {
		f.alterations[n-1].spans = append(f.alterations[n-1].spans, s.at)
		return
	}
	f.alterations = append(f.alterations, alteration{migration: s.m, spans: []byteSpan{s.at}})
}

// functionTarget reads `name [(types)]` and finds the held functions it
// names. certain is false when the pass cannot tell which one it is.
func (s *state) functionTarget(c *cursor) (found []*setFunction, q qname, certain, ok bool) {
	q, err := c.name()
	if err != nil {
		return nil, q, false, false
	}
	schemas := s.functionLookup()
	if q.schema != nil {
		schemas = []string{*q.schema}
	}
	var params []functionParam
	listed, unread := false, false
	if c.isPunct("(") {
		end, err := c.group()
		if err != nil {
			return nil, q, false, false
		}
		var read bool
		params, _, read = functionParams(c, c.i+1, end-1)
		listed, unread = read, !read
		c.i = end
	}
	if len(schemas) == 0 {
		found, _ = s.functionsNamed(q.name, "", params, listed)
		return found, q, false, true
	}
	// The first schema of the path that has the function decides.
	for _, schema := range schemas {
		if found, certain = s.functionsNamed(q.name, schema, params, listed); len(found) > 0 {
			break
		}
	}
	return found, q, certain && !unread, true
}

// functionsNamed lists the held functions of a name in a schema ("" for any),
// with the given argument types when they are listed. certain is false when
// the pass cannot tell which one is meant.
func (s *state) functionsNamed(name, schema string, params []functionParam, listed bool) (found []*setFunction, certain bool) {
	certain = true
	for _, f := range s.functions.held {
		if f.name != name || schema != "" && f.schemaKnown && f.schema != schema {
			continue
		}
		if !f.schemaKnown {
			certain = false
		}
		if listed {
			if !f.read {
				certain = false
			} else if same, proven := sameParams(f.params, params); !same {
				continue
			} else if !proven {
				certain = false
			}
		}
		found = append(found, f)
	}
	return found, certain && len(found) < 2
}

// alterFunction applies ALTER FUNCTION ... RENAME TO and SET SCHEMA; the
// other forms change neither name nor arguments.
func (s *state) alterFunction(c *cursor) {
	found, q, certain, ok := s.functionTarget(c)
	if !ok {
		s.uncertainFunctions("an ALTER FUNCTION whose target could not be read may have renamed it", func(*setFunction) bool { return true })
		s.functionGap("", "", "an ALTER FUNCTION could not be read")
		return
	}
	rename, move := "", ""
	switch {
	case c.acceptKw("rename", "to"):
		rename, _ = c.ident()
	case c.acceptKw("set", "schema"):
		move, _ = c.ident()
	default:
		for _, f := range found {
			if certain {
				if c.peekKw("security", "definer") {
					f.definer = true
				} else if c.peekKw("security", "invoker") {
					f.definer = false
				}
				s.alteredFunction(f)
			}
		}
		return
	}
	if len(found) == 0 || !certain {
		for _, f := range found {
			f.uncertain = true
			f.reasons = append(f.reasons, reason{migration: s.m, span: s.at, text: "an ALTER FUNCTION may have renamed or moved it", row: "SB-F1"})
		}
		name := rename
		if name == "" {
			name = q.name
		}
		s.functionGap(move, name, "an ALTER FUNCTION renames or moves a function that could not be identified")
		return
	}
	f := found[0]
	s.alteredFunction(f)
	if rename != "" {
		f.previousNames = append(f.previousNames, f.name)
		f.name = rename
	}
	if move != "" {
		f.previousNames = append(f.previousNames, f.schema+"."+f.name)
		f.schema, f.schemaKnown = move, true
	}
}

// renameFunctionSchema applies ALTER SCHEMA a RENAME TO b.
func (s *state) renameFunctionSchema(c *cursor) {
	from, err := c.ident()
	if err != nil || !c.acceptKw("rename", "to") {
		return
	}
	to, err := c.ident()
	if err != nil {
		return
	}
	for _, f := range s.functions.held {
		if f.schemaKnown && f.schema == from {
			f.schema = to
			s.alteredFunction(f)
		}
	}
	s.renameTypeSchema(from, to)
}

// dropFunctions applies DROP FUNCTION and DROP ROUTINE.
func (s *state) dropFunctions(c *cursor) {
	c.acceptKw("if", "exists")
	for {
		found, _, certain, ok := s.functionTarget(c)
		if !ok {
			s.uncertainFunctions("a DROP FUNCTION whose target could not be read may have dropped it", func(*setFunction) bool { return true })
			return
		}
		for _, f := range found {
			if !certain {
				f.uncertain = true
				f.reasons = append(f.reasons, reason{migration: s.m, span: s.at, text: "a DROP FUNCTION may have dropped it", row: "SB-F1"})
				continue
			}
			s.functions.held = slices.DeleteFunc(s.functions.held, func(x *setFunction) bool { return x == f })
		}
		if !c.acceptPunct(",") {
			return
		}
	}
}

// uncertainFunctions marks the functions a statement may have dropped,
// renamed or moved.
func (s *state) uncertainFunctions(why string, which func(*setFunction) bool) {
	for _, f := range s.functions.held {
		if which(f) {
			f.uncertain = true
			f.reasons = append(f.reasons, reason{migration: s.m, span: s.at, text: why, row: "SB-F1"})
		}
	}
}

// extensionFunctions records that CREATE EXTENSION adds functions the pass
// does not list to the extension's schema.
func (s *state) extensionFunctions(c *cursor) {
	c.acceptKw("if", "not", "exists")
	name, ok := extensionName(c)
	if !ok {
		name = "an extension"
	}
	c.acceptKw("with")
	schema, known := s.functionSchema(qname{})
	if c.acceptKw("schema") {
		if n, err := c.ident(); err == nil {
			schema, known = n, true
		}
	}
	if !known {
		schema = ""
	}
	s.functionGap(schema, "", "CREATE EXTENSION "+name+" creates functions of its own")
}

// functionCode applies SB-F1 to the code a statement runs (a DO block, a
// routine call, trigger functions of a data statement).
func (s *state) functionCode(st statement, a analysis, inv inventory) {
	if s.set.tool != toolSupabase {
		return
	}
	s.bucketRemovals(st, a, inv)
	if inv.unbounded != "" {
		why := "the migration runs code that is not read: " + plainWhy(inv.unbounded)
		s.functionGap("", "", why)
		s.bucketGap(why)
		functions, buckets, renames := s.unreadCode(st, a)
		if renames {
			s.uncertainFunctions("code of the migration may have renamed a type it uses", (*setFunction).ownTypes)
		}
		if functions {
			s.uncertainFunctions("code of the migration may have changed or dropped it", func(*setFunction) bool { return true })
		}
		if buckets {
			s.uncertainBuckets(func(*setBucket) bool { return true })
		}
		for _, f := range s.functions.held {
			f.opaque++
		}
		s.functions.path = &functionPath{}
		return
	}
	for _, x := range inv.statements {
		c := &cursor{toks: x.st.tokens, src: x.src}
		switch {
		case c.acceptKw("create"):
			c.acceptKw("or", "replace")
			switch {
			case c.acceptKw("function"):
				q, err := c.name()
				if err != nil {
					s.functionGap("", "", "code of the migration creates a function")
					continue
				}
				schema := ""
				if q.schema != nil {
					schema = *q.schema
				}
				s.functionGap(schema, q.name, "code of the migration creates it")
			case c.acceptKw("extension"):
				s.functionGap("", "", "code of the migration creates an extension")
			}
		case c.acceptKw("alter", "function"), c.acceptKw("alter", "routine"), c.acceptKw("drop", "function"), c.acceptKw("drop", "routine"):
			c.acceptKw("if", "exists")
			names := identWords(c.toks[c.i:])
			s.uncertainFunctions("code of the migration may have changed or dropped it", func(f *setFunction) bool { return slices.Contains(names, f.name) })
			for j := c.i; j+2 < len(c.toks); j++ {
				if c.toks[j].value == "rename" && c.toks[j+1].value == "to" {
					s.functionGap("", c.toks[j+2].value, "code of the migration renames a function to it")
				}
			}
		case c.acceptKw("alter", "schema"), c.acceptKw("drop", "schema"):
			s.uncertainFunctions("code of the migration may have changed or dropped its schema", func(*setFunction) bool { return true })
		case c.acceptKw("alter"):
			if names := identWords(c.toks); slices.Contains(names, "rename") || slices.Contains(names, "schema") {
				s.uncertainFunctions("code of the migration may have renamed a type it uses", func(f *setFunction) bool {
					return slices.ContainsFunc(f.types(), func(t string) bool { return slices.Contains(names, ownTypeName(t)) })
				})
			}
		}
	}
}

// plainWhy is a reason of the inventory in words for a reader.
func plainWhy(why string) string { return strings.ReplaceAll(why, "the pass", "Graphvein") }

// qualified is the function's qualified name:
// <schema>.<name>(<input types>).
func (f *setFunction) qualified() string {
	name := qnPart(f.name)
	if f.schemaKnown {
		name = qnPart(f.schema) + "." + name
	}
	if !f.read {
		return name + "(?)"
	}
	var types []string
	for _, p := range f.params {
		types = append(types, p.norm)
	}
	return name + "(" + strings.Join(types, ",") + ")"
}

// functionRecords emits the db_function nodes of a set.
func (e *emitter) functionRecords(set *migrationSet) {
	if set.functions == nil {
		return
	}
	for _, f := range set.functions.held {
		q := f.qualified()
		id := identity("db_function", f.def.file, q)
		if _, dup := e.nodes[id]; dup {
			continue
		}
		state := "complete"
		reasons := []any{}
		for _, r := range f.reasons {
			state = "partial"
			reasons = append(reasons, map[string]any{"migration": r.migration.identity, "span": r.migration.span(r.span), "reason": set.toolText(r.text), "row": r.row})
		}
		var arguments any
		if f.read {
			list := []any{}
			for _, p := range f.params {
				list = append(list, map[string]any{"name": optional(nonEmpty(p.name)), "type": p.typ, "default": p.hasDef, "variadic": p.variadic})
			}
			arguments = list
		}
		security := "invoker"
		if f.definer {
			security = "definer"
		}
		var schema any
		if f.schemaKnown {
			schema = f.schema
		}
		attrs := map[string]any{
			"name": f.name, "schema": schema, "set": set.dir, "tool": set.tool, "dialect": set.dialect,
			"arguments": arguments, "returns": optional(nonEmpty(f.returns)), "returns_set": f.setof, "trigger": f.trigger,
			"language": optional(nonEmpty(f.language)), "security": security,
			"state": state, "uncertain": f.uncertain, "reasons": reasons, "opaque_after": f.opaque, "previous_names": strs(f.previousNames),
			"created":         map[string]any{"file": f.creator.file, "span": f.creator.span(f.created)},
			"definition":      map[string]any{"file": f.def.file, "span": f.def.span(f.defined)},
			"definition_hash": contract.ContentHash(f.def.source[f.defined.start:f.defined.end]),
		}
		if f.outFirst {
			attrs["out_before_input"] = true
		}
		if testscope.Classify(f.creator.file, set.tests) == testscope.Test {
			attrs["scope"] = "test"
		}
		// It stands where its current body is written; the statements before the
		// last one are its history. A replacement in another migration changes
		// the identity with the place: created says that it is the same function.
		span := f.def.span(f.defined)
		e.node(contract.Node{Type: "node", Identity: id, Kind: "db_function", Level: 4, Name: f.name, QualifiedName: q, File: f.def.file, Span: &span, ContentHash: contract.ContentHash(f.def.source[f.defined.start:f.defined.end]), Attributes: attrs})
		e.edge("contains", f.creator.identity, id, contract.Evidence{File: f.creator.file, Span: f.creator.span(f.created)})
		for _, a := range f.alterations {
			var evidence []contract.Evidence
			for _, x := range a.spans {
				evidence = append(evidence, contract.Evidence{File: a.migration.file, Span: a.migration.span(x)})
			}
			e.edge("alters", a.migration.identity, id, evidence...)
		}
	}
}

// functionGaps lists a set's gaps for its platform attribute (nil without
// any).
func (set *migrationSet) functionGaps() []any {
	if set.functions == nil {
		return nil
	}
	return gapList(set, set.functions.gaps)
}

func gapList(set *migrationSet, gaps []functionGap) []any {
	var out []any
	for _, g := range gaps {
		entry := map[string]any{"schema": optional(nonEmpty(g.schema)), "name": optional(nonEmpty(g.name)), "reason": set.toolText(g.why), "migration": nil, "span": nil}
		if g.at != nil {
			entry["migration"], entry["span"] = g.at.identity, g.at.span(g.span)
		}
		out = append(out, entry)
	}
	return out
}

// memberGaps adds the gaps of a set whose members were not all read.
func (set *migrationSet) memberGaps() {
	why := ""
	switch {
	case set.unlisted != "":
		why = "the migrations directory could not be listed"
	case len(set.unreadable) > 0:
		why = "a migration could not be read (" + strings.Join(set.unreadable, ", ") + ")"
	case set.stoppedAt != "":
		why = "the migrations from " + set.stoppedAt + " on may not be applied"
	}
	if why == "" || set.functions == nil {
		return
	}
	set.functions.gaps = append(set.functions.gaps, functionGap{why: why})
	set.buckets.gaps = append(set.buckets.gaps, functionGap{why: why})
}
