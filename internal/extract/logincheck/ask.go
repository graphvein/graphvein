package logincheck

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// This file reads a login check that asks another service (rows LC-29 to
// LC-39). An extractor runs such a step once per answer the service may give
// and stores the question and the outcomes (Ask). What the asked route really
// does is looked up when a route is read: Settle then puts the check, or the
// exact reason, in the place of the stored one. Unsettled, the route is not
// known.

// The answers a step is run for: the two that refuse a request without a
// login, and a call that gives none.
const (
	Answer401   = "401"
	Answer403   = "403"
	AnswerFails = "fails"
)

// Clients whose calls are read as questions (row LC-30).
const (
	ClientHTTPX    = "httpx"
	ClientRequests = "requests"
	ClientAiohttp  = "aiohttp"
	ClientFetch    = "fetch"
	ClientAxios    = "axios"
	ClientNetHTTP  = "net_http"
)

// Clients and AskedAnswers list them in table order.
var (
	Clients      = []string{ClientHTTPX, ClientRequests, ClientAiohttp, ClientFetch, ClientAxios, ClientNetHTTP}
	AskedAnswers = []string{Answer401, Answer403, AnswerFails}
)

// What a step does with a request for one answer.
const (
	// OutcomeRefuses: every way ends in 401, 403 or a redirect to a page.
	OutcomeRefuses = "refuses"
	// OutcomeStops: no way passes the request on, and one ends otherwise.
	OutcomeStops = "stops"
	// OutcomePasses: a way passes the request on.
	OutcomePasses = "passes"
	// OutcomeUndecided: not read or not decided.
	OutcomeUndecided = "undecided"
)

