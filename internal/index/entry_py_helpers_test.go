package index_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
)

// The entry point helpers the Python tests of this package share. The Go
// and TypeScript entry tests moved to packages of their own
// (internal/index/entrygo, internal/index/entryts) with their copies of
// these helpers; the Python tests still run here.

// round0Shipped names the third pass of round 0: the inferred tier table as
// shipped, whose claims are judged as the inferred tier's.
const round0Shipped = "shipped"

// round0Probe holds a probe's allowed verdicts (round0Breaks).
type round0Probe struct {
	Allowed struct {
		Fact     []string `json:"fact"`
		Inferred []string `json:"inferred"`
		Breaks   []string `json:"breaks"`
	} `json:"allowed"`
}

// entryGoShipped makes entryGoRecordsAt read the inferred tier tables as
// shipped instead of the fact tier.
var entryGoShipped bool

// entryTierFixed makes entryGoRecordsAt leave the tier switches as the
// caller set them (a group of parallel subtests indexing in one tier).
var entryTierFixed bool

// entryGoRecords indexes an entry fixture (a directory under
// testdata/fixtures) and returns its cli_command and mcp_tool nodes, the
// edges touching them and the entry diagnostics, in stream order.
func entryGoRecords(t *testing.T, fixture string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("../../testdata/fixtures", fixture))); err != nil {
		t.Fatal(err)
	}
	return entryGoRecordsAt(t, root)
}

// entryGoRecordsAt indexes a directory and returns its entry records: the
// fact tier (no assumption set admitted), unless the test override
// switches the inferred tier on, entryGoShipped asks for the tables as
// shipped or entryTierFixed leaves the switches to the caller.
func entryGoRecordsAt(t *testing.T, root string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	t.Helper()
	if !entryGoShipped && !entryTierFixed {
		defer entry.SetFactOnly()()
	}
	data, _, _ := emit(t, root, open(t), options(t))
	var nodes []contract.Node
	var edges []contract.Edge
	var diags []contract.Diagnostic
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		var head struct {
			Type string `json:"type"`
			Kind string `json:"kind"`
			Code string `json:"code"`
		}
		if err := json.Unmarshal(line, &head); err != nil {
			t.Fatal(err)
		}
		switch {
		case head.Type == "node" && (head.Kind == entry.KindCommand || head.Kind == entry.KindTool):
			var n contract.Node
			if err := json.Unmarshal(line, &n); err != nil {
				t.Fatal(err)
			}
			nodes = append(nodes, n)
		case head.Type == "edge":
			var e contract.Edge
			if err := json.Unmarshal(line, &e); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(e.Target, entry.KindCommand+":") || strings.HasPrefix(e.Target, entry.KindTool+":") {
				edges = append(edges, e)
			}
		case head.Type == "diagnostic" && slices.Contains(entry.DiagnosticCodes, head.Code):
			var d contract.Diagnostic
			if err := json.Unmarshal(line, &d); err != nil {
				t.Fatal(err)
			}
			diags = append(diags, d)
		}
	}
	return nodes, edges, diags
}

// tsHandlerName returns the function name a handler identity ends with.
func tsHandlerName(identity string) string {
	_, _, q, err := contract.ParseIdentity(identity)
	if err != nil {
		return identity
	}
	if i := strings.LastIndexAny(q, ".#"); i >= 0 {
		q = q[i+1:]
	}
	return q
}

// round0Breaks reports an inferred claim naming an assumption the probe
// allows its truth to break.
func round0Breaks(p round0Probe, n contract.Node) bool {
	var ids []string
	switch list := n.Attributes["assumes"].(type) {
	case []string:
		ids = list
	case []any:
		for _, x := range list {
			if id, ok := x.(string); ok {
				ids = append(ids, id)
			}
		}
	}
	for _, id := range ids {
		if slices.Contains(p.Allowed.Breaks, id) {
			return true
		}
	}
	return false
}

// round0Presence checks where a claim is served against the truth's runs
// (as internal/index/entrygo's copy does).
func round0Presence(label string, conditional, changed, unproven, errored, constrained bool, served, absent, quiet, panicked int) []string {
	switch {
	case served+absent+quiet == 0:
		if !unproven && !errored {
			return []string{label + ": claimed with a handler, every run panics"}
		}
	case conditional || changed:
		if served == 0 && !constrained && !changed && !((unproven || errored) && panicked > 0) {
			return []string{label + ": claimed conditionally, never served"}
		}
	case absent > 0:
		return []string{fmt.Sprintf("%s: unconditional, absent in %d run(s)", label, absent)}
	case quiet > 0:
		return []string{fmt.Sprintf("%s: unconditional, not served in %d run(s)", label, quiet)}
	}
	return nil
}
