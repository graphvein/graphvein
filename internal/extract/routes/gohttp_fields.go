package routes

import (
	"fmt"
	"path"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Routers held in struct fields (task T126, contract rows
// GR-F1-GR-F3, ADR 0101 Revision 2). A field whose declared type is a
// router type holds the router objects its writes give it:
//
//   - GR-F1 (one writer): every write of the field in the module that the
//     payload keeps (assignments x.f = v, row RL-field; composite literal
//     keys T{f: v}) is one write; the field then holds that write's value
//     for every owner (objects are creation sites, so all owners agree).
//   - GR-F2 (owners): an owner is a local bound once to a composite
//     literal (&T{...}), a field of an owner whose every write is a
//     composite literal key (&T{F: &U{}}: a nested owner), or a method's
//     receiver. A read x.f on a local owner sees the last write of f on
//     that owner before the read in the owner's function, when every
//     write of f in the module is on a local owner and those on this
//     owner are straight-line statements of its function. A read on a
//     receiver is a field parameter object, bound at every method call
//     y.M() whose receiver y is an owner (row RC-owner) to y's field value
//     at the call: an object built in two functions gives two routers,
//     each with its own paths.
//   - GR-F3 (audit): a write whose owner type is not proven (an untyped
//     target of the field's name), or a field that no rule above reads,
//     reads as no object (receiver_unproven); a store into a field
//     these rules read is no escape, unless it stores a router no
//     composition consumes and some use of the field's name in the module
//     lies outside the kept syntax (rows RN-names and RN-unkept): such a
//     router may be served elsewhere (escaped_router).
//
// Every path through a router read from a field rests on assumption
// GR-V9 (text approved 2026-12-21): reflection, unsafe code or a write
// the payload cannot see may store another router in the field. Writes
// of plain module code are counted (row RN-stores) and refuse.

// goFieldAssumption is the path assumption of a route reached through a
// router read from a struct field (text approved 2026-12-21).
const goFieldAssumption = "GR-V9"

// goFieldWrite is one kept write of a router field.
type goFieldWrite struct {
	at    goAt
	value *facts.GoExpr
	// target is an assignment's field chain; owner its operand. A
	// composite literal key has neither; lit is its literal.
	target *facts.GoExpr
	lit    *facts.GoExpr
	// stmt is the assignment's binding index in at.rec.
	stmt int
}

// goOwner is an owner object of GR-F2: a local's composite literal
// (kind lit) or a method receiver (kind recv), with the field path below
// it.
type goOwner struct {
	kind string
	rec  *goRecord
	decl int
	// at is the owner's position among the names decl declares.
	at   int
	path []string
	// typ and file are the owner's struct type.
	typ  *facts.GoExpr
	file string
}

func (o goOwner) key() string {
	return fmt.Sprintf("%s:%s#%d.%d/%s", o.kind, o.rec.key, o.decl, o.at, strings.Join(o.path, "."))
}

// goFieldParam is a receiver's router field read in a method (GR-F2).
type goFieldParam struct {
	rec  *goRecord
	path []string
	key  string
}

// structKey names a struct type: its package directory and name.
func (l *goLinker) structKey(file string, t *facts.GoExpr) (key string, files []string, name string) {
	files, name = l.typeFiles(file, t)
	if name == "" || len(files) == 0 {
		return "", nil, ""
	}
	return path.Dir(files[0]) + "#" + name, files, name
}

// structField is field name of the struct type t written in file: its
// declared type, the file declaring it and the field key.
func (l *goLinker) structField(file string, t *facts.GoExpr, name string) (*facts.GoExpr, string, string) {
	key, files, typ := l.structKey(file, t)
	if key == "" {
		return nil, "", ""
	}
	for _, p := range files {
		g := l.files[p].Go
		if g == nil {
			continue
		}
		for _, s := range g.Structs {
			if s.Name != typ {
				continue
			}
			for i := range s.Fields {
				if hasName(s.Fields[i].Names, name) >= 0 {
					return &s.Fields[i].Type, p, key + "." + name
				}
			}
		}
	}
	return nil, "", ""
}

// exprType is the stated type of a name (typeOf) or of a field chain
// x.f.g through the struct declarations.
func (l *goLinker) exprType(at goAt, e *facts.GoExpr) (*facts.GoExpr, string) {
	if e == nil {
		return nil, ""
	}
	switch e.Kind {
	case facts.GoIdentifier:
		return l.typeOf(at, e)
	case facts.GoSelector:
		if _, ok := l.importOf(at, e.Object); ok {
			return nil, ""
		}
		t, file := l.exprType(at, e.Object)
		if t == nil {
			return nil, ""
		}
		ft, sfile, _ := l.structField(file, t, e.Name)
		return ft, sfile
	}
	return nil, ""
}

// fieldIndex collects, once, the kept writes of every struct field: the
// assignments with a field target (row RL-field) and the keyed elements of
// composite literals in kept syntax. untypedWrites are the files of each
// field name's assignments whose owner type is not proven.
func (l *goLinker) fieldIndex() {
	if l.fieldWrites != nil {
		return
	}
	l.fieldWrites, l.untypedWrites = map[string][]goFieldWrite{}, map[string]map[string]bool{}
	untyped := func(name, file string) {
		if l.untypedWrites[name] == nil {
			l.untypedWrites[name] = map[string]bool{}
		}
		l.untypedWrites[name][file] = true
	}
	var lits func(at goAt, e *facts.GoExpr)
	lits = func(at goAt, e *facts.GoExpr) {
		if e == nil {
			return
		}
		if e.Kind == facts.GoComposite && e.Type != nil {
			for i := range e.Elements {
				el := &e.Elements[i]
				if el.Key == nil || el.Key.Kind != facts.GoIdentifier {
					continue
				}
				if _, _, key := l.structField(at.rec.file, e.Type, el.Key.Name); key != "" {
					l.fieldWrites[key] = append(l.fieldWrites[key], goFieldWrite{at: at, value: &el.Value, lit: e})
				} else if !l.storeElsewhere(at.rec.file, at.rec.file, e.Type, el.Key.Name) {
					// A kept key whose literal type is not proven may
					// write any field of that name (row RN-stores).
					untyped(el.Key.Name, at.rec.file)
				}
			}
		}
		lits(at, e.Object)
		lits(at, e.Callee)
		lits(at, e.Left)
		lits(at, e.Right)
		for i := range e.Args {
			lits(at, &e.Args[i])
		}
		for i := range e.Elements {
			lits(at, &e.Elements[i].Value)
		}
	}
	for _, file := range facts.Paths(l.files) {
		for _, rec := range l.records[file] {
			fn := rec.fn
			for j := range fn.Bindings {
				bd := &fn.Bindings[j]
				at := goAt{rec, bd.Block, goStart(bd.Span)}
				for i := range bd.Values {
					lits(at, &bd.Values[i])
				}
				if bd.Target == nil || len(bd.Values) != 1 || bd.Target.Kind != facts.GoSelector {
					continue
				}
				t, tfile := l.exprType(at, bd.Target.Object)
				key := ""
				if t != nil {
					_, _, key = l.structField(tfile, t, bd.Target.Name)
				}
				if key == "" {
					if t == nil || !l.storeElsewhere(file, tfile, t, bd.Target.Name) {
						untyped(bd.Target.Name, file)
					}
					continue
				}
				l.fieldWrites[key] = append(l.fieldWrites[key], goFieldWrite{at: at, value: &bd.Values[0], target: bd.Target, stmt: j})
			}
			for k := range fn.Returns {
				ret := &fn.Returns[k]
				for i := range ret.Values {
					lits(goAt{rec, ret.Block, goStart(ret.Span)}, &ret.Values[i])
				}
			}
			for k := range fn.Calls {
				c := &fn.Calls[k]
				lits(goAt{rec, c.Block, goStart(c.Span)}, &c.Call)
			}
			for k := range fn.Escapes {
				x := &fn.Escapes[k]
				if x.Form == facts.GoEscapeComposite {
					// The element itself is in its literal's tree
					// elsewhere only when that literal is kept; an
					// escape names the key and the literal's type.
					at := goAt{rec, x.Block, goStart(x.Span)}
					if x.Type != nil && x.Detail != "" {
						if _, _, key := l.structField(rec.file, x.Type, x.Detail); key != "" {
							l.fieldWrites[key] = append(l.fieldWrites[key], goFieldWrite{at: at, value: &x.Value})
						}
					}
				}
			}
		}
	}
	// A keyed element reached both through its kept literal and through a
	// composite escape is one write: keep the distinct (position, value)
	// pairs.
	for key, ws := range l.fieldWrites {
		seen := map[string]bool{}
		out := ws[:0]
		for _, w := range ws {
			k := fmt.Sprintf("%s %d:%d %p", w.at.rec.key, w.at.pos.line, w.at.pos.col, w.value)
			if w.target == nil {
				k = fmt.Sprintf("%s %d:%d %s", w.at.rec.key, w.at.pos.line, w.at.pos.col, goExprKey(w.value))
			}
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, w)
		}
		l.fieldWrites[key] = out
	}
}

// programWrites are the kept writes of a field a read in file from may
// see: go build leaves the _test.go files out of the program, so a read
// outside them does not see theirs.
func (l *goLinker) programWrites(from, key string) []goFieldWrite {
	if goTestFile(from) {
		return l.fieldWrites[key]
	}
	var out []goFieldWrite
	for _, w := range l.fieldWrites[key] {
		if !goTestFile(w.at.rec.file) {
			out = append(out, w)
		}
	}
	return out
}

// goExprKey is a compact structural key of an expression.
func goExprKey(e *facts.GoExpr) string {
	if e == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "(%s %s %s", e.Kind, e.Name, e.Value)
	for _, x := range []*facts.GoExpr{e.Object, e.Callee, e.Type, e.Left, e.Right} {
		b.WriteString(goExprKey(x))
	}
	for i := range e.Args {
		b.WriteString(goExprKey(&e.Args[i]))
	}
	for i := range e.Elements {
		b.WriteString(goExprKey(e.Elements[i].Key))
		b.WriteString(goExprKey(&e.Elements[i].Value))
	}
	b.WriteString(")")
	return b.String()
}

