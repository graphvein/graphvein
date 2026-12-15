package entry

import (
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads clap's builder (rows ECL-B1..ECL-B4, ECL-C1, ECL-H2,
// ECL-P1 of docs/contract/claims/entry-rust.md): a tree written as a chain
// from `Command::new(..)` (inline, through one immutable binding, or as
// the one exit of a repository function) that a matches call parses, and
// the `match m.subcommand()` dispatch of its result.

// rsBuild is one builder read: the record holding the expression and the
// counter of the trees it made.
type rsBuild struct {
	pr    *rsProgram
	fn    rsFn
	depth int
	// unread marks a form the rows do not read anywhere in the tree (a
	// refused or unlisted method, a dynamic name): no tree.
	unread bool
	// start is what the repository code that runs while the tree is
	// built rests on: method arguments and the statements of tree
	// functions (review findings RV-A4, RV-A5); refused when one of them
	// visibly ends the program.
	start rsStart
}

// builderReceiver reports whether a matches method's receiver may be a
// builder tree (ECL-B4): a chain, a binding or a call; the tree itself is
// read by runBuilder.
func (p *rsPass) builderReceiver(fn rsFn, x *facts.RsExpr) bool {
	if x == nil {
		return false
	}
	switch x.Kind {
	case facts.RsRef, facts.RsIdent:
		return true
	}
	return false
}

// runBuilder reads the tree a matches call parses and its dispatch.
func (p *rsPass) runBuilder(pr *rsProgram, rc rsReach) {
	if rc.start.refused || !rc.argv {
		tag("ECL-B4")
		return
	}
	r := rc.fn.body()
	call := r.Calls[rc.call]
	bd := &rsBuild{pr: pr, fn: rc.fn}
	root := p.builderTree(bd, rc.fn, call.Call.Object, false)
	if root == nil || bd.unread {
		tag("ECL-D")
		return
	}
	if bd.start.refused {
		tag("ECL-B4")
		return
	}
	ver := p.clapVersion(rc.fn.f.path, false)
	if !ver.ok {
		tag("ECL-V1")
		return
	}
	if !pr.runner {
		p.builderDispatch(pr, rc, root)
	}
	p.emitTree(pr, root, ver, rc.start.merge(bd.start))
}

// builderTree reads a tree expression in a record: a chain of methods on
// `Command::new(..)` (each a ref_call of the record), a binding of one, a
// call of a repository function whose one exit is one.
func (p *rsPass) builderTree(bd *rsBuild, fn rsFn, x *facts.RsExpr, conditional bool) *rsCmd {
	if x == nil || bd.depth > 8 {
		return nil
	}
	r := fn.body()
	switch x.Kind {
	case facts.RsRef:
		if x.Ref < 1 || x.Ref > len(r.Calls) {
			return nil
		}
		c := r.Calls[x.Ref-1]
		if c.Block != 0 && !p.straight(fn, c.Block) {
			// A registration in a branch, loop or arm (ECL-C1).
			tag("ECL-C1")
			conditional = true
		}
		return p.builderCall(bd, fn, c, conditional)
	case facts.RsIdent:
		// One immutable binding whose only other occurrence is this one.
		var bind *facts.RsBinding
		for i := range r.Bindings {
			b := &r.Bindings[i]
			for _, n := range b.Names {
				if n == x.Name {
					if bind != nil {
						return nil
					}
					bind = b
				}
			}
		}
		if bind == nil || bind.Kind != facts.RsBindLet || len(bind.Mut) > 0 {
			return nil
		}
		uses := 0
		for _, u := range r.Uses {
			if u.Name == x.Name {
				uses++
			}
		}
		for _, m := range fn.f.e.Macros {
			if m.Func == fn.rec+1 && rsTokensName(m.Tokens, x.Name) {
				uses++
			}
		}
		if uses != 1 {
			tag("ECL-B4")
			return nil
		}
		return p.builderTree(bd, fn, bind.Value, conditional)
	}
	return nil
}

// straight reports whether a block is the body or a plain block in it
// (no branch, loop, closure or arm on the way).
func (p *rsPass) straight(fn rsFn, b int) bool {
	r := fn.body()
	for ; b > 0; b = r.Blocks[b].Parent {
		if r.Blocks[b].Kind != facts.RsBlockBlock {
			return false
		}
	}
	return true
}

// builderCall reads one call of a chain.
func (p *rsPass) builderCall(bd *rsBuild, fn rsFn, c facts.RsEntryCall, conditional bool) *rsCmd {
	x := c.Call
	switch x.Kind {
	case facts.RsCall:
		path := rsCalleePath(x)
		ty, method, ok := rsSplitLast(path)
		if ok && method == "new" {
			crate, name, ok := p.r.EntryExternal(fn.f.path, c.Span.Contract(), ty)
			if !ok || crate != "clap" && crate != "clap_builder" || name != "Command" && name != "builder::Command" {
				return nil
			}
			if _, ok := rsCommandMethod("new"); !ok {
				return nil
			}
			tag("ECL-B1")
			if len(x.Args) != 1 {
				return nil
			}
			cmdName := ""
			switch a := x.Args[0]; a.Kind {
			case facts.RsString:
				if a.Name != "" {
					return nil
				}
				cmdName = a.Value
			case facts.RsMacro:
				if a.Ref < 1 || a.Ref > len(fn.f.e.Macros) {
					return nil
				}
				m := fn.f.e.Macros[a.Ref-1]
				mc, mn, ok := p.r.EntryExternal(fn.f.path, m.Span.Contract(), m.Name)
				if !ok || mc != "clap" && mc != "clap_builder" || mn != "crate_name" || len(m.Tokens) != 0 {
					return nil
				}
				if row, ok := rsAPI("clap_builder", "crate_name!"); !ok || row.Class != "read" {
					return nil
				}
				cmdName = bd.pr.prog.Package
			default:
				p.b.Diagnose(fn.f.path, "info", CodeCommandNameDynamic, "a clap Command whose name is not a literal: it is not claimed")
				return nil
			}
			p.trees++
			owner := fn.f.recordOwner(fn.rec)
			return &rsCmd{name: cmdName, file: fn.f, span: c.Span, owner: owner, conditional: conditional, assumes: rsSet{}, builderID: p.trees}
		}
		// A repository function whose one exit is a tree.
		if path == "" || len(x.Args) != 0 {
			return nil
		}
		next, _, ok := p.resolveFn(fn.f.path, c.Span, path, bd.pr.files)
		if !ok {
			return nil
		}
		return p.treeFn(bd, next, conditional)
	case facts.RsMethod:
		cmd := p.builderTree(bd, fn, x.Object, conditional)
		if cmd == nil {
			return nil
		}
		p.builderMethod(bd, fn, cmd, x, c, conditional)
		if bd.unread {
			return nil
		}
		return cmd
	}
	return nil
}

// treeFn reads the tree a function returns: its body's tail value, with
// no `return`, `?` or other exit (ECL-B2: one exit), its attributes inert.
func (p *rsPass) treeFn(bd *rsBuild, fn rsFn, conditional bool) *rsCmd {
	r := fn.body()
	if r.SelfParam != "" || len(r.Params) != 0 || len(r.Tries) > 0 {
		return nil
	}
	if item := r.Item - 1; item < 0 || fn.f.itemMacroAttrs(item, nil) {
		return nil
	} else if fn.f.itemCfg(item).cfg {
		conditional = true
	}
	var tail *facts.RsExpr
	for _, j := range r.Jumps {
		switch {
		case j.Kind == facts.RsJumpTail && j.Block == 0:
			tail = j.Value
		case j.Kind == facts.RsJumpTail:
		default:
			return nil
		}
	}
	if tail == nil {
		return nil
	}
	// The statements before the tail run while the tree is built, read
	// as startup code (RV-A5).
	for _, j := range r.Jumps {
		if j.Kind == facts.RsJumpTail && j.Block == 0 {
			bd.start = bd.start.merge(p.before(fn, j.Span, false))
		}
	}
	bd.depth++
	defer func() { bd.depth-- }()
	return p.builderTree(bd, fn, tail, conditional)
}

// builderMethod applies one method of a chain to its command (ECL-B2,
// ECL-B3, ECL-S1, ECL-P2, ECL-U1); a refused or unlisted method makes the
// tree unread.
func (p *rsPass) builderMethod(bd *rsBuild, fn rsFn, c *rsCmd, x facts.RsExpr, call facts.RsEntryCall, conditional bool) {
	row, ok := rsCommandMethod(x.Name)
	if !ok || row.Class == "refuse" {
		tag("ECL-D")
		bd.unread = true
		return
	}
	lit := func() (*facts.RsExpr, bool) {
		if len(x.Args) != 1 {
			return nil, false
		}
		return &x.Args[0], true
	}
	switch x.Name {
	case "subcommand":
		tag("ECL-B2")
		a, ok := lit()
		var child *rsCmd
		if ok {
			child = p.builderTree(bd, fn, a, conditional)
		}
		if bd.unread {
			return
		}
		if child == nil {
			// The argument still runs while the tree is built.
			for i := range x.Args {
				bd.start = bd.start.merge(p.buildExpr(fn, &x.Args[i], 0).st)
			}
			c.childrenUnread = true
			p.b.Diagnose(fn.f.path, "info", CodeChildUnproven, "a clap subcommand the rows do not read: its commands are not claimed")
			return
		}
		child.parent = c
		c.children = append(c.children, child)
	case "subcommands", "mut_subcommand", "mut_subcommands", "defer":
		tag("ECL-B2")
		c.childrenUnread = true
	case "name":
		tag("ECL-B2")
		if a, ok := lit(); ok && a.Kind == facts.RsString && a.Name == "" {
			c.name = a.Value
		} else {
			bd.unread = true
		}
	case "alias", "visible_alias":
		tag("ECL-B3")
		if a, ok := lit(); ok && a.Kind == facts.RsString && a.Name == "" {
			c.aliases = append(c.aliases, a.Value)
		} else if ok && (a.Kind == facts.RsIdent || a.Kind == facts.RsPath) && a.Name == "None" {
			c.aliases, c.aliasesUnknown = nil, false
		} else {
			c.aliasesUnknown = true
		}
	case "aliases", "visible_aliases":
		tag("ECL-B3")
		c.aliasesUnknown = true
	case "hide":
		tag("ECL-B3")
		if a, ok := lit(); ok && a.Kind == facts.RsBool {
			c.hidden.write(a.Value == "true")
		} else {
			c.hidden.unknown()
		}
	case "subcommand_required":
		tag("ECL-S1")
		if a, ok := lit(); ok && a.Kind == facts.RsBool {
			c.subRequired.write(a.Value == "true")
		} else {
			c.subRequired.unknown()
		}
	case "arg_required_else_help":
		tag("ECL-S1")
		if a, ok := lit(); !ok || a.Kind != facts.RsBool || a.Value != "false" {
			c.runnableUnknown = true
		}
	case "group", "groups":
		tag("ECL-S1")
		c.asserted, c.runnableUnknown, c.group = true, true, true
	case "infer_subcommands":
		tag("ECL-U1")
		if a, ok := lit(); ok && a.Kind == facts.RsBool {
			c.inferSub.write(a.Value == "true")
		} else {
			c.inferSub.unknown()
		}
	case "disable_help_subcommand":
		tag("ECL-P2")
		if a, ok := lit(); ok && a.Kind == facts.RsBool {
			c.noHelpSub.write(a.Value == "true")
		} else {
			c.noHelpSub.unknown()
		}
	case "allow_external_subcommands", "external_subcommand_value_parser":
		tag("ECL-R5")
		c.external = true
	default:
		switch row.Class {
		case "no-effect":
		default:
			tag("ECL-P2")
			c.asserted = true
			if row.has("ECL-B3") {
				c.aliasesUnknown = true
			}
		}
	}
	// A method argument runs while the tree is built, inside the
	// matches call (RV-A4): read with the startup shapes (buildExpr); a
	// value of clap's own keeps the level asserted (its handlers rest on
	// clap's checks, ECL-P2).
	for i := range x.Args {
		if x.Name != "subcommand" && !rsLiteral(&x.Args[i]) {
			c.asserted = true
			bd.start = bd.start.merge(p.buildExpr(fn, &x.Args[i], 0).st)
		}
	}
}

// builderDispatch starts the builder dispatch from the matches call's
// value: one immutable binding, a match on its `subcommand()`, or a call
// it is handed to (ECL-H2).
func (p *rsPass) builderDispatch(pr *rsProgram, rc rsReach, root *rsCmd) {
	if rc.method != "get_matches" && rc.method != "get_matches_from" && rc.method != "get_matches_mut" {
		return
	}
	r := rc.fn.body()
	isCall := func(x *facts.RsExpr) bool {
		x = rsStripRef(x)
		return x != nil && x.Kind == facts.RsRef && x.Ref-1 == rc.call
	}
	for _, b := range r.Bindings {
		if b.Kind == facts.RsBindLet && isCall(b.Value) && len(b.Names) == 1 && len(b.Mut) == 0 && (b.Pattern == nil || b.Pattern.Kind == facts.RsBind && b.Pattern.Value == "") {
			p.dispatch(pr, rsVal{fn: rc.fn, name: b.Names[0], scope: b.Scope, cmd: root, kind: rsValMatches, from: b.Span})
			return
		}
	}
	for _, m := range r.Matches {
		x := rsStripRef(&m.Value)
		if x == nil || x.Kind != facts.RsRef {
			continue
		}
		c := r.Calls[x.Ref-1].Call
		if c.Kind == facts.RsMethod && c.Name == "subcommand" && len(c.Args) == 0 && isCall(c.Object) && !p.configuredAt(rc.fn, m.Span, m.Block) {
			p.builderArms(pr, rsVal{fn: rc.fn, cmd: root, kind: rsValMatches}, m)
			return
		}
	}
}

// builderAlt classifies one alternative of a `subcommand()` arm: the
// literal name it matches (`Some(("name", sub))`), `None`, a catch-all, or
// unknown; bind is the sub-matches binding.
func (p *rsPass) builderAlts(f *rsFile, span facts.RsSpan, x *facts.RsExpr) (alts []rsAlt, binds []string) {
	x = rsStripRefPat(x)
	if x == nil {
		return []rsAlt{{}}, nil
	}
	switch x.Kind {
	case facts.RsOr:
		for i := range x.Args {
			a, b := p.builderAlts(f, span, &x.Args[i])
			alts, binds = append(alts, a...), append(binds, b...)
		}
		return alts, binds
	case facts.RsWild:
		return []rsAlt{{all: true, known: true, plain: true}}, nil
	case facts.RsBind:
		if x.Name == "None" && !p.r.EntryScanned(f.path, span.Contract(), "None") {
			return []rsAlt{{none: true, known: true}}, nil
		}
		if p.irrefutable(f, span, x) {
			return []rsAlt{{all: true, known: true, plain: true}}, nil
		}
	case facts.RsPath:
		if x.Name == "None" && !p.r.EntryScanned(f.path, span.Contract(), "None") {
			return []rsAlt{{none: true, known: true}}, nil
		}
	case facts.RsTStruct:
		if x.Name != "Some" || len(x.Args) != 1 || p.r.EntryScanned(f.path, span.Contract(), "Some") {
			break
		}
		t := rsStripRefPat(&x.Args[0])
		if t == nil {
			break
		}
		if t.Kind != facts.RsTuple {
			if p.irrefutable(f, span, t) {
				return []rsAlt{{all: true, known: true, plain: true}}, nil
			}
			break
		}
		if len(t.Args) < 1 || len(t.Args) > 2 {
			break
		}
		plain := true
		var bind []string
		if len(t.Args) == 2 {
			s := rsStripRefPat(&t.Args[1])
			plain = p.irrefutable(f, span, s)
			if s != nil && s.Kind == facts.RsBind {
				bind = []string{s.Name}
			}
		}
		switch n := t.Args[0]; {
		case n.Kind == facts.RsString && n.Name == "":
			return []rsAlt{{variant: n.Value, known: true, plain: plain, pattern: x}}, bind
		case p.irrefutable(f, span, &n):
			return []rsAlt{{all: true, known: true, plain: plain, pattern: x}}, bind
		}
	}
	return []rsAlt{{}}, nil
}

// builderArms proves the handlers of a level's children from a `match
// m.subcommand()` (ECL-H2): for each child the first arm whose literal is
// its name (clap reports the canonical name: an alias literal never
// matches, ECL-P1), every earlier alternative a different literal or
// `None`, unguarded and outside `cfg`.
func (p *rsPass) builderArms(pr *rsProgram, v rsVal, m facts.RsEntryMatch) {
	tag("ECL-H2")
	f := v.fn.f
	names := map[string]bool{}
	for _, ch := range v.cmd.children {
		names[ch.name] = true
	}
	for _, arm := range m.Arms {
		alts, _ := p.builderAlts(f, arm.Span, &arm.Pattern)
		for _, a := range alts {
			if a.known && !a.all && !a.none && !names[a.variant] && !v.cmd.childrenUnread {
				tag("ECL-P1")
				p.b.Diagnose(f.path, "info", CodeDispatchDeadArm, "a clap dispatch arm for "+a.variant+" never runs: no subcommand of the level is named so (clap reports the canonical name)")
			}
		}
	}
	for _, ch := range v.cmd.children {
		ch.dispatchNote = "no arm"
		for _, arm := range m.Arms {
			alts, binds := p.builderAlts(f, arm.Span, &arm.Pattern)
			other, unknown := true, false
			var hit *rsAlt
			for i := range alts {
				a := &alts[i]
				switch {
				case !a.known:
					other, unknown = false, true
				case a.none:
				case a.all || a.variant == ch.name:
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
				ch.handler = p.armHandler(pr, v.fn, arm, ch, rsAlt{})
				ch.dispatched = true
				if len(binds) == 1 && len(alts) == 1 && len(ch.children) > 0 {
					p.dispatch(pr, rsVal{fn: v.fn, name: binds[0], scope: arm.Arm, cmd: ch, kind: rsValMatches, depth: v.depth + 1, assumes: v.assumes})
				}
			}
			break
		}
	}
}
