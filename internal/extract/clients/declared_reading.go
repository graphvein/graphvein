package clients

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads the calls of a declared wrapper whose entry of
// clients.wrappers names more than an argument (ADR 0136): a text the
// function puts in front of the path, an attribute of a component, or a
// property of an argument the function unpacks in its parameter list. The
// caller's argument is read as rows HP-1 to HP-U read one: where it is
// written, entry by entry.

// handedOver reports a declaration that is read this way.
func (w declaredWrapper) handedOver() bool {
	return w.decl.Prefix != "" || w.decl.URL.Attribute != "" || w.pattern
}

// proves reports a call whose method and address the source itself shows: each
// value has a written path (row UD-R3).
func (g *handedReading) proves() bool {
	return g.known && g.static && len(g.values) > 0 && !slices.ContainsFunc(g.values, func(v urlValue) bool {
		return v.kind != "string" || !slices.ContainsFunc(v.pieces, func(p piece) bool { return p.literal && strings.Contains(p.text, "/") })
	})
}

// declaredReading reads one call or element of a declared wrapper. ok is
// false for an element that gives the component no path: it sends no request.
func (x *handedReader) declaredReading(file string, c facts.ClientCall, w declaredWrapper) (out *handedReading, ok bool) {
	ev := newEvaluation(x.r)
	at := evaluationContext{file: file, scope: c.URLScope, env: x.outside, route: c.Scope}
	args := handedArguments(c, at)
	unread := valueSet{unknownValue(expr{Kind: "unknown"})}
	value, state := declaredEntry(ev, args, w.decl.URL)
	values := unread
	if state == entryPresent {
		value.given, value.path = true, nil
		values = value.paths(ev.read(value))
	}
	if w.decl.URL.Attribute != "" {
		empty := state == entryPresent && !slices.ContainsFunc(values, func(v urlValue) bool { return !v.emptyKey() })
		if state == entryAbsent || empty {
			udTag("UD-E2")
			return nil, false
		}
		udTag("UD-E1")
	} else {
		udTag("UD-I1")
		if w.pattern {
			udTag("UD-I5")
		}
	}
	if w.decl.Prefix != "" {
		values = prefixed(w.decl.Prefix, values)
	}
	if ev.exhausted {
		values = unread
	}
	home := evaluationContext{file: file, env: x.outside}
	values = x.placed(&handedCall{file: file}, handedRequest{at: home}, values)
	method, static := x.declaredMethod(ev, args, w.decl.Method)
	q := request{library: declaredLibrary, wrapper: w.identity, url: value.e}
	if q.url.Kind == "" || compact(q.url.Text) == "" {
		q.url = expr{Kind: "unknown", Text: unreadArgument(c, w.decl.URL)}
	}
	return &handedReading{request: q, method: method, static: static, values: values, ev: ev, known: true}, true
}

// unreadArgument is the text shown for a path that is not read: the argument
// that may hold it, or the name of the attribute.
func unreadArgument(c facts.ClientCall, a config.WrapperArgument) string {
	if a.Attribute != "" {
		return a.Attribute
	}
	if a.Argument < len(c.Expression.Args) {
		return c.Expression.Args[a.Argument].Text
	}
	return ""
}

// declaredEntry is what a caller gives for the argument, property or
// attribute a declaration names. The attributes of an element are the entries
// of its one argument.
func declaredEntry(ev *evaluation, args []handedValue, a config.WrapperArgument) (handedValue, presence) {
	key := a.Property + a.Attribute
	if a.Argument >= len(args) {
		return handedValue{}, entryAbsent
	}
	v := args[a.Argument]
	if key == "" {
		return v, entryPresent
	}
	return ev.entry(v, key)
}

// prefixed puts the declared text in front of each path (row UD-P1). A value
// that does not start with a written path is not read (row UD-P2): it may be a
// whole address, or hold the text already.
func prefixed(prefix string, values valueSet) valueSet {
	out := make(valueSet, 0, len(values))
	for _, v := range values {
		between, ok := pathBehind(prefix, v)
		if !ok {
			udTag("UD-P2")
			u := unknownValue(expr{Kind: "unknown"})
			u.conditional = v.conditional
			out = append(out, u)
			continue
		}
		udTag("UD-P1")
		text := prefix + between
		conditional := v.conditional
		v = concatenate(urlValue{kind: "string", text: text, pieces: []piece{{literal: true, text: text}}}, v)
		v.conditional = v.conditional || conditional
		out = append(out, v)
	}
	return out
}

