package logincheck

import (
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file follows a function with a request that carries no credentials
// (rows LC-2..LC-4): every credential reads as missing, a condition that
// can't be decided takes both branches, and each way through the function
// ends in passing the request on, refusing it or something else. What is
// not read never decides a branch.

// Kind is what a value is known to be.
type Kind int

const (
	Unknown Kind = iota
	// Missing is a value a request without credentials does not have:
	// nil, undefined, "", false, 0 or an empty list.
	Missing
	// Present is any value that is true in a condition.
	Present
	// Text and Number are literals (S).
	Text
	Number
	// Failure is an error or exception; S its status, "" when it has none.
	Failure
	// Answer is a response that was built but not sent; S its status.
	Answer
	// Thing is a value the host knows by its tag S: the request, the
	// response writer, a header map.
	Thing
	// Next passes the request on when it is called.
	Next
	// Func is a function of the repository.
	Func
	// Several are the values of a list or of a call with several results.
	Several
	// Fields is an object with known members P.
	Fields
)

// Value is one value during the run.
type Value struct {
	K Kind
	S string
	// Cred marks a value read from a credential.
	Cred bool
	// Direct marks a credential read from the request itself, not from what
	// an earlier step stored.
	Direct bool
	T      []Value
	P      map[string]Value
	F      *Function
	// Type is the class of a Failure, "" when it is not known; Bases are
	// the classes it extends, for a Catcher.
	Type  string
	Bases []string
	// Shown marks a value of the request that is no credential, such as its
	// path: the code shows what a condition on it asks.
	Shown bool
	// Open marks Fields that may hold more members.
	Open bool
	// Zero marks a value whose members all have their zero value, but for
	// those of P.
	Zero bool
	// Sent marks a text that holds the login of the request and nothing else
	// but fixed words ("Bearer " and the token).
	Sent bool
	// Nil says which value a Missing one is: one of the Nil constants, ""
	// where the language or the run does not tell them apart.
	Nil string
	// Void marks a value made of a login that is not there and of nothing
	// else the request sends, such as what decrypt(undefined) gives: it is
	// the same for every visitor and no valid login (LC-44).
	Void bool
	// Held marks what code that is not read made of the headers, the cookies or
	// the session of the request: it may tell whether a login is there.
	Held bool
	// By is the call of code that is not read which gave the value, nil for
	// every other one. It only names the call, so it tells no two ways apart.
	By *Reason
	// At is the literal an object or list was made by:
	// every name that holds it sees what one of them changes.
	At *facts.LoginExpr
}

// The values that are false in a condition and yet differ from each other.
const (
	// NilNone is null, None or nil; NilUndefined JavaScript's undefined.
	NilNone      = "null"
	NilUndefined = "undefined"
	NilFalse     = "false"
	// NilFalsy is one of all these: a condition was false.
	NilFalsy = "?"
)

// Function is a repository function with the values its body sees from
// outside.
type Function struct {
	File string
	Fn   *facts.LoginFunction
	// Name is how it is written where it is used; ID its identity.
	Name, ID string
	// Tag is the value the host gives the name of a function it can't follow.
	Tag string
	Env map[string]Value
	// Self is the receiver's value.
	Self *Value
}

// Host answers what the language, the framework and its libraries mean.
type Host interface {
	// Member reads a member of a Thing.
	Member(thing Value, name string) Value
	// Call evaluates a call that is no call of a known function value.
	// recv is the value of the object of a member call.
	Call(c *Call) (Effect, bool)
	// Name is the value of a name that is no local.
	Name(f *Function, name string) Value
	// Literal is a function written in f.
	Literal(f *Function, index int) *facts.LoginFunction
}

// Call is one call for the host.
type Call struct {
	In   *Function
	Expr *facts.LoginExpr
	// Name is the called member or name; Recv the object of a member call.
	Name string
	Recv *Value
	// Callee is the value of the called name.
	Callee Value
	Args   []Value
	Line   int
	// State is the request's own store (req.user, c.Set).
	State map[string]Value
	// Without is that of the way so far: a login that is not there decided it.
	Without bool
}

// Typer is a Host that knows the type an object is made of (Go's composite
// literals). The value it returns carries the type's tag.
type Typer interface {
	Type(f *Function, name string) Value
}

// Zeroer is a Host that knows the zero value of a type of the repository, and
// of a member of a value that is one (Go). ok is false for a type that is no
// struct, or a member whose zero value is not known.
type Zeroer interface {
	Zero(f *Function, name string) (v Value, ok bool)
	ZeroMember(v Value, name string) (m Value, ok bool)
}

// Thrower is a Host whose calls may end the request on their own by throwing
// (Python, TypeScript). A call that is not read and gets the credential, or
// runs after one was read, is then noted as not read.
type Thrower interface {
	// Harmless reports a call that is not read and does not refuse a
	// request, such as one that logs.
	Harmless(name string, callee Value) bool
}

// Recovers is a Host in which recover() takes the error of a function that
// ends with one (Go).
type Recovers interface{ Recovers() }

// Toucher is a Host that knows which calls read or write data, for functions
// that answer with a value (server actions).
type Toucher interface {
	Touches(c *Call) bool
}

// Settings is a Host that knows the settings of the program with an empty
// default. path is a member chain as written, its last names first to last,
// and base the name or call it starts with.
type Settings interface {
	EmptySetting(f *Function, base string, path []string) string
}

// emptyMark starts an entry of End.Assumes that says a setting is empty
// (LC-V8); the others say that a value is not (LC-V6).
const emptyMark = "\x00empty:"

// globalMark starts one that says a global variable holds the object of the
// one place that sets it (LC-V10): the name, the file and the line of it.
const globalMark = "\x00global:"

// GlobalObject is the entry of Effect.Assumes for the global variable name
// that file sets at line.
func GlobalObject(name, file string, line int) string {
	return fmt.Sprintf("%s%s\x00%s\x00%d", globalMark, name, file, line)
}

// globalObject reads such an entry.
func globalObject(s string) (r Reason, ok bool) {
	rest, ok := strings.CutPrefix(s, globalMark)
	if !ok {
		return r, false
	}
	parts := strings.Split(rest, "\x00")
	line, _ := strconv.Atoi(parts[2])
	return Reason{Cause: CauseFunction, Name: parts[0], File: parts[1], Line: line}, true
}

// Exact is a Host of a language in which null, false, 0 and an empty text are
// not equal (Python, TypeScript). Nothing is the value of a function that
// returns none, and of a member that an object does not have.
type Exact interface {
	Nothing() Value
}

// Classes is a Host that knows whether a value is made of a class: x
// instanceof C.
type Classes interface {
	InstanceOf(v, class Value) (is, sure bool)
}

// Promises is a Host whose calls may give a promise: p.catch(f) runs f for
// the error that p throws.
type Promises interface{ Promises() }

// Asyncer is a Host that knows which functions of libraries give a promise.
type Asyncer interface{ Async(*Call) bool }

// Catcher is a Host that knows which classes a clause catches. clause is the
// value of the class the clause names; sure is false when it is not decided.
type Catcher interface {
	Catches(clause, thrown Value) (caught, sure bool)
}

// Effect is what a call does.
type Effect struct {
	Value Value
	// Follow is a function to run with Args instead.
	Follow *Function
	Args   []Value
	// Pass: the request goes on. Stop: it ends here with what was sent.
	// Send: a response with this status is
	// sent. Refuse: the request ends here with this status. Raise: it
	// throws Value.
	Pass   bool
	Stop   bool
	Send   string
	Refuse string
	Raise  bool
	// Assumes is what the answer rests on (GlobalObject).
	Assumes string
	// Quiet: it changes no data, whatever its name says.
	Quiet bool
	// Write: it changes data; the text says what.
	Write string
	// Set stores Value.P into the request's store.
	Set map[string]Value
	// Unread: the request goes to code that is not read.
	Unread *Reason
	// Alone: that code gets the request and nothing to answer it or to pass it
	// on with. It can only throw, or give a value back.
	Alone bool
	// Tests: it tests the credential it gets.
	Tests bool
	// Asks: the credential goes to another service, whose answer is Value.
	Asks *Question
}

// Question is a call that hands the credential of a request to another
// service.
type Question struct {
	// Address is the address as written, with the names of values that are
	// not known in braces: {USERS_URL}/verify.
	Address string
	File    string
	Line    int
	// Throws says that the client throws for an answer that is no success.
	Throws bool
	// Function is the identity of the function that holds the call; Method
	// the call's, "" when it is not read.
	Function, Method string
	// Own and Unread are Ask's.
	Own    string
	Unread bool
	// MissingThrows is Ask's Throws.
	MissingThrows bool
	// Falsy: an answer that is no success is false in a condition. Pair: the
	// call gives the answer and an error (Go).
	Falsy, Pair bool
	// Fails are what the client throws when there is no answer, Refused what
	// it throws for one that is no success.
	Fails   []Value
	Refused Value
}

// same reports the same call, or another to the same address.
func (q *Question) same(o *Question) bool {
	return q == o || q.File == o.File && q.Line == o.Line || q.Address != "" && q.Address == o.Address && q.Method == o.Method
}

// Tags of what another service answers: the answer, its status, and a test
// of it with the words for its two results.
const (
	answerOf     = "\x00answer"
	answerStatus = "\x00answer.status"
	answerBody   = "\x00answer.body"
	answerTest   = "\x00answer?"
)

// AskedAnswer is what another service answers, open.
func AskedAnswer() Value { return Value{S: answerOf, Cred: true} }

// answered is the status an answer is taken to have; ok is false for every
// other value, and the status "" when it is open.
func (v Value) answered() (status string, ok bool) {
	rest, ok := strings.CutPrefix(v.S, answerOf)
	if !ok || rest != "" && rest[0] != ':' {
		return "", false
	}
	return strings.TrimPrefix(rest, ":"), true
}

// answerMember reads a member of another service's answer.
func answerMember(name, status string) Value {
	if status != "" {
		// Only refusals are tried.
		switch name {
		case "status_code", "status", "statusCode", "StatusCode":
			return Value{K: Number, S: status, Cred: true, Direct: true}
		case "ok", "is_success", "is_redirect", "is_server_error":
			return Value{K: Missing, Cred: true}
		case "is_error", "is_client_error":
			return Value{K: Present, Cred: true}
		}
		return Value{S: answerBody, Cred: true}
	}
	switch name {
	case "status_code", "status", "statusCode", "StatusCode":
		return Value{S: answerStatus, Cred: true}
	case "ok", "is_success":
		return Value{S: answerTest + "is a success|isn't a success", Cred: true}
	case "is_error":
		return Value{S: answerTest + "isn't a success|is a success", Cred: true}
	}
	return Value{S: answerBody, Cred: true}
}

// EndKind is how one way through a function ends.
type EndKind int

const (
	// EndPass: the request reaches the next step.
	EndPass EndKind = iota
	// EndRefuse: it is answered or thrown out with a status.
	EndRefuse
	// EndReturn: the function returned Value; Status is what it sent.
	EndReturn
)

// End is one way through a function.
type End struct {
	Kind   EndKind
	Status string
	Value  Value
	// Cred: a credential was read on the way. Doubt: a condition on the
	// way could not be decided. Wrote: data was changed before the end.
	Cred, Doubt bool
	// Assumes are the values a missing credential was compared with: that
	// it differs from one rests on the value not being empty (LC-V6).
	Assumes []string
	// Machine: what is asked for is a machine's secret, no visitor's login.
	Machine bool
	// Direct: one of the credentials came from the request itself.
	Direct bool
	Wrote  string
	Line   int
	State  map[string]Value
	// Unread are the calls that got the request and are not read. Guarded are
	// those that can only throw where the error is caught: they refuse nothing
	// when no way refuses.
	Unread  []Reason
	Guarded []Reason
	// Asks is the first question to another service that got the credential;
	// Answered says that the way hangs on its answer, Answer how ("isn't 200",
	// "" when that is not read).
	Asks     *Question
	Answered bool
	Answer   string
	// Hidden: a condition that could not be decided asks for something that
	// the code does not show, such as the answer of a call. Tested: a
	// credential went to a call that may refuse it.
	Hidden, Tested bool
	// Thrown: code that is not read threw on the way, as far as is known.
	// Cached: an earlier answer that was kept may have been used.
	Thrown, Cached bool
	// Touched is how many calls on the way read or write data (Toucher).
	Touched int
	// Broke: the way read a member of a value that is not there.
	Broke bool
	// Without: a condition on the way was decided by a login that is not there.
	Without bool
	// Guessed: the credential is only what a value may hold (Value.Held).
	Guessed bool
}

// maxSteps bounds one run; maxFollow the calls it goes into.
const (
	maxSteps = 9000
	maxEnds  = 400
)

type path struct {
	env    map[string]Value
	state  map[string]Value
	cred   bool
	direct bool
	doubt  bool
	hidden bool
	tested bool
	thrown bool
	cached bool
	// touched is End's.
	touched int
	broke   bool
	without bool
	guessed bool
	// asks, answered and answer are End's.
	asks     *Question
	answered bool
	answer   string
	// machine: a value that only a machine sends took part.
	machine bool
	sent    string
	// late is the async call that nothing waits for and that sent an answer:
	// what comes after the call may be there first.
	late *Reason
	// answers: code that is not read got the response and may have sent it.
	answers bool
	wrote   string
	// line is the last line of the run's own function; asked the one that
	// first asked for a login, on its own or in what it calls.
	line, asked int
	// unread are the calls that got the request and are not read.
	unread  []Reason
	guarded []Reason
	assumes []string
	// changed are the objects and lists that a followed function changed; its
	// caller's names for them are no longer known.
	changed []*facts.LoginExpr
	// deferred are the calls that run when the function of the way ends,
	// the last one first; panicking says that it ends with an error, and
	// recovered that one of them took the error.
	deferred             []*facts.LoginExpr
	panicking, recovered bool
}

// saw notes a credential among the values read.
func (p *path) saw(v Value) {
	if v.Cred && p.asked == 0 {
		p.asked = p.line
	}
	p.guessed = p.guessed && !v.Cred
	p.cred, p.direct = p.cred || v.Cred, p.direct || v.Direct
	if v.K == Several {
		for _, t := range v.T {
			if t.Cred && p.asked == 0 {
				p.asked = p.line
			}
			p.cred, p.direct = p.cred || t.Cred, p.direct || t.Direct
		}
	}
}

// place is the line that asks for a login, or the last one that ran.
func (p *path) place() int {
	if p.asked > 0 {
		return p.asked
	}
	return p.line
}

func (p *path) fork() *path {
	q := *p
	q.env = make(map[string]Value, len(p.env))
	for k, v := range p.env {
		q.env[k] = v
	}
	q.state = make(map[string]Value, len(p.state))
	for k, v := range p.state {
		q.state[k] = v
	}
	q.unread = append([]Reason(nil), p.unread...)
	q.guarded = append([]Reason(nil), p.guarded...)
	q.assumes = append([]string(nil), p.assumes...)
	q.deferred = append([]*facts.LoginExpr(nil), p.deferred...)
	q.changed = append([]*facts.LoginExpr(nil), p.changed...)
	return &q
}

type frame struct {
	fn    *Function
	depth int
	// up is the frame the function was called from; entry what it was given,
	// "" when that can't be compared.
	up    *frame
	entry string
	// onward says that the function may pass the request on.
	onward bool
	// loose is what happens to the promise that the function gives back.
	loose int
	// guarded says that every error is caught here.
	guarded bool
	raise   func(*path, Value)
	// ret leaves the function with a value (Rust's `?`).
	ret func(*path, Value)
}

type runner struct {
	host  Host
	limit int
	steps int
	over  bool
	ends  []End
	// bare are the calls whose result nobody uses, or that a function
	// returns as they are.
	bare map[*facts.LoginExpr]bool
	// known are the ways out of the calls that were followed to their end.
	known map[string][]outcome
	// loose is the frame.loose of the call that is made next.
	loose int
	// reply is what a service that is asked answers.
	reply Reply
	// exact: the host is Exact, and nothing its Nothing.
	exact bool
	// tracks: objects and lists are changed through every name that holds
	// them. In Go only a pointer to an object is (&T{}).
	tracks  bool
	nothing Value
}

func (r *runner) end(p *path, e End) {
	if len(r.ends) >= maxEnds {
		r.over = true
		return
	}
	e.Cred, e.Direct, e.Doubt, e.Wrote, e.Line, e.State, e.Unread, e.Machine, e.Assumes = p.cred, p.direct, p.doubt, p.wrote, p.place(), p.state, p.unread, p.machine, p.assumes
	e.Hidden, e.Tested = p.hidden, p.tested
	e.Asks, e.Answered, e.Answer = p.asks, p.answered, p.answer
	e.Thrown, e.Cached, e.Guarded, e.Touched, e.Broke = p.thrown, p.cached, p.guarded, p.touched, p.broke
	e.Without, e.Guessed = p.without, p.guessed
	r.ends = append(r.ends, e)
}

// Debug sees every run (tests).
var Debug func(name string, ends []End, ok bool)

// Depth is the depth of calls the login checks follow. It is their own and
// not the shape depth: a check often stands four calls down, and a run is
// bounded by its steps.
const Depth = 8

// Follow runs fn with args; state is the request's store before it, limit
// the depth of calls. ok is false when the run was given up.
func Follow(host Host, fn *Function, args []Value, state map[string]Value, limit int) (ends []End, ok bool) {
	return FollowReply(host, fn, args, state, limit, Reply{})
}

// FollowReply is Follow with an answer for the service that fn asks.
func FollowReply(host Host, fn *Function, args []Value, state map[string]Value, limit int, reply Reply) (ends []End, ok bool) {
	r := &runner{host: host, limit: limit, bare: map[*facts.LoginExpr]bool{}, known: map[string][]outcome{}, reply: reply}
	r.nothing = Value{K: Missing}
	if h, ok := host.(Exact); ok {
		r.exact, r.nothing = true, h.Nothing()
	}
	_, recovers := host.(Recovers)
	r.tracks = r.exact || recovers
	if reply.Login {
		args = slices.Clone(args)
		for i := range args {
			args[i] = r.login(args[i])
		}
	}
	p := &path{state: map[string]Value{}}
	for k, v := range state {
		p.state[k] = v
	}
	top := &frame{raise: func(p *path, v Value) {
		r.end(p, End{Kind: EndRefuse, Status: thrownStatus(v)})
	}}
	if _, ok := host.(Decorated); ok && fn.Fn.Async == facts.LoginPlain {
		// FastAPI awaits no coroutine that a plain function gives back.
		r.loose = facts.LoginLoose
	}
	r.call(p, top, fn, args, func(p *path, v Value) {
		status := p.sent
		if status == "" && p.answers {
			status = StatusUnknown
		}
		r.end(p, End{Kind: EndReturn, Status: status, Value: v})
	})
	if Debug != nil && reply == (Reply{}) {
		Debug(fn.Name, r.ends, !r.over)
	}
	return r.ends, !r.over
}

// thrownStatus is the status an error is answered with: its own, 500 for an
// error without one.
func thrownStatus(v Value) string {
	switch v.K {
	case Failure:
		if v.S == "" {
			return "500"
		}
		return v.S
	case Answer:
		return orUnknown(v.S)
	case Fields:
		for _, key := range []string{"status", "statusCode"} {
			if s, ok := v.P[key]; ok && s.K == Number {
				return s.S
			}
		}
	}
	return StatusUnknown
}

// login gives a login that is missing a value that is none, when the run asks
// for that.
func (r *runner) login(v Value) Value {
	if !r.reply.Login {
		return v
	}
	switch {
	case v.K == Missing && v.Cred && v.Direct:
		v.K, v.Nil = Present, ""
	case v.K == Failure && v.Direct && v.Cred && v.S == "":
		// No error says that it is not there.
		v = Value{K: Missing, Cred: true}
	case v.K == Several && len(v.T) > 0:
		v.T = slices.Clone(v.T)
		for i := range v.T {
			if v.T[i].K == Failure {
				v.T[i].Direct = v.T[i].Cred
			}
			v.T[i] = r.login(v.T[i])
		}
	}
	return v
}

func (r *runner) tick() bool {
	r.steps++
	if r.steps > maxSteps || len(r.ends) >= maxEnds {
		r.over = true
	}
	return !r.over
}

// call runs a repository function; k gets its result.
func (r *runner) call(p *path, from *frame, fn *Function, args []Value, k func(*path, Value)) {
	loose := r.loose
	r.loose = facts.LoginAwaited
	if !r.tick() {
		return
	}
	if from.depth > r.limit {
		p.unclear()
		cred := false
		for _, a := range args {
			cred = cred || a.Cred
			if Carries(a) {
				p.unread = append(p.unread, Reason{Cause: CauseFunction, Name: fn.Name, Function: fn.ID, File: fn.File, Line: fn.Fn.Line})
				break
			}
		}
		for _, a := range args {
			for _, at := range a.made(0) {
				p.change(at)
			}
		}
		k(p, Value{Cred: cred})
		return
	}
	if p.sent != "" && p.late == nil && from.depth > 0 && !maySendOn(fn, args) {
		// The answer is on its way: what only writes its body decides nothing.
		k(p, Value{Shown: true})
		return
	}
	r.decorated(p, fn, args)
	entry := p.entry(fn, args)
	for f := from; f != nil && entry != ""; f = f.up {
		if f.fn != nil && f.fn.Fn == fn.Fn && f.entry == entry {
			// The function calls itself with nothing changed: this way ends
			// like one of its others, or never.
			return
		}
	}
	outer, later, changed := p.env, p.deferred, p.changed
	give := func(list []outcome) {
		for _, o := range list {
			if r.over {
				return
			}
			q := o.p.fork()
			q.env = make(map[string]Value, len(outer))
			for n, v := range outer {
				q.env[n] = v
			}
			q.deferred = append([]*facts.LoginExpr(nil), later...)
			inside := q.changed
			q.changed = slices.Clone(changed)
			for _, at := range inside {
				q.change(at)
			}
			if o.raised {
				from.raise(q, o.v)
			} else {
				k(q, o.v)
			}
		}
	}
	p.changed = nil
	key := ""
	if entry != "" {
		var b strings.Builder
		if p.sign(&b) {
			key = fmt.Sprintf("%p %d %d %s %s", fn.Fn, from.depth, loose, entry, b.String())
		}
	}
	if list, ok := r.known[key]; ok && key != "" {
		// The same call with the same values ends in the same ways.
		give(list)
		return
	}
	// All ways out of the function are found first, then the caller goes on
	// from each.
	var ways []outcome
	p.env, p.deferred = map[string]Value{}, nil
	for n, v := range fn.Env {
		p.env[n] = v
	}
	if fn.Self != nil && fn.Fn.Recv != "" {
		p.env[fn.Fn.Recv] = *fn.Self
	}
	for i, prm := range fn.Fn.Params {
		v := Value{}
		switch {
		case strings.HasPrefix(prm.Type, "..."):
			v = Value{K: Several}
			if i < len(args) {
				v.T = args[i:]
			}
			if len(v.T) == 1 && v.T[0].K == Unknown && v.T[0].S == restUnknown {
				v = Value{}
			}
		case i < len(args) && args[i].K != absent:
			v = args[i]
		case prm.Default != nil:
			v = literalValue(prm.Default)
		}
		if prm.Name != "" {
			p.env[prm.Name] = v
		}
		for _, key := range prm.Keys {
			p.env[key] = r.member(v, key)
		}
	}
	out := func(raised bool) func(*path, Value) {
		return once(func(p *path, v Value) {
			q := *p
			q.env, q.deferred = nil, nil
			ways = append(ways, outcome{q.fork(), v, raised})
		})
	}
	fr := &frame{fn: fn, depth: from.depth + 1, up: from, entry: entry, loose: loose, onward: maySendOn(fn, args)}
	leave, fail := out(false), out(true)
	done := func(p *path, v Value) {
		r.deferred(p, from, fr, func(p *path) { leave(p, v) })
	}
	fr.raise = func(p *path, v Value) {
		if len(p.deferred) == 0 {
			fail(p, v)
			return
		}
		was := p.panicking
		p.panicking = true
		r.deferred(p, from, fr, func(p *path) {
			p.panicking = was
			if p.recovered {
				p.recovered = false
				leave(p, Value{})
				return
			}
			fail(p, v)
		})
	}
	fr.ret = done
	r.block(p, fr, fn.Fn.Body, func(p *path, c ctl) {
		if fn.Fn.Cut && !c.returned {
			// The rest of the body is not kept.
			p.unclear()
			p.unread = append(p.unread, Reason{Cause: CauseFunction, Name: fn.Name, Function: fn.ID, File: fn.File, Line: fn.Fn.Line})
		}
		if !c.returned && r.exact && !fn.Fn.Cut {
			// The end of the body gives undefined or None.
			c.value = r.nothing
		}
		done(p, c.value)
	})
	if r.over {
		return
	}
	ways = gather(ways)
	if key != "" {
		r.known[key] = ways
	}
	give(ways)
}

// maxValues is how many values a function may give back, from ways that differ
// in nothing else, before they count as one that is not known.
const maxValues = 3

// gather makes one way of those that differ only in a value that tells nothing
// about the visitor, such as the name of a cookie put together from settings:
// six of these in one object are thousands of ways that all end alike.
func gather(ways []outcome) []outcome {
	if len(ways) <= maxValues {
		return ways
	}
	groups := map[string][]int{}
	for i, w := range ways {
		var b strings.Builder
		if w.raised || tells(w.v) || !w.v.plain(tells, 0) || !w.p.sign(&b) {
			continue
		}
		groups[b.String()] = append(groups[b.String()], i)
	}
	gone := map[int]bool{}
	out := slices.Clone(ways)
	for _, g := range groups {
		if len(g) <= maxValues {
			continue
		}
		for _, i := range g[1:] {
			out[g[0]].v = either(out[g[0]].v, ways[i].v, 0)
			gone[i] = true
		}
	}
	kept := out[:0]
	for i, w := range out {
		if !gone[i] {
			kept = append(kept, w)
		}
	}
	return kept
}

// tells reports a value that may decide whether a login is there or what is
// answered.
func tells(v Value) bool {
	switch v.K {
	case Unknown, Missing, Present, Text, Number, Several, Fields:
	default:
		return true
	}
	return v.S == answerBody || strings.HasPrefix(v.S, answerTest) || v.Cred || v.Direct || v.Open || v.Shown || v.Sent || v.Void || v.Held || v.Type != ""
}

// either is what is known of a value that is a or b.
func either(a, b Value, depth int) Value {
	var x, y strings.Builder
	if a.sign(&x, 0) && b.sign(&y, 0) && x.String() == y.String() {
		return a
	}
	filled := func(v Value) bool { return v.K == Present || v.K == Text && v.S != "" }
	switch {
	case depth > 3:
		return Value{}
	case a.K == Missing && b.K == Missing && a.Nil == b.Nil:
		return Value{K: Missing, Nil: a.Nil}
	case filled(a) && filled(b):
		return Value{K: Present}
	case a.K == Several && b.K == Several && len(a.T) == len(b.T):
		out := Value{K: Several}
		for i := range a.T {
			out.T = append(out.T, either(a.T[i], b.T[i], depth+1))
		}
		return out
	case a.K != Fields || b.K != Fields:
		return Value{}
	}
	out := Value{K: Fields, P: map[string]Value{}}
	if a.At == b.At {
		out.At = a.At
	}
	for n, v := range a.P {
		out.P[n] = Value{}
		if w, ok := b.P[n]; ok {
			out.P[n] = either(v, w, depth+1)
		}
	}
	for n := range b.P {
		if _, ok := a.P[n]; !ok {
			out.P[n] = Value{}
		}
	}
	return out
}

// Decorated is a Host whose functions may be wrapped where they are declared
// (Python). Quiet reports a decorator that changes no answer; byArgument one
// that keeps answers by the arguments of the call.
type Decorated interface {
	Decorator(fn *Function, name string) (quiet, byArgument bool)
}

// decorated notes a function whose decorator may answer in its place.
func (r *runner) decorated(p *path, fn *Function, args []Value) {
	h, ok := r.host.(Decorated)
	if !ok {
		return
	}
	for _, name := range fn.Fn.Decorators {
		quiet, byArgument := h.Decorator(fn, name)
		if quiet || byArgument && has(args, Value.Visitor) {
			continue
		}
		p.cached = true
	}
}

// outcome is one way out of a function.
type outcome struct {
	p      *path
	v      Value
	raised bool
}

// maySendOn reports a call that may still pass the request on after an answer
// was sent: it is given the next step, a framework's context that holds it, or
// a function.
func maySendOn(fn *Function, args []Value) bool {
	holds := func(v Value) bool {
		return v.K == Next || v.K == Func || v.K == Thing && strings.HasPrefix(v.S, ThingRequest+".")
	}
	for _, v := range args {
		if holds(v) || (v.K == Several || v.K == Fields) && !v.plain(holds, 0) {
			return true
		}
	}
	if fn.Self != nil && (holds(*fn.Self) || !fn.Self.plain(holds, 0)) {
		return true
	}
	for _, v := range fn.Env {
		if holds(v) {
			return true
		}
	}
	return false
}

// plain reports that no part of a value holds.
func (v Value) plain(holds func(Value) bool, depth int) bool {
	if depth > 3 {
		return false
	}
	for _, t := range v.T {
		if holds(t) || !t.plain(holds, depth+1) {
			return false
		}
	}
	for _, m := range v.P {
		if holds(m) || !m.plain(holds, depth+1) {
			return false
		}
	}
	return true
}

// entry is what decides how a call of fn goes: its arguments, its receiver
// and what the way holds so far; "" when a part is too deep to compare.
func (p *path) entry(fn *Function, args []Value) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%t%t%t%t%d%t%q%q", p.without, p.cred, p.direct, p.machine, p.touched, p.broke, p.sent, p.wrote)
	ok := len(fn.Env) <= 60
	outside := make([]string, 0, len(fn.Env))
	for n := range fn.Env {
		outside = append(outside, n)
	}
	sort.Strings(outside)
	for _, n := range outside {
		fmt.Fprintf(&b, "|%q=", n)
		ok = ok && fn.Env[n].sign(&b, 0)
	}
	for _, a := range args {
		ok = ok && a.sign(&b, 0)
	}
	if fn.Self != nil {
		ok = ok && fn.Self.sign(&b, 0)
	}
	keys := make([]string, 0, len(p.state))
	for n := range p.state {
		keys = append(keys, n)
	}
	sort.Strings(keys)
	for _, n := range keys {
		fmt.Fprintf(&b, "|%q=", n)
		ok = ok && p.state[n].sign(&b, 0)
	}
	if !ok {
		return ""
	}
	return b.String()
}

