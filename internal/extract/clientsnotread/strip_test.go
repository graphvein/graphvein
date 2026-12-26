package clientsnotread

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestStripAsExpressions compares the two walks with the expressions they
// stand for, which walk to the end of the text again for every opener that
// nothing closes.
func TestStripAsExpressions(t *testing.T) {
	stripped := regexp.MustCompile("(?s)/\\*.*?\\*/|'(?:[^'\\\\\\n]|\\\\.)*'|\"(?:[^\"\\\\\\n]|\\\\.)*\"")
	holes := regexp.MustCompile(`(?s)\{\{.*?\}\}|\{%.*?%\}|<%.*?%>|<\?.*?\?>|\$\{[^}]*\}`)
	parts := []string{"/*", "*/", "'", "'", "\"", "\"", "\\", "\n", "a", "/", "*", "{{", "}}", "{%", "%}", "<%", "%>", "<?", "?>", "${", "}", "{", "é"}
	r := rand.New(rand.NewPCG(7, 8))
	mark := func(s string) string { return "<" + s + ">" }
	for range 200000 {
		var b strings.Builder
		for range r.IntN(16) {
			b.WriteString(parts[r.IntN(len(parts))])
		}
		s := b.String()
		if got, want := withoutStrings(s), stripped.ReplaceAllString(s, " "); got != want {
			t.Fatalf("%q: %q, want %q", s, got, want)
		}
		if got, want := replaceTemplates(s, mark), holes.ReplaceAllStringFunc(s, mark); got != want {
			t.Fatalf("%q: %q, want %q", s, got, want)
		}
	}
}

// TestStoredCalls compares the merged places with a look at every call.
func TestStoredCalls(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	for range 3000 {
		var spans []contract.Span
		for range r.IntN(6) {
			s := contract.Span{StartLine: 1 + r.IntN(4), StartColumn: r.IntN(6)}
			s.EndLine, s.EndColumn = s.StartLine+r.IntN(2), r.IntN(6)
			if s.EndLine == s.StartLine {
				s.EndColumn = s.StartColumn + 1 + r.IntN(4)
			}
			spans = append(spans, s)
		}
		c := newCollector("", spans)
		for line := 1; line < 7; line++ {
			for column := range 11 {
				want := false
				for _, s := range spans {
					after := line > s.StartLine || line == s.StartLine && column >= s.StartColumn
					want = want || after && (line < s.EndLine || line == s.EndLine && column < s.EndColumn)
				}
				if got := c.stored(line, column); got != want {
					t.Fatalf("%v at %d:%d: %v, want %v", spans, line, column, got, want)
				}
			}
		}
	}
}