// routerField is the framework of the router-typed field x.f ("" when x's
// type or the field is not proven, or the field is no router), with its
// key.
func (l *goLinker) routerField(at goAt, e *facts.GoExpr) (fw, key string) {
	t, file := l.exprType(at, e.Object)
	if t == nil {
		return "", ""
	}
	ft, sfile, key := l.structField(file, t, e.Name)
	if ft == nil {
		return "", ""
	}
	fw, value := l.routerType(sfile, ft)
	if fw == "" || value {
		return "", ""
	}
	return fw, key
}

// ownerOf is the GR-F2 owner an expression names.
func (l *goLinker) ownerOf(at goAt, e *facts.GoExpr) (goOwner, bool) {
	if e == nil {
		return goOwner{}, false
	}
	switch e.Kind {
	case facts.GoIdentifier:
		n := l.lookup(at, e.Name)
		switch n.kind {
		case "receiver":
			if len(l.writes(n, e.Name)) > 0 || n.rec.fn.Receiver == nil {
				return goOwner{}, false
			}
			return goOwner{kind: "recv", rec: n.rec, decl: -1, typ: &n.rec.fn.Receiver.Type, file: n.rec.file}, true
		case "local":
			if len(l.writes(n, e.Name)) != 1 {
				return goOwner{}, false
			}
			bd := n.rec.fn.Bindings[n.decl]
			if bd.Kind != facts.GoBindDefine && bd.Kind != facts.GoBindVar || len(bd.Values) != len(bd.Names) {
				return goOwner{}, false
			}
			i := hasName(bd.Names, e.Name)
			if lit := goLiteral(&bd.Values[i]); lit != nil {
				return goOwner{kind: "lit", rec: n.rec, decl: n.decl, at: i, typ: lit.Type, file: n.rec.file}, true
			}
		}
	case facts.GoSelector:
		o, ok := l.ownerOf(at, e.Object)
		if !ok {
			return goOwner{}, false
		}
		ft, sfile, key := l.structField(o.file, o.typ, e.Name)
		if ft == nil {
			return goOwner{}, false
		}
		if fw, _ := l.routerType(sfile, ft); fw != "" {
			return goOwner{}, false
		}
		// A nested owner: every write of the field is a composite
		// literal key whose value is a fresh literal.
		l.fieldIndex()
		ws := l.programWrites(at.rec.file, key)
		if len(ws) == 0 || l.untypedStore(at.rec.file, key, e.Name) || l.storesOutside(at.rec.file, key, e.Name) > 0 {
			return goOwner{}, false
		}
		for _, w := range ws {
			if w.lit == nil || goLiteral(w.value) == nil {
				return goOwner{}, false
			}
		}
		out := goOwner{kind: o.kind, rec: o.rec, decl: o.decl, at: o.at, path: append(append([]string(nil), o.path...), e.Name), typ: ft, file: sfile}
		if out.kind == "lit" {
			// The nested literal of this owner's own literal.
			if l.ownerLiteral(out) == nil {
				return goOwner{}, false
			}
		}
		return out, true
	}
	return goOwner{}, false
}

