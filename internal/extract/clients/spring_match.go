package clients

import (
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/routes"
)

// Matching rules of Spring MVC routes (rows SM-L2 to SM-L5 of
// docs/contract/claims/spring-mvc.md): a value a variable's expression
// refuses, and which of several patterns Spring calls.

// variableExpression compiles a path variable's Java regular expression
// when Go's syntax reads it the same way: no character class inside
// another, no group modifier, nothing one of the two languages reads
// differently. nil for every other expression.
func variableExpression(expression string) *regexp.Regexp {
	inClass := false
	for i := 0; i < len(expression); i++ {
		switch expression[i] {
		case '\\':
			i++
			if i >= len(expression) || !strings.ContainsRune(`dDwW.-+*?()[]{}|^$\/`, rune(expression[i])) {
				return nil
			}
		case '[':
			if inClass {
				return nil
			}
			inClass = true
			if i+1 < len(expression) && expression[i+1] == ']' || strings.HasPrefix(expression[i:], "[^]") {
				return nil
			}
		case ']':
			if !inClass {
				return nil
			}
			inClass = false
		case '&':
			if inClass {
				return nil
			}
		case '(':
			if !inClass && strings.HasPrefix(expression[i:], "(?") && !strings.HasPrefix(expression[i:], "(?:") {
				return nil
			}
		case '^', '$':
			if !inClass && !(i == 0 && expression[i] == '^') && !(i == len(expression)-1 && expression[i] == '$') {
				return nil
			}
		}
	}
	re, err := regexp.Compile(`^(?:` + expression + `)$`)
	if err != nil {
		return nil
	}
	return re
}

// springValues checks the literal call segments that stand at the route's
// variables with an expression: refused when one cannot match, open when a
// value is not known or an expression is not evaluated (SM-V3 then says
// that the value matches).
func springValues(patterns map[string]string, route, call []string) (refused, open bool) {
	for i, s := range route {
		if i >= len(call) || !param(s) || strings.HasPrefix(s, "{*") {
			continue
		}
		expression, has := patterns[s[1:len(s)-1]]
		if !has || expression == ".+" || expression == ".*" || expression == "[^/]+" {
			continue
		}
		value := call[i]
		plain := strings.IndexFunc(value, func(r rune) bool { return r > 126 || r < 33 || strings.ContainsRune("{}%;", r) }) < 0
		re := variableExpression(expression)
		if !plain || re == nil {
			open = true
			continue
		}
		if !re.MatchString(value) {
			return true, false
		}
	}
	return false, open
}

// springRank is what Spring's pattern comparators look at.
type springRank struct {
	catchAll             bool
	variables, wildcards int
	length               int
	slash                bool
	// counted is set when an expression holds a character Spring 5's older
	// matcher counts as a variable or a wildcard.
	counted bool
}

func rankOf(p routePath) springRank {
	r := springRank{slash: p.TrailingSlash}
	for _, expression := range p.VariablePatterns {
		r.counted = r.counted || strings.ContainsAny(expression, "{}*")
	}
	for _, s := range segments(p.Template) {
		r.length++
		switch {
		case strings.HasPrefix(s, "{*"):
			r.catchAll = true
			r.length += 2
		case param(s) && slices.Contains(p.Wildcards, s[1:len(s)-1]):
			r.wildcards++
			r.length++
		case param(s):
			r.variables++
			r.length++
		default:
			r.length += len(s)
		}
	}
	return r
}

