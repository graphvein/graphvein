package entry

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads the work a program hands to the event loop or to a
// promise that ends the process whenever it runs (grammar rows TSG-205,
// TSG-171, TSG-202; toolchain row GTS-41; the runtime audit's job order):
// a callback of process.nextTick, queueMicrotask, setImmediate,
// setTimeout or setInterval, a promise reaction (`then`, `finally`), or a
// listener of an event the program itself emits, whose body always
// throws or exits. The callbacks themselves are not evaluated (what they
// register comes after the root events, TSG-205); what this file decides
// is whether a run may end before a server serves or before a parse that
// runs in a later job.
//
// Job order (Node v24.22.2, runtime audit "Job order"): the synchronous
// code runs first; then the process.nextTick queue and the microtask
// queue (promise reactions, queueMicrotask, the continuations of async
// functions) drain, before the event loop polls for input; timers,
// setImmediate callbacks and input events (a stdio transport's first
// message) come in later turns of the loop, in an order that depends on
// time and input. So an ending callback of the first kind ends every run
// before any server serves (exact); one of the second kind (a timer, an
// immediate, a listener) may end a run before the first message or
// before a parse in a later job: undecided, so the server's tools and the
// parse's commands are not claimed (no assumption covers a run that ends
// before serving). A parse in the synchronous code dispatches before any
// job runs: its commands stand.

// Job kinds (tsEndJob.kind).
const (
	tsJobMicro    = "micro"    // process.nextTick, queueMicrotask
	tsJobMacro    = "macro"    // setImmediate, setTimeout, setInterval
	tsJobReaction = "reaction" // a promise's then or finally callback
	tsJobListener = "listener" // an event listener
)

// tsEndJob is a callback handed to the event loop or a promise that ends
// the process whenever it runs.
type tsEndJob struct {
	// time is the program clock when it was scheduled; cond marks a
	// scheduling that some runs do not make.
	time int
	cond bool
	kind string
	// event is the listener's event name (eventKnown: a literal).
	event      string
	eventKnown bool
	// exit: the callback ends by an exit (not a throw a handler may catch).
	exit bool
	// handled: a later `catch` (or a `then` with a rejection handler) on
	// the reaction's promise handles its rejection.
	handled bool
}

// tsSchedulers are the runtime functions whose first function argument
// runs in a later job (runtime audit class defers), by job kind.
var tsSchedulers = map[string]string{
	"process.nextTick":      tsJobMicro,
	"global.queueMicrotask": tsJobMicro,
	"global.setImmediate":   tsJobMacro,
	"global.setTimeout":     tsJobMacro,
	"global.setInterval":    tsJobMacro,
	"timers.setImmediate":   tsJobMacro,
	"timers.setTimeout":     tsJobMacro,
	"timers.setInterval":    tsJobMacro,
}

// tsListenerMethods are the EventEmitter methods that register a listener
// (runtime audit: events EventEmitter.prototype.*, inherited by process).
var tsListenerMethods = map[string]bool{"on": true, "once": true, "addListener": true, "prependListener": true,
	"prependOnceListener": true, "addEventListener": true}

// scheduleGlobal records an ending callback handed to a runtime scheduler
// (key is the runtime audit's name) or to process's listener methods.
func (p *tsPass) scheduleGlobal(ctx tsCtx, key string, args []tsVal) {
	if !strings.Contains(key, ".") {
		key = "global." + key
	}
	if kind, ok := tsSchedulers[key]; ok {
		if len(args) > 0 {
			p.scheduleJob(ctx, args[0], kind, nil)
		}
		return
	}
	if m, ok := strings.CutPrefix(key, "process."); ok && tsListenerMethods[m] && len(args) > 1 {
		p.scheduleJob(ctx, args[1], tsJobListener, &args[0])
	}
}

// methodJob records an ending callback handed to a method of a value
// that is no library object: a promise's `then` or `finally` (and marks
// the receiver's reaction handled by `catch` or a rejection handler), or
// an emitter's listener methods. It returns the reaction it records, for
// the value the call returns.
func (p *tsPass) methodJob(ctx tsCtx, recv tsVal, method string, args []tsVal) *tsEndJob {
	switch method {
	case "then":
		if len(args) > 1 && recv.react != nil {
			recv.react.handled = true
		}
		if len(args) > 0 {
			return p.scheduleJob(ctx, args[0], tsJobReaction, nil)
		}
	case "finally":
		if len(args) > 0 {
			return p.scheduleJob(ctx, args[0], tsJobReaction, nil)
		}
	case "catch":
		if recv.react != nil {
			recv.react.handled = true
		}
	default:
		if tsListenerMethods[method] && len(args) > 1 {
			p.scheduleJob(ctx, args[1], tsJobListener, &args[0])
		}
	}
	return nil
}

// scheduleJob records fn as a job of the given kind when its body always
// ends the process (tsAlwaysEnds).
func (p *tsPass) scheduleJob(ctx tsCtx, fn tsVal, kind string, event *tsVal) *tsEndJob {
	if fn.k != vFunc || fn.fn == nil || p.prog == nil {
		return nil
	}
	ends, exit := p.alwaysEnds(fn.fn.f, fn.fn.rec, 0)
	if !ends {
		return nil
	}
	j := &tsEndJob{time: p.prog.clock, cond: ctx.cond || ctx.loop || p.prog.ended, kind: kind, exit: exit}
	if event != nil {
		j.event, j.eventKnown = event.s, event.k == vStr && event.strKnown
	}
	if tsTrace != nil {
		tsTrace("an ending " + kind + " job is scheduled")
	}
	p.prog.endJobs = append(p.prog.endJobs, j)
	return j
}