// goLiteral is the composite literal of T{...} or &T{...} with a type.
func goLiteral(v *facts.GoExpr) *facts.GoExpr {
	if v == nil {
		return nil
	}
	if v.Kind == facts.GoUnary && v.Value == "&" && v.Object != nil {
		v = v.Object
	}
	if v.Kind == facts.GoComposite && v.Type != nil {
		return v
	}
	return nil
}

// ownerLiteral is a local owner's literal at its path (nil when a level
// is not a keyed literal).
func (l *goLinker) ownerLiteral(o goOwner) *facts.GoExpr {
	bd := o.rec.fn.Bindings[o.decl]
	lit := goLiteral(&bd.Values[o.at])
	for _, name := range o.path {
		if lit == nil {
			return nil
		}
		var next *facts.GoExpr
		for i := range lit.Elements {
			el := &lit.Elements[i]
			if el.Key != nil && el.Key.Kind == facts.GoIdentifier && el.Key.Name == name {
				next = goLiteral(&el.Value)
			}
		}
		lit = next
	}
	return lit
}

// fieldRead is the value of the router field read e (x.f) at at (GR-F1,
// GR-F2); ok false when no row reads it.
func (l *goLinker) fieldRead(at goAt, e *facts.GoExpr, fw, key string) (goValue, bool) {
	l.fieldIndex()
	if l.untypedStore(at.rec.file, key, e.Name) || l.storesOutside(at.rec.file, key, e.Name) > 0 {
		return goValue{}, false
	}
	ws := l.programWrites(at.rec.file, key)
	if len(ws) == 1 {
		// GR-F1: one writer for every owner.
		w := ws[0]
		v := copied(l.eval(w.at, w.value, fmt.Sprintf("field:%s", key)))
		if !v.proven() || l.framework(v) != fw {
			return goValue{}, false
		}
		for _, id := range v.objects {
			if l.paramRooted(id) {
				// A parameter's router differs per call of the
				// writer: one write is not one router for every owner.
				return goValue{}, false
			}
		}
		l.tag("GR-F1")
		// The routers leave their writer's run through the field (V6).
		l.expose(v.objects)
		v.viaField = true
		return v, true
	}
	o, ok := l.ownerOf(at, e.Object)
	if !ok || len(ws) == 0 {
		return goValue{}, false
	}
	// GR-F2: every write is on a local owner (an assignment through one,
	// or a key of an owner's literal).
	var mine []goFieldWrite
	for _, w := range ws {
		var wo goOwner
		if w.target != nil {
			x, ok := l.ownerOf(w.at, w.target.Object)
			if !ok || x.kind != "lit" {
				return goValue{}, false
			}
			wo = x
		} else {
			wo, ok = l.literalOwner(w)
			if !ok {
				return goValue{}, false
			}
		}
		if o.kind == "lit" && wo.key() == o.key() {
			mine = append(mine, w)
		}
	}
	if o.kind == "recv" {
		id := l.fieldParam(o, e.Name, fw)
		l.tag("GR-F2")
		return goValue{objects: []string{id}, viaField: true}, true
	}
	if at.rec != o.rec || goDeferred(at.rec, at.block) {
		// A read in a go or defer statement runs at no statement
		// position: the last write before it is not known (V4).
		return goValue{}, false
	}
	// The last write on this owner before the read; every write on it
	// is a straight-line statement of the owner's function (or a key of
	// its literal, which runs first).
	var last *goFieldWrite
	for i := range mine {
		w := &mine[i]
		if w.target != nil {
			if w.at.block != 0 {
				return goValue{}, false
			}
			if !goBefore(o.rec.fn.Bindings[w.stmt].Span, at.pos) {
				continue
			}
		}
		if last == nil || last.target == nil || w.target != nil && goStartBefore(last.at.pos, w.at.pos) {
			last = w
		}
	}
	if last == nil {
		return goValue{}, false
	}
	v := copied(l.eval(last.at, last.value, fmt.Sprintf("field:%s/%d:%d", o.key()+"."+e.Name, last.at.pos.line, last.at.pos.col)))
	if !v.proven() || l.framework(v) != fw {
		return goValue{}, false
	}
	l.tag("GR-F2")
	v.viaField = true
	return v, true
}

