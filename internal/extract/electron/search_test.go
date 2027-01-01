package electron

import (
	"math/rand"
	"regexp"
	"strings"
	"testing"
)

// TestSearches compares the searches with the patterns they stand for, on
// texts put together at random from the pieces that matter.
func TestSearches(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	pieces := []string{"api", "$", ".", "?", "!", "=", "==", "=>", "+=", "??=", "||=", " ", "\n", "\t", "this", "x", "y9", "window", "globalThis", "self", "as any", ")", "(", "]", "[", "{", "}", ";", ",", "\"", "'", "import", "require", "from", "mod", "\"mod\"", "'mod'", "import(", "require (", "const", "é", "\xff", ":", "/", "-", "@", strings.Repeat("a b ", 18), strings.Repeat("é ", 28)}
	first := func(pattern string) func(string) bool {
		p := regexp.MustCompile(pattern)
		return func(s string) bool {
			for at := 0; at <= len(s); {
				m := p.FindStringSubmatchIndex(s[at:])
				if m == nil {
					return false
				}
				// The name is read from its start, whatever stood before.
				from := at + m[2]
				for from > 0 && (wordByte(s[from-1]) || s[from-1] == '$') && (wordByte(s[from]) || s[from] == '$') {
					from--
				}
				if s[from:at+m[3]] != "this" {
					return true
				}
				at += m[3]
			}
			return false
		}
	}
	sets := first(`([\w$]+|[)\]!])\s*\??\.api\s*(?:\?\?|\|\||&&|\+)?=(?:[^=>]|$)`)
	names := first(`([\w$]+|[)\]!?])\s*\.\s*api\b`)
	run, top := regexp.MustCompile(`\b(?:import|require)\s*\(\s*["']mod["']`), regexp.MustCompile(`(?:\bfrom|\bimport)\s*["']mod["']`)
	all := []string{"api", "y9"}
	window, fast := windowPattern(all), newWindowNames(all)
	dynamic := regexp.MustCompile(`\b(?:import|require)\(\s*["']([^"'\n]+)["']\s*\)`)
	word := regexp.MustCompile(`\bapi\b`)
	loads := func(s string) string {
		var out []string
		for _, m := range dynamic.FindAllStringSubmatch(s, -1) {
			out = append(out, m[1])
		}
		return strings.Join(out, "\x00")
	}
	seen := map[string]int{}
	for i := 0; i < 150000; i++ {
		var b strings.Builder
		for n := 1 + r.Intn(14); n > 0; n-- {
			b.WriteString(pieces[r.Intn(len(pieces))])
		}
		s := b.String()
		for _, c := range []struct {
			what      string
			got, want bool
		}{
			{"setsMember", setsMember([]byte(s), "api"), sets(s)},
			{"namesMember", namesMember([]byte(s), "api"), names(s)},
			{"importsAtRun", importsAtRun([]byte(s), "mod"), run.MatchString(s) && !top.MatchString(s)},
			{"dynamicLoads", strings.Join(dynamicLoads([]byte(s)), "\x00") == loads(s), true},
			{"hasWord", hasWord([]byte(s), "api"), word.MatchString(s)},
			{"window", fast.in([]byte(s)), window.MatchString(s)},
		} {
			if c.got != c.want {
				t.Fatalf("%s of %q: %v, the pattern says %v", c.what, s, c.got, c.want)
			}
			if c.got {
				seen[c.what]++
			}
		}
	}
	for _, what := range []string{"setsMember", "namesMember", "importsAtRun", "window"} {
		if seen[what] < 5 {
			t.Errorf("%s was true %d times only", what, seen[what])
		}
	}
}
