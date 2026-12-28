package routes

import (
	"strings"
	"testing"
)

// TestSpringExpression decides Spring Security expressions for a request
// without a login; a form that is not read is never false.
func TestSpringExpression(t *testing.T) {
	for text, want := range map[string]struct {
		value springTruth
		beans int
	}{
		"hasRole('ADMIN')":                                 {springFalse, 0},
		"isAuthenticated()":                                {springFalse, 0},
		"permitAll":                                        {springTrue, 0},
		"permitAll()":                                      {springTrue, 0},
		"!isAuthenticated()":                               {springTrue, 0},
		"not isAnonymous()":                                {springFalse, 0},
		"hasRole('A') or hasAuthority('B')":                {springFalse, 0},
		"hasRole('A') || permitAll()":                      {springTrue, 0},
		"hasRole('A') or #id == principal.id":              {springUnknown, 0},
		"hasRole('A') and #id == principal.id":             {springFalse, 0},
		"#id == principal.id and hasRole('A')":             {springFalse, 0},
		"#id == principal.id && (hasRole('A'))":            {springFalse, 0},
		"(hasRole('A') and hasRole('B')) or isAnonymous()": {springTrue, 0},
		"@ss.may('a,(b')":                                  {springFalse, 1},
		"@ss.may('a') or @ss.may('b')":                     {springFalse, 2},
		"@ss.may('a') or #x > 1":                           {springUnknown, 0},
		"!@ss.may('a')":                                    {springUnknown, 0},
		"@ss.count('a') == 0":                              {springUnknown, 0},
		"hasRole('A') == false":                            {springUnknown, 0},
		"hasRole('ANONYMOUS')":                             {springUnknown, 0},
		"hasAuthority('ROLE_ANONYMOUS')":                   {springUnknown, 0},
		"hasRole(#role)":                                   {springUnknown, 0},
		"hasRole('{value}')":                               {springUnknown, 0},
		"denyAll()":                                        {springUnknown, 0},
		"hasPermission(#order, 'read')":                    {springUnknown, 0},
		"hasRole('A') ? true : false":                      {springUnknown, 0},
		"hasRole('A'":                                      {springUnknown, 0},
		"(hasRole('A')":                                    {springUnknown, 0},
		"":                                                 {springUnknown, 0},
	} {
		got := springExpression(text)
		if got.value != want.value || len(got.beans) != want.beans {
			t.Errorf("%q: %v with %d beans, want %v with %d", text, got.value, len(got.beans), want.value, want.beans)
		}
	}
}

// TestSpringRequestPath compares patterns of Spring's matchers with routes.
func TestSpringRequestPath(t *testing.T) {
	for _, c := range []struct {
		pattern, route string
		want           springTake
	}{
		{"/**", "/a/b", springTakesAll},
		{"/a/**", "/a", springTakesAll},
		{"/a/**", "/a/{id}/c", springTakesAll},
		{"/a/**", "/ab", springTakesNone},
		{"/a", "/a/b", springTakesNone},
		{"/a/*", "/a/{id}", springTakesAll},
		{"/a/*", "/a/{id}/c", springTakesNone},
		{"/a/{x}", "/a/b", springTakesAll},
		{"/a/{x:[0-9]+}", "/a/{id}", springTakesSome},
		{"/a/b", "/a/{id}", springTakesSome},
		{"/a/b", "/a/{number}", springTakesNone},
		{"/a/7", "/a/{number}", springTakesSome},
		{"/*.html", "/{page}", springTakesSome},
		{"/*.html", "/login", springTakesNone},
		{"/*.html", "/index.html", springTakesAll},
		{"/**/*.js", "/a/{number}", springTakesNone},
		{"/**/*.js", "/a/{name}", springTakesSome},
		{"/**/*.js", "/a/b", springTakesNone},
		{"/**/open", "/a/open", springTakesSome},
		{"/a/b/**", "/a/{*}", springTakesSome},
		{"/", "/", springTakesAll},
		{"/a", "/", springTakesNone},
		{"/a/", "/a", springTakesNone},
	} {
		q := springRequest{method: "GET", numbers: map[string]bool{"number": true}}
		for _, s := range strings.Split(c.route, "/") {
			if s != "" {
				q.segments = append(q.segments, s)
			}
		}
		if got := q.path(c.pattern); got != c.want {
			t.Errorf("%s on %s: %v, want %v", c.pattern, c.route, got, c.want)
		}
	}
}