// AskedCall is a call that asks another service. The call's own node, found
// by File, Line and Method, holds the link to the route it reaches.
type AskedCall struct {
	Function string `json:"function,omitempty"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Method   string `json:"method,omitempty"`
	// Address is the address as written: {USERS_URL}/verify.
	Address string `json:"address,omitempty"`
}

// Outcome is what a step does for one answer.
type Outcome struct {
	Result  string   `json:"result"`
	Answers []string `json:"answers,omitempty"`
}

// Ask is a step that hands the login of a request to another service.
type Ask struct {
	Step  Step        `json:"step"`
	Calls []AskedCall `json:"calls"`
	// Answers holds the outcome per answer. It is empty for a step that
	// refuses a request without a login on its own (Refuses).
	Answers map[string]Outcome `json:"answers,omitempty"`
	Refuses bool               `json:"refuses,omitempty"`
	// Own is a login that the call sends beside the visitor's or in its
	// place, by the name of its header or argument (LC-33).
	Own string `json:"own,omitempty"`
	// Unread: how the call is made is not read to the end.
	Unread bool `json:"unread,omitempty"`
	// Throws: the client throws for a login that is not there, before it asks.
	Throws bool `json:"missing_throws,omitempty"`
	// Body: the content of the answer decides; Cached: a stored answer may.
	Body   bool `json:"body,omitempty"`
	Cached bool `json:"cached,omitempty"`
	// Assumptions are what the step itself rests on.
	Assumptions []Assumption `json:"assumptions,omitempty"`
	// Reasons are the positions in Result.Reasons that the answer settles.
	Reasons []int `json:"reasons,omitempty"`
}

// Heeds reports a step that does something with a refusal of the service it
// asks: it does not let the request on.
func (a *Ask) Heeds() bool {
	if a == nil {
		return false
	}
	o := a.Answers[Answer401].Result
	return o == OutcomeRefuses || o == OutcomeStops
}

// Reply is what one run takes for the answer of the asked service. The zero
// value leaves it open.
type Reply struct {
	// Status is the answer's status.
	Status string
	// Fail is what the call throws.
	Fail *Value
	// Login: the request carries a value that is no valid login, and no
	// question is answered.
	Login bool
}

func (y Reply) answered() bool { return y.Status != "" || y.Fail != nil }

// answer is the answer of a service with a known status.
func (y Reply) answer(q *Question) Value {
	k := Present
	if q.Falsy {
		// The truth of the answer is that of its status.
		k = Unknown
	}
	return Value{K: k, S: answerOf + ":" + y.Status, Cred: true, Direct: true}
}

// refused is what a client throws for an answer that is no success.
func (y Reply) refused(q *Question) Value {
	v := q.Refused
	if v.K != Failure {
		v.K = Failure
	}
	v.Cred, v.Direct = true, true
	v.P = map[string]Value{"response": y.answer(q), "status_code": {K: Number, S: y.Status}}
	return v
}

// sentWord matches the fixed words beside a login in a header.
var sentWord = regexp.MustCompile(`(?i)^(bearer|basic|token|jwt|[\w-]+=)?$`)

// Visitor reports a value that is the login of the request itself, with fixed
// words around it at most.
func (v Value) Visitor() bool {
	return v.Sent || v.Cred && v.Direct && (v.K == Missing || v.K == Text && v.S == "")
}

// together is a text made of parts: Sent when it holds the request's login
// and nothing else but fixed words.
func together(words string, parts []Value) bool {
	logins := 0
	for _, v := range parts {
		switch {
		case v.Visitor():
			logins++
		case v.K == Text && sentWord.MatchString(strings.TrimSpace(v.S)):
		default:
			return false
		}
	}
	return logins > 0 && sentWord.MatchString(strings.TrimSpace(words))
}

// cacheWord matches the name of an object that keeps earlier answers.
var cacheWord = regexp.MustCompile(`(?i)(cache|redis|memo)`)

func cacheName(dotted string) bool {
	return dotted != "" && cacheWord.MatchString(dotted[strings.LastIndex(dotted, ".")+1:])
}

// past reports an end at which the request goes on to the route's work.
func (e End) past(mode Mode) bool {
	if mode == Handler {
		moved := strings.HasPrefix(e.status(), "redirect") && (!e.Cred || e.Machine)
		return e.Kind == EndPass || moved || !failing(e.status())
	}
	return e.Kind == EndPass || e.Kind == EndReturn && mode == ReturnPasses
}

// Ask completes the verdict of a step: with the question it asks another
// service, and with whether a check tests the value of the login. again runs
// the step once more under a reply.
func (j *Judged) Ask(ends []End, mode Mode, again func(Reply) ([]End, bool)) {
	if j.Verdict == Refuses {
		tried, ok := again(Reply{Login: true})
		// A step that tests for a login first asks only for a request that
		// carries one.
		ends = append(slices.Clone(ends), tried...)
		j.AnyValue = !ok || !has(tried, func(e End) bool { return e.Cred && !e.past(mode) && Refusal(e.status()) })
	}
	var asked []*Question
	a := &Ask{}
	answered := false
	for _, e := range ends {
		q := e.Asks
		answered = answered || e.Answered
		if q == nil || has(asked, func(o *Question) bool { return o.File == q.File && o.Line == q.Line && o.Method == q.Method }) {
			continue
		}
		asked = append(asked, q)
		a.Calls = append(a.Calls, AskedCall{Function: q.Function, File: q.File, Line: q.Line, Method: q.Method, Address: q.Address})
		if a.Own == "" {
			a.Own = q.Own
		}
		a.Unread = a.Unread || q.Unread
		a.Throws = a.Throws || q.MissingThrows
	}
	if len(asked) == 0 || (j.Verdict == Neutral || j.Verdict == Reading) && !answered {
		return
	}
	a.Assumptions = j.Assumptions()
	if j.Verdict == Refuses {
		a.Refuses, a.Own, a.Unread, a.Throws = true, "", false, false
		j.Asks = a
		return
	}
	a.Answers = map[string]Outcome{}
	var first *Judged
	for _, s := range []string{Answer401, Answer403} {
		o, run := a.outcome(mode, again, Reply{Status: s})
		a.Answers[s] = o
		if first == nil {
			first = &run
		}
	}
	fails := []Value{{K: Failure}}
	for _, q := range asked {
		fails = append(fails, q.Fails...)
	}
	failed := Outcome{Result: OutcomeStops}
	for i := range fails {
		o, _ := a.outcome(mode, again, Reply{Fail: &fails[i]})
		switch {
		case o.Result == OutcomePasses, o.Result == OutcomeUndecided && failed.Result != OutcomePasses:
			failed.Result = o.Result
		}
	}
	a.Answers[AnswerFails] = failed
	j.Asks = a
	if refuses := a.Answers[Answer401].Result == OutcomeRefuses || a.Answers[Answer403].Result == OutcomeRefuses; refuses && j.Cause != CauseOtherService {
		// A handler that hands on the status it gets.
		j.Cause, j.Detail, j.When, j.Unread = CauseOtherService, asked[0].Address, "", nil
	}
	if first.Verdict == Undecided && !a.Body && !a.Cached && (first.Cause == CauseAfterWrite || first.Cause == CauseSomeRequests) {
		// Whatever the service answers, this keeps it from being a check.
		j.Cause, j.Detail, j.When, j.Unread = first.Cause, first.Detail, "", nil
		j.Asks = nil
	}
}

// outcome runs the step for one reply.
func (a *Ask) outcome(mode Mode, again func(Reply) ([]End, bool), y Reply) (Outcome, Judged) {
	ends, ok := again(y)
	j := Judge(ends, ok, mode)
	for _, s := range j.Assumptions() {
		if !slices.Contains(a.Assumptions, s) {
			a.Assumptions = append(a.Assumptions, s)
		}
	}
	if !ok || len(ends) == 0 {
		return Outcome{Result: OutcomeUndecided}, j
	}
	passes, open, body, others, cached := false, false, false, false, false
	var stopped []string
	for _, e := range ends {
		cached = cached || e.Cached
		switch {
		case e.past(mode):
			open = true
			passes = passes || !e.Doubt
			body = body || e.Answered
		case Refusal(e.status()) || e.Thrown || y.Status != "" && e.Asks == nil:
			// An error of its own, before the question or beside it, stops
			// the request too.
		default:
			others = true
			if !slices.Contains(stopped, e.status()) {
				stopped = append(stopped, e.status())
			}
		}
	}
	a.Body = a.Body || body && !passes
	a.Cached = a.Cached || cached
	switch {
	case passes && !cached:
		return Outcome{Result: OutcomePasses}, j
	case open || cached:
		return Outcome{Result: OutcomeUndecided}, j
	case !others && j.Verdict == Refuses:
		return Outcome{Result: OutcomeRefuses, Answers: j.Answers}, j
	case j.Cause == CauseAfterWrite, j.Verdict == Refuses && !others:
		return Outcome{Result: OutcomeUndecided}, j
	}
	sort.Strings(stopped)
	return Outcome{Result: OutcomeStops, Answers: stopped}, j
}

// AskedRoute is a route that a call may reach, with its settled login check.
type AskedRoute struct {
	// Repository is the member of the project, "" for the same repository.
	Repository string `json:"repository,omitempty"`
	ID         string `json:"id"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	File       string `json:"file"`
	Line       int    `json:"line"`
	// Service is the name of the service that serves it, "" when not known.
	Service string `json:"service,omitempty"`
	State   State  `json:"state"`
	// Check is the check that refuses there.
	Check *Check `json:"check,omitempty"`
	// Confidence is the link's.
	Confidence float64 `json:"confidence"`

	checks []Check
	loop   bool
}