// literalOwner is the local owner whose literal holds the keyed element of
// a literal-key write (the literal is a local's value, or nested in one
// through keys).
func (l *goLinker) literalOwner(w goFieldWrite) (goOwner, bool) {
	rec := w.at.rec
	for j, bd := range rec.fn.Bindings {
		if (bd.Kind != facts.GoBindDefine && bd.Kind != facts.GoBindVar) || len(bd.Names) != 1 || len(bd.Values) != 1 {
			continue
		}
		top := goLiteral(&bd.Values[0])
		if top == nil {
			continue
		}
		var path []string
		var find func(lit *facts.GoExpr) bool
		find = func(lit *facts.GoExpr) bool {
			if lit == w.lit {
				return true
			}
			for i := range lit.Elements {
				el := &lit.Elements[i]
				if el.Key == nil || el.Key.Kind != facts.GoIdentifier {
					continue
				}
				if sub := goLiteral(&el.Value); sub != nil {
					path = append(path, el.Key.Name)
					if find(sub) {
						return true
					}
					path = path[:len(path)-1]
				}
			}
			return false
		}
		if find(top) {
			id := facts.GoExpr{Kind: facts.GoIdentifier, Name: bd.Names[0]}
			o, ok := l.ownerOf(goAt{rec, bd.Block, goPos{bd.Span.EndLine, bd.Span.EndColumn}}, &id)
			if !ok || o.decl != j {
				return goOwner{}, false
			}
			o.path = path
			return o, true
		}
	}
	return goOwner{}, false
}

