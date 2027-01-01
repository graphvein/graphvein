package outbound

import "strings"

// The path a client sends (row OB-A10, the Duet TS-O and RS-O oracles
// and the Go and Python wire checks of T119): every client read keeps
// `//` in the path as written, so a path holding `//` reaches a route only
// by the server's own slash handling, which the index does not read. Dot
// segments are removed by the clients that parse the URL by the URL
// Standard or RFC 3986 before they send it (fetch, undici, node-fetch,
// axios, got, ky; requests, httpx, aiohttp; reqwest and the url crate)
// and sent as written by the others (Go net/http, Python urllib, ureq,
// hyper).

// JoinText is how a client builds the URL when a path entry has no
// base_join attribute (row OB-A11): the code or the library puts the base
// and the path side by side, so a base ending in `/` and a path starting
// with `/` send `//`.
const JoinText = ""

// BaseJoins lists the base_join values, in row order. The first group
// puts one slash between the two, whatever each brings; with
// replacesPath, a path starting with `/` replaces the base's own path.
var BaseJoins = []string{JoinGot, JoinKyPrefix, JoinRequest, JoinEffect, JoinAxios, JoinHTTPX, JoinNetURL, JoinHTTPUtil, JoinKyBaseURL, JoinPyURL, JoinURL}

var replacesPath = map[string]bool{JoinKyBaseURL: true, JoinPyURL: true, JoinURL: true}

// JoinPath is the path a client sends for a base whose own path is
// basePath and a call path starting with `/` (row OB-A11).
// It is "" for a call whose path is not read.
func JoinPath(basePath, path, join string) string {
	if path == "" {
		return ""
	}
	if join == JoinText {
		return basePath + path
	}
	if replacesPath[join] {
		return path
	}
	return strings.TrimSuffix(basePath, "/") + path
}

// Path forms of row OB-A10.
const (
	PathDotsResolved = "dots_resolved"
	PathDotsSent     = "dots_sent"
	PathDoubleSlash  = "double_slash"
)

// ResolvesDots are the libraries (the client_call attribute library; the
// TypeScript client pass's own names) that remove dot segments before
// sending. A library not listed sends them as written.
var ResolvesDots = map[string]bool{
	"fetch": true, "native": true, "axios": true, LibraryGot: true, LibraryKy: true, LibraryUndici: true, LibraryNodeFetch: true, LibraryEffect: true,
	LibraryRequests: true, LibraryHTTPX: true, LibraryAiohttp: true,
	LibraryReqwest: true,
}

// PathForms lists the OB-A10 forms, in row order.
var PathForms = []string{PathDotsResolved, PathDotsSent, PathDoubleSlash}

// Reasons of an alternative whose path the endpoint linker does not
// match (row OB-A10): the client sends the path as written and the
// server's handling of it decides the route.
const (
	ReasonPathDoubleSlash = "path_double_slash"
	ReasonPathDotSegment  = "path_dot_segment"
)

// PathReason is the OB-A10 reason a path template is not matched against
// routes, "" for a plain path: a `//` anywhere in it, or a `.` or `..`
// segment (also percent-encoded) left in it.
func PathReason(template string) string {
	if strings.Contains(template, "//") {
		return ReasonPathDoubleSlash
	}
	for _, s := range strings.Split(template, "/") {
		if dotSegment(s) {
			return ReasonPathDotSegment
		}
	}
	return ""
}

// KeepsLeadingSlashes are the route node frameworks, with the name shown,
// that treat a `//` at the start of the path as part of it: no route whose
// first segment is a literal answers such a path, in every audited version
// and router setup (testdata/server-slashes.jsonl, ADR 0123). A framework
// is left out when a version or a setting the index does not read answers
// or redirects it.
var KeepsLeadingSlashes = map[string]string{"express": "Express", "fastapi": "FastAPI"}

// SingleSlashes is a path template with every run of slashes made one.
func SingleSlashes(template string) string {
	for strings.Contains(template, "//") {
		template = strings.ReplaceAll(template, "//", "/")
	}
	return template
}

func dotSegment(s string) bool {
	l := strings.ToLower(s)
	return l == "." || l == ".." || strings.Contains(l, "%2e")
}

// RemoveDots removes the `.` and `..` segments of a path template as the
// URL Standard and RFC 3986 do, for a client that resolves them before
// sending. It returns false, leaving the template unchanged, when a
// parameter segment (`{...}`) comes before a dot segment (the parameter's
// value may hold slashes or dots, so what the dot segment removes is not
// known), when a `..` would climb above the template's first segment
// (into a base path joined later) or when a segment is a percent-encoded
// dot (clients disagree).
func RemoveDots(template string) (string, bool) {
	parts := strings.Split(template, "/")
	dots, hole := false, false
	for _, p := range parts {
		l := strings.ToLower(p)
		if strings.Contains(l, "%2e") {
			return template, false
		}
		if p == "." || p == ".." {
			if hole {
				return template, false
			}
			dots = true
		}
		if strings.Contains(p, "{") {
			hole = true
		}
	}
	if !dots || !strings.HasPrefix(template, "/") {
		return template, !dots
	}
	var out []string
	last := parts[len(parts)-1]
	for _, p := range parts[1:] {
		switch p {
		case ".":
		case "..":
			if len(out) == 0 {
				// It would climb into the base the path is joined to,
				// which the template does not hold.
				return template, false
			}
			out = out[:len(out)-1]
		default:
			out = append(out, p)
		}
	}
	path := "/" + strings.Join(out, "/")
	if (last == "." || last == "..") && path != "/" {
		// A final dot segment leaves the directory: a trailing slash.
		path += "/"
	}
	return path, true
}
