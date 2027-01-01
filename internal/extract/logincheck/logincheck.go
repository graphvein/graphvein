// Package logincheck is the shared model of a route's login check: the
// code that runs before the route does its work and refuses a request
// without valid credentials.
//
// Every framework's extractor describes the way of a request from the
// server to the end of the handler as a Way: what runs, in order, which of
// it is a check, which only reads a login, and what could not be read. The
// package alone decides the state from that (Way.Result), so "none seen"
// means the same for every framework. The rules are the LC rows of
// docs/contract/claims/login-checks.md; Rows in contract.go lists them in
// the same order and a test keeps the two 1:1.
//
// A state says what the code shows. It is never a judgement about the
// route: roles, ownership and open routes are listed beside it as written.
package logincheck

import (
	"cmp"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/entry"
)

// AttributeKey is the route node attribute that holds a Result. A route
// without it is not known (CauseFramework).
const AttributeKey = "login_check"

// ModelVersion is the version of the attribute's own format. A reader
// refuses any other version instead of guessing at its meaning.
const ModelVersion = 1

// State is what is known about a route's login check.
type State string

const (
	// Seen: a check holds on every way to the handler.
	Seen State = "seen"
	// NoneSeen: the whole way was read and nothing on it is a check.
	NoneSeen State = "none_seen"
	// NotKnown: no check holds and something on the way was not read or
	// not decided. The reasons say what.
	NotKnown State = "not_known"
	// Declared: the user marked a function on the way as a login check
	// (LC-23). Never stored in the index: it is applied when a request
	// reads the route.
	Declared State = "declared"
)

// States lists every state in the order of the counts.
var States = []State{Seen, Declared, NoneSeen, NotKnown}

// Place is where a step runs, seen from the route.
type Place string

const (
	PlaceServer     Place = "server"     // wrapped around the whole application
	PlaceApp        Place = "app"        // registered on the application
	PlaceRouter     Place = "router"     // registered on a router, group or mount
	PlaceRoute      Place = "route"      // written in the route's registration
	PlaceDependency Place = "dependency" // a dependency, extractor or parameter of the handler
	PlaceHandler    Place = "handler"    // called in the handler
	PlaceAnnotation Place = "annotation" // a decorator or annotation of the handler or its class
	PlaceRules      Place = "rules"      // a rule of a security configuration
	PlaceFile       Place = "file"       // a middleware file of the framework
	PlaceSpec       Place = "spec"       // a committed API description that a validator applies
)

// Places lists every place.
var Places = []Place{PlaceServer, PlaceApp, PlaceRouter, PlaceRoute, PlaceDependency, PlaceHandler, PlaceAnnotation, PlaceRules, PlaceFile, PlaceSpec}

// Step is one thing that runs before or in the handler, in order. Name is
// how the code writes it at File and Line, the place that makes it run.
// Function is the identity of the repository function it names, empty when
// that is not known; DefinedFile and DefinedLine are where it is declared.
type Step struct {
	Name        string `json:"name"`
	File        string `json:"file"`
	Line        int    `json:"line"`
	Place       Place  `json:"place"`
	Function    string `json:"function,omitempty"`
	DefinedFile string `json:"defined_file,omitempty"`
	DefinedLine int    `json:"defined_line,omitempty"`
}

