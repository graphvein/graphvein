package index_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/decision"
)

// TestDecisionRecords indexes the record fixture and compares the stored
// records and their edges with the golden file (ADR 0138).
func TestDecisionRecords(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../decision/testdata/records")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		Edge       string   `json:"edge"`
		From       string   `json:"from"`
		To         string   `json:"to"`
		Provenance string   `json:"provenance"`
		Confidence float64  `json:"confidence"`
		Evidence   []string `json:"evidence"`
	}
	got := struct {
		Records     map[string]string `json:"records"`
		LeftOut     map[string]string `json:"left_out"`
		Edges       []row             `json:"edges"`
		Diagnostics []string          `json:"diagnostics"`
	}{map[string]string{}, map[string]string{}, nil, nil}
	stored := map[string]bool{}
	for _, n := range snapshot.Nodes {
		stored[n.Identity] = true
		switch n.Kind {
		case decision.KindRecord:
			status, _ := n.Attributes["status"].(map[string]any)
			meaning, _ := status["meaning"].(string)
			got.Records[n.File] = strings.TrimSpace(n.Name + " " + meaning)
		case decision.KindLeftOut:
			got.LeftOut[n.File], _ = n.Attributes["reason"].(string)
		}
	}
	for _, e := range snapshot.Edges {
		if !strings.HasPrefix(e.Kind, "record_") {
			continue
		}
		if !stored[e.Source] || !stored[e.Target] {
			t.Errorf("an edge leads to nothing: %+v", e)
		}
		r := row{Edge: e.Kind, From: e.Source, To: e.Target, Provenance: e.Provenance, Confidence: e.Confidence}
		for _, at := range e.Evidence {
			place, _ := json.Marshal(at.Span.StartLine)
			r.Evidence = append(r.Evidence, at.File+":"+string(place))
		}
		got.Edges = append(got.Edges, r)
	}
	for _, d := range snapshot.Diagnostics {
		if d.Code == decision.UnusedCode {
			got.Diagnostics = append(got.Diagnostics, d.File+" "+d.Message)
		}
		if d.Code == "contract_record_dropped" || d.Severity == "error" {
			t.Errorf("%+v", d)
		}
	}
	data, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	golden := filepath.Join("..", "decision", "testdata", "records.linked.golden.json")
	if os.Getenv("GRAPHVEIN_UPDATE_DECISIONS") != "" {
		if err := os.WriteFile(golden, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != strings.ReplaceAll(string(want), "\r\n", "\n") {
		t.Errorf("the stored records changed; got\n%s", data)
	}
}

// TestDecisionRecordRemoved: a second run without a record drops it and its
// edges, and names it missing where another record links to it.
func TestDecisionRecordRemoved(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../decision/testdata/records")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	const gone = "docs/adr/0004-send-mail-through-a-provider.md"
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(gone))); err != nil {
		t.Fatal(err)
	}
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	id, _ := contract.Identity(decision.KindRecord, gone, gone)
	for _, e := range snapshot.Edges {
		if e.Source == id || e.Target == id {
			t.Errorf("an edge of the removed record stays: %+v", e)
		}
	}
	found := false
	for _, n := range snapshot.Nodes {
		if n.Identity == id {
			t.Error("the removed record stays")
		}
		if n.Kind == decision.KindRecord && n.File == "docs/adr/0002-send-mail-from-a-queue.md" {
			data, _ := json.Marshal(n.Attributes)
			found = strings.Contains(string(data), string(decision.ReferenceMissing))
		}
	}
	if !found {
		t.Error("the replaced record does not say that its successor is missing")
	}
}

// TestDecisionRecordWithSecret: a token in a title is masked wherever the
// record's node shows it, also when the record names a file.
func TestDecisionRecordWithSecret(t *testing.T) {
	const token = "ghp_" + "q8Zr4LmT2vXw9KpN3sYc7HdE" + "5bRf1GjU6aVo"
	root := t.TempDir()
	for name, text := range map[string]string{"docs/adr/0001-rotate.md": "# Rotate key " + token + "\n\n- Status: Accepted\n\nSee `src/keys.js`.\n", "src/keys.js": "export const a = 1\n"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, n := range snapshot.Nodes {
		data, _ := json.Marshal(n)
		if strings.Contains(string(data), token) {
			t.Errorf("the token is stored: %s", data)
		}
		found = found || n.Kind == decision.KindRecord && strings.HasPrefix(n.Name, "Rotate key") && strings.Contains(string(data), "src/keys.js")
	}
	if !found {
		t.Error("the record is not stored with the file it names")
	}
}