// Found is what is known of the place a call reaches.
type Found struct {
	// Call says that the call's node was found; Whole that each address it
	// may have reaches a route.
	Call, Whole bool
	Routes      []AskedRoute
	// External is the host of a service outside the project.
	External string
}

// Serves makes the entry of a route from its settled result. loop says that
// its own login check leads back to a route being read.
func (r *AskedRoute) Serves(res Result, loop bool) {
	r.State, r.loop, r.checks = res.State, loop, res.Checks
	for i := range res.Checks {
		if r.Check == nil || res.Checks[i].Confidence > r.Check.Confidence {
			c := res.Checks[i]
			r.Check = &c
		}
	}
}

// Name is the route as a sentence names it: "GET /verify of users".
func (r AskedRoute) Name() string {
	s := r.Method + " " + r.Path
	if r.Service != "" {
		return s + " of " + r.Service
	}
	return s + " (" + Where(r.File, r.Line) + ")"
}

// Asked is one question of a route with the routes it reaches, for a reader.
type Asked struct {
	Step Step `json:"step"`
	// Decides is false for a step that refuses a request without a login on
	// its own and asks another service after that.
	Decides bool         `json:"decides"`
	Calls   []AskedCall  `json:"calls"`
	Routes  []AskedRoute `json:"routes"`
	// Text says what is asked and what follows from the answer.
	Text string `json:"text"`
}

