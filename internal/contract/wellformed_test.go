package contract

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	schemas "github.com/graphvein/graphvein/docs/contract/v1"
)

// TestWellFormedAgreesWithTheSchemas gives random values to every field of a
// valid record: wellFormed accepts it exactly when its schema does, apart
// from attributes that do not come from encoding/json alone, which it leaves
// to the schema.
func TestWellFormedAgreesWithTheSchemas(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	pick := func(of ...string) string { return of[r.Intn(len(of))] }
	hex := func(n int) string { return strings.Repeat("a9", n/2) }
	path := func() string {
		return pick("a.go", "a/b c.ts", ".", "..", "", "/a", "a:b", `a\b`, "a\nb", "a\rb", "a\x00b", "é/ü.py", "a//b", " ", "\u2028", "a\n")
	}
	kind := func() string { return pick("function", "a1_", "", "A", "1a", "_a", "a-b", "é", "a\n", "a") }
	identity := func() string {
		return pick("function:a.go#F", "function:a/b%20c.ts#x%2Fy~", "function:a.go#", ":a#b", "function#a", "function:a", "function:a#b#c", "function:a:b#c", "f:a b#c", "f:a#b/c", "F:a#b", "f:é#b", "f:a#b\n", "")
	}
	hash := func() string {
		return pick("sha256:"+hex(64), "sha256:"+hex(62), "sha256:"+hex(66), "sha256:"+strings.ToUpper(hex(64)), "sha1:"+hex(64), hex(64), "", "sha256:"+hex(64)+"\n")
	}
	number := func() int { return []int{-1, 0, 1, 2, 5, 6, 1 << 40}[r.Intn(7)] }
	span := func() Span { return Span{number(), number(), number(), number()} }
	type named struct {
		A string `json:"a,omitempty"`
		B []int  `json:"b"`
	}
	type deep struct{ Next *deep }
	type open struct{ V any }
	plain := []any{nil, true, "x", 1, int64(1), 1.5, []string{"a"}, []any{1, "a", nil}, map[string]any{"a": []any{}}, []map[string]any{{"a": 1}}, map[string]string{"a": "b"}, named{}, &named{}, []named{{}}, map[string]named{}, uint8(1)}
	others := []any{json.RawMessage(`{"a":1}`), []any{json.RawMessage(`1`)}, time.Time{}, &deep{Next: &deep{}}, open{V: 1}, map[int]string{1: "a"}}
	accepted, refused := 0, 0
	for i := range 200000 {
		odd := false
		// change replaces one field in three, so that many records stay valid.
		change := func(f func()) {
			if r.Intn(6) == 0 {
				f()
			}
		}
		var record any
		switch i % 4 {
		case 0:
			v := File{Type: "file", Path: "a.go", Language: "go", Precision: "precise", ContentHash: "sha256:" + hex(64)}
			change(func() { v.Type = pick("file", "node", "") })
			change(func() { v.Path = path() })
			change(func() { v.Language = pick("go", "") })
			change(func() { v.Precision = pick("best_effort", "", "Precise") })
			change(func() { v.Size = int64(number()) })
			change(func() { v.ContentHash = hash() })
			change(func() { v.GitBlobOID = pick("", hex(40), hex(64), hex(42), strings.ToUpper(hex(40)), hex(40)+"\n") })
			record = v
		case 1:
			v := Node{Type: "node", Identity: "function:a.go#F", Kind: "function", Level: 4, Name: "F", QualifiedName: "F", File: "a.go", ContentHash: "sha256:" + hex(64), Attributes: map[string]any{}}
			change(func() { v.Type = pick("node", "edge", "") })
			change(func() { v.Identity = identity() })
			change(func() { v.Kind = kind() })
			change(func() { v.Level = number() })
			change(func() { v.Name = pick("", "x", "\x00") })
			change(func() { v.QualifiedName = pick("", "x", "\x00") })
			change(func() { v.File = path() })
			change(func() { s := span(); v.Span = &s })
			change(func() { v.ContentHash = hash() })
			change(func() { v.Attributes = nil })
			if v.Attributes != nil {
				change(func() { v.Attributes["a"] = plain[r.Intn(len(plain))] })
				change(func() { v.Attributes["b"], odd = others[r.Intn(len(others))], true })
			}
			record = v
		case 2:
			v := Edge{Type: "edge", Kind: "calls", Source: "function:a.go#F", Target: "function:a.go#F", Provenance: "fact", Confidence: 1, Evidence: []Evidence{}}
			change(func() { v.Type = pick("edge", "node", "") })
			change(func() { v.Kind = kind() })
			change(func() { v.Source = identity() })
			change(func() { v.Target = identity() })
			change(func() { v.Provenance = pick("fact", "inferred", "assessment", "agent_proposed", "", "guess") })
			change(func() { v.Confidence = []float64{-0.1, 0, 0.3, 1, 1.1, 1e300}[r.Intn(6)] })
			change(func() { v.Evidence = nil })
			change(func() { v.Evidence = append(v.Evidence, Evidence{path(), span()}) })
			change(func() { v.Evidence = append(v.Evidence, Evidence{"a.go", Span{StartLine: 1, EndLine: 1}}) })
			record = v
		case 3:
			v := Diagnostic{Type: "diagnostic", File: "a.go", Severity: "error", Code: "c", Message: "m"}
			change(func() { v.Type = pick("diagnostic", "file", "") })
			change(func() { v.File = path() })
			change(func() { v.Severity = pick("info", "warning", "error", "", "Error") })
			change(func() { v.Code = pick("", "c") })
			change(func() { v.Message = pick("", "m\n") })
			record = v
		}
		data, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		_, typ, err := structure(data, false)
		// A record that says it is of another type is judged as that type.
		schema := err == nil && typ == map[int]string{0: "file", 1: "node", 2: "edge", 3: "diagnostic"}[i%4]
		got := wellFormed(typed(record))
		if got && !schema || !got && schema && !odd || got && odd {
			t.Fatalf("wellFormed is %v, the schema %v: %s", got, err, data)
		}
		if got {
			accepted++
		} else {
			refused++
		}
	}
	if accepted < 20000 || refused < 20000 {
		t.Errorf("%d records accepted, %d refused", accepted, refused)
	}
}

// TestWellFormedFollowsTheSchemas: wellFormed restates these schemas. After a
// change of one, change wellFormed and the test above with it, then the sum.
func TestWellFormedFollowsTheSchemas(t *testing.T) {
	for name, want := range map[string]string{
		"file": "33b9bb625e5f9f6453391f9c222a772f2f3488034b431e112f037db2f77b2b4d", "node": "f40bd4a45e333df8cf15721bd4cf24fd21e0a4ec172aedd44a00f24ebe8367db", "edge": "5a8fde3ef2a6b7203a290a6be2b3a31718412f0d8fff1c49e4406d75af0547ec", "diagnostic": "d51520dc98450e4f46187f0feec72c14936bdba00f5884d904e61ab0a289473f",
	} {
		data, err := schemas.Files.ReadFile(name + ".schema.json")
		if err != nil {
			t.Fatal(err)
		}
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != want {
			t.Errorf("%s.schema.json has the sum %s: does wellFormed still say the same?", name, got)
		}
	}
}
