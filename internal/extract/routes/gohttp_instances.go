package routes

import (
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// One creation site run more than once (T126 review 2, V6). An object is a
// creation site, not a router: a constructor in a function called twice
// makes two routers. A router (a constructor's, a zero value's or a child)
// made in a record that may run more than once and that leaves that run
// (returned by a factory, GR-O5, or read through a field of one writer,
// GR-F1) is read only while every registration on it, every child made
// from it and every parameter bound to it lies in its own record (or a
// function literal in it): then every run gives its router the same
// routes, and serving any one of them serves those routes. A use outside (a caller registering on a factory's result,
// a read through a struct field written by a constructor called twice)
// may be another run's router: it escapes (escaped_router).

// expose records routers that leave the run of the record that makes them:
// returned by a factory (GR-O5) or read through a field of one writer
// (GR-F1).
func (l *goLinker) expose(ids []string) {
	if l.exposed == nil {
		l.exposed = map[string]bool{}
	}
	for _, id := range ids {
		l.exposed[id] = true
	}
}

// made records the record a router is made in and returns its id.
func (l *goLinker) made(rec *goRecord, id string) string {
	if l.createdIn == nil {
		l.createdIn = map[string]*goRecord{}
	}
	if _, ok := l.createdIn[id]; !ok && rec != nil {
		l.createdIn[id] = rec
	}
	return id
}

// caller is the record of the named function enclosing the one call of rec
// in the module (row RN-callers): rec's name is called exactly once and
// used in no other way, outside loops, go and defer statements and
// function literals. nil otherwise (a function literal, a name called
// twice or passed as a value, a caller without route payload): rec may
// then run more than once per run of any caller.
func (l *goLinker) caller(rec *goRecord) *goRecord {
	if v, ok := l.callerMemo[rec]; ok {
		return v
	}
	if l.callerMemo == nil {
		l.callerMemo = map[*goRecord]*goRecord{}
	}
	v := l.callerUncached(rec)
	l.callerMemo[rec] = v
	return v
}

func (l *goLinker) callerUncached(rec *goRecord) *goRecord {
	if rec == nil || rec.parent != nil || rec.fn == nil {
		return nil
	}
	calls, values := 0, 0
	var one facts.GoCaller
	var oneFile string
	l.nameUsesOf(rec, func(file string, u facts.GoNameUse) {
		calls += u.Calls
		values += u.Values
		if len(u.Callers) > 0 {
			one, oneFile = u.Callers[0], file
		}
	})
	if calls != 1 || values != 0 || one.Repeat || one.Func == "" {
		return nil
	}
	// The enclosing function, by its name: one record of that name (a
	// method's name module-wide, a function's in the caller's package).
	name, method := strings.TrimPrefix(one.Func, "."), strings.HasPrefix(one.Func, ".")
	var found *goRecord
	for _, file := range facts.Paths(l.files) {
		if !method && path.Dir(file) != path.Dir(oneFile) {
			continue
		}
		for _, r := range l.records[file] {
			if r.parent != nil || r.fn == nil || r.fn.Name != name || (r.fn.Receiver != nil) != method {
				continue
			}
			if found != nil {
				return nil
			}
			found = r
		}
	}
	return found
}

// runChain is rec and the records above it through caller: rec runs once
// per run of each of them. The last is the run root.
func (l *goLinker) runChain(rec *goRecord) []*goRecord {
	var out []*goRecord
	seen := map[*goRecord]bool{}
	for r := rec; r != nil && !seen[r]; r = l.caller(r) {
		seen[r] = true
		out = append(out, r)
	}
	return out
}

// sameRun reports that a use in record use sees the router a record made
// makes in the same run: made's run root is main or init of no receiver
// (one router per program), or use runs only inside runs of that root
// (the root is on use's run chain; a function literal is read at its
// enclosing record).
func (l *goLinker) sameRun(made, use *goRecord) bool {
	chain := l.runChain(made)
	if len(chain) == 0 {
		return false
	}
	root := chain[len(chain)-1]
	if root.fn.Receiver == nil && (root.fn.Name == "main" || root.fn.Name == "init") {
		return true
	}
	for use != nil && use.parent != nil {
		use = use.parent
	}
	for _, r := range l.runChain(use) {
		if r == root {
			return true
		}
	}
	return false
}

// within reports that r is rec or a function literal inside it.
func within(r, rec *goRecord) bool {
	for ; r != nil; r = r.parent {
		if r == rec {
			return true
		}
	}
	return false
}

// sharedInstances makes escape every router made in a record that may run
// more than once, leaving that run and used outside that record.
func (l *goLinker) sharedInstances() {
	made := map[string]*goRecord{}
	for id, rec := range l.createdIn {
		made[id] = rec
	}
	for id, o := range l.objects {
		if o.parent != "" && o.at.rec != nil && o.kind != "param" {
			made[id] = o.at.rec
		}
	}
	ids := make([]string, 0, len(made))
	for id := range made {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		rec := made[id]
		o := l.objects[id]
		if o == nil || !l.exposed[id] || len(o.escapes) > 0 {
			continue
		}
		var out *goAt
		for _, r := range l.registrations {
			if out == nil && !within(r.record, rec) && goHas(r.objects, id) && !l.sameRun(rec, r.record) {
				out = &goAt{r.record, r.call.Block, goStart(r.call.Span)}
			}
		}
		for _, cid := range ids {
			c := l.objects[cid]
			if out == nil && c != nil && c.parent == id && c.at.rec != nil && !within(c.at.rec, rec) && !l.sameRun(rec, c.at.rec) {
				a := c.at
				out = &a
			}
		}
		for _, b := range l.bindings {
			if out == nil && b.object == id && b.at.rec != nil && !within(b.at.rec, rec) && !l.sameRun(rec, b.at.rec) {
				a := b.at
				out = &a
			}
		}
		if out == nil {
			continue
		}
		if l.shared == nil {
			l.shared = map[string]*goRecord{}
		}
		l.shared[id] = rec
		for i := range l.registrations {
			// Its path hangs on where that one router is mounted.
			if r := &l.registrations[i]; r.noPath == "" && goHas(r.objects, id) && l.otherRun(id, r.record) {
				r.noPath = goEscapedRouter
			}
		}
		site := "shared:" + id
		o.escapes = append(o.escapes, site)
		l.tag("GR-O5/one router per run")
		if !l.counted[site+"\x00"+goEscapedRouter] {
			l.diagnostic(out.rec.file, "route_mount_unresolved", "router used outside the function that makes it (that function may run more than once and make one router per run)", contract.Span{StartLine: out.pos.line, StartColumn: out.pos.col, EndLine: out.pos.line, EndColumn: out.pos.col})
		}
		l.count(out.rec.file, site, goEscapedRouter)
	}
}

// otherRun reports a use in rec of a router that sharedInstances found to
// stand for several: what the use adds belongs to one of them only, and which
// one is not read.
func (l *goLinker) otherRun(id string, rec *goRecord) bool {
	made := l.shared[id]
	return made != nil && rec != nil && !within(rec, made) && !l.sameRun(made, rec)
}
