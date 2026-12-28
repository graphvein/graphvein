// Package outboundurl reads an evaluated URL argument of a server-side
// call (rows OB-A1 to OB-A7 of docs/contract/claims/outbound-http.md) the
// same way for the Go and Rust outbound passes: the origin, the composed
// authority, the environment base and the path template the client sends
// (row OB-A10: `//` kept as written).
package outboundurl

import (
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// Info is what one evaluated URL argument claims (rows OB-A1..OB-A7).
type Info struct {
	Form string
	// Origin is a literal origin; Host and Port its parts.
	Origin, Host, Port string
	// Template is the path template (nil when the path is not known);
	// Trailing marks a path ending in a slash.
	Template *string
	Trailing bool
	// Starts are the written starts of segments that are not fully read
	// (`/bot%s/send`): the template holds such a segment as {}.
	Starts []SegmentStart
	// Join is how the client joins Template to an environment or other
	// base (row OB-A11), set by the pass; "" is text side by side.
	Join string
	// Base is "none" for a literal origin, "unresolved" otherwise;
	// Expression is base_expression.
	Base, Expression string
	// Env, Def and Shown describe an environment base (OB-A4) or host
	// (OB-A5); EnvForm is the read's form.
	Env, Def, EnvForm string
	HasDef, Shown     bool
	// Authority is "literal" or "composed"; AuthHost, AuthPort are the
	// literal parts of a composed authority.
	Authority, AuthHost, AuthPort string
	// Scheme is the literal scheme of a composed authority (http, https).
	Scheme string
	// Withheld marks a literal authority with user information: the call
	// keeps no origin and no path.
	Withheld bool
}

// SegmentStart is the text such a segment starts with; FromEnd counts segments
// from the path's last one (0), as the client pass stores them.
type SegmentStart struct {
	FromEnd int    `json:"from_end"`
	Start   string `json:"start"`
}

// Classify reads evaluated segments as the OB-A rows do.
func Classify(segs []Segment, envText func(Segment) string) Info {
	segs = Merge(segs)
	// Literal URL text loses its user information and secret query values
	// before anything is read: neither decides a link. A path piece that is
	// a token does, and is masked in the records (package secretmask).
	for i := range segs {
		if segs[i].Kind == SegLiteral {
			segs[i].Text = outbound.MaskURLText(segs[i].Text)
		}
	}
	if len(segs) == 0 {
		return Info{Form: outbound.URLNotResolved, Base: "unresolved"}
	}
	first := segs[0]
	switch first.Kind {
	case SegEnv:
		u := Info{Form: outbound.URLTemplateEnvBase, Base: "unresolved", Expression: envText(first), Env: first.Env, EnvForm: first.Form}
		u.SetDefault(first)
		if !u.SetPath(segs[1:]) {
			return Info{Form: outbound.URLNotResolved, Base: "unresolved"}
		}
		return u
	case SegOther:
		u := Info{Form: outbound.URLTemplateOtherBase, Base: "unresolved", Expression: first.Text}
		if !u.SetPath(segs[1:]) {
			return Info{Form: outbound.URLNotResolved, Base: "unresolved"}
		}
		return u
	case SegHole:
		return Info{Form: outbound.URLNotResolved, Base: "unresolved"}
	}
	text := first.Text
	lower := strings.ToLower(text)
	scheme := ""
	switch {
	case strings.HasPrefix(lower, "http://"):
		scheme = "http://"
	case strings.HasPrefix(lower, "https://"):
		scheme = "https://"
	default:
		// A relative or scheme-less URL: reqwest, ureq and hyper refuse
		// it (Rust URL oracle cases RR-05, RR-06, RU-03, RU-07, RH-02).
		return Info{Form: outbound.URLNotResolved, Base: "unresolved"}
	}
	rest := text[len(scheme):]
	end := strings.IndexAny(rest, "/?#")
	if end < 0 && len(segs) > 1 {
		// The authority runs into the next Segment: OB-A5 when every part
		// up to the path is a literal or an environment read.
		return composed(scheme, segs, envText)
	}
	authority := rest
	tail := ""
	if end >= 0 {
		authority, tail = rest[:end], rest[end:]
	}
	// A masked userinfo is not part of the origin.
	if at := strings.LastIndex(authority, "@"); at >= 0 {
		authority = authority[at+1:]
	}
	host, port, ok := SplitAuthority(authority)
	if !ok {
		return Info{Form: outbound.URLNotResolved, Base: "unresolved"}
	}
	u := Info{Base: "none", Authority: outbound.AuthorityLiteral, Origin: scheme + authority, Host: host, Port: port}
	rem := append([]Segment{{Kind: SegLiteral, Text: tail}}, segs[1:]...)
	u.Form = outbound.URLLiteralAbsolute
	for _, s := range segs[1:] {
		if s.Kind != SegLiteral {
			u.Form = outbound.URLTemplateLiteralOrigin
		}
	}
	u.SetPath(rem)
	return u
}

// composed reads an authority built from literals and one environment
// read (row OB-A5): "http://" + host + ":8080/x".
func composed(scheme string, segs []Segment, envText func(Segment) string) Info {
	fail := Info{Form: outbound.URLNotResolved, Base: "unresolved"}
	auth := strings.TrimPrefix(segs[0].Text, segs[0].Text[:len(scheme)])
	u := Info{Form: outbound.URLComposedAuthority, Base: "unresolved", Authority: outbound.AuthorityComposed, Scheme: strings.TrimSuffix(scheme, "://")}
	var hostEnv *Segment
	i := 1
	pathStart := -1
	tail := ""
	for ; i < len(segs); i++ {
		s := segs[i]
		if s.Kind == SegEnv && hostEnv == nil && auth == "" {
			hostEnv = &segs[i]
			continue
		}
		if s.Kind != SegLiteral {
			if hostEnv == nil {
				fail.AuthHost = loopbackBefore(auth, segs[i+1:])
			}
			return fail
		}
		if j := strings.IndexAny(s.Text, "/?#"); j >= 0 {
			auth += s.Text[:j]
			tail = s.Text[j:]
			pathStart = i + 1
			break
		}
		auth += s.Text
	}
	if hostEnv == nil {
		return fail
	}
	// What follows the host read: nothing, or :port.
	switch {
	case auth == "":
	case strings.HasPrefix(auth, ":") && strings.Trim(auth[1:], "0123456789") == "" && len(auth) > 1:
		u.AuthPort = auth[1:]
	default:
		return fail
	}
	u.Env, u.EnvForm = hostEnv.Env, hostEnv.Form
	u.Expression = scheme + "{" + envText(*hostEnv) + "}" + auth
	u.SetDefault(*hostEnv)
	rem := []Segment{{Kind: SegLiteral, Text: tail}}
	if pathStart > 0 {
		rem = append(rem, segs[pathStart:]...)
	} else {
		rem = nil
	}
	if !u.SetPath(rem) {
		return fail
	}
	return u
}

// loopbackBefore is the host of an authority that names the program's own
// machine and whose port is not read (`http://localhost:%d/x`), "" for any
// other: what follows the port must end the authority.
func loopbackBefore(auth string, rest []Segment) string {
	host, ok := strings.CutSuffix(strings.ToLower(auth), ":")
	if !ok || !outbound.LoopbackHost(strings.Trim(host, "[]")) || len(rest) > 0 && (rest[0].Kind != SegLiteral || strings.IndexAny(rest[0].Text, "/?#") != 0) {
		return ""
	}
	return host
}

// SetDefault records an environment read's default when the classifier
// shows it (outbound.Shown); a withheld default is not kept at all.
func (u *Info) SetDefault(s Segment) {
	if s.HasDef {
		u.HasDef = true
		u.Def, u.Shown = outbound.ShownValue(s.Env, s.Def)
	}
}

// SetPath builds the path template from the segments after the base: a
// path Segment holding any value the evaluator does not give is {}, a
// query or fragment ends the path. Unlike the Go and TypeScript templates,
// repeated slashes are kept: reqwest, ureq and hyper send `//users` as
// written (the Rust URL oracle, cases RR-02, RU-05, RH-05), and no route
// matches it. It reports false when no path follows the base (the base
// itself may hold the path).
func (u *Info) SetPath(segs []Segment) bool {
	segs = Merge(segs)
	if len(segs) == 0 || segs[0].Kind != SegLiteral || !strings.HasPrefix(segs[0].Text, "/") {
		if u.Base == "none" && (len(segs) == 0 || segs[0].Kind == SegLiteral && segs[0].Text == "") {
			root := "/"
			u.Template = &root
			return true
		}
		if u.Base == "none" && len(segs) > 0 && segs[0].Kind == SegLiteral && strings.IndexAny(segs[0].Text, "?#") == 0 {
			root := "/"
			u.Template = &root
			return true
		}
		return false
	}
	var parts []string
	part, start := "", ""
	dynamic := false
	slash := false
	started := false
	flush := func() {
		switch {
		case dynamic:
			if start != "" && !strings.ContainsAny(start, "{}") {
				// FromEnd holds the index until the length is known.
				u.Starts = append(u.Starts, SegmentStart{FromEnd: len(parts), Start: start})
			}
			parts = append(parts, "{}")
		case part != "" || started:
			parts = append(parts, part)
		}
		started = true
		part, start, dynamic = "", "", false
	}
	stop := false
	for _, s := range segs {
		if s.Kind != SegLiteral {
			slash = false
			if !dynamic {
				start = part
			}
			dynamic = true
			continue
		}
		for _, c := range s.Text {
			if c == '?' || c == '#' {
				stop = true
				break
			}
			if c == '/' {
				slash = true
				if !started && part == "" && !dynamic {
					// The leading slash of the path.
					started = true
					continue
				}
				flush()
			} else {
				slash = false
				part += string(c)
			}
		}
		if stop {
			break
		}
	}
	if part != "" || dynamic {
		flush()
	}
	for i := range u.Starts {
		u.Starts[i].FromEnd = len(parts) - 1 - u.Starts[i].FromEnd
	}
	t := "/" + strings.Join(parts, "/")
	u.Template = &t
	u.Trailing = slash && t != "/"
	return true
}

func Merge(segs []Segment) []Segment {
	var out []Segment
	for _, s := range segs {
		if s.Kind == SegLiteral && len(out) > 0 && out[len(out)-1].Kind == SegLiteral {
			out[len(out)-1].Text += s.Text
			continue
		}
		if s.Kind == SegLiteral && s.Text == "" {
			continue
		}
		out = append(out, s)
	}
	return out
}

// SplitAuthority splits a literal authority into a lower-cased host and a
// port; false for an empty host or a port that is not digits.
func SplitAuthority(a string) (string, string, bool) {
	if a == "" {
		return "", "", false
	}
	host, port := a, ""
	if strings.HasPrefix(a, "[") {
		end := strings.Index(a, "]")
		if end < 0 {
			return "", "", false
		}
		host, port = a[:end+1], strings.TrimPrefix(a[end+1:], ":")
		if a[end+1:] != "" && !strings.HasPrefix(a[end+1:], ":") {
			return "", "", false
		}
	} else if i := strings.Index(a, ":"); i >= 0 {
		// host:port (net.SplitHostPort's form without brackets); a second
		// colon is an IPv6 address without brackets, which no URL has.
		host, port = a[:i], a[i+1:]
		if port == "" || strings.Contains(port, ":") {
			return "", "", false
		}
	}
	if host == "" || strings.Trim(port, "0123456789") != "" {
		return "", "", false
	}
	return strings.ToLower(host), port, true
}
