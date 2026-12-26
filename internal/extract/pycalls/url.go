package pycalls

import (
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// urlForm is what one value of a URL argument means (rows OB-A1 to
// OB-A8).
type urlForm struct {
	form string
	// parameter names the function whose parameter the whole URL is,
	// parameterScope its scope.
	parameter      string
	parameterScope int
	// scheme, host and port are the literal authority (OB-A1, OB-A3, the
	// literal host of OB-A5).
	scheme, host, port string
	// env is the environment base (OB-A4) or the host variable (OB-A5).
	env        *hole
	hostOnly   bool
	composed   bool
	expression string
	// path is the path template after the base; known reports it is
	// read.
	path  string
	known bool
	// joinPath is set for an environment base whose path the request path
	// is joined to: "httpx" (the client's merge), "replace" (urljoin with
	// a rooted reference), or "" (string concatenation).
	joinPath string
	// bare marks an environment base sent with no path of the call's own.
	bare     bool
	withheld bool
}

var schemePattern = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*)://`)

// templatePath turns the rest of a URL after its base into a path
// template: holes become {}, the query and fragment are dropped (rows
// QM). ok is false when the rest does not start a path.
func templatePath(rest []seg) (string, bool) {
	var b strings.Builder
	for i, s := range rest {
		if s.hole != nil {
			if i == 0 {
				return "", false
			}
			b.WriteString("{}")
			continue
		}
		t := s.lit
		if j := strings.IndexAny(t, "?#"); j >= 0 {
			b.WriteString(t[:j])
			return finishPath(b.String())
		}
		b.WriteString(t)
	}
	return finishPath(b.String())
}

func finishPath(p string) (string, bool) {
	if p == "" {
		return "/", true
	}
	if !strings.HasPrefix(p, "/") {
		return "", false
	}
	return p, true
}