// Settle puts what the asked services answer in the place of a route's
// questions. It is the only place that turns a question into a state. A
// result without questions is returned as it is.
func Settle(r Result, look func(AskedCall) Found) (Result, []Asked) {
	if len(r.Asks) == 0 {
		return r, nil
	}
	drop, put := map[int]bool{}, map[int]Reason{}
	checks := slices.Clone(r.Checks)
	var list []Asked
	for i := range r.Asks {
		a := &r.Asks[i]
		var found []Found
		shown := Asked{Step: a.Step, Decides: !a.Refuses, Calls: a.Calls, Routes: []AskedRoute{}}
		for _, c := range a.Calls {
			f := look(c)
			found = append(found, f)
			for _, t := range f.Routes {
				if !has(shown.Routes, func(o AskedRoute) bool { return o.ID == t.ID && o.Repository == t.Repository }) {
					shown.Routes = append(shown.Routes, t)
				}
			}
		}
		var check *Check
		if !a.Refuses {
			var why *Reason
			check, why = a.settle(found, shown.Routes)
			for n, at := range a.Reasons {
				switch {
				case check != nil:
					drop[at] = true
				case why != nil && n == 0:
					put[at] = *why
				case why != nil:
					drop[at] = true
				}
			}
			if check != nil {
				checks = append(checks, *check)
			}
		}
		shown.Text = a.sentence(shown.Routes, check)
		list = append(list, shown)
	}
	var reasons []Reason
	for i, x := range r.Reasons {
		if y, ok := put[i]; ok {
			y.Text = ReasonText(y)
			x = y
		}
		if !drop[i] && !slices.Contains(reasons, x) {
			reasons = append(reasons, x)
		}
	}
	r.Checks, r.Reasons = checks, reasons
	if len(checks) > 0 {
		r.State, r.Opened = Seen, nil
	}
	return r, list
}

// settle decides one question: the check, or the exact reason; neither keeps
// the stored reason.
func (a *Ask) settle(found []Found, routes []AskedRoute) (*Check, *Reason) {
	service, address := "", ""
	for _, r := range routes {
		if service == "" {
			service = r.Service
		}
	}
	if len(a.Calls) > 0 {
		address = a.Calls[0].Address
	}
	who := service
	if who == "" {
		who = address
	}
	why := func(c Cause, detail, when string) (*Check, *Reason) {
		return nil, &Reason{Cause: c, Name: a.Step.Name, Function: a.Step.Function, File: a.Step.File, Line: a.Step.Line, Place: a.Step.Place, Detail: detail, When: when, Asks: who}
	}
	first, second, fails := a.Answers[Answer401], a.Answers[Answer403], a.Answers[AnswerFails]
	external, whole, calls := "", true, true
	for _, f := range found {
		calls = calls && f.Call
		whole = whole && f.Whole
		if external == "" {
			external = f.External
		}
	}
	if len(routes) == 0 && external != "" {
		who = external
	}
	switch {
	case a.Own != "":
		return why(CauseAsksOwn, a.Own, "")
	case a.Unread:
		return why(CauseAsksUnread, "", "")
	case a.Cached:
		return why(CauseAsksCached, "", "")
	case fails.Result == OutcomePasses:
		return why(CauseAsksOpen, "", "")
	case a.Body:
		return why(CauseAsksBody, "", "")
	case first.Result == OutcomeStops && second.Result == OutcomeStops && slices.Equal(first.Answers, []string{"500"}):
		return why(CauseAsksError, "", "")
	case fails.Result != OutcomeStops || first.Result != OutcomeRefuses && second.Result != OutcomeRefuses:
		return nil, nil
	case !calls:
		return why(CauseAsksUnread, "", "")
	case external != "":
		return why(CauseAsksExternal, external, "")
	case !whole || len(routes) == 0:
		return why(CauseAsksUnplaced, address, "")
	}
	out := Check{Step: a.Step, Rule: "LC-29", Confidence: 1}
	lower := func(c float64) {
		if c < out.Confidence {
			out.Confidence = c
		}
	}
	lower(ConfidenceOf(a.Assumptions))
	var rests []Assumption
	for _, r := range routes {
		refuses, any := r.refuses(a)
		if !refuses {
			switch {
			case len(routes) > 1:
				return why(CauseAsksSeveral, strconv.Itoa(len(routes)), "")
			case r.loop:
				return why(CauseAsksLoop, r.Name(), "")
			case any:
				return why(CauseAsksValue, r.Name(), "")
			case r.State == NoneSeen:
				return why(CauseAsksRoute, r.Name(), string(NoneSeen))
			case r.State == Seen && r.statuses() != nil && !has(r.checks, func(c Check) bool { return c.Stops }):
				// The step lets this answer through: the stored reason says
				// which one it refuses for.
				return nil, nil
			case r.State == Seen:
				return why(CauseAsksRoute, r.Name(), string(Seen))
			}
			return why(CauseAsksRoute, r.Name(), "")
		}
		c := r.decides()
		lower(c.Confidence)
		lower(r.Confidence)
		if r.Confidence < 1 {
			rests = append(rests, Assume(AssumesReaches, a.addressOf(found, r)+" reaches "+r.Name()))
		}
		rests = append(rests, c.Assumptions...)
		for _, s := range r.statuses() {
			for _, x := range a.Answers[s].Answers {
				if !slices.Contains(out.Answers, x) {
					out.Answers = append(out.Answers, x)
				}
			}
		}
	}
	for _, s := range append(rests, a.Assumptions...) {
		if !slices.Contains(out.Assumptions, s) {
			out.Assumptions = append(out.Assumptions, s)
		}
	}
	sort.Strings(out.Answers)
	if a.Throws {
		out.Stops, out.refusing, out.Answers = true, out.Answers, nil
	}
	return &out, nil
}

