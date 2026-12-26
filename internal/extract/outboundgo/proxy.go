package outboundgo

import (
	"encoding/json"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// proxy reads row OB-GO6 (row CP-1 of the T119 task record (internal)):
// p := httputil.NewSingleHostReverseProxy(t), t a local stored once from
// url.Parse of a URL the evaluator reads, p stored once and never given
// another Director or Rewrite, mounted in the same function by a Handle
// call the Go route linker read as a route, directly or through
// http.StripPrefix with a literal prefix. The proxy forwards the route's
// requests to the target: the outgoing path is the target's path joined
// to the incoming path with exactly one slash (the library's
// singleJoiningSlash, checked by TestReverseProxyOracle); the incoming
// path is never stripped but by StripPrefix. The call is one client_call
// whose gateway_route names the route: the inferred gateway hop the
// identity and project rows follow.
func (l *linker) proxy(s scope, i int) {
	site := s.fn.Sites[i]
	if len(site.Args) != 1 || site.Assign == 0 || site.Assign > len(s.fn.Locals) {
		l.count(s.file, "proxy_not_stored")
		return
	}
	p := s.fn.Locals[site.Assign-1]
	if len(p.Values) != 1 || p.Addr {
		l.count(s.file, "proxy_reassigned")
		return
	}
	for _, f := range p.Fields {
		if f == "Director" || f == "Rewrite" {
			l.count(s.file, "proxy_director_changed")
			return
		}
	}
	target, ok := l.proxyTarget(s, site.Args[0])
	if !ok {
		l.count(s.file, "proxy_target_not_read")
		return
	}
	route, pattern, strip, ok := l.proxyMount(s, site.Assign)
	if !ok {
		l.count(s.file, "proxy_mount_not_read")
		return
	}
	incoming := pattern
	if strip != nil {
		if !strings.HasPrefix(incoming, *strip) {
			l.count(s.file, "proxy_strip_not_prefix")
			return
		}
		incoming = strings.TrimPrefix(incoming, *strip)
	}
	targetPath := ""
	if target.Template != nil && *target.Template != "/" {
		targetPath = *target.Template
		if target.Trailing {
			targetPath += "/"
		}
	}
	forwarded := singleJoiningSlash(targetPath, incoming)
	u := target
	u.SetPath([]segment{{Kind: SegLiteral, Text: forwarded}})
	if strings.HasSuffix(pattern, "/") {
		// The route is a subtree: so is what the proxy forwards to.
		t := strings.TrimSuffix(*u.Template, "/") + "/{*}"
		u.Template, u.Trailing = &t, false
	}
	u.Join = outbound.JoinHTTPUtil
	if target.Form == outbound.URLLiteralAbsolute {
		u.Form = outbound.URLLiteralAbsolute
	}
	gateway := map[string]any{"row": "OB-GO6", "route": route, "pattern": pattern, "forwarded_prefix": forwarded, "strip_prefix": nil}
	if strip != nil {
		gateway["strip_prefix"] = *strip
	}
	text := ""
	if len(site.Texts) > 0 {
		text = site.Texts[0]
	}
	l.emit(s, site, emitted{library: outbound.LibraryHTTPUtil, row: "OB-GO6", methodText: "(any)", url: u, urlText: text, resolution: "evaluated", gateway: gateway})
}

// proxyTarget reads the target of a reverse proxy: a local stored once
// from url.Parse(x), with x a literal URL with no query or fragment
// (OB-A1) or an environment read alone (its value is the whole base).
func (l *linker) proxyTarget(s scope, e facts.GoOutExpr) (urlInfo, bool) {
	if e.Kind != facts.GoOutLocal || e.Local < 1 || e.Local > len(s.fn.Locals) {
		return urlInfo{}, false
	}
	t := s.fn.Locals[e.Local-1]
	if t.Param || t.Addr || len(t.Values) != 1 || len(t.Fields) > 0 {
		return urlInfo{}, false
	}
	v := t.Values[0]
	if v.Kind != facts.GoOutCall || v.Result != 0 || len(v.Args) != 1 {
		return urlInfo{}, false
	}
	if std, name := l.packageFunc(s.file, v); std != "net/url" || name != "Parse" {
		return urlInfo{}, false
	}
	ev := l.newEvaluator()
	ev.line = t.Line
	segs := merge(ev.eval(s, v.Args[0]))
	if len(segs) == 1 && segs[0].Kind == SegEnv {
		u := urlInfo{Form: outbound.URLTemplateEnvBase, Base: "unresolved", Expression: envText(segs[0]), Env: segs[0].Env, EnvForm: segs[0].Form}
		u.SetDefault(segs[0])
		return u, true
	}
	u := classify(segs)
	if u.Form != outbound.URLLiteralAbsolute || u.Withheld || u.Template == nil || len(segs) != 1 || strings.ContainsAny(segs[0].Text, "?#") {
		return urlInfo{}, false
	}
	return u, true
}

// proxyMount finds the Handle call that mounts the proxy local p: its
// route node (the Go route linker's record of that call), its one path
// template, and the literal prefix of an http.StripPrefix wrapper.
func (l *linker) proxyMount(s scope, p int) (string, string, *string, bool) {
	var routeID, pattern string
	var strip *string
	found := 0
	for _, m := range s.fn.Sites {
		if m.Callee.Kind != facts.GoOutSelect || m.Callee.Name != "Handle" || len(m.Args) != 2 {
			continue
		}
		h := m.Args[1]
		var prefix *string
		switch {
		case h.Kind == facts.GoOutLocal && h.Local == p:
		case h.Kind == facts.GoOutCall && len(h.Args) == 2 && h.Args[1].Kind == facts.GoOutLocal && h.Args[1].Local == p:
			if std, name := l.packageFunc(s.file, h); std != "net/http" || name != "StripPrefix" {
				continue
			}
			lit, ok := l.newEvaluator().literal(s, h.Args[0])
			if !ok {
				return "", "", nil, false
			}
			prefix = &lit
		default:
			continue
		}
		found++
		for _, r := range l.routes[s.file] {
			if *r.Span != m.Span {
				continue
			}
			paths := routePaths(r.Attributes["paths"])
			if len(paths) != 1 {
				return "", "", nil, false
			}
			t, ok := paths[0]["template"].(string)
			if !ok {
				return "", "", nil, false
			}
			if paths[0]["trailing_slash"] == true {
				t += "/"
			}
			// A subtree pattern's wildcard: the proxy forwards every path
			// below the prefix.
			t = strings.TrimSuffix(t, "{*}")
			routeID, pattern, strip = r.Identity, t, prefix
		}
	}
	return routeID, pattern, strip, found == 1 && routeID != ""
}

// routePaths reads a route node's paths attribute, whatever Go type the
// route linker stored it as.
func routePaths(v any) []map[string]any {
	data, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out []map[string]any
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

// singleJoiningSlash is net/http/httputil's join of a target path and an
// incoming path (for paths without escapes).
func singleJoiningSlash(a, b string) string {
	aslash := strings.HasSuffix(a, "/")
	bslash := strings.HasPrefix(b, "/")
	switch {
	case aslash && bslash:
		return a + b[1:]
	case !aslash && !bslash:
		return a + "/" + b
	}
	return a + b
}
