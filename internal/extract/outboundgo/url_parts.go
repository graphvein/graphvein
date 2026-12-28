package outboundgo

import (
	"net/url"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundurl"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Two forms of row OB-GO4 put a URL together in steps, and its host is
// written in one of them:
//
//	u := "https://ipinfo.io/"          u := url.URL{Scheme: "https", Host: "www.duckdns.org", Path: "/update"}
//	if ip.IsValid() { u += ip.String() }    u.RawQuery = values.Encode()
//	http.Get(u)                        http.Get(u.String())
//
// Where the path is not known in full, only a public host is read: it is an
// outside system whatever the path. A host of the repository's own services
// would be matched against their routes, and the unread part could decide
// which one.

// parts are the forms of this file the value went through.
func (ev *evaluator) parts() []string {
	var out []string
	if ev.appended {
		out = append(out, outbound.FormatGoAppend)
	}
	if ev.assembled {
		out = append(out, outbound.FormatURLString)
	}
	return out
}

// extended reads a local whose declaration writes the host and whose every
// later store puts text behind the value it has (`u += e`, `u = u + e`). What
// is added, in which branch and how often is not read.
func (ev *evaluator) extended(s scope, e facts.GoOutExpr, l facts.GoOutLocalVar) ([]segment, bool) {
	if len(l.Values) < 2 || l.Values[0].Arm != nil {
		return nil, false
	}
	for _, v := range l.Values[1:] {
		for v.Kind == facts.GoOutAdd && v.Left != nil {
			v = *v.Left
		}
		if v.Kind != facts.GoOutLocal || v.Local != e.Local {
			return nil, false
		}
	}
	first := merge(ev.eval(s, l.Values[0]))
	if len(first) == 0 || first[0].Kind != SegLiteral {
		return nil, false
	}
	u, whole := hostOf(first[0].Text)
	if !whole {
		return nil, false
	}
	if !outbound.PublicHost(u) && !strings.ContainsAny(first[0].Text, "?#") {
		return nil, false
	}
	ev.evaluated, ev.appended = true, true
	return append(first, segment{Kind: SegOther, Text: e.Name}), true
}

// hostOf is the host a literal's authority names. whole says that the
// authority ends inside the literal, so that text behind it can't change the
// host.
func hostOf(text string) (host string, whole bool) {
	scheme, rest, ok := strings.Cut(text, "://")
	if !ok || !strings.EqualFold(scheme, "http") && !strings.EqualFold(scheme, "https") {
		return "", false
	}
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		return "", false
	}
	host, _, ok = outboundurl.SplitAuthority(rest[strings.LastIndex(rest[:end], "@")+1 : end])
	return host, ok
}

// pathFields are the fields of a url.URL that decide its path; urlFields and
// User change neither the host nor the path.
var pathFields = map[string]bool{"Path": true, "RawPath": true}

// urlString reads u.String() for a url.URL literal, or a local stored once
// with one, whose Scheme and Host are written out. The local's address, a copy
// and a call that receives it may change it, so any of them stops the reading.
func (ev *evaluator) urlString(s scope, u facts.GoOutExpr) ([]segment, bool) {
	known := true
	if u.Kind == facts.GoOutLocal {
		if s.fn == nil || u.Local < 1 || u.Local > len(s.fn.Locals) {
			return nil, false
		}
		l := s.fn.Locals[u.Local-1]
		if l.Param || l.Addr || l.Alias || len(l.Values) != 1 || len(l.PassedTo) > 0 {
			return nil, false
		}
		for _, f := range l.Fields {
			if !urlFields[f] && !pathFields[f] && f != "User" {
				return nil, false
			}
			known = known && !pathFields[f]
		}
		u = l.Values[0]
	}
	if u.Kind == facts.GoOutAddr && u.X != nil {
		u = *u.X
	}
	if u.Kind != facts.GoOutComposite || u.Result != 0 || u.X == nil {
		return nil, false
	}
	if t, ok := ev.l.typeExpr(s.file, *u.X); !ok || t.std != "net/url" || t.name != "URL" || t.ptr {
		return nil, false
	}
	values := map[string]facts.GoOutExpr{}
	for _, f := range u.Args {
		switch {
		case f.X != nil:
			values[f.Name] = *f.X
		case f.Name == "RawPath":
			known = false
		case !urlFields[f.Name] && f.Name != "User":
			// Opaque, or a literal without keys.
			return nil, false
		}
	}
	scheme, ok := ev.literalOf(s, values, "Scheme")
	if !ok {
		return nil, false
	}
	authority, ok := ev.literalOf(s, values, "Host")
	if !ok {
		return nil, false
	}
	origin := strings.ToLower(scheme) + "://" + authority
	host, ok := hostOf(origin + "/")
	if !ok || strings.ContainsAny(authority, "/?#@") {
		return nil, false
	}
	var rest []segment
	if p, written := values["Path"]; written && known {
		rest = merge(ev.eval(s, p))
		known = plainPath(rest)
	}
	switch {
	case !known && !outbound.PublicHost(host):
		return nil, false
	case !known:
		rest = []segment{{Kind: SegLiteral, Text: "/"}, {Kind: SegOther, Text: "path"}}
	case len(rest) > 0 && !strings.HasPrefix(rest[0].Text, "/"):
		// String puts a slash between a host and a path without one.
		origin += "/"
	}
	ev.evaluated, ev.assembled = true, true
	return append([]segment{{Kind: SegLiteral, Text: origin}}, rest...), true
}

func (ev *evaluator) literalOf(s scope, values map[string]facts.GoOutExpr, field string) (string, bool) {
	e, ok := values[field]
	if !ok {
		return "", false
	}
	return ev.literal(s, e)
}

// plainPath reports a path that starts with a literal and that String writes
// as it is: a space, a `?` or a `%` would be escaped.
func plainPath(segs []segment) bool {
	if len(segs) == 0 {
		return true
	}
	for _, s := range segs {
		if s.Kind == SegLiteral && (&url.URL{Path: "/" + s.Text}).EscapedPath() != "/"+s.Text {
			return false
		}
	}
	return segs[0].Kind == SegLiteral
}
