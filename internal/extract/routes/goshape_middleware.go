package routes

import (
	"context"
	"fmt"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Middleware before a gin or chi route (ADR 0119, row SH-G39 of
// docs/contract/claims/route-shape-go.md): a middleware of the route
// attributes middleware and group_middleware (row SH-S18: proven to run
// before the handler) that is one repository function is read like a
// handler, and its names and responses are added to the route.

// goMethodCondition is the condition of every response a Go middleware
// sends: the payload keeps calls, not the tests around them.
const goMethodCondition = "a test of the request's method or path around it is not read"

// middlewareRef is the function a middleware expression names when that
// function itself takes the request: a function, a method value, or the
// one literal written in the call. nil otherwise: the payload does not
// keep which literal a function returns.
func (l *goLinker) middlewareRef(m goMW) *goShapeRef {
	if m.expr == nil || m.at.rec == nil {
		return nil
	}
	var ref *goShapeRef
	switch m.expr.Kind {
	case facts.GoFuncLit:
		ref = l.literalIn(m.file, m.span)
	case facts.GoIdentifier, facts.GoSelector:
		ref = l.refOfNode(l.handlerName(m.at, m.expr))
	}
	if ref == nil || !goCarries(ref) {
		return nil
	}
	return ref
}

func goCarries(ref *goShapeRef) bool {
	for _, p := range ref.fn.Params {
		if p.Carrier != "" && p.Name != "" && p.Name != "_" {
			return true
		}
	}
	return false
}

// goMiddlewareReading reads one middleware function once.
func (l *goLinker) goMiddlewareReading(ref *goShapeRef) *routeshape.Shape {
	key := goShapeKey(ref.file, ref.fn.Line, fmt.Sprintf("%s@%d", ref.name, ref.fn.Column))
	if s, ok := l.mwShapes[key]; ok {
		return s
	}
	if l.mwShapes == nil {
		l.mwShapes = map[string]*routeshape.Shape{}
	}
	s := l.shapeOf(&goRegistration{file: ref.file}, ref)
	l.mwShapes[key] = s
	return s
}

// addMiddleware adds the names and responses of the route's middleware to
// its shape (row SH-G39).
func (l *goLinker) addMiddleware(reg *goRegistration, s *routeshape.Shape) {
	rm := l.groupMW.byRoute[reg.identity]
	list := append(append([]goMW{}, rm.group...), rm.route...)
	added := map[string]bool{}
	for _, m := range list {
		ref := l.middlewareRef(m)
		if ref == nil {
			continue
		}
		read := l.goMiddlewareReading(ref)
		if read == nil {
			continue
		}
		step := routeshape.Step{File: m.file, Line: m.span.StartLine, Function: goMiddlewareLabel(m)}
		if key := fmt.Sprint(step); added[key] {
			continue
		} else {
			added[key] = true
		}
		prov := func(p routeshape.Provenance, condition string) routeshape.Provenance {
			goShapeTagRow("SH-G39")
			return routeshape.Provenance{Kind: routeshape.ReadInMiddleware, Rule: "SH-G39", File: p.File, Line: p.Line, Chain: append([]routeshape.Step{step}, p.Chain...), Confidence: 1, Condition: condition}
		}
		for _, sec := range []struct {
			header   bool
			from, to *routeshape.ParamSection
		}{{false, &read.Query, &s.Query}, {true, &read.Header, &s.Header}, {false, &read.Cookie, &s.Cookie}} {
			for _, p := range sec.from.Items {
				if p.Provenance.Kind == routeshape.ReadInHandler {
					addMiddlewareName(sec.to, sec.header, p.Name, prov(p.Provenance, ""))
				}
			}
		}
		for _, c := range read.Body.Items {
			if c.Provenance.Kind == routeshape.ReadInHandler {
				c.Provenance = prov(c.Provenance, "")
				s.Body.Items = append(s.Body.Items, c)
			}
		}
		for _, r := range read.Responses.Items {
			if r.Provenance.Kind == routeshape.ReadInHandler || r.Provenance.Kind == routeshape.Returned {
				// A body's type is the middleware's own model: only that
				// it answers is stated here.
				r.Schema, r.Provenance = nil, prov(r.Provenance, goMethodCondition)
				s.Responses.Items = append(s.Responses.Items, r)
			}
		}
	}
	if len(added) == 0 {
		return
	}
	dedupeMiddlewareResponses(s)
	for _, sec := range []*routeshape.Section{&s.Path.Section, &s.Query.Section, &s.Header.Section, &s.Cookie.Section, &s.Body.Section, &s.Responses.Section} {
		if rest, ok := strings.CutPrefix(sec.Reason, goBaseReason); ok {
			sec.Reason = strings.Replace(goMiddlewareReason+rest, " parameter read", " parameter read in the handler", 1)
		}
	}
}

func addMiddlewareName(sec *routeshape.ParamSection, header bool, name string, p routeshape.Provenance) {
	for _, it := range sec.Items {
		if it.Provenance.Kind == p.Kind && (it.Name == name || header && strings.EqualFold(it.Name, name)) {
			return
		}
	}
	sec.Items = append(sec.Items, routeshape.Param{Name: name, Access: routeshape.ReadByDependency, Presence: routeshape.PresenceUnknown, Provenance: p})
}

// dedupeMiddlewareResponses keeps one response per middleware, status and
// content type (row SM-30).
func dedupeMiddlewareResponses(s *routeshape.Shape) {
	seen := map[string]bool{}
	kept := s.Responses.Items[:0]
	for _, r := range s.Responses.Items {
		if r.Provenance.Kind == routeshape.ReadInMiddleware {
			ct := "\x00"
			if r.ContentType != nil {
				ct = *r.ContentType
			}
			key := r.Status + "\x00" + ct + fmt.Sprint(r.Provenance.Chain[0])
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		kept = append(kept, r)
	}
	s.Responses.Items = kept
}

func goMiddlewareLabel(m goMW) string {
	if m.expr.Kind == facts.GoFuncLit || m.text == "" {
		return "<inline middleware>"
	}
	if len(m.text) > 80 && m.expr.Kind == facts.GoCall && m.expr.Callee != nil {
		name := goArgText(*m.expr.Callee)
		if name == "" {
			name = goExprText(m.expr.Callee)
		}
		return name + "(...)"
	}
	return m.text
}

// shapeOf reads one function that takes the request as a route's shape.
func (l *goLinker) shapeOf(reg *goRegistration, ref *goShapeRef) *routeshape.Shape {
	env := goEnv{Carriers: map[string]string{}}
	for _, p := range ref.fn.Params {
		if p.Carrier != "" && p.Name != "" && p.Name != "_" {
			env.Carriers[p.Name] = p.Carrier
		}
	}
	if len(env.Carriers) == 0 {
		return nil
	}
	col := newGoShapeCollector(l, reg)
	r := &goShapeResolver{l: l, col: col, refs: map[string]*goShapeRef{}}
	start := routeshape.Step{File: ref.file, Line: ref.fn.Line, Function: ref.name}
	r.refs[goStepKey(start)] = ref
	res, err := routeshape.Follow(context.Background(), routeshape.Frame{Function: start, Value: env.encode()}, l.shapeDepth, r)
	if err != nil {
		return nil
	}
	return col.build(res)
}