// deferred runs what the function put off until its end. An error in one of
// them goes to the caller.
func (r *runner) deferred(p *path, from, fr *frame, k func(*path)) {
	if len(p.deferred) == 0 || p.sent != "" && !p.panicking {
		// Once it is answered, nothing put off refuses the request.
		p.deferred = nil
		k(p)
		return
	}
	last := p.deferred[len(p.deferred)-1]
	p.deferred = p.deferred[:len(p.deferred)-1]
	own := *fr
	own.raise = from.raise
	r.eval(p, &own, last, func(p *path, _ Value) { r.deferred(p, from, fr, k) })
}

// once drops a way out of a call that nothing tells apart from one before it:
// what follows would run the same way again. The names inside the function
// are gone at that point.
func once(k func(*path, Value)) func(*path, Value) {
	seen := map[string]bool{}
	return func(p *path, v Value) {
		var b strings.Builder
		if !p.sign(&b) || !v.sign(&b, 0) {
			k(p, v)
			return
		}
		if s := b.String(); !seen[s] {
			seen[s] = true
			k(p, v)
		}
	}
}

// The sign functions write parts that can't be read as another list of parts. A
// run signs a path after every call, so they do without package fmt.
func signFlags(b *strings.Builder, flags ...bool) {
	for _, f := range flags {
		if f {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	}
}

func signNumbers(b *strings.Builder, numbers ...int) {
	var buf [20]byte
	for _, n := range numbers {
		b.Write(strconv.AppendInt(buf[:0], int64(n), 10))
		b.WriteByte(' ')
	}
}

func signText(b *strings.Builder, s string) {
	signNumbers(b, len(s))
	b.WriteString(s)
}

func signPointer[T any](b *strings.Builder, p *T) {
	if p != nil {
		var buf [20]byte
		b.Write(strconv.AppendUint(buf[:0], uint64(reflect.ValueOf(p).Pointer()), 16))
	}
	b.WriteByte('@')
}

// sign writes all that a later step reads of a path, without its names.
func (p *path) sign(b *strings.Builder) bool {
	signFlags(b, p.answers, p.answered, p.thrown, p.cached, p.broke, p.without, p.guessed, p.late != nil, p.panicking, p.recovered,
		p.cred, p.direct, p.doubt, p.hidden, p.tested, p.machine)
	signPointer(b, p.asks)
	signNumbers(b, p.touched, len(p.deferred), p.line, p.asked, len(p.assumes))
	signText(b, p.answer)
	signText(b, p.sent)
	signText(b, p.wrote)
	for _, a := range p.assumes {
		signText(b, a)
	}
	if len(p.unread)+len(p.guarded) > 0 {
		fmt.Fprintf(b, "%v|%v|", p.unread, p.guarded)
	}
	for _, at := range p.changed {
		signPointer(b, at)
	}
	keys := make([]string, 0, len(p.state))
	for n := range p.state {
		keys = append(keys, n)
	}
	sort.Strings(keys)
	for _, n := range keys {
		b.WriteByte('|')
		signText(b, n)
		if !p.state[n].sign(b, 0) {
			return false
		}
	}
	return true
}

// sign writes a value; false for one too deep to compare.
func (v Value) sign(b *strings.Builder, depth int) bool {
	if depth > 4 {
		return false
	}
	b.WriteByte('(')
	signNumbers(b, int(v.K))
	signText(b, v.S)
	signText(b, v.Type)
	signText(b, v.Nil)
	signFlags(b, v.Cred, v.Direct, v.Open, v.Shown, v.Sent, v.Zero, v.Void, v.Held)
	signPointer(b, v.At)
	// Function values differ by what they see from outside.
	signPointer(b, v.F)
	for _, t := range v.T {
		if !t.sign(b, depth+1) {
			return false
		}
	}
	keys := make([]string, 0, len(v.P))
	for n := range v.P {
		keys = append(keys, n)
	}
	sort.Strings(keys)
	for _, n := range keys {
		b.WriteByte(':')
		signText(b, n)
		if !v.P[n].sign(b, depth+1) {
			return false
		}
	}
	b.WriteString(")")
	return true
}

type ctl struct {
	// left is a break or continue that leaves the loop or switch around it.
	returned, left, next bool
	value                Value
}

// restUnknown tags the one argument of a spread list that is not known.
const restUnknown = "\x00rest"

func (r *runner) block(p *path, fr *frame, list []facts.LoginStmt, k func(*path, ctl)) {
	if !r.tick() {
		return
	}
	if len(list) == 0 {
		k(p, ctl{})
		return
	}
	next := func(p *path, c ctl) {
		if c.returned || c.left {
			k(p, c)
			return
		}
		r.block(p, fr, list[1:], k)
	}
	r.stmt(p, fr, &list[0], next)
}

func (r *runner) stmt(p *path, fr *frame, s *facts.LoginStmt, k func(*path, ctl)) {
	if p.sent != "" && p.late == nil && !fr.onward && inert(s) {
		// The answer is on its way: this only writes its body or a log line.
		k(p, ctl{})
		return
	}
	if s.L > 0 && fr.depth == 1 {
		p.line = s.L
	}
	switch s.K {
	case facts.LoginIf:
		r.when(p, fr, s.X, func(p *path) { r.block(p, fr, s.A, k) }, func(p *path) { r.block(p, fr, s.B, k) })
	case facts.LoginReturn:
		if len(s.Xs) == 1 {
			r.bare[&s.Xs[0]] = true
		}
		r.all(p, fr, s.Xs, func(p *path, vs []Value) {
			v := r.nothing
			if len(vs) == 1 {
				v = vs[0]
			} else if len(vs) > 1 {
				v = Value{K: Several, T: vs}
			}
			k(p, ctl{returned: true, value: v})
		})
	case facts.LoginThrow:
		if s.X == nil {
			fr.raise(p, p.env["\x00caught"])
			return
		}
		r.bare[s.X] = true
		r.eval(p, fr, s.X, func(p *path, v Value) { fr.raise(p, v) })
	case facts.LoginLet:
		if s.X == nil && len(s.Xs) == 0 {
			for _, n := range s.N {
				p.env[n] = r.nothing
			}
			k(p, ctl{})
			return
		}
		if s.X != nil {
			r.eval(p, fr, s.X, func(p *path, v Value) {
				r.bind(p, s.N, v)
				k(p, ctl{})
			})
			return
		}
		r.all(p, fr, s.Xs, func(p *path, vs []Value) {
			for i, n := range s.N {
				if i < len(vs) && n != "" {
					p.env[n] = vs[i]
				}
			}
			k(p, ctl{})
		})
	case facts.LoginDefer:
		if s.X != nil {
			p.deferred = append(p.deferred[:len(p.deferred):len(p.deferred)], s.X)
		}
		k(p, ctl{})
	case facts.LoginDo:
		if s.X == nil {
			k(p, ctl{})
			return
		}
		r.bare[s.X] = true
		r.eval(p, fr, s.X, func(p *path, v Value) { k(p, ctl{}) })
	case facts.LoginLoop:
		run := func(p *path, v Value) {
			if v.K == Several && len(v.T) <= 12 {
				r.each(p, fr, s, v.T, 0, k)
				return
			}
			// The body runs once for any item, or not at all.
			if v.K != Missing {
				q := p.fork()
				q.unclear()
				for _, n := range s.N {
					q.env[n] = Value{Cred: v.Cred}
				}
				before := q.changed
				q.changed = nil
				r.block(q, fr, s.A, func(p *path, c ctl) {
					c.left, c.next = false, false
					r.forget(p, s.A)
					// Another round may change them again.
					inside := p.changed
					p.changed = slices.Clone(before)
					for _, at := range inside {
						p.change(at)
					}
					k(p, c)
				})
				p = p.fork()
				p.unclear()
			}
			k(p, ctl{})
		}
		if s.X == nil {
			run(p, Value{})
			return
		}
		r.eval(p, fr, s.X, run)
	case facts.LoginTry:
		inner := *fr
		finally := func(p *path, c ctl) {
			r.block(p, fr, s.C, func(p *path, d ctl) {
				if d.returned || d.left {
					c = d
				}
				k(p, c)
			})
		}
		// out is where the clauses raise to, and the body without one: finally
		// runs first, and a return, break or continue in it takes the error.
		out := *fr
		if len(s.C) > 0 {
			out.raise = func(p *path, v Value) {
				r.block(p, fr, s.C, func(p *path, d ctl) {
					if d.returned || d.left {
						k(p, d)
						return
					}
					fr.raise(p, v)
				})
			}
			inner.raise = out.raise
		}
		if len(s.B) > 0 {
			inner.raise = func(p *path, v Value) { r.caught(p, &out, s.B, v, finally) }
			inner.guarded = has(s.B, func(c facts.LoginStmt) bool { return len(c.Xs) == 0 })
			// Code that is not read may raise anywhere in the body.
			if raises(s.A) {
				q := p.fork()
				q.unclear()
				q.thrown = true
				r.forget(q, s.A)
				r.caught(q, &out, s.B, Value{K: Failure}, finally)
			}
		}
		r.block(p, &inner, s.A, finally)
	case facts.LoginSwitch:
		r.cases(p, fr, s, k)
	case facts.LoginLeave:
		k(p, ctl{left: true, next: len(s.N) > 0})
	case facts.LoginBlock:
		r.block(p, fr, s.A, k)
	default:
		p.unclear()
		p.unread = append(p.unread, Reason{Cause: CauseFunction, Name: fr.fn.Name, Function: fr.fn.ID, File: fr.fn.File, Line: s.L})
		if r.exact {
			// It may hold a return.
			k(p.fork(), ctl{returned: true})
		}
		k(p, ctl{})
	}
}

// inert reports a statement that neither leaves the function nor gives a
// name a value: once an answer is sent it decides nothing.
func inert(s *facts.LoginStmt) bool {
	switch s.K {
	case facts.LoginDo, facts.LoginDefer:
		return s.X == nil || s.X.K != facts.LoginAssign
	case facts.LoginIf, facts.LoginLoop, facts.LoginBlock, facts.LoginSwitch, facts.LoginCase, facts.LoginTry:
		for _, l := range [][]facts.LoginStmt{s.A, s.B, s.C} {
			for i := range l {
				if !inert(&l[i]) {
					return false
				}
			}
		}
		return true
	}
	return false
}

// caught runs the clause that catches v. A clause that names another type
// than a known one does not.
func (r *runner) caught(p *path, fr *frame, clauses []facts.LoginStmt, v Value, k func(*path, ctl)) {
	if len(clauses) == 0 {
		fr.raise(p, v)
		return
	}
	c := &clauses[0]
	t := no
	if len(c.Xs) == 0 {
		t = yes
	}
	for i := range c.Xs {
		if n := r.catches(fr, &c.Xs[i], v); n == yes || n == maybe && t == no {
			t = n
		}
	}
	if v.Cred {
		p.without = true
	}
	r.split(p, t, Value{}, func(p *path) {
		for _, n := range c.N {
			if n != "" {
				p.env[n] = v
			}
		}
		p.env["\x00caught"] = v
		r.block(p, fr, c.A, k)
	}, func(p *path) { r.caught(p, fr, clauses[1:], v, k) })
}

// catches reports whether a clause that names the class x catches v. Without
// a host that knows the classes, only the names of Python's two roots decide.
func (r *runner) catches(fr *frame, x *facts.LoginExpr, v Value) truth {
	name := x.Dotted()
	name = name[strings.LastIndex(name, ".")+1:]
	if name == "Exception" || name == "BaseException" {
		return yes
	}
	c, ok := r.host.(Catcher)
	if !ok || v.Type == "" || x.Dotted() == "" {
		return maybe
	}
	parts := strings.Split(x.Dotted(), ".")
	clause := r.host.Name(fr.fn, parts[0])
	for _, m := range parts[1:] {
		clause = r.member(clause, m)
	}
	caught, sure := c.Catches(clause, v)
	switch {
	case !sure:
		return maybe
	case caught:
		return yes
	}
	return no
}

// each runs a loop over the known items of a list, one after another. The
// last name of the loop is the item.
func (r *runner) each(p *path, fr *frame, s *facts.LoginStmt, items []Value, i int, k func(*path, ctl)) {
	if i >= len(items) {
		k(p, ctl{})
		return
	}
	for j, n := range s.N {
		switch {
		case n == "":
		case j == len(s.N)-1:
			p.env[n] = items[i]
		default:
			p.env[n] = Value{K: Number, S: strconv.Itoa(i)}
		}
	}
	r.block(p, fr, s.A, func(p *path, c ctl) {
		if c.returned || c.left && !c.next {
			c.left = false
			k(p, c)
			return
		}
		r.each(p, fr, s, items, i+1, k)
	})
}

// raises reports a call in the statements that may throw on its own: any but
// the making of the error that is thrown and the reading of a header or
// cookie by its name.
func raises(list []facts.LoginStmt) bool {
	thrown := map[*facts.LoginExpr]bool{}
	var mark func(list []facts.LoginStmt)
	mark = func(list []facts.LoginStmt) {
		for i := range list {
			if list[i].K == facts.LoginThrow {
				thrown[list[i].X] = true
			}
			mark(list[i].A)
			mark(list[i].B)
			mark(list[i].C)
		}
	}
	mark(list)
	found := false
	for i := range list {
		eachExpr(&list[i], func(e *facts.LoginExpr) {
			if thrown[e] {
				return
			}
			if e.K == facts.LoginCall && e.O != nil && e.O.K == facts.LoginMember && e.O.N == "get" && len(e.A) > 0 && e.A[0].K == facts.LoginString {
				if o := e.O.O.Dotted(); strings.HasSuffix(o, ".headers") || strings.HasSuffix(o, ".cookies") {
					return
				}
			}
			found = found || e.K == facts.LoginCall || e.K == facts.LoginNew
		})
	}
	return found
}

// eachExpr sees every expression of a statement and those in it.
func eachExpr(s *facts.LoginStmt, f func(*facts.LoginExpr)) {
	eachOwn(s, f)
	for _, l := range [][]facts.LoginStmt{s.A, s.B, s.C} {
		for i := range l {
			eachExpr(&l[i], f)
		}
	}
}

// eachOwn sees the expressions of the statement itself.
func eachOwn(s *facts.LoginStmt, f func(*facts.LoginExpr)) {
	var walk func(e *facts.LoginExpr)
	walk = func(e *facts.LoginExpr) {
		if e == nil {
			return
		}
		f(e)
		walk(e.O)
		for i := range e.A {
			walk(&e.A[i])
		}
	}
	walk(s.X)
	for i := range s.Xs {
		walk(&s.Xs[i])
	}
}

// forget drops what is known of the names the statements set.
func (r *runner) forget(p *path, list []facts.LoginStmt) {
	for i := range list {
		s := &list[i]
		if s.K == facts.LoginLet || s.K == facts.LoginLoop {
			for _, n := range s.N {
				p.env[n] = Value{Cred: p.env[n].Cred}
			}
		}
		eachExpr(s, func(e *facts.LoginExpr) {
			if e.K != facts.LoginAssign || e.O == nil {
				return
			}
			if e.O.K == facts.LoginName {
				p.env[e.O.N] = Value{}
			} else if n := rootName(e.O); n != "" && p.env[n].K == Fields {
				p.env[n] = Value{Cred: p.env[n].Cred}
			}
		})
		r.forget(p, s.A)
		r.forget(p, s.B)
		r.forget(p, s.C)
	}
}

// change forgets what is known of an object or list: something set a part of
// it.
func (p *path) change(at *facts.LoginExpr) {
	if at == nil {
		return
	}
	if !slices.Contains(p.changed, at) {
		p.changed = append(p.changed, at)
	}
	for _, m := range []map[string]Value{p.env, p.state} {
		for n, v := range m {
			m[n] = v.without(at, 0)
		}
	}
}

// without is a value in which the object or list made at at is not known.
func (v Value) without(at *facts.LoginExpr, depth int) Value {
	if v.At == at {
		return Value{Cred: HoldsCred(v, 0)}
	}
	if depth > 3 || len(v.T) == 0 && len(v.P) == 0 {
		return v
	}
	found := false
	if len(v.T) > 0 {
		t := make([]Value, len(v.T))
		for i := range v.T {
			t[i] = v.T[i].without(at, depth+1)
			found = found || v.T[i].At == at || len(v.T[i].P)+len(v.T[i].T) > 0
		}
		if found {
			v.T = t
		}
	}
	if len(v.P) > 0 {
		c := make(map[string]Value, len(v.P))
		for n, m := range v.P {
			c[n] = m.without(at, depth+1)
		}
		v.P = c
	}
	return v
}

// made are the objects and lists among the parts of a value, always in the
// same order: it decides which ways once takes for equal.
func (v Value) made(depth int) []*facts.LoginExpr {
	var out []*facts.LoginExpr
	if v.At != nil {
		out = append(out, v.At)
	}
	if depth < 3 {
		for _, t := range v.T {
			out = append(out, t.made(depth+1)...)
		}
		for _, n := range slices.Sorted(maps.Keys(v.P)) {
			out = append(out, v.P[n].made(depth+1)...)
		}
	}
	return out
}

// alters matches a function that changes the object it is given, and a method
// that changes the list or object it is called on.
var (
	altersArgument = regexp.MustCompile(`(?i)(assign|merge|extend|defaults|set|populate|mutate|apply|fill|update|delete|define\w*)$`)
	altersOwner    = regexp.MustCompile(`^(push|unshift|pop|shift|splice|sort|reverse|fill|append|add|extend|insert|remove|clear|update|setdefault|set|delete)$`)
)

// alters notes what a call that is not followed may change: the objects it is
// given, unless it is known to leave them alone, and the list it belongs to.
func (r *runner) alters(p *path, x *facts.LoginExpr, name string, recv *Value, callee Value, args []Value) {
	if !r.tracks {
		return
	}
	full := x.O.Dotted()
	h, ok := r.host.(Thrower)
	if !ok || altersArgument.MatchString(name) || !h.Harmless(full, callee) {
		for _, a := range args {
			for _, at := range a.made(0) {
				p.change(at)
			}
		}
	}
	if recv != nil && recv.At != nil && altersOwner.MatchString(name) {
		p.change(recv.At)
		if n := x.O.O; name == "push" && recv.K == Several && n != nil && n.K == facts.LoginName {
			v := *recv
			v.T = append(slices.Clone(recv.T), args...)
			p.env[n.N] = v
		}
	}
}

// rootName is the name a member or index chain starts with.
func rootName(x *facts.LoginExpr) string {
	for x != nil && (x.K == facts.LoginMember || x.K == facts.LoginIndex) {
		x = x.O
	}
	if x == nil || x.K != facts.LoginName {
		return ""
	}
	return x.N
}

// outside drops what is known of the names around a function literal that
// its body sets.
func (r *runner) outside(p *path, f *Function, depth int) {
	if f == nil || f.Env == nil || depth > 4 {
		return
	}
	var walk func(list []facts.LoginStmt)
	set := func(n string) {
		if v, ok := p.env[n]; ok {
			p.env[n] = Value{Cred: v.Cred}
		}
	}
	walk = func(list []facts.LoginStmt) {
		for i := range list {
			s := &list[i]
			if s.K == facts.LoginLet {
				for _, n := range s.N {
					set(n)
				}
			}
			eachOwn(s, func(e *facts.LoginExpr) {
				if e.K == facts.LoginAssign && e.O != nil {
					if e.O.K == facts.LoginName {
						set(e.O.N)
					} else if n := rootName(e.O); n != "" && p.env[n].K == Fields {
						set(n)
					}
				}
				if e.K == facts.LoginFunc {
					if fn := r.host.Literal(f, e.F); fn != nil {
						r.outside(p, &Function{File: f.File, Fn: fn, Env: f.Env}, depth+1)
					}
				}
			})
			walk(s.A)
			walk(s.B)
			walk(s.C)
		}
	}
	walk(f.Fn.Body)
}

func (r *runner) cases(p *path, fr *frame, s *facts.LoginStmt, k func(*path, ctl)) {
	done := func(p *path, c ctl) { c.left = c.next; k(p, c) }
	run := func(p *path, subject Value, has bool) {
		var fallback *facts.LoginStmt
		var try func(p *path, i int)
		try = func(p *path, i int) {
			for ; i < len(s.A); i++ {
				if len(s.A[i].Xs) == 0 {
					fallback = &s.A[i]
					continue
				}
				break
			}
			if i >= len(s.A) {
				if fallback != nil {
					r.block(p, fr, fallback.A, done)
				} else {
					k(p, ctl{})
				}
				return
			}
			c := &s.A[i]
			r.all(p, fr, c.Xs, func(p *path, vs []Value) {
				truth, shown := no, true
				for _, v := range vs {
					t := truthOf(v)
					if has {
						t = r.equal(subject, v, false)
						shown = shown && shows(subject, v)
					} else {
						shown = shown && v.Shown
					}
					if t == yes {
						truth = yes
						break
					}
					if t == maybe {
						truth = maybe
					}
				}
				r.split(p, truth, Value{Shown: shown, Cred: subject.Cred, Held: subject.Held}, func(p *path) { r.block(p, fr, c.A, done) }, func(p *path) { try(p, i+1) })
			})
		}
		try(p, 0)
	}
	if s.X == nil {
		run(p, Value{}, false)
		return
	}
	r.eval(p, fr, s.X, func(p *path, v Value) { run(p, v, true) })
}

func (r *runner) bind(p *path, names []string, v Value) {
	if len(names) == 1 {
		if names[0] != "" {
			p.env[names[0]] = v
		}
		return
	}
	for i, n := range names {
		if n == "" {
			continue
		}
		p.env[n] = item(v, i)
	}
}

func item(v Value, i int) Value {
	switch v.K {
	case Several:
		if i < len(v.T) {
			return v.T[i]
		}
		return Value{K: Missing, Cred: v.Cred}
	case Missing:
		return Value{K: Missing, Cred: v.Cred}
	}
	return Value{Cred: v.Cred, Void: v.Void, Held: v.Held, By: v.By}
}

type truth int

const (
	no truth = iota
	yes
	maybe
)

func truthOf(v Value) truth {
	switch v.K {
	case Unknown:
		return maybe
	case Missing:
		return no
	case Text:
		if v.S == "" {
			return no
		}
	case Number:
		if v.S == "0" {
			return no
		}
	case Several:
		// An empty list is false in Python and true in JavaScript.
		if len(v.T) == 0 {
			return maybe
		}
	}
	return yes
}

// equal reports whether two values are equal in the host's language. loose is
// JavaScript's ==, which takes null for undefined.
func (r *runner) equal(a, b Value, loose bool) truth {
	t := same(a, b)
	if !r.exact || t != yes || truthOf(a) != no || truthOf(b) != no {
		return t
	}
	x, y := falsy(a), falsy(b)
	none := func(s string) bool { return s == NilNone || s == NilUndefined }
	switch {
	case x == y && x != NilFalsy:
		return yes
	case x == "" || y == "":
		// Which one is missing is not known: a header that is not there is
		// null or undefined, and never false.
		if o := x + y; o == "" || none(o) {
			return yes
		}
		return maybe
	case x == NilFalsy || y == NilFalsy:
		return maybe
	case none(x) && none(y):
		return literalTruth(loose)
	case none(x) || none(y):
		return no
	case loose, x != "text" && y != "text":
		// 0 and false are equal in Python and with JavaScript's ==.
		return maybe
	}
	return no
}

// falsy names a value that is false in a condition.
func falsy(v Value) string {
	switch v.K {
	case Text:
		return "text"
	case Number:
		return "0"
	}
	return v.Nil
}

// same reports whether two values are equal, all that are false in a
// condition being one.
func same(a, b Value) truth {
	if a.K == Unknown || b.K == Unknown {
		return maybe
	}
	fa, fb := truthOf(a), truthOf(b)
	if fa == maybe || fb == maybe {
		return maybe
	}
	if fa != fb {
		return no
	}
	if fa == no {
		return yes
	}
	if (a.K == Text || a.K == Number) && a.K == b.K {
		if a.S == b.S {
			return yes
		}
		return no
	}
	return maybe
}

// unclear marks a way that hangs on something the code does not show.
func (p *path) unclear() { p.doubt, p.hidden = true, true }

// shows reports a comparison of a value of the request with one that is
// known or of the request too.
func shows(a, b Value) bool {
	known := func(v Value) bool { return v.Shown || v.K != Unknown }
	return (a.Shown || b.Shown) && known(a) && known(b)
}

// split runs the branches a condition on v can take.
func (r *runner) split(p *path, t truth, v Value, then, other func(*path)) {
	switch {
	case t != maybe:
		p.without = p.without || v.Cred
	case v.Held:
		p.guessed = p.guessed || !p.cred
		if p.cred = true; p.asked == 0 {
			p.asked = p.line
		}
	}
	switch t {
	case yes:
		then(p)
	case no:
		other(p)
	default:
		q := p.fork()
		p.doubt, q.doubt = true, true
		if !v.Shown {
			p.hidden, q.hidden = true, true
		}
		if v.S == answerBody {
			p.answered, q.answered = true, true
		}
		if words, ok := strings.CutPrefix(v.S, answerTest); ok {
			p.answered, q.answered = true, true
			p.answer, q.answer, _ = strings.Cut(words, "|")
		}
		then(p)
		other(q)
	}
}

// when evaluates a condition and runs the branches it can take. A name
// tested on its own is known afterwards.
func (r *runner) when(p *path, fr *frame, x *facts.LoginExpr, then, other func(*path)) {
	if x == nil {
		r.split(p, maybe, Value{}, then, other)
		return
	}
	switch x.K {
	case facts.LoginNot:
		r.when(p, fr, x.O, other, then)
		return
	case facts.LoginAnd:
		r.when(p, fr, &x.A[0], func(p *path) { r.when(p, fr, &x.A[1], then, other) }, other)
		return
	case facts.LoginOr:
		r.when(p, fr, &x.A[0], then, func(p *path) { r.when(p, fr, &x.A[1], then, other) })
		return
	}
	r.eval(p, fr, x, func(p *path, v Value) {
		name, full := "", Value{K: Present, S: v.S, Cred: v.Cred, Held: v.Held}
		empty := Value{K: Missing, Cred: v.Cred, Nil: NilFalsy}
		switch {
		case x.K == facts.LoginName && v.K == Unknown:
			name = x.N
		case (x.K == facts.LoginEqual || x.K == facts.LoginDiffer) && x.A[0].K == facts.LoginName && x.A[1].K == facts.LoginNil && p.env[x.A[0].N].K == Unknown:
			name = x.A[0].N
			full.Cred, full.S, full.Held = p.env[name].Cred, p.env[name].S, p.env[name].Held
			empty.Cred, empty.Nil = full.Cred, x.A[1].N
			if x.N == "==" {
				empty.Nil = ""
			}
			if x.K == facts.LoginEqual {
				full, empty = empty, full
			}
		}
		r.split(p, truthOf(v), v, func(p *path) {
			if name != "" {
				p.env[name] = full
			}
			then(p)
		}, func(p *path) {
			if name != "" {
				p.env[name] = empty
			}
			other(p)
		})
	})
}

func (r *runner) all(p *path, fr *frame, list []facts.LoginExpr, k func(*path, []Value)) {
	var step func(p *path, i int, vs []Value)
	step = func(p *path, i int, vs []Value) {
		if i == len(list) {
			k(p, vs)
			return
		}
		r.eval(p, fr, &list[i], func(p *path, v Value) { step(p, i+1, append(vs[:len(vs):len(vs)], v)) })
	}
	step(p, 0, nil)
}

// memberPath is the name or call a member chain starts with, and the members
// read from it: conf.Server().Auth.User is "conf.Server" and Auth, User.
func memberPath(x *facts.LoginExpr) (string, []string) {
	var path []string
	for x != nil && x.K == facts.LoginMember {
		path = append([]string{x.N}, path...)
		x = x.O
	}
	if x == nil {
		return "", path
	}
	if x.K == facts.LoginCall {
		return x.O.Dotted(), path
	}
	return x.Dotted(), path
}

// optional reports a member, index or call behind a "?.": the rest of the
// chain is skipped with it (a?.b.c()).
func optional(x *facts.LoginExpr) bool {
	for x != nil && (x.K == facts.LoginMember || x.K == facts.LoginIndex || x.K == facts.LoginCall) {
		if x.Q {
			return true
		}
		x = x.O
	}
	return false
}

func literal(t truth, cred bool) Value {
	switch t {
	case yes:
		return Value{K: Present, Cred: cred}
	case no:
		return Value{K: Missing, Cred: cred, Nil: NilFalse}
	}
	return Value{Cred: cred}
}

func (r *runner) member(v Value, name string) Value {
	if status, ok := v.answered(); ok {
		return answerMember(name, status)
	}
	switch v.S {
	case answerStatus, answerBody:
		return Value{S: answerBody, Cred: true}
	}
	if v.K == Fields && v.S != "" {
		if m, ok := v.P[name]; ok {
			return m
		}
		if z, ok := r.host.(Zeroer); ok && v.Zero {
			if m, ok := z.ZeroMember(v, name); ok {
				return m
			}
		}
		// A method of the value's type sees its fields.
		m := r.host.Member(Value{K: Present, S: v.S, Cred: v.Cred}, name)
		if m.K == Func && m.F != nil && m.F.Fn.Recv != "" {
			f, self := *m.F, v
			f.Self = &self
			m.F = &f
		}
		return m
	}
	if v.S != "" && (v.K == Unknown || v.K == Present) && v.S != StatusUnknown {
		return r.host.Member(v, name)
	}
	switch v.K {
	case Thing:
		return r.host.Member(v, name)
	case Fields:
		if m, ok := v.P[name]; ok {
			return m
		}
		if !v.Open {
			m := r.nothing
			m.Cred = v.Cred
			return m
		}
	case Several:
		if name == "length" {
			return Value{K: Number, S: strconv.Itoa(len(v.T))}
		}
	case Failure, Answer:
		if m, ok := v.P[name]; ok {
			return m
		}
		if name == "status" || name == "statusCode" || name == "status_code" {
			if v.S != "" {
				return Value{K: Number, S: v.S}
			}
		}
	}
	if v.S == promised {
		// A promise has no such member: what the code makes of that is not read.
		return Value{Held: true}
	}
	return Value{Cred: v.Cred, Shown: v.Shown, Void: v.Void, Held: v.Held, By: v.By}
}

func (r *runner) eval(p *path, fr *frame, x *facts.LoginExpr, k func(*path, Value)) {
	if !r.tick() {
		return
	}
	if x == nil {
		k(p, Value{})
		return
	}
	if x.L > 0 && fr.depth == 1 {
		p.line = x.L
	}
	give := func(p *path, v Value) {
		v = r.login(v)
		p.saw(v)
		k(p, v)
	}
	if (x.K == facts.LoginName || x.K == facts.LoginMember) && machineWord.MatchString(x.N) {
		p.machine = true
	}
	switch x.K {
	case facts.LoginName:
		if v, ok := p.env[x.N]; ok {
			if x.Q {
				// Its address goes elsewhere: it may be set there.
				p.env[x.N] = Value{Cred: v.Cred}
			}
			give(p, v)
			return
		}
		give(p, r.host.Name(fr.fn, x.N))
	case facts.LoginMember:
		r.eval(p, fr, x.O, func(p *path, o Value) {
			if o.K == Missing {
				if optional(x) {
					give(p, o)
					return
				}
				p.broke = true
				fr.raise(p, Value{K: Failure, Cred: o.Cred})
				return
			}
			if o.K == Thing && (o.S == ThingStore || o.S == ThingRequest) {
				if v, ok := p.state[x.N]; ok {
					give(p, v)
					return
				}
			}
			v := r.member(o, x.N)
			if h, ok := r.host.(Settings); ok && v.K == Unknown && !v.Cred && !v.Shown {
				base, path := memberPath(x)
				if name := h.EmptySetting(fr.fn, base, path); name != "" {
					if name = emptyMark + name; !has(p.assumes, func(s string) bool { return s == name }) {
						p.assumes = append(p.assumes, name)
					}
					v = Value{K: Missing}
				}
			}
			give(p, v)
		})
	case facts.LoginIndex:
		if cacheName(x.O.Dotted()) {
			p.cached = true
		}
		r.eval(p, fr, x.O, func(p *path, o Value) {
			if i := &x.A[0]; o.K == Several && len(o.T) > 0 && i.K == facts.LoginAny && len(i.A) == 2 && i.A[0].K == facts.LoginMember && i.A[0].N == "length" &&
				x.O.Dotted() != "" && i.A[0].O.Dotted() == x.O.Dotted() && i.A[1].K == facts.LoginNumber && i.A[1].N == "1" {
				// args[args.length - 1]
				give(p, o.T[len(o.T)-1])
				return
			}
			r.eval(p, fr, &x.A[0], func(p *path, i Value) {
				switch {
				case o.K == Missing && !optional(x):
					p.broke = true
					fr.raise(p, Value{K: Failure, Cred: o.Cred})
				case o.K == Missing:
					give(p, o)
				case i.K == Text:
					give(p, r.member(o, i.S))
				case i.K == Number || i.K == Missing:
					n, _ := strconv.Atoi(i.S)
					give(p, item(o, n))
				default:
					give(p, Value{Cred: o.Cred, Held: Holds(o)})
				}
			})
		})
	case facts.LoginCall, facts.LoginNew:
		r.callExpr(p, fr, x, give)
	case facts.LoginString:
		k(p, Value{K: Text, S: x.N})
	case facts.LoginNumber:
		k(p, Value{K: Number, S: x.N})
	case facts.LoginNil, facts.LoginFalse:
		k(p, literalValue(x))
	case facts.LoginTrue:
		k(p, Value{K: Present})
	case facts.LoginNot, facts.LoginAnd, facts.LoginOr:
		if x.K != facts.LoginNot {
			// The value of && and || is one of its sides.
			r.eval(p, fr, &x.A[0], func(p *path, a Value) {
				right := func(p *path) { r.eval(p, fr, &x.A[1], k) }
				if x.K == facts.LoginOr && a.K == Missing && a.Visitor() {
					// The login or an empty text is still the login.
					right = func(p *path) {
						r.eval(p, fr, &x.A[1], func(p *path, b Value) {
							if b.K == Missing || b.K == Text && b.S == "" {
								b.Cred, b.Direct = true, true
							}
							k(p, b)
						})
					}
				}
				left := func(p *path) {
					if a.K == Unknown {
						a.K, a.Nil = Missing, NilFalsy
						if x.K == facts.LoginOr {
							a.K, a.Nil = Present, ""
						}
					}
					give(p, a)
				}
				if x.K == facts.LoginAnd {
					r.split(p, truthOf(a), a, right, left)
				} else {
					r.split(p, truthOf(a), a, left, right)
				}
			})
			return
		}
		r.eval(p, fr, x.O, func(p *path, v Value) {
			switch truthOf(v) {
			case yes:
				give(p, literal(no, v.Cred))
			case no:
				give(p, literal(yes, v.Cred))
			default:
				give(p, Value{Cred: v.Cred, Shown: v.Shown, Held: v.Held})
			}
		})
	case facts.LoginElse:
		r.eval(p, fr, &x.A[0], func(p *path, a Value) {
			switch {
			case a.K == Missing && r.exact && a.Nil == NilFalse:
				// false ?? x is false.
				give(p, a)
			case a.K == Missing:
				r.eval(p, fr, &x.A[1], func(p *path, b Value) { b.Cred = b.Cred || a.Cred; give(p, b) })
			default:
				give(p, a)
			}
		})
	case facts.LoginEqual, facts.LoginDiffer, facts.LoginLess, facts.LoginMore, facts.LoginIn:
		r.all(p, fr, x.A, func(p *path, vs []Value) {
			if len(vs) != 2 {
				k(p, Value{})
				return
			}
			t := maybe
			switch x.K {
			case facts.LoginEqual, facts.LoginDiffer:
				t = r.equal(vs[0], vs[1], x.N == "==")
				if other := setting(x, vs); t == maybe && other != "" {
					// A missing credential against a value of the program,
					// such as its API key: they differ unless that is empty.
					t = no
					if !has(p.assumes, func(s string) bool { return s == other }) {
						p.assumes = append(p.assumes, other)
					}
				}
				if x.K == facts.LoginDiffer {
					t = negate(t)
				}
			case facts.LoginLess, facts.LoginMore:
				a, okA := number(vs[0])
				b, okB := number(vs[1])
				if okA && okB {
					t = no
					if x.K == facts.LoginLess && a < b || x.K == facts.LoginMore && a > b {
						t = yes
					}
				}
			case facts.LoginIn:
				if vs[1].K == Several && vs[0].K == Number && r.reply.answered() {
					t = among(vs[0], vs[1].T)
				}
				if vs[1].K == Missing {
					t = no
				}
				if vs[1].K == Thing && vs[0].K == Text {
					// "authorization" in request.headers
					if m := r.host.Member(vs[1], vs[0].S); m.K == Missing {
						p.saw(m)
						t = no
					}
				}
			}
			v := literal(t, vs[0].Cred || vs[1].Cred)
			v.Shown = shows(vs[0], vs[1])
			v.Held = t == maybe && (vs[0].Held || vs[1].Held)
			for i := range vs {
				if vs[i].S == answerBody {
					v.S = answerTest + "|"
				}
				if o := vs[1-i]; vs[i].S == answerStatus {
					words := "|"
					if o.K == Number && x.K == facts.LoginEqual {
						words = "is " + o.S + "|isn't " + o.S
					} else if o.K == Number && x.K == facts.LoginDiffer {
						words = "isn't " + o.S + "|is " + o.S
					}
					v.S = answerTest + words
				}
			}
			give(p, v)
		})
	case facts.LoginCond:
		r.when(p, fr, &x.A[0], func(p *path) { r.eval(p, fr, &x.A[1], k) }, func(p *path) { r.eval(p, fr, &x.A[2], k) })
	case facts.LoginFunc:
		fn := r.host.Literal(fr.fn, x.F)
		if fn == nil {
			k(p, Value{K: Present})
			return
		}
		env := make(map[string]Value, len(p.env))
		for n, v := range p.env {
			env[n] = v
		}
		k(p, Value{K: Func, F: &Function{File: fr.fn.File, Fn: fn, Name: fr.fn.Name, ID: fr.fn.ID, Env: env}})
	case facts.LoginObject:
		r.all(p, fr, x.A, func(p *path, vs []Value) {
			o := Value{K: Fields, P: map[string]Value{}}
			if r.exact || r.tracks && x.Q {
				o.At = x
			}
			if t, ok := r.host.(Typer); ok && x.N != "" {
				o.S = t.Type(fr.fn, x.N).S
				// The fields that a Go literal leaves out have their zero
				// value; the first entry holds what it gives without a name.
				o.Zero = o.S != "" && len(x.A) > 0 && len(x.Keys) > 0 && x.Keys[0] == "..." && x.A[0].K == facts.LoginAny && len(x.A[0].A) == 0
			}
			for i, key := range x.Keys {
				if i >= len(vs) {
					break
				}
				if key != "..." {
					o.P[key] = vs[i]
					continue
				}
				if vs[i].K == Fields {
					for n, v := range vs[i].P {
						o.P[n] = v
					}
					o.Open = o.Open || vs[i].Open
				} else if vs[i].K != Missing {
					// A spread may replace every key before it.
					o.P, o.Open = map[string]Value{}, true
				}
			}
			k(p, o)
		})
	case facts.LoginZero:
		v := Value{}
		if z, ok := r.host.(Zeroer); ok {
			if zero, ok := z.Zero(fr.fn, x.N); ok {
				v = zero
			}
		}
		k(p, v)
	case facts.LoginList:
		r.all(p, fr, x.A, func(p *path, vs []Value) {
			v := Value{K: Several, T: vs}
			if r.tracks {
				v.At = x
			}
			k(p, v)
		})
	case facts.LoginIs:
		r.eval(p, fr, x.O, func(p *path, v Value) {
			t := matches(v, x.N)
			out := literal(t, v.Cred)
			out.Held = t == maybe && v.Held
			give(p, out)
		})
	case facts.LoginTryOp:
		r.eval(p, fr, x.O, func(p *path, v Value) {
			switch v.K {
			case Failure, Missing:
				fr.ret(p, v)
			case Unknown:
				q := p.fork()
				p.unclear()
				q.unclear()
				if v.Held {
					q.saw(Value{Cred: true, Direct: true})
				}
				k(p, v)
				fr.ret(q, Value{K: Failure, S: StatusUnknown, Cred: v.Cred || v.Held, By: v.By})
			default:
				k(p, v)
			}
		})
	case facts.LoginSpread:
		r.eval(p, fr, x.O, k)
	case facts.LoginText:
		r.all(p, fr, x.A, func(p *path, vs []Value) {
			cred := false
			for _, v := range vs {
				cred = cred || v.Cred
			}
			k(p, Value{K: Present, Cred: cred, Sent: x.N != "" && together(textHole.ReplaceAllString(x.N, ""), vs), Void: Empty(vs...)})
		})
	case facts.LoginAssign:
		r.eval(p, fr, &x.A[0], func(p *path, v Value) {
			if x.O.K == facts.LoginName {
				p.env[x.O.N] = v
				k(p, v)
				return
			}
			if x.O.K == facts.LoginIndex && cacheName(x.O.O.Dotted()) {
				p.cached = true
			}
			if x.O.K != facts.LoginMember {
				if x.O.K == facts.LoginIndex && r.tracks {
					// r[key] = v
					r.eval(p, fr, x.O.O, func(p *path, o Value) {
						p.change(o.At)
						k(p, v)
					})
					return
				}
				k(p, v)
				return
			}
			r.eval(p, fr, x.O.O, func(p *path, o Value) {
				switch {
				case o.K == Fields && x.O.O.K == facts.LoginName && p.env[x.O.O.N].K == Fields:
					// Another way may hold the same value: change a copy.
					c := o
					c.P = make(map[string]Value, len(o.P)+1)
					for n, m := range o.P {
						c.P[n] = m
					}
					c.P[x.O.N] = v
					p.change(o.At)
					p.env[x.O.O.N] = c
				case o.K == Thing && (o.S == ThingStore || o.S == ThingRequest):
					p.state[x.O.N] = v
				case o.K == Thing && strings.HasPrefix(o.S, "response"):
					p.state["\x00"+x.O.N] = v
				default:
					// An object behind another one: r.auth.ok = true.
					p.change(o.At)
				}
				k(p, v)
			})
		})
	default:
		r.all(p, fr, x.A, func(p *path, vs []Value) {
			cred := false
			for _, v := range vs {
				cred = cred || v.Cred
			}
			v := Value{Cred: cred}
			switch {
			case x.N == "typeof" && len(vs) == 1:
				v = typeOf(vs[0])
			case len(vs) != 2:
			case x.N == "instanceof":
				v = literal(r.instance(vs[0], vs[1]), cred)
			case x.N == "in":
				v = literal(r.holds(vs[1], vs[0]), cred)
			case x.N == "+":
				v.Sent, v.Void = together("", vs), Empty(vs...)
			case x.N == ">=" || x.N == "<=":
				a, okA := number(vs[0])
				b, okB := number(vs[1])
				if okA && okB {
					v = literal(literalTruth(x.N == ">=" && a >= b || x.N == "<=" && a <= b), cred)
				} else if vs[0].S == answerStatus || vs[1].S == answerStatus {
					v.S = answerTest + "|"
				}
				v.Shown = shows(vs[0], vs[1])
			}
			k(p, v)
		})
	}
}

// Empty reports parts of which one is made of a login that is not there and
// the others say nothing of the request: what they give is no valid login.
func Empty(parts ...Value) bool {
	void := false
	for _, v := range parts {
		switch {
		case v.Void || v.Visitor():
			void = true
		case v.K == Text || v.K == Number || v.K == Missing || v.K == Present && v.S == "" && !v.Cred:
		default:
			return false
		}
	}
	return void
}

// typeOf is JavaScript's typeof. What is not known of a missing value stays
// open.
func typeOf(v Value) Value {
	name := ""
	switch v.K {
	case Text:
		name = "string"
	case Number:
		name = "number"
	case Func, Next:
		name = "function"
	case Several, Fields, Failure, Answer, Thing:
		name = "object"
	case Missing:
		switch v.Nil {
		case NilNone:
			name = "object"
		case NilUndefined:
			name = "undefined"
		case NilFalse:
			name = "boolean"
		}
	}
	if name == "" {
		return Value{Cred: v.Cred, Shown: v.Shown}
	}
	return Value{K: Text, S: name, Cred: v.Cred}
}

// instance is x instanceof class.
func (r *runner) instance(v, class Value) truth {
	switch v.K {
	case Missing, Text, Number:
		return no
	}
	h, ok := r.host.(Classes)
	if !ok {
		return maybe
	}
	is, sure := h.InstanceOf(v, class)
	if !sure {
		return maybe
	}
	return literalTruth(is)
}

// holds is key in v: whether an object literal has a member.
func (r *runner) holds(v, key Value) truth {
	if v.K != Fields || key.K != Text || v.S != "" {
		return maybe
	}
	if _, ok := v.P[key.S]; ok {
		return yes
	}
	if v.Open {
		return maybe
	}
	return no
}

// textHole matches a value in a text as written: {name} and ${name}.
var textHole = regexp.MustCompile(`\$?\{[^{}]*\}`)

// among reports whether a list of known items holds a value.
func among(v Value, items []Value) truth {
	t := no
	for _, i := range items {
		switch same(v, i) {
		case yes:
			return yes
		case maybe:
			t = maybe
		}
	}
	return t
}

// Tags of the values every host shares.
const (
	// ThingRequest is the request, ThingStore what earlier steps stored
	// for it (req.locals, request.state).
	ThingRequest = "request"
	ThingStore   = "store"
	// ThingWriter is what a Go handler answers through.
	ThingWriter = "writer"
)

// absent marks an argument that a call leaves out.
const absent Kind = -1

func literalValue(x *facts.LoginExpr) Value {
	switch x.K {
	case facts.LoginNil:
		if x.N == "" {
			return Value{K: Missing, Nil: NilNone}
		}
		return Value{K: Missing, Nil: x.N}
	case facts.LoginFalse:
		return Value{K: Missing, Nil: NilFalse}
	case facts.LoginTrue:
		return Value{K: Present}
	case facts.LoginString:
		return Value{K: Text, S: x.N}
	case facts.LoginNumber:
		return Value{K: Number, S: x.N}
	}
	return Value{}
}

// arrange puts the named arguments of a call where fn declares them.
func arrange(fn *facts.LoginFunction, x *facts.LoginExpr, args []Value) []Value {
	named := false
	for _, key := range x.Keys {
		named = named || key != ""
	}
	if !named || len(x.Keys) != len(args) {
		return args
	}
	out := make([]Value, len(fn.Params))
	for i := range out {
		out[i].K = absent
	}
	for i, key := range x.Keys {
		if key == "" {
			if i < len(out) {
				out[i] = args[i]
			}
			continue
		}
		for j, prm := range fn.Params {
			if prm.Name == key || key == "**" && out[j].K == absent {
				out[j] = args[i]
				if key == "**" {
					out[j] = Value{Cred: args[i].Cred}
				}
			}
		}
	}
	return out
}

// spread puts the items of a spread list among the arguments.
func spread(x *facts.LoginExpr, args []Value) []Value {
	var out []Value
	for i, v := range args {
		if i < len(x.A) && x.A[i].K == facts.LoginSpread {
			switch v.K {
			case Several:
				out = append(out, v.T...)
			case Missing:
			default:
				out = append(out, Value{S: restUnknown, Cred: v.Cred})
			}
			continue
		}
		out = append(out, v)
	}
	return out
}

// setting is the text of the operand that a missing credential of the
// request is compared with, when it is a name of the program whose value is
// not known; "" otherwise.
func setting(x *facts.LoginExpr, vs []Value) string {
	for i := range vs {
		o := 1 - i
		if vs[i].K == Missing && vs[i].Direct && vs[o].K == Unknown && !vs[o].Cred {
			return x.A[o].Dotted()
		}
	}
	return ""
}

// matches tests a value against a Rust pattern's constructor.
func matches(v Value, name string) truth {
	bad := maybe
	switch v.K {
	case Failure:
		bad = yes
	case Unknown:
	default:
		bad = no
	}
	switch name {
	case "None":
		if v.K == Unknown {
			return maybe
		}
		return literalTruth(v.K == Missing)
	case "Some":
		if v.K == Unknown {
			return maybe
		}
		return literalTruth(v.K != Missing)
	case "Err":
		return bad
	case "Ok":
		return negate(bad)
	}
	if v.Type == "" {
		return maybe
	}
	return literalTruth(v.Type == name || strings.HasSuffix(v.Type, "::"+name))
}

func literalTruth(b bool) truth {
	if b {
		return yes
	}
	return no
}

func negate(t truth) truth {
	switch t {
	case yes:
		return no
	case no:
		return yes
	}
	return maybe
}

func number(v Value) (int, bool) {
	switch v.K {
	case Missing:
		return 0, true
	case Number:
		n, err := strconv.Atoi(v.S)
		return n, err == nil
	}
	return 0, false
}

func (r *runner) callExpr(p *path, fr *frame, x *facts.LoginExpr, k func(*path, Value)) {
	mode := x.P
	if mode == facts.LoginHanded {
		// The function gives the promise back: an async one passes its error on,
		// from any other it is what the caller makes of it.
		mode = fr.loose
		if fr.fn != nil && fr.fn.Fn.Async != facts.LoginPlain {
			mode = facts.LoginAwaited
		}
	}
	if _, ok := r.host.(Promises); ok && mode != facts.LoginAwaited && x.O != nil && x.O.K == facts.LoginMember && (x.O.N == "then" || x.O.N == "catch" || x.O.N == "finally") {
		r.detached(p, fr, x, mode, facts.LoginAsync, k, func(p *path, fr *frame, k func(*path, Value)) { r.called(p, fr, x, facts.LoginAwaited, k) })
		return
	}
	r.called(p, fr, x, mode, k)
}

// promised tags a promise that nothing waited for.
const promised = "\x00promise"

// detached runs a call that gives a promise which its function doesn't wait for
// (row LC-51): what it throws ends no way, and its value is the promise. kind is
// how the function runs.
func (r *runner) detached(p *path, fr *frame, x *facts.LoginExpr, mode, kind int, k func(*path, Value), run func(*path, *frame, func(*path, Value))) {
	name := x.O.Dotted()
	if name == "" && x.O != nil {
		name = x.O.N
	}
	by := &Reason{Cause: CauseFunction, Name: name, File: fr.fn.File, Line: x.L, Place: PlaceHandler}
	value := Value{K: Present, S: promised}
	if mode == facts.LoginGiven {
		value = Value{Held: true, By: by}
	}
	if kind == facts.LoginCoroutine && mode == facts.LoginLoose {
		k(p, value)
		return
	}
	before := p.fork()
	went, asked := false, false
	inner := *fr
	inner.guarded = false
	inner.raise = func(q *path, v Value) {
		if went && (asked || !v.Cred && !q.cred) {
			return
		}
		went, asked = true, v.Cred || q.cred
		on := before.fork()
		on.cred, on.direct = on.cred || asked, on.direct || q.direct
		if mode == facts.LoginGiven {
			// Who gets the promise may wait for it and pass the error on.
			on.unclear()
			on.unread = append(on.unread, *by)
		}
		k(on, value)
	}
	run(p, &inner, func(q *path, _ Value) {
		if q.sent != before.sent && kind != facts.LoginAsync {
			q.late = by
		}
		k(q, value)
	})
}

// overtakes notes that the way goes on although a call that nothing waits for
// has still to send its answer: which of them is first is not known.
func (p *path) overtakes() {
	if p.late == nil {
		return
	}
	p.unclear()
	p.unread, p.late = append(p.unread, *p.late), nil
}

func (r *runner) called(p *path, fr *frame, x *facts.LoginExpr, mode int, k func(*path, Value)) {
	withArgs := func(p *path, recv *Value, callee Value, name string) {
		r.all(p, fr, x.A, func(p *path, args []Value) {
			args = spread(x, args)
			for i := range x.A {
				if a := &x.A[i]; a.K == facts.LoginName && a.Q {
					// json.Decode(&body) gives body a value.
					p.env[a.N] = Value{Cred: p.env[a.N].Cred}
				}
			}
			// A function written here may set the names around it.
			for _, a := range args {
				r.outside(p, a.F, 0)
			}
			r.outside(p, callee.F, 0)
			if callee.K == Next {
				r.next(p, args)
				return
			}
			if Logs(x.O.Dotted()) && !answersOrPasses(args) {
				// A log line, whatever it writes of the request.
				k(p, Value{})
				return
			}
			if callee.K == Func && callee.F.Fn.Aside && !r.bare[x] && !has(args, func(v Value) bool {
				return HoldsCred(v, 0) || Carries(v) || Holds(v) || !v.plain(isStore, 0) || isStore(v)
			}) {
				// It gets nothing of the request, and what it does is no answer:
				// following it would only use up the run.
				callee = Value{S: callee.F.Tag}
			}
			if callee.K == Func {
				args := arrange(callee.F.Fn, x, args)
				if mode != facts.LoginAwaited && callee.F.Fn.Async != facts.LoginPlain {
					r.detached(p, fr, x, mode, callee.F.Fn.Async, k, func(p *path, fr *frame, k func(*path, Value)) { r.call(p, fr, callee.F, args, k) })
					return
				}
				r.loose = mode
				r.call(p, fr, callee.F, args, k)
				return
			}
			if name == "recover" && recv == nil && len(args) == 0 {
				if _, ok := r.host.(Recovers); ok {
					v := Value{K: Missing}
					if p.panicking {
						v, p.recovered = Value{K: Present}, true
					}
					k(p, v)
					return
				}
			}
			if recv != nil && cacheName(x.O.O.Dotted()) {
				if name == "get" && len(args) == 1 && args[0].Visitor() {
					if r.reply.answered() {
						// Nothing is kept for a login that is not there: what is
						// kept before the answer is tested sets p.cached.
						k(p, Value{K: Missing, Cred: true})
						return
					}
				} else {
					p.cached = true
				}
			}
			if recv != nil && name == "includes" && recv.K == Several && len(args) == 1 && args[0].K == Number && r.reply.answered() {
				k(p, literal(among(args[0], recv.T), args[0].Cred))
				return
			}
			status, answer := "", false
			if recv != nil {
				status, answer = recv.answered()
			}
			if answer || recv != nil && recv.S == answerBody {
				if name == "raise_for_status" && status != "" {
					fr.raise(p, r.reply.refused(p.asks))
					return
				}
				if name == "raise_for_status" {
					q := p.fork()
					q.unclear()
					q.answered, q.answer = true, "isn't a success"
					p.unclear()
					p.answered, p.answer = true, "is a success"
					fr.raise(q, Value{K: Failure})
				}
				k(p, Value{S: answerBody, Cred: true})
				return
			}
			c := &Call{In: fr.fn, Expr: x, Name: name, Recv: recv, Callee: callee, Args: args, Line: x.L, State: p.state, Without: p.without}
			r.alters(p, x, name, recv, callee, args)
			if t, ok := r.host.(Toucher); ok && t.Touches(c) {
				p.touched++
			}
			e, known := r.host.Call(c)
			if !known {
				r.unknownCall(p, fr, x, recv, args, callee, k)
				return
			}
			if e.Unread != nil {
				r.handedOn(p, fr, args)
			}
			if e.Follow == nil && !e.Quiet && (recv == nil || recv.K != Thing) {
				p.writes(x)
			}
			a, _ := r.host.(Asyncer)
			switch {
			case mode == facts.LoginAwaited:
			case e.Follow != nil && e.Follow.Fn.Async != facts.LoginPlain:
				r.detached(p, fr, x, mode, e.Follow.Fn.Async, k, func(p *path, fr *frame, k func(*path, Value)) { r.apply(p, fr, x, e, k) })
				return
			case a != nil && a.Async(c):
				r.detached(p, fr, x, mode, facts.LoginAsync, k, func(p *path, fr *frame, k func(*path, Value)) { r.apply(p, fr, x, e, k) })
				return
			}
			r.apply(p, fr, x, e, k)
		})
	}
	if x.O == nil {
		withArgs(p, nil, Value{}, "")
		return
	}
	if x.O.K == facts.LoginMember {
		from := fr
		if f := r.failed(p, fr, x, k); f != nil {
			from = f
		}
		r.eval(p, from, x.O.O, func(p *path, recv Value) {
			if recv.K == Missing {
				if optional(x.O) {
					k(p, recv)
					return
				}
				// A call on a missing value: the host may know a method
				// that works on it (Go's zero values, Rust's Option).
				r.all(p, fr, x.A, func(p *path, args []Value) {
					e, known := r.host.Call(&Call{In: fr.fn, Expr: x, Name: x.O.N, Recv: &recv, Args: args, Line: x.L, State: p.state})
					if known {
						r.apply(p, fr, x, e, k)
						return
					}
					p.broke = true
					fr.raise(p, Value{K: Failure, Cred: recv.Cred})
				})
				return
			}
			callee := r.member(recv, x.O.N)
			if n := rootName(x.O.O); n != "" && recv.K == Fields && recv.Zero {
				// The method may set the fields of its receiver.
				p.env[n] = Value{Cred: p.env[n].Cred}
			}
			withArgs(p, &recv, callee, x.O.N)
		})
		return
	}
	r.eval(p, fr, x.O, func(p *path, callee Value) {
		name := ""
		if x.O.K == facts.LoginName {
			name = x.O.N
		}
		withArgs(p, nil, callee, name)
	})
}

// next is a call of the next step, with an error or without one.
func (r *runner) next(p *path, args []Value) {
	p.overtakes()
	if len(args) == 0 || args[0].K == Missing || args[0].K == Thing || args[0].K == Text {
		// next(), next(request) and next('route').
		r.end(p, End{Kind: EndPass})
		return
	}
	// next(err): an error handler answers.
	if truthOf(args[0]) != yes {
		q := p.fork()
		q.unclear()
		r.end(q, End{Kind: EndPass})
		p.unclear()
	}
	r.end(p, End{Kind: EndRefuse, Status: thrownStatus(args[0])})
}

// failed is the frame in which the promise of p.catch(f) or p.then(ok, f)
// runs: what it throws goes to f. nil for every other call. Code that is not
// read may throw as well, so f runs once for that too.
func (r *runner) failed(p *path, fr *frame, x *facts.LoginExpr, k func(*path, Value)) *frame {
	if _, ok := r.host.(Promises); !ok {
		return nil
	}
	var f *facts.LoginExpr
	switch {
	case x.O.N == "catch" && len(x.A) > 0:
		f = &x.A[0]
	case x.O.N == "then" && len(x.A) > 1:
		f = &x.A[1]
	default:
		return nil
	}
	catch := func(p *path, thrown Value) {
		r.eval(p, fr, f, func(p *path, callee Value) {
			switch callee.K {
			case Next:
				r.next(p, []Value{thrown})
			case Func:
				r.outside(p, callee.F, 0)
				r.call(p, fr, callee.F, []Value{thrown}, k)
			case Missing:
				// catch(undefined): the promise stays refused.
				fr.raise(p, thrown)
			default:
				p.unclear()
				p.unread = append(p.unread, Reason{Cause: CauseFunction, Name: f.Dotted(), File: fr.fn.File, Line: x.L, Place: PlaceHandler})
				k(p, Value{Cred: thrown.Cred})
			}
		})
	}
	if raises([]facts.LoginStmt{{X: x.O.O}}) {
		q := p.fork()
		q.unclear()
		q.thrown = true
		catch(q, Value{K: Failure})
	}
	inner := *fr
	inner.raise = catch
	return &inner
}

func orUnknown(s string) string {
	if s == "" {
		return StatusUnknown
	}
	return s
}

func (r *runner) apply(p *path, fr *frame, x *facts.LoginExpr, e Effect, k func(*path, Value)) {
	p.saw(e.Value)
	p.tested = p.tested || e.Tests
	if e.Assumes != "" && !slices.Contains(p.assumes, e.Assumes) {
		p.assumes = append(p.assumes, e.Assumes)
	}
	if e.Write != "" && p.wrote == "" {
		p.wrote = e.Write
	}
	for n, v := range e.Set {
		p.state[n] = v
	}
	if e.Asks != nil {
		if p.asks == nil {
			p.asks = e.Asks
		}
		if r.reply.answered() && p.asks.same(e.Asks) {
			r.replied(p, fr, e.Asks, k)
			return
		}
		if e.Asks.Throws {
			q := p.fork()
			q.unclear()
			q.answered, q.answer = true, "isn't a success"
			p.unclear()
			p.answered, p.answer = true, "is a success"
			fr.raise(q, Value{K: Failure})
		}
	}
	if e.Unread != nil {
		p.unclear()
		if e.Alone && fr.guarded {
			p.guarded = append(p.guarded, *e.Unread)
		} else {
			p.unread = append(p.unread, *e.Unread)
		}
	}
	if e.Send != "" && p.sent != "" {
		p.overtakes()
	}
	if e.Send != "" && p.sent == "" {
		p.sent = e.Send
	}
	switch {
	case e.Pass:
		r.end(p, End{Kind: EndPass})
	case e.Stop:
		r.end(p, End{Kind: EndRefuse, Status: orUnknown(p.sent)})
	case e.Refuse != "":
		r.end(p, End{Kind: EndRefuse, Status: e.Refuse})
	case e.Raise:
		fr.raise(p, e.Value)
	case e.Follow != nil:
		r.call(p, fr, e.Follow, e.Args, k)
	default:
		k(p, e.Value)
	}
}

// replied goes on with the answer that the run takes for the question.
func (r *runner) replied(p *path, fr *frame, q *Question, k func(*path, Value)) {
	switch {
	case r.reply.Fail != nil && q.Pair:
		k(p, Value{K: Several, T: []Value{{K: Missing, Cred: true}, {K: Failure, Cred: true}}})
	case r.reply.Fail != nil:
		v := *r.reply.Fail
		v.Cred = true
		if v.P == nil {
			v.P = map[string]Value{"response": {K: Missing, Cred: true}}
		}
		fr.raise(p, v)
	case q.Throws:
		fr.raise(p, r.reply.refused(q))
	case q.Pair:
		k(p, Value{K: Several, T: []Value{r.reply.answer(q), {K: Missing}}})
	default:
		k(p, r.reply.answer(q))
	}
}

// unknownCall is a call of code that is not read. It decides nothing. When
// it gets the request, or a function to pass the request on, it may answer
// or pass on itself.
//
// Where a call may throw (Thrower) it may also refuse by what it gets of a
// credential, or by itself once the code has read one: company.deny().
func (r *runner) unknownCall(p *path, fr *frame, x *facts.LoginExpr, recv *Value, args []Value, callee Value, k func(*path, Value)) {
	cred, gets, held := false, false, false
	name := x.O.Dotted()
	if name == "" && x.O.K == facts.LoginMember {
		name = "?." + x.O.N
	}
	h, throws := r.host.(Thrower)
	if throws && !h.Harmless(name, callee) {
		given := false
		for _, a := range args {
			given = given || HoldsCred(a, 0)
			held = held || Holds(a)
		}
		p.tested = p.tested || given
		gets = given || held || r.bare[x] && p.cred
	}
	all := args
	if recv != nil {
		all = append(append([]Value(nil), args...), *recv)
	}
	for _, a := range all {
		cred = cred || a.Cred
		gets = gets || Carries(a) || !a.plain(isStore, 0) && holdsLogin(p.state) || isStore(a) && holdsLogin(p.state)
	}
	by := &Reason{Cause: CauseFunction, Name: strings.TrimPrefix(name, "?."), File: fr.fn.File, Line: x.L, Place: PlaceHandler}
	if gets {
		p.unclear()
		p.unread = append(p.unread, *by)
	}
	if !throws {
		// It can only give a value back: what the code does with that decides.
		held = has(args, Holds) || has(all, func(v Value) bool { return v.Held })
	}
	p.writes(x)
	r.handedOn(p, fr, args)
	for _, a := range args {
		if a.K != Func {
			continue
		}
		// A callback may run.
		q := p.fork()
		q.unclear()
		r.call(q, fr, a.F, Unknowns(a.F), func(p *path, v Value) {
			// Its result may be what the call gives back.
			k(p, Value{Cred: cred || HoldsCred(v, 0), Held: held || v.Held, By: by})
		})
		p.unclear()
	}
	v := Value{Cred: cred, Held: held, By: by}
	if recv != nil && recv.Shown {
		// A method of a text of the request: req.path.startsWith("/x").
		v.Shown = true
		for _, a := range args {
			v.Shown = v.Shown && (a.Shown || a.K == Text || a.K == Number)
		}
	}
	k(p, v)
}

// Unknowns are the arguments of a function that code which is not read calls: it
// may give any value for each parameter.
func Unknowns(f *Function) []Value {
	out := make([]Value, len(f.Fn.Params))
	for i, p := range f.Fn.Params {
		if strings.HasPrefix(p.Type, "...") {
			out[i].S = restUnknown
		}
	}
	return out
}

// isStore reports what earlier steps stored for the request.
func isStore(v Value) bool { return v.K == Thing && v.S == ThingStore }

// HoldsCred reports a credential among the parts of a value.
func HoldsCred(v Value, depth int) bool {
	if v.Cred || depth > 3 {
		return v.Cred
	}
	for _, t := range v.T {
		if HoldsCred(t, depth+1) {
			return true
		}
	}
	for _, m := range v.P {
		if HoldsCred(m, depth+1) {
			return true
		}
	}
	return false
}

// answersOrPasses reports arguments through which a call can answer or pass
// the request on.
func answersOrPasses(args []Value) bool {
	for _, a := range args {
		if a.K == Next || a.K == Func || a.K == Thing && (a.S == ThingWriter || strings.HasPrefix(a.S, "response") || strings.HasPrefix(a.S, ThingRequest+".")) {
			return true
		}
	}
	return false
}

// writes notes a call that changes data and is not followed.
func (p *path) writes(x *facts.LoginExpr) {
	if name := x.O.Dotted(); p.wrote == "" && Writes(name) {
		p.wrote = fmt.Sprintf("%s at line %d", name, x.L)
	}
}

// handedOn adds the way on which code that is not read passes the request to
// the next step: it got the step itself, or the request with the response.
func (r *runner) handedOn(p *path, fr *frame, args []Value) {
	next, request, response := false, false, false
	defer func() { p.answers = p.answers || response }()
	for _, a := range args {
		next = next || a.K == Next
		request = request || Carries(a)
		response = response || a.K == Thing && (a.S == ThingWriter || strings.HasPrefix(a.S, "response"))
	}
	if next || request && response {
		q := p.fork()
		q.unclear()
		r.end(q, End{Kind: EndPass})
	}
}

// holdsLogin reports that an earlier step stored what it read of a login:
// code that gets the request's store may ask for it.
func holdsLogin(state map[string]Value) bool {
	for _, v := range state {
		if v.Cred {
			return true
		}
	}
	return false
}

// containers are the parts of a request that hold a login beside other things.
var containers = map[string]bool{"headers": true, "header": true, "cookies": true, "session": true}

// Holds reports a value that code which is not read may look for a login in:
// the headers, the cookies or the session of the request, on their own or in
// an object or list.
func Holds(v Value) bool {
	part := func(v Value) bool { return v.K == Thing && containers[v.S] }
	return part(v) || !v.plain(part, 0)
}

// Carries reports a value through which code that is not read may look for
// a login or pass the request on.
func Carries(v Value) bool {
	switch v.K {
	case Next:
		return true
	case Thing:
		return v.S == ThingRequest || strings.HasPrefix(v.S, ThingRequest+".")
	case Fields:
		for _, m := range v.P {
			if Carries(m) {
				return true
			}
		}
	case Several:
		for _, m := range v.T {
			if Carries(m) {
				return true
			}
		}
	}
	return false
}
