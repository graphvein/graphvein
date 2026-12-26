package entry

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file emits a clap tree's records (derive and builder) through the
// builder: the tiers of each part (fact, or inferred under the startup's,
// the item's and the version's assumptions), the settings, the duplicate
// words of a level (ECL-P2) and the edges.

// runDerive reads the tree of a derive parse reach and its dispatch, and
// emits its records (ECL-K1).
func (p *rsPass) runDerive(pr *rsProgram, rc rsReach) {
	if rc.start.refused || !rc.argv {
		tag("ECL-K1")
		return
	}
	root := p.deriveTree(rc.root)
	if root == nil {
		tag("ECL-D")
		return
	}
	ver := p.clapVersion(rc.root.f.path, true)
	if !ver.ok {
		tag("ECL-V1")
		return
	}
	if (rc.method == "parse" || rc.method == "parse_from") && !pr.runner {
		p.deriveDispatch(pr, rc, root)
	}
	p.emitTree(pr, root, ver, rc.start)
}

// deriveDispatch starts the dispatch from a parse call's value: one
// immutable `let` binding of it, a match on its subcommand field, or a
// call it is handed to.
func (p *rsPass) deriveDispatch(pr *rsProgram, rc rsReach, root *rsCmd) {
	r := rc.fn.body()
	kind := rsValStruct
	if root.subField == "" {
		kind = rsValEnum
	}
	isParse := func(x *facts.RsExpr) bool {
		x = rsStripRef(x)
		return x != nil && x.Kind == facts.RsRef && x.Ref-1 == rc.call
	}
	for _, b := range r.Bindings {
		if b.Kind == facts.RsBindLet && isParse(b.Value) && len(b.Names) == 1 && len(b.Mut) == 0 && (b.Pattern == nil || b.Pattern.Kind == facts.RsBind && b.Pattern.Value == "") {
			p.dispatch(pr, rsVal{fn: rc.fn, name: b.Names[0], scope: b.Scope, cmd: root, kind: kind, from: b.Span})
			return
		}
	}
	for _, m := range r.Matches {
		x := rsStripRef(&m.Value)
		direct := kind == rsValEnum && isParse(x) || kind == rsValStruct && x != nil && x.Kind == facts.RsFieldX && x.Name == root.subField && isParse(x.Object)
		if direct && !p.configuredAt(rc.fn, m.Span, m.Block) {
			p.arms(pr, rsVal{fn: rc.fn, cmd: root, kind: kind}, m)
			return
		}
	}
	for _, c := range r.Calls {
		if c.Call.Kind == facts.RsMethod && isParse(c.Call.Object) {
			// `X::parse().run()`: the one impl method of the parser type
			// of that name, its receiver the value.
			id, ok := p.inherentMethod(pr, rc.root, c.Call.Name)
			if !ok {
				return
			}
			ref, ok := p.byID[id]
			if !ok || ref.f.e.Items[ref.i].Record == 0 || !pr.files[ref.f.path] {
				return
			}
			next := rsFn{ref.f, ref.f.e.Items[ref.i].Record - 1}
			if sp := next.body().SelfParam; sp != "self" && sp != "&self" || ref.f.itemMacroAttrs(ref.i, nil) {
				return
			}
			p.dispatch(pr, rsVal{fn: next, name: "self", cmd: root, kind: kind, depth: 1})
			return
		}
		if c.Call.Kind != facts.RsCall {
			continue
		}
		for pos := range c.Call.Args {
			if !isParse(&c.Call.Args[pos]) {
				continue
			}
			path := rsCalleePath(c.Call)
			next, id, ok := p.resolveFn(rc.fn.f.path, c.Span, path, pr.files)
			if !ok || id == "" {
				return
			}
			nr := next.body()
			if nr.SelfParam != "" || pos >= len(nr.Params) || nr.Params[pos].Pattern.Kind != facts.RsBind || nr.Params[pos].Pattern.Value != "" {
				return
			}
			if item := nr.Item - 1; item >= 0 && next.f.itemMacroAttrs(item, nil) {
				return
			}
			p.dispatch(pr, rsVal{fn: next, name: nr.Params[pos].Pattern.Name, cmd: root, kind: kind, depth: 1})
			return
		}
	}
}

// rsEmitCtx is the state handed down a tree's emission.
type rsEmitCtx struct {
	pr    *rsProgram
	ver   rsVer
	start rsStart
	row   string
}

// emitTree emits a tree's records from its root.
func (p *rsPass) emitTree(pr *rsProgram, root *rsCmd, ver rsVer, start rsStart) {
	ctx := rsEmitCtx{pr: pr, ver: ver, start: start, row: "ECL-K1"}
	if root.builderID != 0 {
		ctx.row = "ECL-B4"
	}
	exist := rsSet{}.union(start.assumes)
	if ver.ea2 {
		exist.add("EA-2")
	}
	p.emitCmd(ctx, root, "", exist, false, false, false, rsFlag{}, rsFlag{})
}