// Condition is a further condition as the code writes it, such as a role.
// No state hangs on it.
type Condition struct {
	Text string `json:"text"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// Assumption is what a check rests on that Graphvein could not check.
type Assumption struct {
	// ID is the row of the assumption (LC-V1).
	ID string `json:"id"`
	// Text is the assumption with its values filled in (AssumptionText).
	Text string `json:"text"`
}

// Check is a step that refuses a request without valid credentials.
type Check struct {
	Step
	// Rule is the row that reads the form.
	Rule string `json:"rule"`
	// Answers is what a request without a login gets: a status ("401") or
	// a redirect ("redirect to /login"). Empty when the code does not show
	// it.
	Answers []string `json:"answers,omitempty"`
	// Further are the further checks beside it, such as a role.
	Further []Condition `json:"further_checks,omitempty"`
	// Assumptions are empty for a check the code proves.
	Assumptions []Assumption `json:"assumptions,omitempty"`
	// Confidence is 1 for a proven check, ConfidenceOf for one that rests on
	// assumptions.
	Confidence float64 `json:"confidence"`
	// AnyValue: no test of the login's value was seen, only one that a value
	// is there. It counts for a service that asks this route (LC-29).
	AnyValue bool `json:"any_value,omitempty"`
	// Stops: a request that lacks the header ends in an error of the program
	// (500), because the client that asks for it throws. Answers is empty
	// then; refusing are the answers to an empty or wrong login.
	Stops bool `json:"stops,omitempty"`
	// StandsFor and AlsoAsksFor tell several checks of a route apart (LC-46):
	// "all routes under /api/v1/request" and "Permission.MANAGE_REQUESTS".
	// They are not stored: package access writes them.
	StandsFor   string `json:"stands_for,omitempty"`
	AlsoAsksFor string `json:"also_asks_for,omitempty"`
	refusing    []string
}

// UnjudgedConfidence is the confidence of a check that rests on an
// assumption confirmed for fewer than five things.
const UnjudgedConfidence = 0.3

// judged counts, for each assumption, the different things it named in the
// claims that were checked against their repository, all of them right: every
// assumption is about one named method, setting or variable, and many checks
// can rest on the same one (docs/contract/claims/login-checks.md, "Judged
// claims").
var judged = map[string]int{AssumesMethod: 3, AssumesFilter: 4, AssumesSetting: 2, AssumesEmpty: 2, AssumesValue: 1, AssumesGlobal: 1}

// ConfidenceOf is the confidence of what rests on assumptions: the lowest of
// theirs, each by its own count alone (entry.InferredFamily.Band).
func ConfidenceOf(list []Assumption) float64 {
	out := 1.0
	for _, a := range list {
		c, ok := entry.InferredFamily{Family: "login_check", Set: a.ID, Adjudicated: judged[a.ID]}.Confidence()
		if !ok {
			c = UnjudgedConfidence
		}
		out = min(out, c)
	}
	return out
}

// Reason is one cause for which a route's login check is not known. Name
// and Function say what is meant, File and Line where it stands.
type Reason struct {
	Cause    Cause  `json:"cause"`
	Name     string `json:"name,omitempty"`
	Function string `json:"function,omitempty"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Place    Place  `json:"place,omitempty"`
	// Detail is the cause's own value, such as the text of a condition.
	Detail string `json:"detail,omitempty"`
	// When is what makes the step refuse, as part of the sentence.
	When string `json:"when,omitempty"`
	// Asks is the service a step asks, for the causes asks_*.
	Asks string `json:"asks,omitempty"`
	// Text is the cause as one sentence. It is not stored: Read writes it.
	Text string `json:"text,omitempty"`
}