// merge joins adjacent literal segments and drops empty ones.
func merge(segs []seg) []seg {
	var out []seg
	for _, s := range segs {
		if s.hole == nil {
			if s.lit == "" {
				continue
			}
			if n := len(out); n > 0 && out[n-1].hole == nil {
				out[n-1].lit += s.lit
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

// classify reads one value of a URL argument without a client base.
func classify(segs []seg, joined bool) urlForm {
	segs = merge(segs)
	// Literal URL text loses its user information and secret query values
	// before anything is read: neither decides a link. A path piece that is
	// a token does, and is masked in the records (package secretmask).
	for i := range segs {
		if segs[i].hole == nil {
			segs[i].lit = outbound.MaskURLText(segs[i].lit)
		}
	}
	if len(segs) == 0 {
		return urlForm{form: outbound.URLNotResolved}
	}
	first := segs[0]
	if first.hole != nil {
		h := first.hole
		if h.env != "" {
			u := urlForm{form: outbound.URLTemplateEnvBase, env: h, expression: h.text}
			if h.rootPath {
				u.joinPath = "replace"
			}
			if joined {
				u.form = outbound.URLJoin
			}
			u.path, u.known = templatePath(segs[1:])
			if len(segs) == 1 {
				u.path, u.known = "/", true
			}
			// Nothing but a query or fragment after the base is no path
			// either.
			u.bare = len(segs) == 1 || segs[1].hole == nil && strings.IndexAny(segs[1].lit, "?#") == 0
			return u
		}
		if len(segs) == 1 && h.parameter != "" {
			return urlForm{form: outbound.URLNotResolved, parameter: h.parameter, parameterScope: h.parameterScope, expression: h.text}
		}
		if len(segs) > 1 && segs[1].hole == nil && strings.HasPrefix(segs[1].lit, "/") {
			u := urlForm{form: outbound.URLTemplateOtherBase, expression: h.text}
			u.path, u.known = templatePath(segs[1:])
			return u
		}
		return urlForm{form: outbound.URLNotResolved}
	}
	m := schemePattern.FindStringSubmatch(first.lit)
	if m == nil {
		u := urlForm{form: outbound.URLRelativeOnBase}
		if !strings.HasPrefix(first.lit, "//") {
			u.path, u.known = templatePath(segs)
			if !strings.HasPrefix(first.lit, "/") {
				// A relative path without a leading slash: httpx and
				// urljoin both read it against the base path.
				p, ok := templatePath(append([]seg{{lit: "/" + first.lit}}, segs[1:]...))
				u.path, u.known = p, ok
			}
		}
		return u
	}
	scheme := strings.ToLower(m[1])
	if scheme != "http" && scheme != "https" {
		return urlForm{form: outbound.URLNotResolved}
	}
	rest := first.lit[len(m[0]):]
	end := strings.IndexAny(rest, "/?#")
	if end < 0 && (len(segs) == 1 || segs[1].hole == nil) {
		// The authority is the whole literal: the next literal, if any,
		// is where the path starts.
		end = len(rest)
	}
	if end < 0 {
		// The authority runs on into a hole: OB-A5 when the pieces are a
		// host variable and a literal port.
		return composed(scheme, rest, segs[1:], joined)
	}
	authority := rest[:end]
	// A masked userinfo is not part of the origin.
	if at := strings.LastIndex(authority, "@"); at >= 0 {
		authority = authority[at+1:]
	}
	host, port, ok := splitHostPort(authority)
	if !ok {
		return urlForm{form: outbound.URLNotResolved}
	}
	tail := append([]seg{{lit: rest[end:]}}, segs[1:]...)
	u := urlForm{form: outbound.URLLiteralAbsolute, scheme: scheme, host: host, port: port}
	if len(segs) > 1 {
		u.form = outbound.URLTemplateLiteralOrigin
	}
	if joined {
		u.form = outbound.URLJoin
	}
	u.path, u.known = templatePath(merge(tail))
	return u
}

// composed reads an authority built from parts (row OB-A5): a literal
// host prefix "" followed by one environment hole and an optional
// literal ":<port>" before the path, or a literal host whose port is an
// environment read (not read: the port is not known).
func composed(scheme, prefix string, rest []seg, joined bool) urlForm {
	if prefix != "" || len(rest) == 0 || rest[0].hole == nil || rest[0].hole.env == "" {
		return urlForm{form: outbound.URLNotResolved}
	}
	h := rest[0].hole
	u := urlForm{form: outbound.URLComposedAuthority, scheme: scheme, env: h, hostOnly: true, composed: true, expression: h.text}
	tail := rest[1:]
	if len(tail) > 0 && tail[0].hole == nil {
		t := tail[0].lit
		if strings.HasPrefix(t, ":") {
			end := strings.IndexAny(t, "/?#")
			if end < 0 {
				end = len(t)
			}
			port := t[1:end]
			if !isDigits(port) || len(tail) > 1 && end == len(t) {
				return urlForm{form: outbound.URLNotResolved}
			}
			u.port = port
			tail = append([]seg{{lit: t[end:]}}, tail[1:]...)
		}
	}
	if len(tail) > 0 && tail[0].hole != nil {
		return urlForm{form: outbound.URLNotResolved}
	}
	if joined {
		u.form = outbound.URLJoin
	}
	u.path, u.known = templatePath(merge(tail))
	return u
}

// splitHostPort splits a literal authority; IPv6 literals keep brackets.
func splitHostPort(a string) (host, port string, ok bool) {
	if strings.HasPrefix(a, "[") {
		end := strings.Index(a, "]")
		if end < 0 {
			return "", "", false
		}
		host, rest := a[:end+1], a[end+1:]
		if rest == "" {
			return host, "", true
		}
		if !strings.HasPrefix(rest, ":") || !isDigits(rest[1:]) {
			return "", "", false
		}
		return host, rest[1:], true
	}
	host, port, found := strings.Cut(a, ":")
	if found && !isDigits(port) {
		return "", "", false
	}
	if host == "" || !outbound.ValidHost(strings.ToLower(host)) {
		return "", "", false
	}
	return strings.ToLower(host), port, true
}

// httpxMerge is httpx's Client._merge_url for a literal base and a
// literal relative request path (checked by the httpx oracle): the base
// path gets a trailing slash, the request path's leading slashes are
// dropped, and the two are joined; the query and fragment of the request
// are dropped from the template as for every call.
func httpxMerge(basePath, request string) string {
	if !strings.HasSuffix(basePath, "/") {
		basePath += "/"
	}
	return basePath + strings.TrimLeft(request, "/")
}