// fieldParam is the object of a receiver owner's router field in its
// method (GR-F2), bound at the method's owner calls by bindFieldParams.
func (l *goLinker) fieldParam(o goOwner, name, fw string) string {
	path := append(append([]string(nil), o.path...), name)
	id := fmt.Sprintf("param:%s#field.%s", o.rec.key, strings.Join(path, "."))
	if _, ok := l.objects[id]; !ok {
		l.object(goObject{id: id, framework: fw, kind: "param", file: o.rec.file, span: o.rec.fn.Span, assume: []string{goFieldAssumption}})
		l.fieldParams = append(l.fieldParams, goFieldParam{rec: o.rec, path: path, key: id})
	}
	return id
}

// bindFieldParams binds every field parameter object at the owner calls
// of its method (row RC-owner): y.M() with y an owner binds the object to
// y's field value at the call. New field parameters a value creates are
// bound in turn.
func (l *goLinker) bindFieldParams() {
	done := 0
	for done < len(l.fieldParams) {
		fp := l.fieldParams[done]
		done++
		name := fp.rec.fn.Name
		for _, file := range facts.Paths(l.files) {
			for _, rec := range l.records[file] {
				for k := range rec.fn.Calls {
					c := &rec.fn.Calls[k]
					callee := c.Call.Callee
					if c.Kind != facts.GoCallPlain || callee == nil || callee.Kind != facts.GoSelector || callee.Name != name || callee.Object == nil {
						continue
					}
					at := goAt{rec, c.Block, goStart(c.Span)}
					if l.methodRecord(at, callee.Object, name) != fp.rec {
						continue
					}
					if goDeferred(rec, c.Block) {
						// A deferred or started owner call reads the
						// field when it runs, not at its statement
						// (V4): it binds nothing.
						continue
					}
					read := l.chainExpr(callee.Object, fp.path)
					fw, key := l.routerField(at, read)
					if fw == "" {
						continue
					}
					v, ok := l.fieldRead(at, read, fw, key)
					if !ok || !v.proven() {
						continue
					}
					for _, id := range v.objects {
						l.bind(fp.key, id, at, false)
					}
					l.tag("GR-F2")
				}
			}
		}
	}
}

// chainExpr is x.p1.p2... as a selector chain.
func (l *goLinker) chainExpr(x *facts.GoExpr, path []string) *facts.GoExpr {
	e := x
	for _, name := range path {
		e = &facts.GoExpr{Kind: facts.GoSelector, Object: e, Name: name}
	}
	return e
}

