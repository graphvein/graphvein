package clients

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/testscope"
)

// TestCodeTextIndex compares the answers of the index with a walk over the
// text, on random texts that are often unbalanced.
func TestCodeTextIndex(t *testing.T) {
	parts := []string{"(", ")", "[", "]", "{", "}", "a", "b1", "$", ".", ";", "\n", " ", strings.Repeat(" ", 70), strings.Repeat("\n", 65)}
	r := rand.New(rand.NewPCG(3, 4))
	for range 20000 {
		var b strings.Builder
		for range r.IntN(20) {
			b.WriteString(parts[r.IntN(len(parts))])
		}
		code := b.String()
		c := newCodeText(code)
		for i := 0; i <= len(code); i++ {
			if got, want := c.before(i), strings.TrimRight(code[:i], " \t\r\n"); got != want {
				t.Fatalf("%q before %d: %q, want %q", code, i, got, want)
			}
			if got, want := c.after(i), strings.TrimLeft(code[i:], " \t\r\n"); got != want {
				t.Fatalf("%q after %d: %q, want %q", code, i, got, want)
			}
			if got, want := c.lineStart(i), strings.LastIndexByte(code[:i], '\n')+1; got != want {
				t.Fatalf("%q line of %d: %d, want %d", code, i, got, want)
			}
			if got, want := c.enclosingOpen(i), walkOut(code, i); got != want {
				t.Fatalf("%q around %d: %d, want %d", code, i, got, want)
			}
			if i == len(code) || !strings.ContainsRune("([{", rune(code[i])) {
				continue
			}
			got, ok := c.closeOf(i)
			want, wantOK := closeOf(code, i)
			if got != want && ok || ok != wantOK {
				t.Fatalf("%q close of %d: %d %v, want %d %v", code, i, got, ok, want, wantOK)
			}
			if back, _ := c.openOf(got); ok && back != i {
				t.Fatalf("%q open of %d: %d, want %d", code, got, back, i)
			}
		}
		for range 6 {
			if got, want := fmt.Sprint(c.occurrences("a")), fmt.Sprint(nameOccurrences(code, "a")); got != want {
				t.Fatalf("%q: %s, want %s", code, got, want)
			}
		}
	}
}

func walkOut(code string, at int) int {
	level := 0
	for i := at - 1; i >= 0; i-- {
		switch code[i] {
		case ')', ']', '}':
			level++
		case '(', '[', '{':
			if level == 0 {
				return i
			}
			level--
		}
	}
	return -1
}

// TestRegexScan compares regexScan, which keeps what a failed walk saw, with
// a walk per slash.
func TestRegexScan(t *testing.T) {
	parts := []string{"/", "/", "[", "]", "\\", "a", "\n"}
	r := rand.New(rand.NewPCG(5, 6))
	for range 50000 {
		var b strings.Builder
		for range r.IntN(24) {
			b.WriteString(parts[r.IntN(len(parts))])
		}
		text := []byte(b.String())
		kept := regexScan{b: text}
		for i := range text {
			if text[i] != '/' {
				continue
			}
			got, ok := kept.end(i)
			want, wantOK := (&regexScan{b: text}).end(i)
			if got != want || ok != wantOK {
				t.Fatalf("%q at %d: %d %v, want %d %v", text, i, got, ok, want, wantOK)
			}
		}
	}
}

