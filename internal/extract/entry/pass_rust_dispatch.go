package entry

import (
	"slices"
	"strings"
	"unicode"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file proves which function runs for a command (rows ECL-H1,
// ECL-H2, ECL-P1): the parse's value followed through one immutable
// binding, a parameter fed by the program's one call, or an arm binding,
// each closed by occurrence (it occurs only where the rows read it), to a
// match whose arms name the subcommands.

// Value kinds a dispatch follows.
const (
	rsValStruct  = iota // a struct value: its subcommand field holds the enum (derive)
	rsValEnum           // the subcommand enum itself (derive)
	rsValMatches        // clap's ArgMatches (builder)
)

// rsVal is a value the dispatch follows: name bound in a record's scope
// block to the command it is the parse of.
type rsVal struct {
	fn    rsFn
	name  string
	scope int
	cmd   *rsCmd
	kind  int
	depth int
	// from is where the value is bound (the zero span: the record's
	// start); assumes are what the code run since the parse rests on.
	from    facts.RsSpan
	assumes rsSet
}

// inBlock reports whether block b of a record lies in block scope.
func inBlock(r *facts.RsEntryFunc, b, scope int) bool {
	for i := 0; i <= len(r.Blocks); i++ {
		if b == scope {
			return true
		}
		if b == 0 {
			return false
		}
		b = r.Blocks[b].Parent
	}
	return false
}

// rsUse is an occurrence of a followed name in its record.
type rsUse struct {
	u   facts.RsEntryUse
	idx int
}

// usesOf returns the occurrences of a name in a record's scope block, and
// false when the name occurs in a nested record (a closure or async block
// capturing it) or is bound more than once there.
func (p *rsPass) usesOf(v rsVal) ([]rsUse, bool) {
	r := v.fn.body()
	binds := 0
	for _, b := range r.Bindings {
		if slices.Contains(b.Names, v.name) {
			binds++
		}
	}
	if v.name == "self" {
		// The receiver: no binding can rebind `self`.
		binds++
	}
	if binds != 1 {
		return nil, false
	}
	var out []rsUse
	for i, u := range r.Uses {
		if u.Name == v.name && inBlock(r, u.Block, v.scope) {
			out = append(out, rsUse{u, i})
		}
	}
	for i := range v.fn.f.e.Funcs {
		nf := &v.fn.f.e.Funcs[i]
		if !p.nested(v.fn, i) {
			continue
		}
		for _, u := range nf.Uses {
			if u.Name == v.name {
				return nil, false
			}
		}
	}
	for _, m := range v.fn.f.e.Macros {
		if m.Func == v.fn.rec+1 && rsTokensName(m.Tokens, v.name) {
			return nil, false
		}
	}
	return out, true
}

// nested reports whether record i is nested (at any depth) in fn.
func (p *rsPass) nested(fn rsFn, i int) bool {
	for j := fn.f.e.Funcs[i].Parent; j > 0; j = fn.f.e.Funcs[j-1].Parent {
		if j-1 == fn.rec {
			return true
		}
	}
	return false
}

// rsTokensName reports an identifier token of a name in a token tree.
func rsTokensName(tokens []facts.RsToken, name string) bool {
	for _, t := range tokens {
		if t.Kind == facts.RsTokIdent && t.Text == name || len(t.Tokens) > 0 && rsTokensName(t.Tokens, name) {
			return true
		}
		if t.Kind == facts.RsTokUnaligned {
			return true
		}
	}
	return false
}

// rsStripRef removes `&`, `&mut` and `*` around an expression.
func rsStripRef(x *facts.RsExpr) *facts.RsExpr {
	for x != nil && (x.Kind == facts.RsRefExpr || x.Kind == facts.RsUnary && x.Name == "*") {
		x = x.Object
	}
	return x
}

// isField reports `name.field` (through references).
func isField(x *facts.RsExpr, name, field string) bool {
	x = rsStripRef(x)
	if x == nil || x.Kind != facts.RsFieldX || x.Name != field {
		return false
	}
	o := rsStripRef(x.Object)
	return o != nil && o.Kind == facts.RsIdent && o.Name == name
}

func isIdent(x *facts.RsExpr, name string) bool {
	x = rsStripRef(x)
	return x != nil && x.Kind == facts.RsIdent && x.Name == name
}

// dispatch follows a value to its dispatch match (or a call handing it on)
// and proves the handlers of the command's children.
func (p *rsPass) dispatch(pr *rsProgram, v rsVal) {
	if v.depth > 6 || len(v.cmd.children) == 0 || v.cmd.childrenUnread {
		return
	}
	uses, ok := p.usesOf(v)
	if !ok {
		v.cmd.dispatchNote = "occurrence"
		return
	}
	r := v.fn.body()
	var scrut []int
	for i, m := range r.Matches {
		if !inBlock(r, m.Block, v.scope) {
			continue
		}
		val := &m.Value
		switch v.kind {
		case rsValStruct:
			if isField(val, v.name, v.cmd.subField) {
				scrut = append(scrut, i)
			}
		case rsValEnum:
			if isIdent(val, v.name) {
				scrut = append(scrut, i)
			}
		case rsValMatches:
			if x := rsStripRef(val); x != nil && x.Kind == facts.RsRef {
				if c := r.Calls[x.Ref-1].Call; c.Kind == facts.RsMethod && c.Name == "subcommand" && len(c.Args) == 0 && isIdent(c.Object, v.name) {
					scrut = append(scrut, i)
				}
			}
		}
	}
	// The occurrences the rows read: the scrutinee, reads of other fields
	// (derive), matches accessors that read argument values (builder), and
	// at most one hand-over to a call.
	var handOver []rsUse
	for _, u := range uses {
		inScrut := false
		for _, i := range scrut {
			m := r.Matches[i]
			if rsWithin(u.u.Span, m.Span) && (len(m.Arms) == 0 || rsSpanBefore(u.u.Span, m.Arms[0].Span)) {
				inScrut = true
			}
		}
		switch {
		case inScrut:
		case u.u.Ctx == facts.RsCtxMacro, u.u.Ctx == facts.RsCtxTarget, u.u.Ctx == facts.RsCtxCallee, u.u.Ctx == facts.RsCtxPattern:
			v.cmd.dispatchNote = "occurrence"
			return
		case v.kind == rsValMatches && u.u.Ctx == facts.RsCtxRecv && len(u.u.Path) == 1:
			switch u.u.Path[0] {
			case "subcommand_matches", "subcommand_name", "remove_subcommand", "subcommand":
				tag("ECL-H2")
				v.cmd.dispatchNote = "occurrence"
				return
			}
		case v.kind == rsValStruct && len(u.u.Path) > 0 && u.u.Path[0] != v.cmd.subField && !(u.u.Ctx == facts.RsCtxRecv && len(u.u.Path) == 1):
		case u.u.Ctx == facts.RsCtxArg && len(u.u.Path) == 0:
			handOver = append(handOver, u)
		default:
			v.cmd.dispatchNote = "occurrence"
			return
		}
	}
	switch {
	case len(scrut) == 1 && len(handOver) == 0:
		m := r.Matches[scrut[0]]
		if p.configuredAt(v.fn, m.Span, m.Block) {
			tag("ECL-C2")
			v.cmd.dispatchNote = "configured"
			return
		}
		if !p.reaches(&v, m.Block, m.Span) {
			return
		}
		for _, ch := range v.cmd.children {
			ch.handlerAssumes = rsSet{}.union(ch.handlerAssumes).union(v.assumes)
		}
		if v.kind == rsValMatches {
			p.builderArms(pr, v, m)
		} else {
			p.arms(pr, v, m)
		}
	case len(scrut) == 0 && len(handOver) == 1:
		for _, c := range r.Calls {
			if rsWithin(handOver[0].u.Span, c.Span) && c.Call.Kind == facts.RsCall {
				if !p.reaches(&v, c.Block, c.Span) {
					return
				}
				break
			}
		}
		p.handOver(pr, v, handOver[0].u)
	case len(scrut) > 1:
		v.cmd.dispatchNote = "dispatch_arms"
	}
}

// reaches reports whether a dispatch match or hand-over at span in block
// runs whenever the value's code runs: it is in plain blocks of the
// value's scope, and the code between the value's binding and it has no
// exit or `return` (refused); what that code rests on is added to the
// value's assumptions (a call, a panic: EA-3, EA-5).
func (p *rsPass) reaches(v *rsVal, block int, span facts.RsSpan) bool {
	r := v.fn.body()
	for b := block; b != v.scope; b = r.Blocks[b].Parent {
		if b == 0 || r.Blocks[b].Kind != facts.RsBlockBlock {
			v.cmd.dispatchNote = "branch"
			return false
		}
	}
	from := v.from
	if from == (facts.RsSpan{}) && v.scope > 0 {
		from = facts.RsSpan{r.BlockSpans[v.scope][0], r.BlockSpans[v.scope][1], r.BlockSpans[v.scope][0], r.BlockSpans[v.scope][1]}
	}
	st := p.between(v.fn, from, span, r.Async)
	if st.refused {
		v.cmd.dispatchNote = "exit before dispatch"
		return false
	}
	v.assumes = rsSet{}.union(v.assumes).union(st.assumes)
	return true
}

// configuredAt reports a statement-level `cfg`/`cfg_attr` on a span or a
// statement around it in its function, or a block around it that a
// `cfg!` condition decides (ECL-C2).
func (p *rsPass) configuredAt(fn rsFn, span facts.RsSpan, block int) bool {
	r := fn.body()
	for _, a := range r.Attrs {
		if rsWithin(span, a.Span) {
			st := rsCfgOf(a.Attrs)
			if st.cfg || st.cfgAttr {
				return true
			}
		}
	}
	for b := block; b > 0; b = r.Blocks[b].Parent {
		if c := r.Blocks[b].Cond; c != nil && rsHasCfgMacro(fn.f, c) {
			return true
		}
	}
	return false
}

func rsHasCfgMacro(f *rsFile, x *facts.RsExpr) bool {
	if x == nil {
		return false
	}
	if x.Kind == facts.RsMacro && x.Ref > 0 && x.Ref <= len(f.e.Macros) && f.e.Macros[x.Ref-1].Name == "cfg" {
		return true
	}
	if rsHasCfgMacro(f, x.Object) || rsHasCfgMacro(f, x.Index) {
		return true
	}
	for i := range x.Args {
		if rsHasCfgMacro(f, &x.Args[i]) {
			return true
		}
	}
	return false
}

// handOver follows a value handed to a call of a repository function as
// an argument (`run(cli)`): the function's parameter at that position,
// one plain binding, when the program's sources name the function only in
// that call (ECL-H1).
func (p *rsPass) handOver(pr *rsProgram, v rsVal, u facts.RsEntryUse) {
	r := v.fn.body()
	for _, c := range r.Calls {
		if c.Call.Kind != facts.RsCall || !rsWithin(u.Span, c.Span) {
			continue
		}
		pos := -1
		for i := range c.Call.Args {
			if isIdent(&c.Call.Args[i], v.name) {
				pos = i
			}
		}
		if pos < 0 {
			continue
		}
		path := rsCalleePath(c.Call)
		next, id, ok := p.resolveFn(v.fn.f.path, c.Span, path, pr.files)
		if !ok || id == "" {
			v.cmd.dispatchNote = "hand-over"
			return
		}
		nr := next.body()
		if nr.SelfParam != "" || pos >= len(nr.Params) || nr.Params[pos].Pattern.Kind != facts.RsBind || nr.Params[pos].Pattern.Value != "" {
			v.cmd.dispatchNote = "hand-over"
			return
		}
		if item := nr.Item - 1; item >= 0 && next.f.itemMacroAttrs(item, nil) {
			v.cmd.dispatchNote = "attribute macro"
			return
		}
		p.dispatch(pr, rsVal{fn: next, name: nr.Params[pos].Pattern.Name, cmd: v.cmd, kind: v.kind, depth: v.depth + 1, assumes: v.assumes})
		return
	}
	v.cmd.dispatchNote = "hand-over"
}

// rsAlt is one alternative of an arm pattern: the variant it names (or
// catch-all), whether its sub-patterns are irrefutable, the binding its
// one tuple field or the subcommand field binds.
type rsAlt struct {
	// none marks `None` against an Option subcommand field: no child.
	none    bool
	variant string
	enum    rsItemRef
	all     bool
	known   bool
	plain   bool
	pattern *facts.RsExpr
}

// alts splits an arm pattern into its alternatives.
func (p *rsPass) alts(f *rsFile, span facts.RsSpan, x *facts.RsExpr, optional bool) []rsAlt {
	x = rsStripRefPat(x)
	if x == nil {
		return []rsAlt{{}}
	}
	if x.Kind == facts.RsOr {
		var out []rsAlt
		for i := range x.Args {
			out = append(out, p.alts(f, span, &x.Args[i], optional)...)
		}
		return out
	}
	if optional {
		switch {
		case (x.Kind == facts.RsBind || x.Kind == facts.RsPath) && x.Name == "None" && !p.r.EntryScanned(f.path, span.Contract(), "None"):
			return []rsAlt{{none: true, known: true}}
		case x.Kind == facts.RsTStruct && x.Name == "Some" && len(x.Args) == 1 && !p.r.EntryScanned(f.path, span.Contract(), "Some"):
			return p.alts(f, span, &x.Args[0], false)
		case x.Kind == facts.RsWild:
			return []rsAlt{{all: true, known: true, plain: true}}
		}
		return []rsAlt{{}}
	}
	switch x.Kind {
	case facts.RsWild:
		return []rsAlt{{all: true, known: true, plain: true}}
	case facts.RsBind:
		if x.Name != "" && unicode.IsLower(rune(x.Name[0])) && !p.r.EntryScanned(f.path, span.Contract(), x.Name) {
			return []rsAlt{{all: true, known: true, plain: true}}
		}
		return []rsAlt{{}}
	case facts.RsPath, facts.RsTStruct, facts.RsSStruct:
		qual, last, ok := rsSplitLast(x.Name)
		if !ok {
			return []rsAlt{{}}
		}
		enum, ok := p.deriveType(f, span, qual)
		if !ok {
			return []rsAlt{{}}
		}
		plain := true
		for i := range x.Args {
			if !p.irrefutable(f, span, &x.Args[i]) {
				plain = false
			}
		}
		return []rsAlt{{variant: last, enum: enum, known: true, plain: plain, pattern: x}}
	}
	return []rsAlt{{}}
}

func rsStripRefPat(x *facts.RsExpr) *facts.RsExpr {
	for x != nil && x.Kind == facts.RsRefPat {
		x = x.Object
	}
	return x
}

// irrefutable reports a sub-pattern that always matches: a binding that
// names no item, `_`, `..`, references, tuples and field patterns of
// those.
func (p *rsPass) irrefutable(f *rsFile, span facts.RsSpan, x *facts.RsExpr) bool {
	x = rsStripRefPat(x)
	if x == nil {
		return true
	}
	switch x.Kind {
	case facts.RsWild, facts.RsRest:
		return true
	case facts.RsBind:
		return x.Name != "" && unicode.IsLower(rune(x.Name[0])) && !p.r.EntryScanned(f.path, span.Contract(), x.Name)
	case facts.RsFPat:
		return p.irrefutable(f, span, x.Object)
	case facts.RsTuple:
		for i := range x.Args {
			if !p.irrefutable(f, span, &x.Args[i]) {
				return false
			}
		}
		return true
	case facts.RsAt:
		return p.irrefutable(f, span, x.Object)
	}
	return false
}

// arms proves the handlers of a command's children from its dispatch
// match (ECL-H1): for each child the first arm that can match its
// variant, every earlier arm's every alternative a different variant of
// the same enum, unguarded and outside `cfg`, its sub-patterns
// irrefutable.
func (p *rsPass) arms(pr *rsProgram, v rsVal, m facts.RsEntryMatch) {
	tag("ECL-H1")
	f := v.fn.f
	for _, ch := range v.cmd.children {
		ch.dispatchNote = "no arm"
		for _, arm := range m.Arms {
			alts := p.alts(f, arm.Span, &arm.Pattern, v.kind == rsValStruct && v.cmd.subOptional)
			other, unknown := true, false
			var hit *rsAlt
			for i := range alts {
				a := &alts[i]
				switch {
				case !a.known:
					other, unknown = false, true
				case a.none:
				case a.all:
					other = false
					if hit == nil {
						hit = a
					}
				case rsItemKey(a.enum) != rsItemKey(ch.enum):
					other, unknown = false, true
				case a.variant == ch.variant:
					other = false
					if hit == nil {
						hit = a
					}
				}
			}
			if other {
				continue
			}
			ch.dispatchNote = ""
			switch {
			case unknown || hit == nil:
				ch.dispatchNote = "arm unread"
			case arm.Guard != nil:
				ch.dispatchNote = "guarded"
			case len(rsAttrs(arm.Attrs, "cfg", "cfg_attr")) > 0:
				ch.dispatchNote = "configured"
			case !hit.plain:
				ch.dispatchNote = "refutable"
			default:
				ch.handler = p.armHandler(pr, v.fn, arm, ch, *hit)
				ch.dispatched = true
				p.nestedDispatch(pr, v, arm, ch, *hit)
			}
			break
		}
	}
}

// armHandler is the handler an arm's value proves: one call the linker
// resolves to a repository function (or a method of the arm binding's
// Args type), directly or awaited or tried, or a block holding exactly
// that and nothing else: `function`; any other value: `inline`; a call
// that does not resolve: `unproven`.
func (p *rsPass) armHandler(pr *rsProgram, fn rsFn, arm facts.RsEntryArm, ch *rsCmd, hit rsAlt) Handler {
	r := fn.body()
	x := arm.Value
	for x != nil && (x.Kind == facts.RsAwait || x.Kind == facts.RsTry) {
		x = x.Object
	}
	if x == nil {
		return Handler{Kind: HandlerInline}
	}
	if x.Kind == facts.RsBlockX && x.Ref > 0 {
		b := x.Ref - 1
		var calls []int
		for i, c := range r.Calls {
			if inBlock(r, c.Block, b) {
				calls = append(calls, i)
			}
		}
		for _, bd := range r.Bindings {
			if inBlock(r, bd.Block, b) {
				return Handler{Kind: HandlerInline}
			}
		}
		for _, mc := range fn.f.e.Macros {
			if mc.Func == fn.rec+1 && rsWithin(mc.Span, r.BlockSpans[b]) {
				return Handler{Kind: HandlerInline}
			}
		}
		for _, mt := range r.Matches {
			if inBlock(r, mt.Block, b) {
				return Handler{Kind: HandlerInline}
			}
		}
		for _, x := range r.Exits {
			if inBlock(r, x.Block, b) && x.Kind != facts.RsExitDebugAssert {
				return Handler{Kind: HandlerUnproven}
			}
		}
		for _, j := range r.Jumps {
			if inBlock(r, j.Block, b) && j.Kind == facts.RsJumpReturn {
				return Handler{Kind: HandlerUnproven}
			}
		}
		if len(calls) != 1 || !r.Calls[calls[0]].Statement && !p.tailCall(r, b, calls[0]) {
			return Handler{Kind: HandlerInline}
		}
		return p.callHandler(pr, fn, calls[0], ch, hit)
	}
	if x.Kind == facts.RsRef {
		return p.callHandler(pr, fn, x.Ref-1, ch, hit)
	}
	return Handler{Kind: HandlerInline}
}

// tailCall reports whether call i is the tail value of block b.
func (p *rsPass) tailCall(r *facts.RsEntryFunc, b, i int) bool {
	for _, j := range r.Jumps {
		if j.Kind == facts.RsJumpTail && j.Block == b && j.Value != nil {
			x := j.Value
			for x != nil && (x.Kind == facts.RsAwait || x.Kind == facts.RsTry) {
				x = x.Object
			}
			if x != nil && x.Kind == facts.RsRef && x.Ref-1 == i {
				return true
			}
		}
	}
	return false
}

// callHandler resolves call i of a record to the handler it runs. The
// call proves its handler only when every argument is a plain value
// (rsPlainArg, review finding RV-A2: an argument is evaluated first and
// may leave the arm before the handler runs), and, inside an async
// runtime, the handler is no `#[tokio::main]` function (its runtime
// panics before the body runs, RV-A3).
func (p *rsPass) callHandler(pr *rsProgram, fn rsFn, i int, ch *rsCmd, hit rsAlt) Handler {
	c := fn.body().Calls[i]
	for j := range c.Call.Args {
		if !rsPlainArg(&c.Call.Args[j]) {
			tag("ECL-H1")
			return Handler{Kind: HandlerUnproven}
		}
	}
	if fn.body().Async {
		if next, ok := p.followCall(fn, c); ok && p.tokioMainFn(next) {
			tag("ECL-A1")
			return Handler{Kind: HandlerUnproven}
		}
	}
	switch c.Call.Kind {
	case facts.RsCall:
		path := rsCalleePath(c.Call)
		if path == "" || p.locallyBound(fn, path) {
			return Handler{Kind: HandlerUnproven}
		}
		id, decl, ok := p.r.EntryResolve(fn.f.path, c.Span.Contract(), path)
		if !ok || !rsFnKind(id) || !pr.files[decl] {
			return Handler{Kind: HandlerUnproven}
		}
		return Handler{Kind: HandlerFunction, Identity: id}
	case facts.RsMethod:
		// A method of the arm binding's Args type (`Cmd::Add(a) =>
		// a.run()`): the one inherent method of that name.
		if !ch.argsTuple || hit.pattern == nil || hit.pattern.Kind != facts.RsTStruct || len(hit.pattern.Args) != 1 {
			return Handler{Kind: HandlerUnproven}
		}
		bind := rsStripRefPat(&hit.pattern.Args[0])
		if bind == nil || bind.Kind != facts.RsBind || !isIdent(c.Call.Object, bind.Name) {
			return Handler{Kind: HandlerUnproven}
		}
		if id, ok := p.inherentMethod(pr, ch.argsType, c.Call.Name); ok {
			return Handler{Kind: HandlerFunction, Identity: id}
		}
	}
	return Handler{Kind: HandlerUnproven}
}

// inherentMethod returns the method of a name a type's impls define, when
// exactly one impl of the program's files defines a method of that name
// for the type (inherent or of a trait), no blanket impl defines one and
// every impl's self type resolves.
func (p *rsPass) inherentMethod(pr *rsProgram, ty rsItemRef, name string) (string, bool) {
	tyID := ty.f.ids[ty.i]
	found := ""
	for file := range pr.files {
		f := p.files[file]
		if f == nil {
			continue
		}
		for i, it := range f.e.Items {
			if it.Kind != facts.RsItemFn || it.Name != name || it.Parent == 0 {
				continue
			}
			impl := f.e.Items[it.Parent-1]
			if impl.Kind != facts.RsItemImpl || impl.Type == nil || impl.Type.Kind != facts.RsType {
				continue
			}
			if slices.Contains(impl.Generics, impl.Type.Name) {
				// A blanket impl may define the name for the type.
				return "", false
			}
			ref, ok := p.typeThrough(f, impl.Span, impl.Type.Name, 0)
			if !ok {
				return "", false
			}
			if ref.f.ids[ref.i] != tyID {
				continue
			}
			// The one impl of the program's files defining the name for
			// the type, inherent or of a trait (a trait method is called
			// by the name only with its trait in scope: otherwise the
			// program does not compile, EP-1).
			if found != "" || f.ids[i] == "" {
				return "", false
			}
			found = f.ids[i]
		}
	}
	return found, found != ""
}

// nestedDispatch follows the arm's binding of a child that has children
// of its own: the Args value of a tuple variant, the subcommand field of a
// named variant, the enum of a `#[command(subcommand)]` variant, within
// the arm or handed on by the arm's one call.
func (p *rsPass) nestedDispatch(pr *rsProgram, v rsVal, arm facts.RsEntryArm, ch *rsCmd, hit rsAlt) {
	if len(ch.children) == 0 || hit.pattern == nil {
		return
	}
	name, kind := "", rsValStruct
	switch {
	case hit.pattern.Kind == facts.RsTStruct && len(hit.pattern.Args) == 1 && (ch.argsTuple || ch.subVariant):
		b := rsStripRefPat(&hit.pattern.Args[0])
		if b == nil || b.Kind != facts.RsBind {
			return
		}
		name = b.Name
		if ch.subVariant {
			kind = rsValEnum
		}
	case hit.pattern.Kind == facts.RsSStruct && ch.subField != "":
		for _, a := range hit.pattern.Args {
			if a.Kind != facts.RsFPat || a.Name != ch.subField {
				continue
			}
			if a.Object == nil {
				name = a.Name
			} else if b := rsStripRefPat(a.Object); b != nil && b.Kind == facts.RsBind {
				name = b.Name
			}
		}
		kind = rsValEnum
	}
	if name == "" {
		return
	}
	p.dispatch(pr, rsVal{fn: v.fn, name: name, scope: arm.Arm, cmd: ch, kind: kind, depth: v.depth + 1, assumes: v.assumes})
}

// locallyBound reports a bare name that a binding of the record or of a
// record around it binds (a `let`, a parameter, a pattern, a name a macro
// invocation may bind): a call of it is not the item of that name.
func (p *rsPass) locallyBound(fn rsFn, path string) bool {
	if strings.Contains(path, "::") {
		return false
	}
	for rec := fn.rec; rec >= 0; rec = fn.f.e.Funcs[rec].Parent - 1 {
		for _, b := range fn.f.e.Funcs[rec].Bindings {
			if b.Kind != facts.RsBindItem && slices.Contains(b.Names, path) {
				return true
			}
		}
		for _, m := range fn.f.e.Macros {
			// An unread macro invocation naming it may bind it (grammar
			// row RSG-194).
			if m.Func == rec+1 && m.Read != facts.RsReadStd && (m.Read == "" || rsTokensName(m.Tokens, path)) {
				return true
			}
		}
	}
	return false
}