// alwaysEnds reports a function whose body ends the process whenever it
// runs (exit: by an exit): on the body's straight path (no branch, loop,
// try block or lazily evaluated operand around it, no return statement
// before it) a throw statement, an exit (runtime audit class exits:
// process.exit, process.abort, process.reallyExit, process.execve), a
// call of a name no scope declares and the global object lacks (a
// ReferenceError), or a call of a function declaration of the file whose
// body always ends. A generator's body does not run when it is called.
func (p *tsPass) alwaysEnds(f *tsFile, rec, depth int) (ends, exit bool) {
	if depth > 4 || rec < 0 || rec >= len(f.e.Funcs) {
		return false, false
	}
	f.prepare()
	r := &f.e.Funcs[rec]
	if r.Generator {
		return false, false
	}
	best := facts.TSSpan{}
	found := false
	take := func(s facts.TSSpan, block int, isExit bool) {
		if !f.straight(rec, block) || f.flowDead(rec, s) || p.returnsBefore(r, s) {
			return
		}
		if !found || tsSpanEndsBefore(s, best) || s[0] < best[0] || s[0] == best[0] && s[1] < best[1] {
			best, found, exit = s, true, isExit
		}
	}
	for _, t := range r.Throws {
		take(t.Span, t.Block, false)
	}
	for _, c := range r.Calls {
		callee := c.Call.Object
		if c.Call.Kind != facts.TSCall || callee == nil {
			continue
		}
		switch {
		case callee.Kind == facts.TSMember && callee.Object != nil && callee.Object.Kind == facts.TSIdent && callee.Object.Name == "process":
			if _, _, bound := f.resolveName(rec, c.Block, "process"); bound {
				continue
			}
			switch callee.Name {
			case "exit", "abort", "reallyExit", "execve":
				take(c.Span, c.Block, true)
			}
		case callee.Kind == facts.TSIdent:
			dr, scope, bound := f.resolveName(rec, c.Block, callee.Name)
			if !bound {
				if p.undeclared(callee.Name) {
					take(c.Span, c.Block, false)
				}
				continue
			}
			fr := tsDeclaredFunc(f, dr, scope, callee.Name)
			if fr < 0 || fr == rec {
				continue
			}
			if e, x := p.alwaysEnds(f, fr, depth+1); e && (x || !f.e.Funcs[fr].Async || c.Statement) {
				take(c.Span, c.Block, x)
			}
		}
	}
	return found, found && exit
}

// straight reports a block of rec that runs whenever the body runs to
// it: the body and plain blocks only.
func (f *tsFile) straight(rec, block int) bool {
	blocks := f.e.Funcs[rec].Blocks
	for b := block; b > 0; b = blocks[b].Parent {
		if b >= len(blocks) || blocks[b].Kind != facts.TSBlockPlain || blocks[b].Guard != "" {
			return false
		}
	}
	return true
}

// returnsBefore reports a return statement of r that ends before s (an
// arrow's expression body holds s: no return before it).
func (p *tsPass) returnsBefore(r *facts.TSEntryFunc, s facts.TSSpan) bool {
	for _, ret := range r.Returns {
		if tsSpanEndsBefore(ret.Span, s) {
			return true
		}
	}
	return false
}

// tsDeclaredFunc returns the record of the function declaration named
// name in scope of rec, or -1.
func tsDeclaredFunc(f *tsFile, rec, scope int, name string) int {
	for _, b := range f.e.Funcs[rec].Bindings {
		if b.Kind != facts.TSBindFunction || b.Func == 0 || b.Scope != scope {
			continue
		}
		for _, n := range b.Names {
			if n == name {
				return b.Func - 1
			}
		}
	}
	return -1
}

// endingJob reports an ending job scheduled on every run (before the
// clock time before, when it is not 0) that a run may reach: a throw
// counts unless an uncaughtException or unhandledRejection listener may
// keep the process alive or (a reaction) a later catch handles it; a
// listener counts only when the program emits its event itself.
func (p *tsPass) endingJob(before int) bool {
	for _, j := range p.prog.endJobs {
		if j.cond || before > 0 && j.time >= before {
			continue
		}
		if !j.exit && (p.listensUncaught() || j.kind == tsJobReaction && j.handled) {
			continue
		}
		if j.kind == tsJobListener && !p.emitsEvent(j) {
			continue
		}
		return true
	}
	return false
}

// emitsEvent reports a module of the program that emits the listener's
// event: an `emit` or `dispatchEvent` call whose first argument is the
// event's literal name, or no literal.
func (p *tsPass) emitsEvent(j *tsEndJob) bool {
	for file := range p.prog.mods {
		f := p.files[file]
		if f == nil {
			continue
		}
		for _, r := range f.e.Funcs {
			for _, c := range r.Calls {
				callee := c.Call.Object
				if c.Call.Kind != facts.TSCall || callee == nil || callee.Kind != facts.TSMember || callee.Name != "emit" && callee.Name != "dispatchEvent" {
					continue
				}
				if len(c.Call.Args) == 0 || !j.eventKnown {
					return true
				}
				a := c.Call.Args[0]
				if a.Kind != facts.TSString || a.Value == j.event {
					return true
				}
			}
		}
	}
	return false
}

// endsInJobs reports a server or parse that a job ending the process may
// precede (GTS-41, TSG-205): servers serve only after the synchronous
// code and the jobs before input, so any ending job a run schedules ends
// it before (a microtask) or maybe before (a timer, an immediate, a
// listener) the first message; a parse in a later job may follow an
// ending job scheduled before it. root is the root event; server marks a
// connect.
func (p *tsPass) endsInJobs(root *tsRoot, server bool) bool {
	switch {
	case server && p.endingJob(0):
	case !server && root.job && p.endingJob(root.time):
	default:
		return false
	}
	p.b.Tag("TSG-205")
	return true
}
