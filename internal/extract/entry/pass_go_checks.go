package entry

import (
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Startup checks of audited dependencies (the dependency audit's may-panic
// rows, claim file section "Startup checks"): a call that panics only when
// a check fails. The rows evaluate some checks (a flag definition on a
// proven command's flag set with literal names that runs at most once on
// it, a range over a literal list of literals unrolled; a shorthand lookup
// of a literal; and the checks of the registration rows themselves). A
// check counts when it may run on some serving run (not proven to run on
// no run before the root event): proven to pass, it keeps the fact; proven
// to fail on every run that reaches it, it refuses the claims it guards in
// both tiers; not evaluated, it leaves them unproven in the fact tier and
// is taken to pass only in the inferred tier, under EA-3 ("the committed
// program starts").

// Check outcomes.
const (
	goCheckPass     = "pass"
	goCheckUnproven = "unproven"
	goCheckFail     = "fail"
)

// goWorse returns the worse of two check outcomes (fail before unproven
// before pass).
func goWorse(a, b string) string {
	rank := map[string]int{goCheckPass: 0, goCheckUnproven: 1, goCheckFail: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// goRowChecks are the checks the registration rows evaluate themselves
// (ECB-P2 self-add, EMG-K1/EMG-H1/EMG-P2 server options, schemas and
// clashes): a call of them adds no guard here.
var goRowChecks = map[string]bool{"self-add": true, "server-options": true, "tool-schema": true, "tool-clash": true}

// goFlag is one flag a proven command defines on its local (Flags) or
// persistent (PersistentFlags) set. every marks a definition that runs on
// every serving run that creates the command (after its creation in the
// creating function's straight-line part, or unconditional; calls that
// exit or block taken to return); group numbers the definition call (the
// flags of one unrolled range share it: they run together).
type goFlag struct {
	name, short string
	persistent  bool
	every       bool
	group       int
}

// goFlagProof is the outcome of pflag's definition checks in one program:
// pass when every flag definition that may run is on a proven command's
// Flags() or PersistentFlags() with literal names, runs at most once on
// it, and no name or shorthand is defined twice in one set (the merge of
// the parents' persistent flags is checked per command path when the tree
// is known); fail when a name or shorthand is defined twice by
// definitions one of which runs on every serving run that creates the
// command (or that run together); unproven otherwise.
type goFlagProof struct {
	status string
	flags  map[*goObj][]goFlag
}

// flagProof evaluates pflag's definition checks of the programs a claim
// of kind in file belongs to (guardScope; memoized per kind and scope):
// the definitions that may run before kind's root event (goPass.live).
func (p *goPass) flagProof(kind, file string, normalized bool) *goFlagProof {
	scopeKey, scope := p.guardScope(file)
	key := kind + "\x00" + scopeKey
	if fp, ok := p.flagProofs[key]; ok {
		return fp
	}
	fp := &goFlagProof{status: goCheckPass, flags: map[*goObj][]goFlag{}}
	p.flagProofs[key] = fp
	if normalized {
		// A normalization function may give two flags one name (ECB-U1).
		fp.status = goCheckUnproven
	}
	group := 0
	for _, file := range append(append([]string(nil), p.order...), p.liteOrder...) {
		if goTest(file) || !scope[path.Dir(file)] {
			continue
		}
		for _, r := range p.records[file] {
			for i := range r.f.Calls {
				c := &r.f.Calls[i]
				cl := callee(c.Call)
				if cl == nil || cl.Kind != facts.GoSelector || cl.Name != "Flags" && cl.Name != "PersistentFlags" {
					continue
				}
				at := r.atPos(c.Block, c.Span)
				if t, ok := p.depType(at, cl.Object, 0); ok && t.lib != goCobra {
					continue
				}
				// The command's own sets (Flags, PersistentFlags; the other
				// methods build new sets on each call) must be the receiver
				// of a pflag call written on them: any other use may define
				// flags the rows do not read.
				consumed := false
				for j := range r.f.Calls {
					o := &r.f.Calls[j]
					ocl := callee(o.Call)
					if j == i || ocl == nil || ocl.Kind != facts.GoSelector || ocl.Object == nil || ocl.Object.Kind != facts.GoCall {
						continue
					}
					if o.Span.StartLine == c.Span.StartLine && o.Span.StartColumn == c.Span.StartColumn &&
						(o.Span.EndLine > c.Span.EndLine || o.Span.EndLine == c.Span.EndLine && o.Span.EndColumn > c.Span.EndColumn) {
						if inner := callee(*ocl.Object); inner != nil && inner.Kind == facts.GoSelector && inner.Name == cl.Name {
							consumed = true
						}
					}
				}
				if !consumed && !p.flagSetLocal(r, c) {
					fp.status = goWorse(fp.status, goCheckUnproven)
				}
			}
			for _, ck := range r.checks {
				if !strings.HasPrefix(ck.check, "flag-") || ck.check == "flag-merge" {
					continue
				}
				if !p.live(kind, r.atPos(ck.block, ck.span)) {
					// No run reaches it before the root event.
					continue
				}
				group++
				if !p.flagDef(kind, r, ck, group, fp) {
					fp.status = goWorse(fp.status, goCheckUnproven)
				}
			}
		}
	}
	for _, list := range fp.flags {
		fp.status = goWorse(fp.status, goFlagsClash(list))
	}
	return fp
}

// flagDef reads one flag definition (check "flag-def:N:S") on a proven
// command's Flags() or PersistentFlags() and records it (each name of an
// unrolled range); false when it is not read: a name or shorthand that is
// no literal, a set that is not a proven command's, or a definition that
// may run more than once on its set (in a loop, unless a range over a
// literal list it runs once per element; in a function other than the one
// creating the command, main or init).
func (p *goPass) flagDef(kind string, r *goRec, ck goCheck, group int, fp *goFlagProof) bool {
	parts := strings.Split(ck.check, ":")
	if len(parts) != 3 || parts[0] != "flag-def" {
		return false
	}
	nameAt, err1 := strconv.Atoi(parts[1])
	shortAt, err2 := strconv.Atoi(parts[2])
	cl := callee(ck.call.Call)
	if err1 != nil || err2 != nil || cl == nil || cl.Kind != facts.GoSelector || cl.Object == nil {
		return false
	}
	at := r.atPos(ck.block, ck.span)
	setAt := at
	setCall := cl.Object
	if setCall.Kind == facts.GoIdentifier {
		// A local bound once to the set (flagSetLocal checked its uses).
		v, vat, idx, ok := p.value(at, setCall.Name)
		if !ok || idx != 0 || v == nil || v.Kind != facts.GoCall {
			return false
		}
		setCall, setAt = v, vat
	}
	if setCall.Kind != facts.GoCall {
		return false
	}
	set := callee(*setCall)
	if set == nil || set.Kind != facts.GoSelector || set.Name != "Flags" && set.Name != "PersistentFlags" {
		return false
	}
	o := p.command(setAt, set.Object, 0)
	args := ck.call.Call.Args
	if o == nil || nameAt < 0 || nameAt >= len(args) || shortAt >= len(args) {
		return false
	}
	// At most once on the set: the function creating the command (a new
	// object per call), or main or init (run once).
	made, _ := o.created()
	once := made.rec == r || r.parent == nil && r.f.Receiver == nil &&
		(r.f.Name == "init" || r.f.Name == "main" && p.files[r.file].Package == "main")
	if !once || r.noOrder {
		return false
	}
	names, unrolled := p.unrolled(r, ck, &args[nameAt])
	if !unrolled {
		if r.inLoop(ck.block) {
			return false
		}
		name, ok := p.stringOf(at, &args[nameAt], 0)
		if !ok {
			return false
		}
		names = []string{name}
	}
	short := ""
	if shortAt >= 0 {
		var ok bool
		if short, ok = p.stringOf(at, &args[shortAt], 0); !ok {
			return false
		}
	}
	every := false
	p.underNoMays(func() { every = p.afterCreation(o, at) || p.unconditional(kind, at) })
	for _, name := range names {
		fp.flags[o] = append(fp.flags[o], goFlag{name: name, short: short, persistent: set.Name == "PersistentFlags", every: every, group: group})
	}
	return true
}

// inLoop reports a block of r inside a for statement.
func (r *goRec) inLoop(block int) bool {
	for b := block; b > 0 && b < len(r.f.Blocks); b = r.f.Blocks[b].Parent {
		if r.f.Blocks[b].Kind == facts.GoBlockFor {
			return true
		}
	}
	return false
}

// unrolled evaluates a definition whose name is the value variable of the
// innermost enclosing range over a literal slice or array of string
// literals or constants (`for _, n := range []string{"a", "b"} { ...(n) }`)
// as one definition per element, in order: the loop is in no other loop,
// the body runs the definition on every iteration (every path of the
// flow graph from the body back to the loop header passes it), and the
// body leaves the loop only through its header (no break, return or
// goto out of it). A path that ends the program is no path back.
func (p *goPass) unrolled(r *goRec, ck goCheck, name *facts.GoExpr) ([]string, bool) {
	if name == nil || name.Kind != facts.GoIdentifier || len(r.f.Flow) == 0 {
		return nil, false
	}
	loop := -1
	for b := ck.block; b > 0 && b < len(r.f.Blocks); b = r.f.Blocks[b].Parent {
		if r.f.Blocks[b].Kind == facts.GoBlockFor {
			if loop >= 0 {
				return nil, false
			}
			loop = b
		}
	}
	if loop < 0 || loop >= len(r.f.BlockSpans) {
		return nil, false
	}
	span := r.f.BlockSpans[loop]
	within := func(s contract.Span) bool {
		return !goBefore(s, span) && !goEndsBefore(goSpanEnd(span), goSpanEnd(s)) && s != (contract.Span{})
	}
	// The range binding of the loop, its value variable the name, not
	// declared or assigned again inside the loop.
	var rng *facts.GoBinding
	for i := range r.f.Bindings {
		b := &r.f.Bindings[i]
		if !within(b.Span) {
			continue
		}
		for _, n := range b.Names {
			if n == name.Name && (rng != nil || b.Kind != facts.GoBindRange || b.Block != loop || len(b.Names) != 2 || b.Names[1] != name.Name) {
				return nil, false
			}
		}
		if b.Kind == facts.GoBindRange && b.Block == loop && len(b.Names) == 2 && b.Names[1] == name.Name {
			rng = b
		}
	}
	if rng == nil || len(rng.Values) != 1 {
		return nil, false
	}
	lit := &rng.Values[0]
	if lit.Kind != facts.GoComposite || lit.Type == nil || lit.Type.Kind != facts.GoSlice && lit.Type.Kind != facts.GoArray {
		return nil, false
	}
	at := r.atPos(rng.Block, rng.Span)
	var names []string
	for i := range lit.Elements {
		if lit.Elements[i].Key != nil {
			return nil, false
		}
		s, ok := p.stringOf(at, &lit.Elements[i].Value, 0)
		if !ok {
			return nil, false
		}
		names = append(names, s)
	}
	// The flow graph: the header is the loop's first node; the body's
	// nodes lie in the loop's span.
	header, def := -1, r.flowNode(ck.span)
	for i, n := range r.f.Flow {
		if i > 0 && within(n.Span) && n.Span.StartLine == span.StartLine && n.Span.StartColumn == span.StartColumn {
			header = i
			break
		}
	}
	if header < 0 || def < 0 || def == header {
		return nil, false
	}
	for _, ret := range r.f.Returns {
		if within(ret.Span) {
			return nil, false
		}
	}
	stops := r.flowStops(r.exits)
	inside := func(n int) bool { return n >= 0 && n < len(r.f.Flow) && within(r.f.Flow[n].Span) }
	for i, n := range r.f.Flow {
		if i == header || !inside(i) || stops[i] {
			continue
		}
		for _, m := range n.Next {
			if !inside(m) {
				// A break or goto out of the loop.
				return nil, false
			}
		}
	}
	// No path from the header's body successors back to the header
	// avoids the definition.
	seen := map[int]bool{def: true, header: true}
	var work []int
	for _, m := range r.f.Flow[header].Next {
		if inside(m) && !seen[m] {
			seen[m] = true
			work = append(work, m)
		}
	}
	for len(work) > 0 {
		n := work[len(work)-1]
		work = work[:len(work)-1]
		if stops[n] {
			continue
		}
		for _, m := range r.f.Flow[n].Next {
			if m == header {
				return nil, false
			}
			if inside(m) && !seen[m] {
				seen[m] = true
				work = append(work, m)
			}
		}
	}
	return names, true
}

// goFlagsClash decides pflag's definition check over one set's flags: fail
// when a name or shorthand is defined twice by definitions of which one
// runs on every serving run that creates the command or that run
// together (one unrolled range), or a shorthand is longer than one
// character (pflag's AddFlag panics); unproven when only definitions that
// may each run on some run define one twice; pass otherwise.
func goFlagsClash(list []goFlag) string {
	out := goCheckPass
	for i, f := range list {
		if len(f.short) > 1 {
			return goCheckFail
		}
		for _, g := range list[i+1:] {
			if f.persistent != g.persistent || f.name != g.name && (f.short == "" || f.short != g.short) {
				continue
			}
			if f.every || g.every || f.group == g.group {
				return goCheckFail
			}
			out = goCheckUnproven
		}
	}
	return out
}

// objFlags returns the flags a command node's object defines (its own and,
// for a factory call's object, its factory literal's).
func (fp *goFlagProof) objFlags(o *goObj) []goFlag {
	out := append([]goFlag(nil), fp.flags[o]...)
	if o.base != nil {
		out = append(out, fp.flags[o.base]...)
	}
	return out
}

// mergeClash decides cobra's merge of a command's persistent flags and its
// parents' persistent flags into its flag set (mergePersistentFlags:
// AddFlagSet skips a name already there and panics on a shorthand already
// used): fail when the flags that run on every serving run that creates
// their commands clash, unproven when only flags that may run make a
// clash, pass otherwise.
func (fp *goFlagProof) mergeClash(n *goCmdNode) string {
	if fp.mergeClashOf(n, false) {
		return goCheckFail
	}
	if fp.mergeClashOf(n, true) {
		return goCheckUnproven
	}
	return goCheckPass
}

// mergeClashOf reports a clash of the merge over the flags that run on
// every serving run, or (all) over every flag that may run.
func (fp *goFlagProof) mergeClashOf(n *goCmdNode, all bool) bool {
	flagsOf := func(o *goObj) []goFlag {
		var out []goFlag
		for _, f := range fp.objFlags(o) {
			if all || f.every {
				out = append(out, f)
			}
		}
		return out
	}
	parents := map[string]bool{}
	parentShorts := map[string]bool{}
	var parentFlags []goFlag
	for a := n.parent; a != nil; a = a.parent {
		for _, f := range flagsOf(a.obj) {
			if !f.persistent || parents[f.name] {
				continue
			}
			if f.short != "" && parentShorts[f.short] {
				return true
			}
			parents[f.name] = true
			if f.short != "" {
				parentShorts[f.short] = true
			}
			parentFlags = append(parentFlags, f)
		}
	}
	names, shorts := map[string]bool{}, map[string]bool{}
	own := flagsOf(n.obj)
	add := func(f goFlag) bool {
		if names[f.name] {
			return false
		}
		if f.short != "" && shorts[f.short] {
			return true
		}
		names[f.name] = true
		if f.short != "" {
			shorts[f.short] = true
		}
		return false
	}
	for _, f := range own {
		if !f.persistent && add(f) {
			return true
		}
	}
	for _, f := range own {
		if f.persistent && add(f) {
			return true
		}
	}
	for _, f := range parentFlags {
		if add(f) {
			return true
		}
	}
	return false
}

// startupChecks returns the outcome of the startup checks of audited
// calls that may run before kind's root event on some serving run of the
// programs a claim in file belongs to (guardScope: the programs whose
// import closure reaches its package; goPass.live: not after an exit of
// its function's straight-line part or the root event, not in a function
// called only from there, not in a function literal no path reaches):
// fail when one is proven to fail on every run that reaches it, unproven
// when one is not evaluated, pass otherwise. The rows' own checks are
// decided where they register.
func (p *goPass) startupChecks(kind, file string, normalized bool) string {
	scopeKey, scope := p.guardScope(file)
	key := kind + "\x00" + scopeKey
	if s, ok := p.checkMemo[key]; ok {
		return s
	}
	out := goCheckPass
	flags := false
	for _, f := range append(append([]string(nil), p.order...), p.liteOrder...) {
		if goTest(f) || !scope[path.Dir(f)] {
			continue
		}
		for _, r := range p.records[f] {
			for _, ck := range r.checks {
				if goRowChecks[ck.check] || !p.live(kind, r.atPos(ck.block, ck.span)) {
					continue
				}
				switch {
				case strings.HasPrefix(ck.check, "flag-"):
					flags = true
				case strings.HasPrefix(ck.check, "shorthand-lookup:"):
					out = goWorse(out, p.shorthandLiteral(r, ck))
				default:
					out = goWorse(out, goCheckUnproven)
				}
			}
		}
	}
	if flags {
		out = goWorse(out, p.flagProof(kind, file, normalized).status)
	}
	p.checkMemo[key] = out
	return out
}

// shorthandLiteral evaluates a ShorthandLookup: a string literal of at
// most one character passes, a longer one fails (pflag panics), any other
// argument is not evaluated.
func (p *goPass) shorthandLiteral(r *goRec, ck goCheck) string {
	args := ck.call.Call.Args
	if len(args) != 1 {
		return goCheckUnproven
	}
	s, ok := p.stringOf(r.atPos(ck.block, ck.span), &args[0], 0)
	switch {
	case !ok:
		return goCheckUnproven
	case len(s) > 1:
		return goCheckFail
	}
	return goCheckPass
}

// flagSetLocal reports a call X.Flags() or X.PersistentFlags() bound once
// to a local (set := cmd.Flags()) whose every occurrence in the record and
// its function literals is the receiver of a call: the set does not
// escape, its pflag calls are read through the local.
func (p *goPass) flagSetLocal(r *goRec, c *facts.GoEntryCall) bool {
	cl := callee(c.Call)
	name := ""
	var scope goAt
	for _, b := range r.f.Bindings {
		if len(b.Names) != 1 || len(b.Values) != 1 || b.Kind != facts.GoBindDefine && b.Kind != facts.GoBindVar {
			continue
		}
		v := b.Values[0]
		vcl := callee(v)
		if v.Kind != facts.GoCall || vcl == nil || vcl.Kind != facts.GoSelector || vcl.Name != cl.Name || !goSameExpr(vcl.Object, cl.Object) {
			continue
		}
		if b.Span.StartLine <= c.Span.StartLine && c.Span.EndLine <= b.Span.EndLine {
			// Resolved where the name's scope starts.
			name, scope = b.Names[0], r.atPos(b.Block, goSpanEnd(b.Span))
		}
	}
	if name == "" {
		return false
	}
	if v, _, idx, ok := p.value(scope, name); !ok || idx != 0 || v == nil {
		return false
	}
	// Every occurrence of the name: a call's receiver only.
	for _, x := range p.records[r.file] {
		inside := false
		for y := x; y != nil; y = y.parent {
			inside = inside || y == r
		}
		if !inside {
			continue
		}
		for _, u := range x.f.Uses {
			if u.Name == name {
				return false
			}
		}
		for _, s := range x.f.Stores {
			if goMentions(&s.Target, name, true) || goMentions(&s.Value, name, true) {
				return false
			}
		}
		for _, ret := range x.f.Returns {
			for i := range ret.Values {
				if goMentions(&ret.Values[i], name, true) {
					return false
				}
			}
		}
		for _, b := range x.f.Bindings {
			for i := range b.Values {
				if goMentions(&b.Values[i], name, true) {
					return false
				}
			}
		}
		for _, k := range x.f.Calls {
			if goMentions(&k.Call, name, true) {
				return false
			}
		}
	}
	return true
}

// goMentions reports an occurrence of the identifier name in e other
// than as the receiver of a called selector (when receivers is set, the
// object of a call's callee selector is allowed).
func goMentions(e *facts.GoExpr, name string, receivers bool) bool {
	if e == nil {
		return false
	}
	if e.Kind == facts.GoIdentifier {
		return e.Name == name
	}
	if e.Kind == facts.GoCall && receivers {
		if c := callee(*e); c != nil && c.Kind == facts.GoSelector && c.Object != nil && c.Object.Kind == facts.GoIdentifier && c.Object.Name == name {
			for i := range e.Args {
				if goMentions(&e.Args[i], name, receivers) {
					return true
				}
			}
			return false
		}
	}
	for _, x := range []*facts.GoExpr{e.Object, e.Callee, e.Type, e.Left, e.Right} {
		if goMentions(x, name, receivers) {
			return true
		}
	}
	for i := range e.Args {
		if goMentions(&e.Args[i], name, receivers) {
			return true
		}
	}
	for i := range e.Elements {
		if goMentions(&e.Elements[i].Value, name, receivers) || goMentions(e.Elements[i].Key, name, receivers) {
			return true
		}
	}
	return false
}

// guardScope returns the package directories whose startup checks guard
// a claim made in file, with a key naming them: the packages of every
// program of the module whose import closure reaches file's package (a
// program is a main package and the module packages its imports reach,
// transitively; a library package several programs reach is guarded by
// each of them). A package no main package of the module reaches (a
// library whose programs are outside the module) is guarded by the whole
// module, as is a file outside every module.
func (p *goPass) guardScope(file string) (string, map[string]bool) {
	module := p.moduleOf(file)
	dir := path.Dir(file)
	if p.programs == nil {
		p.programs = map[string][]string{}
		p.closures = map[string]map[string]bool{}
		mains := map[string]bool{}
		for f, x := range p.files {
			if x.Go == nil || !strings.HasSuffix(f, ".go") || goTest(f) || x.Package != "main" || !goBuilt(f, x) {
				continue
			}
			mains[path.Dir(f)] = true
		}
		var list []string
		for m := range mains {
			list = append(list, m)
		}
		sort.Strings(list)
		for _, m := range list {
			for d := range p.closure(m) {
				p.programs[d] = append(p.programs[d], m)
			}
		}
	}
	var mains []string
	for _, m := range p.programs[dir] {
		if p.moduleOf(m+"/x.go") == module {
			mains = append(mains, m)
		}
	}
	scope := map[string]bool{}
	if len(mains) == 0 {
		for f := range p.files {
			if p.moduleOf(f) == module {
				scope[path.Dir(f)] = true
			}
		}
		return "module:" + module, scope
	}
	for _, m := range mains {
		for d := range p.closure(m) {
			scope[d] = true
		}
	}
	return "programs:" + strings.Join(mains, ","), scope
}

// closure returns the package directories a package's imports reach in
// its module, the package included (memoized).
func (p *goPass) closure(dir string) map[string]bool {
	if p.closures == nil {
		p.closures = map[string]map[string]bool{}
	}
	if c, ok := p.closures[dir]; ok {
		return c
	}
	if p.byDir == nil {
		p.byDir = map[string][]string{}
		for f, x := range p.files {
			if x.Go != nil && strings.HasSuffix(f, ".go") && !goTest(f) && goBuilt(f, x) {
				p.byDir[path.Dir(f)] = append(p.byDir[path.Dir(f)], f)
			}
		}
		for d := range p.byDir {
			sort.Strings(p.byDir[d])
		}
	}
	out := map[string]bool{dir: true}
	work := []string{dir}
	for len(work) > 0 {
		d := work[0]
		work = work[1:]
		for _, f := range p.byDir[d] {
			for _, imp := range p.importsOf(f) {
				if len(imp.files) == 0 {
					continue
				}
				t := path.Dir(imp.files[0])
				if !out[t] {
					out[t] = true
					work = append(work, t)
				}
			}
		}
	}
	p.closures[dir] = out
	return out
}