// levelWords marks the words a level's subcommands repeat (ECL-P2): each
// name and alias, and the implicit `help` unless disabled; false when the
// level cannot be decided (a conditional or unread part).
func (p *rsPass) levelWords(c *rsCmd, noHelp rsFlag) (dup bool, decided bool) {
	if c.childrenUnread || len(c.children) == 0 {
		return false, !c.childrenUnread
	}
	if noHelp.set && !noHelp.known {
		return false, false
	}
	seen := map[string][]*rsCmd{}
	if !noHelp.known || !noHelp.value {
		seen["help"] = []*rsCmd{nil}
	}
	for _, ch := range c.children {
		if ch.conditional || ch.aliasesUnknown {
			return false, false
		}
		// A word a command lists twice (an alias equal to its name, a
		// repeated alias) is asserted too (debug_asserts.rs).
		for _, w := range append([]string{ch.name}, ch.aliases...) {
			seen[w] = append(seen[w], ch)
		}
	}
	for _, w := range slices.Sorted(maps.Keys(seen)) {
		cmds := seen[w]
		if len(cmds) < 2 {
			continue
		}
		dup = true
		for i, ch := range cmds {
			if ch == nil {
				continue
			}
			ch.duplicate = true
			if i > 0 && ch.name == w && cmds[0] != ch {
				// Release builds take the first registration of the word
				// (the implicit help before any user command): this one
				// never runs under its name.
				ch.shadowed = true
			}
		}
		p.b.Diagnose(c.file.path, "warning", CodeRegistrationError,
			fmt.Sprintf("clap: the word %q is registered twice on one level: debug builds panic when the level is built, release builds take the first registration", w))
	}
	return dup, true
}

// emitCmd emits one command and its subtree. exist are the assumptions its
// existence rests on, asserted marks an asserted level on the way from
// the root (its handler rests on clap's startup checks: EA-3), unproven a
// level whose handlers the rows cannot decide (a duplicate or undecided
// word, ECL-P2).
func (p *rsPass) emitCmd(ctx rsEmitCtx, c *rsCmd, parentID string, exist rsSet, asserted, unproven, group bool, infer, noHelp rsFlag) {
	exist = exist.union(c.assumes)
	asserted = asserted || c.asserted
	group = group || c.group
	if c.inferSub.set {
		infer = c.inferSub
	}
	if c.noHelpSub.set {
		noHelp = c.noHelpSub
	}
	dupBelow, decided := p.levelWords(c, noHelp)
	runnable, runKnown := true, true
	switch {
	case c.needsSub || c.subRequired.known && c.subRequired.value || c.shadowed:
		runnable = false
	case c.subRequired.set && !c.subRequired.known || c.runnableUnknown || group || c.duplicate:
		runKnown = false
	}
	h := Handler{Kind: HandlerUnproven}
	hAssumes := rsSet{}
	switch {
	case runKnown && !runnable:
		h = Handler{Kind: HandlerNone}
	case unproven || c.duplicate:
		tag("ECL-P2")
	case c.dispatched && (c.handler.Kind == HandlerFunction || c.handler.Kind == HandlerInline):
		h = c.handler
		hAssumes = hAssumes.union(c.handlerAssumes)
		if asserted {
			// The handler runs only when clap's checks at parse time
			// pass for the level and its ancestors (ECL-P2, EA-3).
			hAssumes.add("EA-3")
		}
	}
	extra := map[string]any{"program_file": ctx.pr.prog.File}
	if c.aliasesUnknown {
		extra["aliases_unknown"] = true
	}
	if c.hidden.set && !c.hidden.known {
		extra["hidden_unknown"] = true
	}
	if !runKnown {
		extra["runnable_unknown"] = true
	}
	if c.childrenUnread {
		extra["children_unread"] = true
	}
	if infer.set && (!infer.known || infer.value) {
		tag("ECL-U1")
		extra["matching_unread"] = true
	}
	if c.external {
		extra["external_subcommands"] = true
	}
	if c.duplicate {
		extra["duplicate"] = true
	}
	conditional := c.conditional || ctx.pr.prog.RequiredFeatures || p.prod[c.file.path]
	cmd := Command{
		Site: p.site(c.file, c.span, c.owner), Row: ctx.row, Path: c.path(), Framework: "clap", Program: ctx.pr.prog.Name,
		Aliases: c.aliases, Hidden: c.hidden.known && c.hidden.value, Conditional: conditional, Runnable: runnable,
		VersionBasis: BasisLockfile, Extra: extra,
	}
	if c.parent != nil {
		cmd.Row = "ECL-R1"
		if c.builderID != 0 {
			cmd.Row = "ECL-B2"
		}
	}
	id := ""
	all := exist.union(hAssumes)
	switch {
	case len(exist) > 0:
		band, ok := p.b.admitted(RustInferred, "clap", all.list()...)
		if !ok {
			return
		}
		cmd.Handler = h
		cmd.Inference = ctx.ver.inference(all, band)
	case len(hAssumes) > 0:
		band, ok := p.b.admitted(RustInferred, "clap", all.list()...)
		if ok {
			cmd.Handler = h
			cmd.Inference = ctx.ver.inference(all, band)
		} else {
			cmd.Handler = Handler{Kind: HandlerUnproven}
		}
	default:
		cmd.Handler = h
	}
	id = p.b.Command(cmd)
	if id == "" {
		return
	}
	for _, t := range c.types {
		p.b.Hold(t.f.path, t.f.e.Items[t.i].Span.Contract())
	}
	if parentID != "" {
		p.b.Subcommand(parentID, id, c.file.path, c.span.Contract())
	}
	for _, ch := range c.children {
		p.emitCmd(ctx, ch, id, exist, asserted, unproven || dupBelow || !decided, group, infer, noHelp)
	}
}

// inference builds the inferred fields of a record resting on a set:
// EA-2's release(s) read when the set names it.
func (v rsVer) inference(set rsSet, band inferredBand) Inference {
	in := Inference{Assumes: set.list(), Confidence: band.confidence, Evidence: band.evidence, Adjudicated: band.adjudicated}
	if set["EA-2"] {
		in.VersionRead = v.read
		if len(v.reads) > 1 {
			in.ReleasesRead = slices.Clone(v.reads)
		}
	}
	return in
}

// rsJoin is strings.Join for messages.
func rsJoin(s []string) string { return strings.Join(s, " ") }
