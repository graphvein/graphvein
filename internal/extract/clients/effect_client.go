package clients

import (
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// LibraryEffect is the library of a request of Effect's HTTP client.
const LibraryEffect = outbound.LibraryEffect

// EffectRequest is a request of Effect's HTTP client (rows EH-Q1 to EH-Q8 of
// docs/extract/effect-http.md), read by internal/extract/effectrpc because
// clients and requests are values that services and functions hand on. URL and
// Method are read where the call stands.
type EffectRequest struct {
	URL, Method facts.RouteExpr
	// Base is what the client puts before the address.
	Base *EffectBase
	// Unread marks a request whose address a step changes that is not read.
	Unread bool
}

// unreadClient is what a link leaves out when the client that sends a request is
// not known: only the whole path of a route matches then (row EH-Q6).
const unreadClient = "the base address of the HttpClient"

// EffectBase is the text a client puts before the address of a request.
type EffectBase struct {
	File  string
	Scope int
	Value facts.RouteExpr
	// Plain marks @effect/platform, which puts no slash between a base and a
	// path without one; effect 4 does.
	Plain bool
	// Env and Default are the environment variable the base is read from and
	// its default (row EH-Q8).
	Env     string
	Default *string
}

// SiteKey names the place of a call in the maps of requests.
func SiteKey(file string, s contract.Span) string { return siteKey(file, s) }

// effectRequest gives a request read from an Effect program.
func (r *resolver) effectRequest(file string, c facts.ClientCall) (request, bool) {
	e, ok := r.effects[siteKey(file, c.Span)]
	if !ok {
		return request{}, false
	}
	return request{library: LibraryEffect, url: e.URL, method: e.Method, effect: &e}, true
}

// effectJoin puts the base of the client before the address (row EH-Q5). It
// returns the address, the join of a base that is not a constant, and false
// when the result is not known.
func (r *resolver) effectJoin(file string, scope int, q request, pieces []piece, u urlResult) (urlResult, string, bool) {
	base := q.effect.Base
	if q.effect.Unread {
		return u, "", false
	}
	if base == nil {
		if u.valid && u.origin == "" && u.expression == "page-relative" || u.valid && u.origin == "" && u.base == "none" {
			// Row EH-Q6: only a path. The client that sends it has the rest.
			u.base, u.expression, u.source, u.open = "unresolved", "HttpClient", nil, unreadClient
			return u, "", len(pieces) > 0 && pieces[0].literal && strings.HasPrefix(pieces[0].text, "/")
		}
		return u, "", true
	}
	if !u.valid || u.origin != "" || len(pieces) == 0 || !pieces[0].literal {
		// A base before a whole address gives no address.
		return u, "", false
	}
	slash := strings.HasPrefix(pieces[0].text, "/")
	if text, ok := r.literal(base.File, base.Scope, base.Value, nil); ok {
		if !absolute.MatchString(text) || strings.ContainsAny(text, "?#") || base.Plain && !slash && !strings.HasSuffix(text, "/") {
			return u, "", false
		}
		input := append([]piece(nil), pieces...)
		input[0].text = strings.TrimPrefix(input[0].text, "/")
		joined := r.template(file, scope, append([]piece{{literal: true, text: strings.TrimSuffix(text, "/") + "/"}}, input...))
		joined.base = "literal"
		if base.Value.Kind != "literal" {
			joined.base = "constant"
		}
		return joined, "", joined.valid
	}
	if base.Plain && !slash {
		return u, "", false
	}
	u.base, u.open = "unresolved", ""
	if base.Env != "" {
		u.expression = "process.env." + base.Env
		if base.Default != nil {
			u.expression += "??" + strconv.Quote(*base.Default)
		}
		u.source = nil
	} else {
		u.expression = compact(base.Value.Text)
		u.source = &baseSource{file: base.File, scope: base.Scope, value: base.Value}
	}
	return u, outbound.JoinEffect, true
}
