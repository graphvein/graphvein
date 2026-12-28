package routes

import (
	"reflect"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads the responses of a Spring MVC handler (rows SH-J19 and
// SH-J20 of docs/contract/claims/route-shape-spring.md).

// status is the constant of HttpStatus an expression names, "" when it is
// not one; a number is read where the called method takes one.
func (b *springShapeBuild) status(t *springType, e facts.JavaExpr) string {
	switch e.Kind {
	case facts.JavaInt:
		if len(e.Text) == 3 && e.Text >= "100" && e.Text <= "599" {
			return e.Text
		}
	case facts.JavaName:
		const enum = "org.springframework.http.HttpStatus"
		i := strings.LastIndexByte(e.Text, '.')
		code := springStatus[e.Text[i+1:]]
		if i > 0 {
			if b.s.l.resolve(t, e.Text[:i]).fqn == enum {
				return code
			}
			return ""
		}
		for _, imp := range b.s.l.importsOf(t.file) {
			if imp.Static && (imp.Star && imp.Name == enum || !imp.Star && imp.Name == enum+"."+e.Text) {
				return code
			}
		}
	}
	return ""
}

// annotated is the status of a @ResponseStatus on the method, else on the
// class; found says there is one.
func (b *springShapeBuild) annotated() (code string, found bool) {
	for _, list := range [][]facts.JavaAnnotation{b.m.Annotations, b.in.t.Annotations} {
		for _, a := range list {
			if b.s.l.resolve(b.in.t, a.Name).fqn != springWeb+"ResponseStatus" {
				continue
			}
			for _, arg := range a.Args {
				b.reason = b.reason || arg.Name == "reason" && arg.Value.Text != ""
			}
			for _, arg := range a.Args {
				if arg.Name == "value" || arg.Name == "code" {
					return b.status(b.in.t, arg.Value), true
				}
			}
			return "500", true // the annotation's own default
		}
	}
	return "", false
}

// response reads the return type and the returned expressions.
func (b *springShapeBuild) response() {
	sec := &b.sh.Responses
	defer func() {
		if len(sec.Items) > 0 {
			sec.State = routeshape.Partial
		}
		sec.AddGap(routeshape.Gap{Cause: routeshape.CauseErrorHandling})
		sec.State = map[bool]routeshape.State{true: routeshape.Partial, false: routeshape.NotRead}[len(sec.Items) > 0]
	}()
	line := b.m.Annotations[0].Span.StartLine
	r := b.ref(*b.m.Result)
	n := b.s.named(r)
	for i := 0; i < 4 && r.ref.Dims == 0 && slices.Contains(springAsync, n.fqn); i++ {
		springShapeTag("response:async")
		r = r.arg(0)
		n = b.s.named(r)
	}
	if r.ref.Dims == 0 && (n.fqn == "org.springframework.http.ResponseEntity") {
		b.entity(r.arg(0), len(b.m.Sent) == 0)
		return
	}
	code, set := b.annotated()
	switch {
	case b.statusOpen:
		return
	case set && code == "":
		springShapeTag("status:not-read")
		b.cause(routeshape.CauseStatusNotRead, line, &sec.Section)
		return
	case set:
		springShapeTag("status:annotation")
	default:
		springShapeTag("status:default")
		code = "200"
	}
	if n.fqn == "org.springframework.http.HttpEntity" && r.ref.Dims == 0 {
		b.typeOpen = true
		r = r.arg(0)
		n = b.s.named(r)
	}
	if r.ref.Dims == 0 && (n.fqn == "void" || n.fqn == "java.lang.Void") && !b.reason {
		if n.fqn == "void" && b.writer() {
			springShapeTag("response:written")
			b.cause(routeshape.CauseResponseUse, line, &sec.Section)
			return
		}
		b.send(code, nil, &routeshape.Schema{Type: routeshape.TypeNull}, line)
		return
	}
	ct, schema := b.written(r, n)
	b.send(code, ct, schema, line)
}

// writer reports a parameter the handler writes the response through.
func (b *springShapeBuild) writer() bool {
	for _, p := range b.m.Parameters {
		if n := b.s.named(b.ref(p.Type)); n.fqn == "java.io.OutputStream" || n.fqn == "java.io.Writer" || n.fqn == "java.io.PrintWriter" {
			return true
		}
	}
	return false
}

// written is the content type and schema Spring's converters give a value
// of a type (row SH-J20).
func (b *springShapeBuild) written(r springRef, n springTypeName) (*string, *routeshape.Schema) {
	var ct *string
	var schema routeshape.Schema
	switch {
	case r.ref.Dims == 0 && n.fqn == "java.lang.String":
		springShapeTag("response:text")
		ct = b.contentType("produces", nil)
		schema = routeshape.Schema{Type: routeshape.TypeString}
	case r.ref.Dims == 1 && n.fqn == "byte", strings.HasPrefix(n.fqn, "org.springframework.core.io."), strings.HasPrefix(n.fqn, "org.springframework.web.servlet.mvc.method.annotation."), strings.HasPrefix(n.fqn, "reactor.core.publisher."):
		ct = b.contentType("produces", nil)
		schema = unknownSchema("Graphvein doesn't read a response of the type " + springTypeText(r.ref))
	default:
		ct = b.contentType("produces", b.json())
		if !isJSONType(ct) {
			schema = unknownSchema("Graphvein reads the fields of JSON responses only")
			break
		}
		springShapeTag("response:json")
		schema = b.s.schema(r, springOut, 0)
		if f, ok := r.filled(); ok && f.ref.Dims == 0 && (b.s.named(f).why != "" || b.s.named(f).fqn == "java.lang.Object") {
			// Spring chooses the converter by the value: a text is sent as
			// text, whatever type the method declares.
			ct = b.contentType("produces", nil)
		}
	}
	if b.reason {
		// The status goes out as an error, and the value is dropped.
		ct, schema = nil, unknownSchema("@ResponseStatus with a reason sends Spring's error answer")
	}
	if a := b.s.app.responseAdvice; a != nil {
		ct, schema = nil, unknownSchema("the app changes what its handlers return before it is sent ("+at(a)+")")
	}
	if slices.ContainsFunc(b.m.Annotations, func(a facts.JavaAnnotation) bool { return strings.HasSuffix(a.Name, "JsonView") }) {
		schema = unknownSchema("@JsonView chooses the fields of the response")
	}
	if b.typeOpen {
		ct = nil
	}
	return ct, &schema
}

// send adds one response; a second one with the same status and type is
// listed as another place, and its schema must agree.
func (b *springShapeBuild) send(code string, ct *string, schema *routeshape.Schema, line int) {
	if code[0] == '1' || code == "204" || code == "304" {
		ct, schema = nil, &routeshape.Schema{Type: routeshape.TypeNull}
	}
	if schema != nil && schema.Type == routeshape.TypeNull {
		springShapeTag("response:empty")
		ct = nil
	}
	items := &b.sh.Responses.Items
	for i := range *items {
		o := &(*items)[i]
		if o.Status != code || (o.ContentType == nil) != (ct == nil) || ct != nil && *ct != *o.ContentType {
			continue
		}
		if !reflect.DeepEqual(o.Schema, schema) {
			u := unknownSchema("the handler answers " + code + " with different values")
			if o.Schema != nil {
				u.Decls = append(u.Decls, o.Schema.Decls...)
			}
			o.Schema = &u
		}
		step := routeshape.Step{File: b.in.t.file, Line: line, Function: b.m.Name}
		if line != o.Provenance.Line && !slices.Contains(o.Provenance.Also, step) {
			o.Provenance.Also = append(o.Provenance.Also, step)
		}
		return
	}
	*items = append(*items, routeshape.Response{Status: code, ContentType: ct, Schema: schema, Provenance: b.prov(routeshape.Returned, springRowResponse, line)})
}

// springBuilders are the static methods of ResponseEntity with the status
// each starts with.
var springBuilders = map[string]string{"ok": "200", "created": "201", "accepted": "202", "noContent": "204", "badRequest": "400", "notFound": "404", "unprocessableEntity": "422", "unprocessableContent": "422", "internalServerError": "500"}

// entity reads the ResponseEntity values a handler returns (row SH-J19).
func (b *springShapeBuild) entity(body springRef, none bool) {
	sec := &b.sh.Responses.Section
	n := b.s.named(body)
	empty := &routeshape.Schema{Type: routeshape.TypeNull}
	unread := func(line int) {
		springShapeTag("status:not-read")
		b.cause(routeshape.CauseStatusNotRead, line, sec)
	}
	if none {
		unread(b.m.Annotations[0].Span.StartLine)
		return
	}
	value := func(e facts.JavaExpr) *routeshape.Schema {
		_, schema := b.written(body, n)
		if e.Kind == facts.JavaOther && e.Text == "null" || n.fqn == "java.lang.Void" {
			return empty
		}
		return schema
	}
	for _, r := range b.m.Sent {
		if r.Base == "" || b.s.l.resolve(b.in.t, r.Base).fqn != "org.springframework.http.ResponseEntity" || len(r.Calls) == 0 {
			unread(r.Line)
			continue
		}
		if r.Optional {
			springShapeTag("status:optional")
		}
		ct, _ := b.written(body, n)
		if r.New {
			args := r.Calls[0].Args
			if len(args) == 0 {
				unread(r.Line)
				continue
			}
			code := b.status(b.in.t, args[len(args)-1])
			switch {
			case code == "" || len(args) > 3:
				unread(r.Line)
			case len(args) == 1:
				springShapeTag("status:entity")
				b.send(code, nil, empty, r.Line)
			case len(args) == 2 && strings.Contains(strings.ToLower(args[0].Text), "header"):
				unread(r.Line) // the headers or the body: the overload is not known
			case len(args) == 3:
				springShapeTag("status:entity")
				b.send(code, nil, value(args[0]), r.Line)
			default:
				springShapeTag("status:entity")
				b.send(code, ct, value(args[0]), r.Line)
			}
			continue
		}
		first := r.Calls[0]
		code, schema, done, also := springBuilders[first.Name], (*routeshape.Schema)(nil), false, false
		switch first.Name {
		case "ok":
			if len(first.Args) == 1 {
				schema, done = value(first.Args[0]), true
			}
		case "status":
			if len(first.Args) == 1 {
				code = b.status(b.in.t, first.Args[0])
			}
		case "of", "ofNullable":
			if len(r.Calls) == 1 && len(first.Args) == 1 {
				code, schema, done, also = "200", value(facts.JavaExpr{}), true, true
			}
		}
		for _, c := range r.Calls[1:] {
			switch c.Name {
			case "location", "eTag", "lastModified", "cacheControl", "varyBy", "allow", "contentLength":
			case "header", "headers", "contentType":
				ct = nil
			case "body":
				if len(c.Args) != 1 {
					code = ""
					break
				}
				schema, done = value(c.Args[0]), true
			case "build":
				schema, done = empty, true
			default:
				code = ""
			}
		}
		if code == "" || !done {
			unread(r.Line)
			continue
		}
		springShapeTag("status:entity")
		b.send(code, ct, schema, r.Line)
		if also {
			b.send("404", nil, empty, r.Line)
		}
	}
}
