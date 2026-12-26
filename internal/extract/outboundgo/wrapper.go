package outboundgo

import (
	"path"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Wrappers (row OB-GO5, T126 class 4): a method of a module struct that
// sends one request (row OB-GO2) to a URL built from a field of its
// receiver joined with a path parameter it never writes,
// `u := c.base.JoinPath(path)` sent as `u.String()`, is a wrapper: its own
// request gets status `wrapper`, and each invocation `c.M(.., "/api/x", ..)`
// on the receiver of a method of the same type is one client_call at the
// invocation, its path the argument read by the OB-A rows and joined below
// the base as net/url joins it (checked by the net/url oracle). A method
// that forwards its own unwritten path parameter to a wrapper on its
// receiver is a wrapper too (three levels at most, as row OB-PY7). The
// base is the receiver's field: row OB-A7 (`base: unresolved`,
// `base_expression`), placed only as the identity layer places such a
// base; a call is never linked by its path alone.

// goWrapper is one wrapper method.
type goWrapper struct {
	file, recvType, name string
	// identity is the wrapper's structure node.
	identity string
	// pathPos is the position of the path parameter; methodPos the
	// position of a method parameter (0: the method is method).
	pathPos, methodPos int
	method             string
	// base is the receiver field's expression text (c.base).
	base string
	// level is 1 for the method that sends, 2 or 3 for a forwarding one.
	level int
}

// wrapperKey names a wrapper by its package directory, receiver type and
// method name.
func wrapperKey(file, recvType, name string) string {
	return path.Dir(file) + "\x00" + recvType + "\x00" + name
}

// urlFields are the fields of a url.URL a wrapper may store to its URL
// local: they change no path (the query and the fragment). A local whose
// pointee another expression may change (Alias: *u = v, &u.F, a copy) is
// no wrapper local (T126 review 2, V5).
var urlFields = map[string]bool{"RawQuery": true, "ForceQuery": true, "Fragment": true, "RawFragment": true}

// sendingWrapper reads an OB-GO2 request site sent in its function as the
// request of a wrapper (level 1), nil when it is none.
func (l *linker) sendingWrapper(s scope, site facts.GoOutSite, methodArg, urlArg int) *goWrapper {
	fn := s.fn
	if fn.Kind != "method" || fn.Receiver < 1 || fn.Receiver > len(fn.Locals) || site.Closure {
		return nil
	}
	call := site.Args[urlArg]
	// u.String() with u a local stored once (JoinPath's result), or the
	// JoinPath call written in place.
	if call.Kind != facts.GoOutCall || call.X == nil || call.X.Kind != facts.GoOutSelect || call.X.Name != "String" || call.X.X == nil || len(call.Args) != 0 {
		return nil
	}
	join := *call.X.X
	if join.Kind == facts.GoOutLocal {
		if join.Local < 1 || join.Local > len(fn.Locals) {
			return nil
		}
		u := fn.Locals[join.Local-1]
		if u.Param || u.Addr || u.Alias || len(u.Values) != 1 || len(u.PassedTo) > 0 {
			return nil
		}
		for _, f := range u.Fields {
			if !urlFields[f] {
				return nil
			}
		}
		join = u.Values[0]
	}
	if join.Kind != facts.GoOutCall || join.Result != 0 || join.Ellipsis || len(join.Args) != 1 || join.X == nil || join.X.Kind != facts.GoOutSelect || join.X.Name != "JoinPath" {
		return nil
	}
	base := join.X.X
	if base == nil || base.Kind != facts.GoOutSelect || base.X == nil || base.X.Kind != facts.GoOutLocal || base.X.Local != fn.Receiver {
		return nil
	}
	steps := 0
	if t, ok := l.typeOf(s, *base, &steps); !ok || t.std != "net/url" || t.name != "URL" || !t.ptr {
		return nil
	}
	pathPos := l.forwarded(fn, join.Args[0])
	if pathPos == 0 {
		return nil
	}
	w := &goWrapper{file: s.file, recvType: fn.ReceiverType, name: shortName(fn.Name), pathPos: pathPos, base: exprText(*base), level: 1}
	if !l.wrapperMethod(s, w, site.Args[methodArg]) {
		return nil
	}
	return w
}

// forwarded returns the position of the parameter an argument passes
// unchanged: a named parameter of a declared function that the function
// never stores to or takes the address of (0 for any other argument).
func (l *linker) forwarded(fn *facts.GoOutFunc, a facts.GoOutExpr) int {
	if a.Kind != facts.GoOutLocal || a.Ellipsis || a.Local < 1 || a.Local > len(fn.Locals) {
		return 0
	}
	p := fn.Locals[a.Local-1]
	if !p.Param || p.Pos == 0 || p.Addr || len(p.Values) > 0 {
		return 0
	}
	return p.Pos
}

// wrapperMethod reads the request method of a wrapper: a method the rows
// read, or a parameter forwarded unchanged (read at each invocation).
func (l *linker) wrapperMethod(s scope, w *goWrapper, e facts.GoOutExpr) bool {
	if pos := l.forwarded(s.fn, e); pos != 0 {
		w.methodPos = pos
		return true
	}
	if m, ok := l.method(s, e); ok {
		w.method = m
		return true
	}
	return false
}

func shortName(q string) string {
	if i := strings.LastIndex(q, "."); i >= 0 {
		return q[i+1:]
	}
	return q
}

// invokedWrapper returns the wrapper an invocation site calls: x.M(..)
// with x the receiver of a method whose receiver type is the wrapper's,
// in the wrapper's package.
func (l *linker) invokedWrapper(s scope, site facts.GoOutSite) *goWrapper {
	c := site.Callee
	if !site.Invoke || c.Kind != facts.GoOutSelect || c.X == nil || c.X.Kind != facts.GoOutLocal || s.fn.Kind != "method" || c.X.Local != s.fn.Receiver {
		return nil
	}
	for _, a := range site.Args {
		if a.Ellipsis {
			return nil
		}
	}
	return l.wrappers[wrapperKey(s.file, s.fn.ReceiverType, c.Name)]
}

// forwardingWrappers finds the wrappers of levels 2 and 3: a method whose
// invocation of a wrapper on its receiver passes its own unwritten
// parameter as the path (and, for a wrapper with a method parameter, a
// method the rows read or another forwarded parameter).
func (l *linker) forwardingWrappers() {
	for level := 2; level <= 3; level++ {
		found := map[string]*goWrapper{}
		l.eachInvocation(func(s scope, i int, w *goWrapper) {
			site := s.fn.Sites[i]
			if w.level != level-1 || w.pathPos > len(site.Args) || site.Closure {
				return
			}
			pos := l.forwarded(s.fn, site.Args[w.pathPos-1])
			if pos == 0 {
				return
			}
			key := wrapperKey(s.file, s.fn.ReceiverType, shortName(s.fn.Name))
			if l.wrappers[key] != nil || found[key] != nil {
				// A method that invokes several wrappers, or is one
				// already: read at its own level only once.
				found[key] = nil
				return
			}
			f := &goWrapper{file: s.file, recvType: s.fn.ReceiverType, name: shortName(s.fn.Name), pathPos: pos, base: w.base, level: level,
				method: w.method}
			if w.methodPos != 0 {
				if w.methodPos > len(site.Args) || !l.wrapperMethod(s, f, site.Args[w.methodPos-1]) {
					return
				}
			}
			found[key] = f
		})
		for key, w := range found {
			if w != nil {
				w.identity = facts.ID("method", w.file, w.recvType+"."+w.name)
				l.wrappers[key] = w
			}
		}
	}
}

// eachInvocation calls f for every invocation of a known wrapper.
func (l *linker) eachInvocation(f func(s scope, i int, w *goWrapper)) {
	for _, file := range l.order {
		o := l.files[file].Go.Outbound
		for j := range o.Funcs {
			fn := &o.Funcs[j]
			s := scope{file: file, fn: fn}
			for i := range fn.Sites {
				if w := l.invokedWrapper(s, fn.Sites[i]); w != nil {
					f(s, i, w)
				}
			}
		}
	}
}

// invocations emits one client_call per invocation of a wrapper whose
// path argument is no parameter the invoking method forwards to it (that
// method is a wrapper itself).
func (l *linker) invocations() {
	l.forwardingWrappers()
	l.eachInvocation(func(s scope, i int, w *goWrapper) {
		site := s.fn.Sites[i]
		if w.pathPos > len(site.Args) {
			return
		}
		key := wrapperKey(s.file, s.fn.ReceiverType, shortName(s.fn.Name))
		if outer := l.wrappers[key]; outer != nil && outer.level == w.level+1 && l.forwarded(s.fn, site.Args[w.pathPos-1]) == outer.pathPos {
			return
		}
		method := w.method
		methodText := ""
		if w.methodPos != 0 {
			if w.methodPos > len(site.Args) {
				return
			}
			if m, ok := l.method(s, site.Args[w.methodPos-1]); ok {
				method = m
			} else if w.methodPos-1 < len(site.Texts) {
				methodText = site.Texts[w.methodPos-1]
			}
		}
		ev := l.newEvaluator()
		ev.line = site.Span.StartLine
		segs, ok := ev.join([]segment{{Kind: SegOther, Text: w.base}}, [][]segment{ev.eval(s, site.Args[w.pathPos-1])})
		if !ok {
			segs = other(w.base + ".JoinPath(..)")
		}
		pathText := ""
		if w.pathPos-1 < len(site.Texts) {
			pathText = site.Texts[w.pathPos-1]
		}
		urlText := outbound.MaskURLText(w.base + ".JoinPath(" + pathText + ")")
		e := emitted{library: outbound.LibraryNetHTTP, row: "OB-GO5", method: method, methodText: methodText, url: joinedURL(classify(segs), ev), urlText: urlText,
			resolution: resolutionOf(ev), sprintf: ev.sprinted, joined: true, wrapper: w.identity}
		l.emit(s, site, e)
	})
}