// pathBehind reports a value that is a path to put behind a prefix, and what
// stands between the two: nothing, or a slash.
func pathBehind(prefix string, v urlValue) (between string, ok bool) {
	first := slices.IndexFunc(v.pieces, func(p piece) bool { return !p.literal || p.text != "" })
	if v.kind != "string" || v.pageOrigin || first < 0 || !v.pieces[first].literal {
		return "", false
	}
	// A path may be written in parts, `/${API}/items`: its start is all of
	// them up to the first value that is not read.
	text := ""
	for _, p := range v.pieces[first:] {
		if !p.literal {
			break
		}
		text += p.text
	}
	head, _, _ := strings.Cut(text, "/")
	if strings.HasPrefix(text, "//") || strings.HasPrefix(text, ".") || strings.ContainsAny(head, ":\\") {
		return "", false
	}
	switch text[0] {
	case '?', '#':
		return "", true
	case '/':
	default:
		between = "/"
	}
	path := between + text
	if path == prefix || strings.HasPrefix(path, prefix+"/") || strings.HasPrefix(path, prefix+"?") {
		return "", false
	}
	return between, true
}

// declaredMethod applies the declaration's method rule to a caller's values
// (rows UD-M1 to UD-M5).
func (x *handedReader) declaredMethod(ev *evaluation, args []handedValue, m config.WrapperMethod) (string, bool) {
	const unread = "DYNAMIC"
	token := func(method string) (string, bool) {
		if text, ok := fetchMethodToken(method); ok && method != config.MethodUnknown {
			return text, true
		}
		udTag("UD-M5")
		return unread, false
	}
	if m.Argument == nil {
		if m.Fixed == config.MethodUnknown {
			udTag("UD-M2")
			return unread, false
		}
		udTag("UD-M1")
		return token(m.Fixed)
	}
	if m.Argument.Property+m.Argument.Attribute == "" {
		udTag("UD-M3")
	} else {
		udTag("UD-M4")
	}
	value, state := declaredEntry(ev, args, *m.Argument)
	switch state {
	case entryAbsent:
		return token(m.Default)
	case entryUnknown:
		return unread, false
	}
	result := ""
	for i, v := range ev.read(value) {
		text := v.text
		if v.kind == "undefined" {
			text = m.Default
		} else if v.kind != "string" || !allLiteral(v.pieces) {
			udTag("UD-M5")
			return unread, false
		}
		text, ok := token(text)
		if !ok || i > 0 && text != result {
			return unread, false
		}
		result = text
	}
	return result, result != ""
}

// declaredElements finds the elements that show a declared component, by
// file, and adds them to the targets of the call sites (row UD-E1).
func (r *resolver) declaredElements(declared map[string]declaredWrapper, targets map[string]string, bridges []contract.Edge) map[string][]facts.ClientCall {
	out := map[string][]facts.ClientCall{}
	shown := map[string]string{}
	for _, e := range bridges {
		if w, found := declared[e.Target]; found && w.decl.URL.Attribute != "" && e.Kind == "renders" {
			for _, v := range e.Evidence {
				shown[siteKey(v.File, v.Span)] = e.Target
			}
		}
	}
	if len(shown) == 0 {
		return out
	}
	for _, file := range facts.Paths(r.files) {
		d := r.files[file].Routes
		if d == nil {
			continue
		}
		for _, c := range d.Elements {
			site := siteKey(file, c.Span)
			if target := shown[site]; target != "" {
				targets[site] = target
				out[file] = append(out[file], c)
			}
		}
	}
	return out
}

// declaredExpansion is parameterExpansion for a call read by declaredReading:
// the value is put into the call's arguments.
func (x *handedReader) declaredExpansion(file string, c facts.ClientCall, w declaredWrapper, method string, static bool, basePaths map[string]string, envBases map[string]config.EnvBase) func(parameter, value string) (map[string]any, *evaluation) {
	return func(parameter, value string) (map[string]any, *evaluation) {
		with := c
		args := make([]expr, len(c.Expression.Args))
		for i, a := range c.Expression.Args {
			args[i] = substitute(a, map[string]expr{parameter: {Kind: "literal", Name: value, Text: value}})
		}
		with.Expression.Args = args
		got, ok := x.declaredReading(file, with, w)
		if !ok {
			got = &handedReading{values: valueSet{unknownValue(expr{Kind: "unknown"})}, ev: newEvaluation(x.r)}
			got.request = request{library: declaredLibrary, wrapper: w.identity, url: expr{Kind: "unknown"}}
		}
		attrs, ev := x.r.addressAttributes(file, c.Scope, c.URLScope, got.request, method, static, basePaths, got.ev, got.values)
		applyEnvBase(attrs, ev, envBases)
		return attrs, ev
	}
}
