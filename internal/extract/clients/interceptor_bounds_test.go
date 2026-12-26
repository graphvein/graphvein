package clients

import (
	"fmt"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// TestInterceptorWorkBounded counts the work of rows IW-1 to IW-U on shapes
// that name thousands of interceptors: the readings, the bytes of the trees
// loaded and names walked, and the steps of the conditions.
func TestInterceptorWorkBounded(t *testing.T) {
	const n = 3000
	var uses, functions strings.Builder
	for i := range n {
		fmt.Fprintf(&uses, "a.interceptors.request.use(f%d);\n", i)
		fmt.Fprintf(&functions, "export function f%d(c) { g%d(c); c.url = '/v' + c.url; return c; }\n", i, i)
	}
	shapes := map[string]map[string][]byte{
		"functions of the file": {"a.js": []byte("const a = {};\n" + uses.String() + functions.String())},
		"inline":                {"a.js": []byte(strings.Repeat("a.interceptors.request.use((c) => { c.url = '/v' + c.url; return c; });\n", n))},
	}
	for name, sources := range shapes {
		r := &resolver{sources: sources, texts: newSourceTexts(), modules: typescript.NewModuleResolver(map[string]facts.Facts{}, nil)}
		r.syntax = newSyntaxCache(nil)
		src := string(sources["a.js"])
		read := 0
		for at := 0; ; at++ {
			next := strings.Index(src[at:], "interceptors")
			if next < 0 {
				break
			}
			at += next
			if _, _, ok := r.interceptorEffects("a.js", at); ok {
				read++
			}
		}
		if read > maxInterceptors || r.treeBytes > maxTreeBytes+maxInterceptors*len(src) {
			t.Errorf("%s: %d interceptors read, %d bytes walked", name, read, r.treeBytes)
		}
		t.Logf("%s: %d of %d read, %d bytes walked", name, read, n, r.treeBytes)
	}
	test := addressTest{kind: "match", text: `(a|b|[c-z]*x){5,20}q.*y[^k]*(foo|bar){3}`}
	x := piece{expression: expr{Kind: "identifier", Name: "x"}}
	steps := 0
	for range 20000 {
		test.holds([]piece{{literal: true, text: "/v/"}, x, {literal: true, text: "/abc/"}, x, {literal: true, text: "/foo"}}, &steps)
	}
	if steps > maxMatchSteps+40000 {
		t.Errorf("%d steps of conditions, over the bound of %d", steps, maxMatchSteps)
	}
}
