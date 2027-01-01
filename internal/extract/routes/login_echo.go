package routes

import (
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Login checks of echo routes (row LC-27 of
// docs/contract/claims/login-checks.md), as echo v4.12.0 runs them (echo.go
// and group.go): middleware of Echo.Use runs for every route, whenever it is
// registered; a group hands the middleware it holds at that moment to a route
// or to a group made from it; then the route's own arguments run, in order.

const goThingEcho = logincheck.ThingRequest + ".echo"

// goEchoMW holds the middleware of echo objects.
type goEchoMW struct {
	uses []goUse
	// args are a group's own middleware arguments.
	args map[string][]goMW
}

func (l *goLinker) recordEchoUse(at goAt, e *facts.GoExpr, recv goValue) {
	span := l.callSpan(at, e)
	if l.seenOnce("echo use " + at.rec.file + goSpanKey(span)) {
		return
	}
	l.echoMW.uses = append(l.echoMW.uses, goUse{objects: append([]string(nil), recv.objects...), mw: echoArguments(at, e, 0, span), at: at, span: span})
}

func (l *goLinker) recordEchoGroup(id string, at goAt, e *facts.GoExpr) {
	if l.echoMW.args == nil {
		l.echoMW.args = map[string][]goMW{}
	}
	if _, done := l.echoMW.args[id]; !done {
		l.echoMW.args[id] = echoArguments(at, e, 1, l.callSpan(at, e))
	}
}

func goSpanKey(s contract.Span) string {
	return strings.Join([]string{"", strconv.Itoa(s.StartLine), strconv.Itoa(s.StartColumn), strconv.Itoa(s.EndLine), strconv.Itoa(s.EndColumn)}, ":")
}

func echoArguments(at goAt, e *facts.GoExpr, from int, span contract.Span) []goMW {
	var out []goMW
	for i := from; i < len(e.Args); i++ {
		out = append(out, goMW{expr: &e.Args[i], text: goArgText(e.Args[i]), file: at.rec.file, span: span, at: at})
	}
	return out
}

// echoStep is one middleware of a way, or why it may not run.
type echoStep struct {
	mw    goMW
	cause logincheck.Cause
}

// maxEchoWays bounds the ways to one route.
const maxEchoWays = 16

// echoWays are the ways from the echo instance to what is registered on obj
// at p, with the middleware of each in the order it runs.
func (l *goLinker) echoWays(obj string, p goPoint, depth int) [][]echoStep {
	o := l.objects[obj]
	broken := [][]echoStep{{{cause: logincheck.CauseMount}}}
	if o == nil || depth > 12 {
		return broken
	}
	root := o.kind != "echoGroup" && o.kind != "param"
	var own []echoStep
	for _, m := range l.echoMW.args[obj] {
		own = append(own, echoStep{mw: m})
	}
	for _, u := range l.echoMW.uses {
		if !goHas(u.objects, obj) {
			continue
		}
		cause := logincheck.Cause("")
		switch at := placeBefore(u.at.rec, u.span, p); {
		case len(u.objects) > 1:
			cause = logincheck.CauseSomeWays
		case conditional(u.at) || jumps(u.at.rec) || returnsBefore(u.at.rec, u.span):
			cause = logincheck.CauseCondition
		case at == "unknown" || o.kind == "param" && at != "before":
			// Another function: whether it is called, and when, is not read.
			// On a parameter the caller may hand over the instance itself.
			cause = logincheck.CauseOrder
		case at == "after" && !root:
			continue
		}
		for _, m := range u.mw {
			own = append(own, echoStep{mw: m, cause: cause})
		}
	}
	// A function that got the router before may have registered on it.
	for _, b := range l.bindings {
		if b.object != obj || b.at.rec == nil || o.kind != "param" && !root && placeBefore(b.at.rec, b.span, p) == "after" {
			continue
		}
		for _, u := range l.echoMW.uses {
			if goHas(u.objects, b.param) && (p.rec == nil || u.at.rec != p.rec) {
				for _, m := range u.mw {
					own = append(own, echoStep{mw: m, cause: logincheck.CauseOrder})
				}
			}
		}
	}
	if root {
		return [][]echoStep{own}
	}
	var out [][]echoStep
	add := func(parent string, at goPoint) {
		for _, w := range l.echoWays(parent, at, depth+1) {
			out = append(out, append(append([]echoStep(nil), w...), own...))
		}
	}
	if o.kind == "echoGroup" {
		if o.at.rec == nil {
			return broken
		}
		add(o.parent, goPoint{rec: o.at.rec, span: l.callSpan(o.at, o.expr)})
	} else {
		for _, b := range l.bindings {
			if b.param == obj && b.at.rec != nil {
				add(b.object, goPoint{rec: b.at.rec, span: b.span})
			}
		}
	}
	if len(out) == 0 || len(out) > maxEchoWays {
		return broken
	}
	return out
}

// returnsBefore reports a return that may end the body before span.
func returnsBefore(rec *goRecord, span contract.Span) bool {
	if rec == nil || rec.fn == nil {
		return true
	}
	for _, r := range rec.fn.Returns {
		if goStart(span).after(r.Span) {
			return true
		}
	}
	return false
}

// echoWay decides the login check of an echo route.
func (l *goLinker) echoWay(g *goGraph, reg *goRegistration, paths int) logincheck.Result {
	at := goAt{reg.record, reg.call.Block, goStart(reg.call.Span)}
	first := 2
	if n := reg.call.Call.Callee.Name; n == "Add" || n == "Match" {
		first = 3
	}
	var ways [][]echoStep
	for _, obj := range l.realObjects(reg.objects) {
		ways = append(ways, l.echoWays(obj, goPoint{rec: reg.record, span: reg.call.Span}, 0)...)
	}
	if len(ways) == 0 || len(ways) > maxEchoWays {
		ways = [][]echoStep{{{cause: logincheck.CauseMount}}}
	}
	var results []logincheck.Result
	for _, steps := range ways {
		h := &loginHost{l: l}
		if goHTTPMethods[reg.method] {
			h.method = reg.method
		}
		way := &logincheck.Way{}
		state := map[string]logincheck.Value{}
		unread := false
		if paths == 0 {
			way.AddReason(logincheck.CauseMount, logincheck.Step{}, "")
			unread = true
		}
		for _, id := range reg.objects {
			for _, s := range g.starts[id] {
				for _, w := range s.wrappers {
					way.AddReason(logincheck.CauseFunction, logincheck.Step{Name: w, File: s.file, Place: logincheck.PlaceServer}, "")
					unread = true
				}
			}
		}
		for _, m := range echoArguments(at, &reg.call.Call, first, reg.call.Span) {
			steps = append(steps[:len(steps):len(steps)], echoStep{mw: m})
		}
		for _, s := range steps {
			if s.cause == logincheck.CauseMount {
				way.AddReason(s.cause, logincheck.Step{}, "")
				unread = true
				continue
			}
			step := logincheck.Step{Name: goMiddlewareLabel(s.mw), File: s.mw.file, Line: s.mw.span.StartLine, Place: logincheck.PlaceRouter}
			if s.mw.span == reg.call.Span && s.mw.file == reg.file {
				step.Place = logincheck.PlaceRoute
			}
			ls := goLoginStep{step: step, at: s.mw.at, expr: s.mw.expr}
			if s.cause != "" {
				try := &logincheck.Way{}
				h.middleware(try, ls, s.mw, map[string]logincheck.Value{}, false)
				try.ReadToEnd()
				if r := try.Result(); r.State == logincheck.NoneSeen && len(r.Reads) == 0 {
					// It asks for no login whenever it runs.
					continue
				}
				way.AddReason(s.cause, step, "")
				unread = true
				continue
			}
			unread = h.middleware(way, ls, s.mw, state, unread) || unread
		}
		h.handler(way, reg, at, state, unread)
		results = append(results, way.Result())
	}
	return logincheck.Join(results...)
}

// echoEnds turns what an echo function returns into answers: an error is
// answered by the error handler with the status it carries; which status an
// error without one gets is not read.
func echoEnds(ends []logincheck.End) []logincheck.End {
	logincheck.AnswerRead(ends, true)
	for i := range ends {
		e := &ends[i]
		if e.Kind != logincheck.EndReturn || e.Status != "" || e.Value.K != logincheck.Failure {
			continue
		}
		e.Kind, e.Status = logincheck.EndRefuse, e.Value.S
		if e.Status == "" {
			e.Status = logincheck.StatusUnknown
		}
	}
	return ends
}

var goEchoErrors = map[string]string{"ErrUnauthorized": "401", "ErrForbidden": "403", "ErrNotFound": "404", "ErrMethodNotAllowed": "405", "ErrBadRequest": "400", "ErrTooManyRequests": "429", "ErrInternalServerError": "500", "ErrServiceUnavailable": "503"}

// echoCall is a method of echo.Context.
func (h *loginHost) echoCall(c *logincheck.Call) (logincheck.Effect, bool) {
	name := ""
	if len(c.Args) > 0 && c.Args[0].K == logincheck.Text {
		name = c.Args[0].S
	}
	send := func(status string) (logincheck.Effect, bool) {
		return logincheck.Effect{Send: status, Value: missing(false)}, true
	}
	switch c.Name {
	case "Request":
		return does(thing(logincheck.ThingRequest))
	case "Response":
		return does(thing(goThingWriter))
	case "JSON", "JSONPretty", "JSONBlob", "JSONP", "JSONPBlob", "XML", "XMLPretty", "XMLBlob", "HTML", "HTMLBlob", "String", "Blob", "Stream", "NoContent", "Render":
		return send(goWriteStatus(c.Args, 0))
	case "File", "Attachment", "Inline":
		return send("200")
	case "Redirect":
		return send(goSends(c, 1))
	case "Error":
		return send(logincheck.StatusUnknown)
	case "Cookie":
		return does(several(missing(true), failure(true)))
	case "QueryParam", "FormValue":
		return does(logincheck.Query(name))
	case "Get":
		if v, ok := goStored(c); ok {
			return does(v)
		}
	case "Set":
		if name == "" && len(c.Expr.A) > 0 {
			name = c.Expr.A[0].Dotted()
		}
		v := logincheck.Value{}
		if len(c.Args) > 1 {
			v = c.Args[1]
		}
		v.Cred = v.Cred || logincheck.UserName(name)
		return logincheck.Effect{Set: map[string]logincheck.Value{name: v}}, true
	}
	return does(logincheck.Value{})
}
