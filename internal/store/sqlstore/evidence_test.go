package sqlstore

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestEvidenceFiles compares the files cut out of a stored edge with those of
// the decoded one.
func TestEvidenceFiles(t *testing.T) {
	span := contract.Span{StartLine: 1, EndLine: 2, EndColumn: 3}
	edge := func(source string, files ...string) contract.Edge {
		e := contract.Edge{Type: "edge", Kind: "calls", Source: source, Target: "b", Provenance: "fact", Confidence: 1, Evidence: []contract.Evidence{}}
		for _, f := range files {
			e.Evidence = append(e.Evidence, contract.Evidence{File: f, Span: span})
		}
		return e
	}
	payloads := []string{`{"evidence" : [ {"span":{}, "file" : "spaced.go"} ]}`, `{"evidence":null}`, `{}`,
		`{"evidence":[{"file":"a.go","span":{"start_line":1}},{"extra":1,"file":"b.go"}]}`}
	for _, e := range []contract.Edge{edge("a"), edge("a", "x.go"), edge("a", "x.go", "dir/y.go", "x.go"), edge("a", `q"uote.go`, "z.go"), edge("a", `back\slash`),
		edge(`","evidence":[{"file":"no.go","span":{}}]`, "é.go"), edge("a", "a}}]}.go"), edge("a", "<&>.go")} {
		data, err := payload(e)
		if err != nil {
			t.Fatal(err)
		}
		payloads = append(payloads, data)
	}
	for _, data := range payloads {
		var decoded contract.Edge
		if err := json.Unmarshal([]byte(data), &decoded); err != nil {
			t.Fatal(err)
		}
		want, got := map[string]bool{}, map[string]bool{}
		for _, e := range decoded.Evidence {
			want[e.File] = true
		}
		if err := evidenceFiles([]byte(data), got); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v (%v), want %v", data, got, err, want)
		}
	}
	if err := evidenceFiles([]byte(`{"evidence":[{"file":"a`), map[string]bool{}); err == nil {
		t.Error("a truncated payload was read")
	}
}