// Opening is the place that opens a route on purpose (permitAll, @Public).
type Opening struct {
	Text string `json:"text"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// Switched is a step whose login check an argument turns off, such as
// parseRequest(request, { skipAuth: true }).
type Switched struct {
	Step
	// Detail is the argument as written.
	Detail string `json:"detail"`
}

// Result is the stored verdict of one route.
type Result struct {
	Version int   `json:"version"`
	State   State `json:"state"`
	// Checks hold on every way to the handler, in the order they run.
	Checks []Check `json:"checks,omitempty"`
	// SeveralWays: the ways to the route have different checks, so a request
	// does not pass all of them.
	SeveralWays bool `json:"several_ways,omitempty"`
	// Reasons are why the state is not known; with a check they are the
	// parts beside it that were not read.
	Reasons []Reason `json:"reasons,omitempty"`
	// Reads are steps that read a login and let a request without one
	// through (LC-21).
	Reads []Step `json:"reads,omitempty"`
	// Off are steps whose login check an argument turns off (LC-4).
	Off []Switched `json:"off,omitempty"`
	// Opened is set when the code opens the route on purpose.
	Opened *Opening `json:"opened,omitempty"`
	// Outside is the package of a handler whose code is not in the repository
	// and that is known to ask for no login, or OutsideFiles.
	Outside string `json:"outside,omitempty"`
	// Steps is all that runs before or in the handler, for marking one of
	// it as a login check (LC-23).
	Steps []Step `json:"steps,omitempty"`
	// Asks are the steps that hand the login to another service (LC-29).
	// Settle takes them out when a route is read.
	Asks []Ask `json:"asks,omitempty"`
}

// Way collects one way of a request to a route's handler, in the order the
// code runs. The zero value is a way of which nothing was read, so a form
// nobody reports can never become "none seen".
type Way struct {
	result Result
	read   bool
}

// AddStep records something that runs and is neither a check nor unread,
// such as a logger. A step that several ways through a function run stands
// once, where the request first meets it.
func (w *Way) AddStep(s Step) {
	if !slices.Contains(w.result.Steps, s) {
		w.result.Steps = append(w.result.Steps, s)
	}
}

// AddCheck records a check. Its step joins the way.
func (w *Way) AddCheck(c Check) {
	if c.Confidence == 0 {
		c.Confidence = ConfidenceOf(c.Assumptions)
	}
	if len(c.Further) == 0 && c.Place != PlaceRules && c.Place != PlaceAnnotation && NamesRight(c.Name) {
		c.Further = []Condition{{Text: c.Name, File: c.File, Line: c.Line}}
	}
	w.AddStep(c.Step)
	w.result.Checks = append(w.result.Checks, c)
}

// Checked reports a check on the way so far: no request without a login gets
// past it.
func (w *Way) Checked() bool { return len(w.result.Checks) > 0 }

// AddFurther records what a later step asks for beside the last check.
func (w *Way) AddFurther(c Condition) {
	last := &w.result.Checks[len(w.result.Checks)-1]
	last.Further = append(last.Further, c)
}

// AddRead records a step that reads a login and lets a request without one
// through (LC-21).
func (w *Way) AddRead(s Step) {
	w.AddStep(s)
	w.result.Reads = append(w.result.Reads, s)
}

// AddOff records a step whose login check the argument detail turns off
// (LC-4).
func (w *Way) AddOff(s Step, detail string) {
	w.AddStep(s)
	w.result.Off = append(w.result.Off, Switched{Step: s, Detail: detail})
}

// AddReason records something on the way that was not read or not decided
// (LC-20). s is the step it concerns; a step without a name is not listed
// among the steps.
func (w *Way) AddReason(cause Cause, s Step, detail string) {
	w.reason(s, Reason{Cause: cause, Detail: detail})
}

func (w *Way) reason(s Step, r Reason) {
	if s.Name != "" {
		w.AddStep(s)
	}
	r.Name, r.Function, r.File, r.Line, r.Place = s.Name, s.Function, s.File, s.Line, s.Place
	for _, old := range w.result.Reasons {
		if old == r {
			return
		}
	}
	w.result.Reasons = append(w.result.Reasons, r)
}

// AddUndecided records a step that its run did not decide, with the cause and
// the values the verdict gives.
func (w *Way) AddUndecided(s Step, j Judged) {
	from := len(w.result.Reasons)
	w.reason(s, Reason{Cause: j.Cause, Detail: j.Detail, When: j.When})
	if n := len(w.result.Reasons); j.Asks != nil && n > from {
		a := *j.Asks
		a.Step, a.Reasons = s, nil
		for i := from; i < n; i++ {
			a.Reasons = append(a.Reasons, i)
		}
		w.result.Asks = append(w.result.Asks, a)
	}
}

// AddJudged records the check that a step's verdict makes it, and whom it
// asks beside that.
func (w *Way) AddJudged(s Step, rule string, j Judged) {
	w.AddCheck(Check{Step: s, Rule: rule, Answers: j.Answers, Assumptions: j.Assumptions(), AnyValue: j.AnyValue})
	if j.Asks != nil {
		a := *j.Asks
		a.Step = s
		w.result.Asks = append(w.result.Asks, a)
	}
}

// Open records that the code opens the route on purpose. It does not end
// the way: a check elsewhere still counts.
func (w *Way) Open(o Opening) { w.result.Opened = &o }

// ReadToEnd states that every step from the server to the end of the
// handler was reported to the way. Without it the state is never "none
// seen".
func (w *Way) ReadToEnd() { w.read = true }

// OutsideFiles stands for a handler of a library that serves files.
const OutsideFiles = "files"

// ReadToPackage is ReadToEnd for a handler whose code is not in the
// repository: pkg is its package, or OutsideFiles.
func (w *Way) ReadToPackage(pkg string) { w.read, w.result.Outside = true, pkg }

// Result decides the state (section "States" of the contract): a check
// that holds wins, then anything unread, then none seen.
func (w *Way) Result() Result {
	r := w.result
	r.Version = ModelVersion
	switch {
	case len(r.Checks) > 0:
		r.State = Seen
	case len(r.Reasons) > 0:
		r.State = NotKnown
	case !w.read:
		r.State = NotKnown
		r.Reasons = []Reason{{Cause: CauseUnread}}
	default:
		r.State = NoneSeen
	}
	if r.State != NoneSeen {
		r.Outside = ""
	}
	if r.State == Seen {
		// An opening beside a check that holds states nothing.
		r.Opened = nil
	}
	return r
}

// Join is the verdict of a route that several ways lead to. A check counts
// when every way has one; the checks listed are those of the first way and
// what the others add.
func Join(ways ...Result) Result {
	if len(ways) == 0 {
		return (&Way{}).Result()
	}
	if len(ways) == 1 {
		return ways[0]
	}
	out := Result{Version: ModelVersion}
	seen, none := 0, 0
	for _, w := range ways {
		switch w.State {
		case Seen:
			seen++
		case NoneSeen:
			none++
		}
		if out.Opened == nil {
			out.Opened = w.Opened
		}
		for _, c := range w.Checks {
			if !has(out.Checks, func(o Check) bool { return o.Step == c.Step }) {
				out.Checks = append(out.Checks, c)
			}
		}
		for _, r := range w.Reasons {
			if !has(out.Reasons, func(o Reason) bool { return o == r }) {
				out.Reasons = append(out.Reasons, r)
			}
		}
		for _, s := range w.Reads {
			if !has(out.Reads, func(o Step) bool { return o == s }) {
				out.Reads = append(out.Reads, s)
			}
		}
		for _, s := range w.Off {
			if !has(out.Off, func(o Switched) bool { return o == s }) {
				out.Off = append(out.Off, s)
			}
		}
		for _, s := range w.Steps {
			if !has(out.Steps, func(o Step) bool { return o == s }) {
				out.Steps = append(out.Steps, s)
			}
		}
	}
	switch {
	case seen == len(ways):
		out.State = Seen
	case none == len(ways):
		out.State = NoneSeen
		if out.Outside = ways[0].Outside; has(ways, func(w Result) bool { return w.Outside != out.Outside }) {
			out.Outside = ""
		}
	default:
		out.State = NotKnown
		// A check on some ways only is no check of the route.
		for _, c := range out.Checks {
			out.Reasons = append(out.Reasons, Reason{Cause: CauseSomeWays, Name: c.Name, Function: c.Function, File: c.File, Line: c.Line, Place: c.Place})
		}
		out.Checks = nil
	}
	if out.State == Seen {
		out.Opened = nil
		out.SeveralWays = has(ways, func(w Result) bool { return w.SeveralWays || len(w.Checks) != len(out.Checks) })
	}
	out.Asks = sameAsks(ways, out.Reasons)
	return out
}

// sameAsks are the questions that every way asks alike, with their reasons'
// places in the joined list. Another question decides some ways only.
func sameAsks(ways []Result, reasons []Reason) []Ask {
	var out []Ask
next:
	for _, a := range ways[0].Asks {
		for _, w := range ways[1:] {
			same := func(b Ask) bool {
				x, y := a, b
				x.Reasons, y.Reasons = nil, nil
				return reflect.DeepEqual(x, y)
			}
			if !has(w.Asks, same) {
				continue next
			}
		}
		var at []int
		for _, i := range a.Reasons {
			if n := slices.Index(reasons, ways[0].Reasons[i]); n >= 0 {
				at = append(at, n)
			}
		}
		a.Reasons = at
		out = append(out, a)
	}
	return out
}

func has[T any](list []T, same func(T) bool) bool {
	for _, v := range list {
		if same(v) {
			return true
		}
	}
	return false
}

// Store writes the result into a route's attributes, without the sentences
// Read writes again.
func Store(attrs map[string]any, r Result) {
	r.Reasons = append([]Reason(nil), r.Reasons...)
	for i := range r.Reasons {
		r.Reasons[i].Text = ""
	}
	attrs[AttributeKey] = r
}

// Read returns the stored result of a route, with every reason's sentence.
// framework names the route's framework in the reason of a route without a
// result.
func Read(attrs map[string]any, framework string) (Result, error) {
	v, ok := attrs[AttributeKey]
	if !ok {
		return withTexts(Result{Version: ModelVersion, State: NotKnown, Reasons: []Reason{{Cause: CauseFramework, Detail: framework}}}), nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return Result{}, fmt.Errorf("reading the login check: %w", err)
	}
	var r Result
	if err := json.Unmarshal(data, &r); err != nil {
		return Result{}, fmt.Errorf("reading the login check: %w", err)
	}
	if r.Version != ModelVersion {
		return Result{}, fmt.Errorf("reading the login check: version %d is not %d", r.Version, ModelVersion)
	}
	return withTexts(r), nil
}

func withTexts(r Result) Result {
	// What can check a login decides, so it stands before a step whose name
	// says that it does something else.
	slices.SortStableFunc(r.Reasons, func(a, b Reason) int {
		return cmp.Compare(a.Rank(), b.Rank())
	})
	for i := range r.Reasons {
		r.Reasons[i].Text = ReasonText(r.Reasons[i])
	}
	return r
}

// Redirect is the answer of a check that sends the visitor to a page.
func Redirect(to string) string {
	if to = strings.TrimSpace(to); to == "" {
		return "redirect"
	}
	return "redirect to " + to
}

// ByPathKey holds the results of a route or procedure that is reached by
// several paths with different results; AttributeKey then holds what is known of
// all of them together.
const ByPathKey = "login_check_by_path"

// PathResult is the result of one path (row LC-53).
type PathResult struct {
	Path  string `json:"path"`
	Check Result `json:"check"`
}

// StoreByPath stores the results of the paths, unless they are all the same.
func StoreByPath(attrs map[string]any, list []PathResult) {
	written := map[string]bool{}
	var out []map[string]any
	for _, p := range list {
		one := map[string]any{}
		Store(one, p.Check)
		data, _ := json.Marshal(one[AttributeKey])
		written[string(data)] = true
		out = append(out, map[string]any{"path": p.Path, "check": one[AttributeKey]})
	}
	if len(written) > 1 {
		attrs[ByPathKey] = out
	}
}

// ByPath are the stored results of the paths, as attributes that Read takes;
// nil when every path has the same.
func ByPath(attrs map[string]any) (map[string]map[string]any, error) {
	v, ok := attrs[ByPathKey]
	if !ok {
		return nil, nil
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("reading the login checks by path: %w", err)
	}
	var list []PathResult
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("reading the login checks by path: %w", err)
	}
	out := map[string]map[string]any{}
	for _, p := range list {
		out[p.Path] = map[string]any{AttributeKey: p.Check}
	}
	return out, nil
}