// hardShapes are texts of about n bytes that made a reading walk the file
// once per name, bracket, line, string or call.
var hardShapes = map[string]func(n int) string{
	// A webpack-like bundle in one line: short names used everywhere, one
	// statement around everything.
	"minified": func(n int) string {
		return "!function(e){" + repeat(n, func(i int) string {
			return fmt.Sprintf("%d:function(e,t,n){var r=n(%d),o=r.defaults,i=function(e){return e.url=t(e)};e.exports=r.create({defaults:o}),r.interceptors.request.use(i),t.a%d=o.baseURL||r.defaults.adapter},", i, i+1, i)
		}) + "}(this);"
	},
	"one name bound in nested patterns": func(n int) string {
		return "f(" + strings.Repeat("[", 400) + repeat(n, func(int) string { return "a,{b:a}," }) + strings.Repeat("]", 400) + ");x.defaults=a;"
	},
	"comma list": func(n int) string {
		return "a.defaults" + repeat(n, func(i int) string { return fmt.Sprintf(",b%d.defaults", i) })
	},
	"nested blocks": func(n int) string {
		return repeat(n/2, func(int) string { return "if(a){a.defaults.url=b;" }) + strings.Repeat("}", n/50)
	},
	"nested calls": func(n int) string {
		return repeat(n/2, func(int) string { return "f(a.defaults," }) + strings.Repeat(")", n/30)
	},
	"unclosed brackets": func(n int) string { return repeat(n, func(int) string { return "({[a.defaults " }) },
	"blank lines": func(n int) string {
		return "a.defaults" + strings.Repeat("\n", n/2) + repeat(n/2, func(int) string { return "\n\n\nb\n.defaults" })
	},
	"functions that call each other": func(n int) string {
		return repeat(n, func(i int) string {
			return fmt.Sprintf("function f%d(c){return f%d(c)}\nx.interceptors.request.use(f%d);\n", i, i+1, i)
		})
	},
	"unclosed regexes":   func(n int) string { return "x.defaults=" + strings.Repeat("(/[ ", n/4) },
	"escaped quotes":     func(n int) string { return "x.defaults;'" + strings.Repeat("\\'", n/2) },
	"unclosed templates": func(n int) string { return "x.defaults;" + strings.Repeat("`${", n/3) },
	"long string":        func(n int) string { return "const s = '" + strings.Repeat("ab ", n/3) + "';\nx.defaults = s;\n" },
	"an alias per statement": func(n int) string {
		return repeat(n, func(i int) string { return fmt.Sprintf("const d%d=axios.defaults;d%d.timeout=1;", i, i) }) + "axios.defaults.url = 1;"
	},
	"loads that give one name": func(n int) string {
		return "x.defaults.url = 1;" + repeat(n, func(int) string { return "import('./m1').then(m=>m.go(api));" })
	},
	"module loads": func(n int) string {
		return repeat(n, func(i int) string {
			return fmt.Sprintf("const e = require('./m%d'); const t = e.defaults; t.url = e;\n", i)
		})
	},
}

func repeat(n int, piece func(int) string) string {
	var b strings.Builder
	for i := 0; b.Len() < n; i++ {
		b.WriteString(piece(i))
	}
	return b.String()
}

// TestAuditStepsBounded bounds the steps of the audit, not its time: for a
// file of any shape they stay within the file's allowance (one more reading
// of one occurrence may start before it is noticed), so a file eight times
// as long takes at most eight times the allowance, never a multiple of it.
func TestAuditStepsBounded(t *testing.T) {
	for name, shape := range hardShapes {
		t.Run(name, func(t *testing.T) {
			for _, size := range []int{1 << 16, 1 << 19, 2 << 20} {
				src := shape(size)
				texts := newSourceTexts()
				sources := map[string][]byte{"a.js": []byte(src)}
				a := auditAxios(sources, testscope.Rules{}, nil, nil, nil, texts)
				if !a.refused() {
					t.Errorf("%d bytes: nothing found", len(src))
				}
				steps := texts.text(src).steps
				if steps.used > steps.limit+steps.limit/4 {
					t.Errorf("%d bytes took %d steps, over the allowance of %d", len(src), steps.used, steps.limit)
				}
				t.Logf("%d bytes: %d steps a byte, given up: %v, %d places", len(src), steps.used/len(src), texts.text(src).spent(), len(a.findings))
			}
		})
	}
}

// TestTrackingStepsBounded is the same bound for the readings that follow
// names through a file: the tracking of axios objects and the module loads.
func TestTrackingStepsBounded(t *testing.T) {
	for name, shape := range hardShapes {
		t.Run(name, func(t *testing.T) {
			src := "import axios from 'axios';\nconst e = axios.create(); let a = e, x = e, r = e;\n" + shape(1<<17)
			r := &resolver{sources: map[string][]byte{"a.js": []byte(src)}, texts: newSourceTexts()}
			a := r.runAudit()
			r.dynamicallyLoaded("a.js", testscope.Rules{})
			if !a.refused() {
				t.Error("nothing found")
			}
			steps := r.texts.text(src).steps
			if steps.used > steps.limit+steps.limit/4 {
				t.Errorf("%d bytes took %d steps, over the allowance of %d", len(src), steps.used, steps.limit)
			}
			t.Logf("%d steps a byte, given up: %v, %d places", steps.used/len(src), r.texts.text(src).spent(), len(a.findings))
		})
	}
}
