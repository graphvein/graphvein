package schema

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Storage buckets a Supabase set declares (the migration half of row SB-S1
// of docs/extract/supabase.md, ADR
// 0130): the rows of `INSERT INTO storage.buckets (id, ...) VALUES (...)`
// with a literal id. Any other statement on storage.buckets that may add,
// remove or rename a bucket leaves a gap in the list.

// setBucket is one bucket the set inserts.
type setBucket struct {
	id string
	// name is the literal name column (nil when not literal), public the
	// literal public column (nil when not known).
	name        *string
	public      *bool
	creator     *migration
	created     byteSpan
	alterations []alteration
	// uncertain is set when a statement or code may have removed it.
	uncertain bool
}

// bucketList is the bucket part of the state.
type bucketList struct {
	held []*setBucket
	gaps []functionGap
}

func (s *state) bucketGap(why string) {
	for _, g := range s.buckets.gaps {
		if g.why == why {
			return
		}
	}
	s.buckets.gaps = append(s.buckets.gaps, functionGap{why: why, at: s.m, span: s.at})
}

// uncertainBuckets marks the buckets a statement or code may have removed.
func (s *state) uncertainBuckets(which func(*setBucket) bool) {
	for _, b := range s.buckets.held {
		if which(b) {
			b.uncertain = true
		}
	}
}

// namesABucket reports a token of code that may remove a bucket: a string
// constant with the word bucket, a call of a function with it in its name
// (storage.delete_bucket), or the relation storage.buckets, which an
// unqualified name reaches only as the target of a change (a query may call
// a common table expression buckets).
func namesABucket(toks []token, i int) bool {
	if !strings.Contains(strings.ToLower(toks[i].value), "bucket") {
		return false
	}
	switch {
	case toks[i].kind == tokString, i+1 < len(toks) && toks[i+1].kind == tokPunct && toks[i+1].value == "(":
		return true
	case toks[i].value != "buckets" || i == 0:
		return false
	}
	before := toks[i-1]
	if before.value == "." {
		return i >= 2 && toks[i-2].value == "storage"
	}
	return before.kind == tokIdent && (before.value == "update" || before.value == "into" || before.value == "only" || before.value == "truncate" || before.value == "table") ||
		before.value == "from" && i >= 2 && toks[i-2].value == "delete"
}

// isDeleteBucket reports the name of the platform's function that deletes a
// bucket (storage.delete_bucket).
func isDeleteBucket(t token) bool {
	return (t.kind == tokIdent || t.kind == tokQuoted) && t.value == "delete_bucket"
}

// bucketRemovals applies SB-S1 to code that was read and deletes rows of
// storage.buckets or calls the platform's function that does.
func (s *state) bucketRemovals(st statement, a analysis, inv inventory) {
	deletes := slices.ContainsFunc(inv.deletes, func(q qname) bool { return q.name == "buckets" })
	toks := st.tokens
	if a.opaqueKind == "do" {
		if lexed, failure := lexStatements([]byte(doBody(toks, s.m.source).text)); failure == nil {
			toks = nil
			for _, x := range lexed {
				toks = append(toks, x.tokens...)
			}
		}
	}
	if deletes || slices.ContainsFunc(toks, isDeleteBucket) {
		s.uncertainBuckets(func(*setBucket) bool { return true })
	}
}

// bucketStatement applies SB-S1 to one top-level statement of a Supabase
// set.
func (s *state) bucketStatement(st statement) {
	if s.set.tool != toolSupabase {
		return
	}
	if len(st.tokens) > 0 && st.tokens[0].value == "select" && slices.ContainsFunc(st.tokens, isDeleteBucket) {
		s.uncertainBuckets(func(*setBucket) bool { return true })
	}
	if !namesBuckets(st.tokens) {
		return
	}
	c := &cursor{toks: st.tokens, src: s.m.source}
	switch {
	case isBucketInsert(st.tokens):
		if !s.insertBuckets(c) {
			s.bucketGap("an INSERT INTO storage.buckets whose rows are not literal values")
		}
	case c.acceptKw("update"):
		s.updateBuckets(c)
	case c.acceptKw("delete", "from"):
		c.acceptKw("only")
		if q, err := c.name(); err != nil || !isBuckets(q) {
			return
		}
		if id, ok := bucketCondition(c); ok {
			s.buckets.held = slices.DeleteFunc(s.buckets.held, func(b *setBucket) bool { return b.id == id })
			return
		}
		s.buckets.held = nil
		s.bucketGap("a DELETE FROM storage.buckets whose condition is not read")
	case c.peekKw("merge"), c.peekKw("copy"), c.peekKw("truncate"), c.peekKw("with"), c.peekKw("do"):
		if c.peekKw("truncate") {
			s.buckets.held = nil
		}
		s.bucketGap("a statement on storage.buckets that is not read")
	}
}

func isBuckets(q qname) bool {
	return q.name == "buckets" && q.schema != nil && *q.schema == "storage"
}

// namesBuckets reports a statement that names storage.buckets, in its own
// tokens or in the text of a DO block.
func namesBuckets(toks []token) bool {
	for i, t := range toks {
		if t.kind == tokString && len(toks) > 0 && toks[0].kind == tokIdent && toks[0].value == "do" && strings.Contains(strings.ToLower(t.value), "buckets") {
			return true
		}
		if i >= 2 && (t.kind == tokIdent || t.kind == tokQuoted) && t.value == "buckets" && toks[i-1].value == "." && toks[i-2].value == "storage" {
			return true
		}
	}
	return false
}

// bucketValue reads one VALUES item: a string constant or a boolean, with
// or without a cast.
func bucketValue(c *cursor, from, to int) (text string, isBool, ok bool) {
	if to-from >= 2 && c.toks[from+1].kind == tokOp && c.toks[from+1].value == "::" {
		to = from + 1
	}
	if to-from != 1 {
		return "", false, false
	}
	t := c.toks[from]
	switch {
	case t.kind == tokString:
		text, ok := literalValue(t, c.src)
		return text, false, ok
	case t.kind == tokIdent && (t.value == "true" || t.value == "false"):
		return t.value, true, true
	}
	return "", false, false
}

// insertBuckets reads INSERT INTO storage.buckets [AS a] (columns) VALUES
// (...), ... [ON CONFLICT ...]. It reports false, and records nothing, when
// a row's id is not a literal or the statement has another shape.
func (s *state) insertBuckets(c *cursor) bool {
	if !c.acceptKw("insert", "into") {
		return false
	}
	if _, err := c.name(); err != nil {
		return false
	}
	if c.acceptKw("as") {
		if _, err := c.ident(); err != nil {
			return false
		}
	}
	end, err := c.group()
	if !c.isPunct("(") || err != nil {
		return false
	}
	columns := c.identifiers(c.i+1, end-1)
	idAt := slices.Index(columns, "id")
	c.i = end
	if idAt < 0 || !c.acceptKw("values") {
		return false
	}
	var rows []*setBucket
	for {
		end, err := c.group()
		if !c.isPunct("(") || err != nil {
			return false
		}
		items := c.splitList(c.i+1, end-1)
		if len(items) != len(columns) {
			return false
		}
		b := &setBucket{creator: s.m, created: s.at}
		for i, r := range items {
			v, boolean, ok := bucketValue(c, r[0], r[1])
			switch columns[i] {
			case "id":
				if !ok || boolean || v == "" {
					return false
				}
				b.id = v
			case "name":
				if ok && !boolean {
					name := v
					b.name = &name
				}
			case "public":
				if ok && (v == "true" || v == "false") {
					p := v == "true"
					b.public = &p
				}
			}
		}
		if !slices.Contains(columns, "public") {
			// The column's default (supabase/storage tenant migration 0008).
			p := false
			b.public = &p
		}
		rows = append(rows, b)
		c.i = end
		if !c.acceptPunct(",") {
			break
		}
	}
	updates := false
	for j := c.i; j < len(c.toks); j++ {
		updates = updates || c.toks[j].kind == tokIdent && c.toks[j].value == "update"
	}
	for _, b := range rows {
		i := slices.IndexFunc(s.buckets.held, func(x *setBucket) bool { return x.id == b.id })
		if i < 0 {
			s.buckets.held = append(s.buckets.held, b)
			continue
		}
		h := s.buckets.held[i]
		// Inserted again: it exists from here on.
		h.uncertain = false
		if updates {
			// ON CONFLICT ... DO UPDATE: the row stays, its public flag is
			// what the update sets, which the pass does not evaluate unless
			// both inserts agree.
			if h.public == nil || b.public == nil || *h.public != *b.public {
				h.public = nil
			}
			h.alter(s)
		}
	}
	return true
}

func (b *setBucket) alter(s *state) {
	if n := len(b.alterations); n > 0 && b.alterations[n-1].migration == s.m {
		b.alterations[n-1].spans = append(b.alterations[n-1].spans, s.at)
		return
	}
	b.alterations = append(b.alterations, alteration{migration: s.m, spans: []byteSpan{s.at}})
}

// updateBuckets reads UPDATE storage.buckets SET ... [WHERE id = '...'].
func (s *state) updateBuckets(c *cursor) {
	c.acceptKw("only")
	q, err := c.name()
	if err != nil || !isBuckets(q) || !c.acceptKw("set") {
		return
	}
	where := len(c.toks)
	depth := 0
	for j := c.i; j < len(c.toks); j++ {
		switch t := c.toks[j]; {
		case t.kind == tokPunct && t.value == "(":
			depth++
		case t.kind == tokPunct && t.value == ")":
			depth--
		case depth == 0 && t.kind == tokIdent && (t.value == "where" || t.value == "from"):
			where = min(where, j)
		}
	}
	var public *bool
	setsPublic := false
	for _, r := range c.splitList(c.i, where) {
		if r[1]-r[0] < 3 || c.toks[r[0]].value == "id" || c.toks[r[0]].value == "(" || c.toks[r[0]].value == "name" {
			s.buckets.held = nil
			s.bucketGap("an UPDATE of storage.buckets that may rename a bucket")
			return
		}
		if c.toks[r[0]].value == "public" {
			setsPublic = true
			if v, _, ok := bucketValue(c, r[0]+2, r[1]); ok && (v == "true" || v == "false") {
				p := v == "true"
				public = &p
			}
		}
	}
	c.i = where
	id, one := bucketCondition(c)
	for _, b := range s.buckets.held {
		if one && b.id != id {
			continue
		}
		if setsPublic {
			b.public = public
			if !one {
				b.public = nil
			}
		}
		b.alter(s)
	}
}

// bucketCondition reads exactly `WHERE id = '<literal>'`.
func bucketCondition(c *cursor) (string, bool) {
	if !c.acceptKw("where", "id") || c.done() || c.toks[c.i].kind != tokOp || c.toks[c.i].value != "=" {
		return "", false
	}
	v, boolean, ok := bucketValue(c, c.i+1, len(c.toks))
	return v, ok && !boolean
}

// bucketRecords emits the storage_bucket nodes of a set.
func (e *emitter) bucketRecords(set *migrationSet) {
	if set.buckets == nil {
		return
	}
	for _, b := range set.buckets.held {
		id := identity("storage_bucket", b.creator.file, qnPart(b.id))
		var public any
		if b.public != nil {
			public = *b.public
		}
		attrs := map[string]any{"name": b.id, "display_name": optional(b.name), "public": public, "uncertain": b.uncertain, "set": set.dir, "tool": set.tool, "declared_in": []string{"migration"}}
		if testscope.Classify(b.creator.file, set.tests) == testscope.Test {
			attrs["scope"] = "test"
		}
		span := b.creator.span(b.created)
		e.node(contract.Node{Type: "node", Identity: id, Kind: "storage_bucket", Level: 4, Name: b.id, QualifiedName: qnPart(b.id), File: b.creator.file, Span: &span, ContentHash: contract.ContentHash(b.creator.source[b.created.start:b.created.end]), Attributes: attrs})
		e.edge("contains", b.creator.identity, id, contract.Evidence{File: b.creator.file, Span: span})
		for _, a := range b.alterations {
			var evidence []contract.Evidence
			for _, x := range a.spans {
				evidence = append(evidence, contract.Evidence{File: a.migration.file, Span: a.migration.span(x)})
			}
			e.edge("alters", a.migration.identity, id, evidence...)
		}
	}
}
