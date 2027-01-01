package index_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
)

// TestSettingsObjects indexes the client-settings-objects fixture (rows ES-1
// to ES-3 and ES-D): a base read from createEnv or `window` is a setting, and
// one that may hold more than its variable is not read. The code and the table
// in docs/extract/clients.md list the same rows, and each is reached.
func TestSettingsObjects(t *testing.T) {
	doc, err := os.ReadFile("../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, line := range strings.Split(string(doc), "\n") {
		if strings.HasPrefix(line, "| ES-") {
			rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	if !slices.Equal(rows, clients.SettingsObjectRows) {
		t.Errorf("docs rows %v, code rows %v", rows, clients.SettingsObjectRows)
	}
	const fixture = "../../testdata/fixtures/client-settings-objects"
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	tags := map[string]int{}
	clients.SetSettingsObjectHook(func(row string) { tags[row]++ })
	defer clients.SetSettingsObjectHook(nil)
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	for _, row := range clients.SettingsObjectRows {
		if tags[row] == 0 {
			t.Errorf("the fixture never reaches row %s", row)
		}
	}
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, fixture+".golden.json", nextSnapshot(t, snapshot))
	linked := map[string]float64{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			linked[e.Source] = e.Confidence
		}
	}
	want := map[string]struct {
		base       string
		confidence float64
	}{
		"es1": {`process.env.PUBLIC_API_URL??''`, 0.8}, "es1Default": {`process.env.PUBLIC_EMPTY??""`, 0.8},
		"es1Whole": {"import.meta.env.VITE_API", 0.8}, "es1Next": {"process.env.NEXT_PUBLIC_API", 0.8},
		"es1Server": {"process.env.SERVER_API", 0.8}, "es2": {"window.config.apiUrl", 0.3},
		"es2Word": {"window.__API_URL__", 0.3}, "es3": {"process.env.PUBLIC_API_URL", 0.8}, "es3Page": {"window.config.apiUrl", 0.3},
	}
	calls := 0
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		calls++
		_, rest, _ := strings.Cut(n.Identity, "#")
		name, _, _ := strings.Cut(rest, ".")
		w, read := want[name]
		if base, _ := n.Attributes["base_expression"].(string); read && base != w.base {
			t.Errorf("%s: base %q, want %q", name, base, w.base)
		}
		if linked[n.Identity] != w.confidence {
			t.Errorf("%s: confidence %v, want %v (%v)", name, linked[n.Identity], w.confidence, n.Attributes["paths"])
		}
	}
	if calls != 18 {
		t.Errorf("%d calls, want 18", calls)
	}
}