// addressOf is the address of the call that reaches r.
func (a *Ask) addressOf(found []Found, r AskedRoute) string {
	for i, f := range found {
		if has(f.Routes, func(o AskedRoute) bool { return o.ID == r.ID && o.Repository == r.Repository }) {
			if a.Calls[i].Address != "" {
				return a.Calls[i].Address
			}
			return "the call at " + Where(a.Calls[i].File, a.Calls[i].Line)
		}
	}
	return ""
}

// statuses are the answers of a route's checks to a request without a login;
// nil when one is not 401 or 403.
func (r AskedRoute) statuses() []string {
	var out []string
	for _, c := range r.checks {
		answers := append(slices.Clone(c.Answers), c.refusing...)
		if len(answers) == 0 {
			return nil
		}
		for _, s := range answers {
			for _, x := range strings.Split(s, " or ") {
				if x != Answer401 && x != Answer403 {
					return nil
				}
				if !slices.Contains(out, x) {
					out = append(out, x)
				}
			}
		}
	}
	return out
}

// Refuses reports a route that answers 401 or 403 to every request without a
// login.
func (r AskedRoute) Refuses() bool {
	return r.State == Seen && !r.loop && len(r.statuses()) > 0 && r.Check != nil && !has(r.checks, func(c Check) bool { return c.Stops })
}

// decides is the surest check of the route that tests the value of a login. A
// client may send a text for one that is not there ("Bearer None", the
// "undefined" of fetch, an empty header), which a check that only looks
// whether something is there lets through.
func (r AskedRoute) decides() *Check {
	var out *Check
	for i := range r.checks {
		if c := &r.checks[i]; !c.AnyValue && (out == nil || c.Confidence > out.Confidence) {
			out = c
		}
	}
	return out
}

// refuses reports that the route refuses the question of a request without a
// login, and that the step then refuses the request. any says that only the
// test of a value is missing.
func (r AskedRoute) refuses(a *Ask) (refuses, any bool) {
	statuses := r.statuses()
	if r.State != Seen || r.loop || len(statuses) == 0 {
		return false, false
	}
	if !a.Throws && has(r.checks, func(c Check) bool { return c.Stops }) {
		// It gets a request without the header and answers 500 to it.
		return false, false
	}
	if r.decides() == nil {
		return false, true
	}
	for _, s := range statuses {
		if a.Answers[s].Result != OutcomeRefuses {
			return false, false
		}
	}
	return true, false
}

// sentence says what a step asks, what the asked route does, and what
// follows when it refuses.
func (a *Ask) sentence(routes []AskedRoute, check *Check) string {
	if len(a.Calls) == 0 {
		return ""
	}
	target := a.Calls[0].Address
	if target == "" {
		target = "another service"
	}
	if len(routes) > 0 {
		var names []string
		for _, r := range routes {
			names = append(names, r.Name())
		}
		target = strings.Join(names, " or ")
	}
	out := a.Step.Name
	if a.Refuses {
		out += " refuses a request without a login, then"
	}
	out += " asks " + target + " (" + Where(a.Calls[0].File, a.Calls[0].Line) + ")"
	if check != nil {
		out += " and answers " + strings.Join(append(slices.Clone(check.Answers), check.refusing...), " or ") + " when that refuses"
	}
	out += "."
	if len(routes) != 1 {
		return out
	}
	r := routes[0]
	switch {
	case r.State == Seen && r.Check != nil:
		return out + fmt.Sprintf(" %s %s refuses a request without a login at %s.", r.Method, r.Path, Where(r.Check.File, r.Check.Line))
	case r.State == NoneSeen:
		return out + fmt.Sprintf(" Graphvein saw no login check in %s %s.", r.Method, r.Path)
	}
	return out + fmt.Sprintf(" Whether %s %s refuses a request without a login is not known.", r.Method, r.Path)
}