// compareSpring orders two patterns that take one request: negative when
// Spring calls a, positive when it calls b, 0 when it refuses to choose.
// known is false when the two matchers Spring 5 has, or an unknown version,
// may choose differently.
func compareSpring(a, b springRank, major6, major5 bool) (order int, known bool) {
	if a.catchAll != b.catchAll {
		if a.catchAll {
			return 1, true
		}
		return -1, true
	}
	after := func(x, y int) int {
		if x != 0 {
			return x
		}
		return y
	}
	full := func(r springRank) int {
		if r.slash {
			return r.length + 1
		}
		return r.length
	}
	score := a.variables + 100*a.wildcards - b.variables - 100*b.wildcards
	path := after(score, full(b)-full(a))
	ant := after(a.variables+a.wildcards-b.variables-b.wildcards, after(b.length-a.length, a.wildcards-b.wildcards))
	if a.catchAll {
		path, ant = after(b.length-a.length, score), b.length-a.length
	}
	// PathPattern, the only matcher from Spring 6: a wildcard weighs a
	// hundred variables; then the longer pattern.
	if major6 {
		return path, true
	}
	if a.counted || b.counted {
		return 0, false
	}
	if a.variables+a.wildcards+b.variables+b.wildcards == 0 && !a.catchAll {
		// Two fixed paths that differ in the slash: the one the request
		// names exactly is looked up first.
		return path, true
	}
	// AntPathMatcher, Spring 5's older one: variables and wildcards count
	// alike; then the longer pattern, then fewer wildcards.
	same := path < 0 && ant < 0 || path > 0 && ant > 0 || path == 0 && ant == 0
	if !major5 && (a.wildcards > 0 || b.wildcards > 0) {
		return 0, false
	}
	return path, same
}

// springChoice is what Spring's own order says about the Spring paths that
// take a call: the paths another one outranks, and those the order does not
// settle, which share one score so that the call stays ambiguous.
type springChoice struct {
	outranked map[string]bool
	shared    map[string]int
}

func springKey(identity string, p routePath) string {
	slash := ""
	if p.TrailingSlash {
		slash = "/"
	}
	return identity + "\x00" + p.Template + slash
}

// springChoices compares every Spring path a call reaches.
func (m matcher) springChoices(method string, call []string, slash, test bool) springChoice {
	out := springChoice{outranked: map[string]bool{}, shared: map[string]int{}}
	type candidate struct {
		key            string
		rank           springRank
		literals       int
		major6, major5 bool
		application    string
	}
	var list []candidate
	for _, r := range m {
		if r.framework != routes.SpringFramework || r.method != method && r.method != "ANY" && !(method == "HEAD" && r.method == "GET") {
			continue
		}
		for _, p := range r.paths {
			if p.Template == "" || p.Scope == "test" && !test || otherSlashForm(r, p, slash) {
				continue
			}
			variants := [][]string{segments(p.Template)}
			if p.Optional && len(variants[0]) > 0 {
				variants = append(variants, variants[0][:len(variants[0])-1])
			}
			for _, route := range variants {
				score, match := pathScore(call, route)
				if !match {
					continue
				}
				if refused, _ := springValues(p.VariablePatterns, route, call); refused {
					continue
				}
				list = append(list, candidate{springKey(r.identity, p), rankOf(p), score, r.slashMatch != nil && !*r.slashMatch, r.slashMatch != nil && *r.slashMatch, r.application})
				break
			}
		}
	}
	for i, a := range list {
		for _, b := range list[i+1:] {
			if a.key == b.key {
				continue
			}
			order, known := compareSpring(a.rank, b.rank, a.major6 && b.major6, a.major5 && b.major5)
			if a.application != b.application || a.application == "" {
				// Two applications, or a route that names none: each answers
				// its own requests, and nothing says which one is called.
				known = false
			}
			switch {
			case !known:
				top := max(a.literals, b.literals, out.shared[a.key], out.shared[b.key])
				out.shared[a.key], out.shared[b.key] = top, top
			case order < 0:
				out.outranked[b.key] = true
			case order > 0:
				out.outranked[a.key] = true
			default:
				// Spring refuses to choose.
				top := max(a.literals, b.literals, out.shared[a.key], out.shared[b.key])
				out.shared[a.key], out.shared[b.key] = top, top
			}
		}
	}
	return out
}
