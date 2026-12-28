package clients

import (
	"math/rand"
	"strings"
	"testing"
)

// TestPatternSigns: a text without the sign of a pattern has no match of it,
// so leaving the search out changes nothing.
func TestPatternSigns(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	pieces := []string{"require", "import", "axios", "defaults", "interceptors", "const", "let", "function", "class", "(", "(", ")", "[", "]", "'", "\"", "`", " ", "\n", "\t", "\f", "\v", "\u00a0", "{", "}", "=", ".", "$", "x", "requires"}
	forms := []string{"const x = require('", " require (\n'", "import (", "class axios ", ".defaults", "['interceptors']", "let {a} = require( \""}
	for name, p := range map[string]filePattern{"auditName": auditName, "computedName": computedName, "requireString": requireString, "axiosBinding": axiosBinding, "requireBinding": requireBinding, "dynamicLoad": dynamicLoad} {
		matched, without := 0, 0
		for range 40000 {
			var b strings.Builder
			for range 1 + r.Intn(6) {
				if r.Intn(8) == 0 {
					b.WriteString(forms[r.Intn(len(forms))])
				} else {
					b.WriteString(pieces[r.Intn(len(pieces))])
				}
			}
			text := b.String()
			found, sign := p.re.MatchString(text), p.sign(text)
			if found && !sign {
				t.Fatalf("%s matches %q, which has no sign of it", name, text)
			}
			if found {
				matched++
			}
			if !sign {
				without++
			}
		}
		if matched < 100 || without < 100 {
			t.Errorf("%s: %d texts matched, %d without the sign", name, matched, without)
		}
	}
}