// fieldStoreRead reports a write of the field (T, name) that GR-F1 or
// GR-F2 reads (no escape, GR-F3): the field is a router field with no
// untyped write, and the stored value is no root candidate, or every use
// of the field's name in the module is kept syntax.
func (l *goLinker) fieldStoreRead(at goAt, value *facts.GoExpr, file string, t *facts.GoExpr, name string) bool {
	if t == nil {
		return false
	}
	ft, sfile, key := l.structField(file, t, name)
	if ft == nil {
		return false
	}
	if fw, value := l.routerType(sfile, ft); fw == "" || value {
		return false
	}
	l.fieldIndex()
	if l.untypedStore(at.rec.file, key, name) || l.storesOutside(at.rec.file, key, name) > 0 {
		return false
	}
	v := l.eval(at, value, fmt.Sprintf("fieldstore:%d:%d", at.pos.line, at.pos.col))
	for _, id := range v.objects {
		// A router no composition consumes (a constructor, a parameter's
		// objects) may be served wherever the field is read: every use
		// of the field's name must be kept syntax of a proven type.
		if o := l.objects[id]; o != nil && o.parent == "" && (l.unkeptUses("."+name) > 0 || !l.provenUses(name)) {
			return false
		}
	}
	return true
}

// provenUses reports that every kept selector use x.name of the module
// has an operand of proven type (exprType), and that each use of a router
// field among them is read by GR-F1 or GR-F2 as proven objects: a read no
// rule proves may serve the stored router under another prefix.
func (l *goLinker) provenUses(name string) bool {
	if v, ok := l.typedMemo[name]; ok {
		return v
	}
	ok := true
	var visit func(at goAt, e *facts.GoExpr)
	visit = func(at goAt, e *facts.GoExpr) {
		if e == nil || !ok {
			return
		}
		if e.Kind == facts.GoSelector && e.Name == name {
			if _, imp := l.importOf(at, e.Object); !imp {
				if t, _ := l.exprType(at, e.Object); t == nil {
					ok = false
					return
				}
				if fw, key := l.routerField(at, e); fw != "" {
					if v, read := l.fieldRead(at, e, fw, key); !read || !v.proven() {
						ok = false
						return
					}
				}
			}
		}
		for _, x := range []*facts.GoExpr{e.Object, e.Callee, e.Left, e.Right} {
			visit(at, x)
		}
		for i := range e.Args {
			visit(at, &e.Args[i])
		}
		for i := range e.Elements {
			visit(at, &e.Elements[i].Value)
		}
	}
	for _, file := range facts.Paths(l.files) {
		for _, rec := range l.records[file] {
			fn := rec.fn
			for j := range fn.Bindings {
				bd := &fn.Bindings[j]
				at := goAt{rec, bd.Block, goStart(bd.Span)}
				if bd.Target != nil {
					// The written field is no read; its owner is.
					visit(at, bd.Target.Object)
				}
				for i := range bd.Values {
					visit(at, &bd.Values[i])
				}
			}
			for k := range fn.Returns {
				for i := range fn.Returns[k].Values {
					visit(goAt{rec, fn.Returns[k].Block, goStart(fn.Returns[k].Span)}, &fn.Returns[k].Values[i])
				}
			}
			for k := range fn.Calls {
				visit(goAt{rec, fn.Calls[k].Block, goStart(fn.Calls[k].Span)}, &fn.Calls[k].Call)
			}
			for k := range fn.Escapes {
				visit(goAt{rec, fn.Escapes[k].Block, goStart(fn.Escapes[k].Span)}, &fn.Escapes[k].Value)
			}
		}
	}
	if l.typedMemo == nil {
		l.typedMemo = map[string]bool{}
	}
	l.typedMemo[name] = ok
	return ok
}

// unkeptUses counts the uses of a `.f` key in the module outside the
// kept syntax: every value use in a file without route payload (row
// RN-names), the payload's Unkept count otherwise (row RN-unkept).
func (l *goLinker) unkeptUses(key string) int {
	if n, ok := l.unkeptMemo[key]; ok {
		return n
	}
	n := 0
	for _, file := range facts.Paths(l.files) {
		g := l.files[file].Go
		if g == nil {
			continue
		}
		if g.Routes != nil {
			n += g.Routes.Unkept[key]
		} else {
			n += g.Names[key].Values
		}
	}
	if l.unkeptMemo == nil {
		l.unkeptMemo = map[string]int{}
	}
	l.unkeptMemo[key] = n
	return n
}

// paramRooted reports an object that is a parameter or a child made from
// one (its router depends on the call).
func (l *goLinker) paramRooted(id string) bool {
	for seen := map[string]bool{}; id != "" && !seen[id]; {
		seen[id] = true
		o := l.objects[id]
		if o == nil {
			return false
		}
		if o.kind == "param" {
			return true
		}
		id = o.parent
	}
	return false
}
