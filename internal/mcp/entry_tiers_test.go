package mcp

import (
	"bytes"
	"context"
	"os"
	"slices"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry/entrytest"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
)

// indexTieredEntryFixture is indexEntryFixture with the synthetic
// inferred records of entrytest.TieredFixtureRecords.
func indexTieredEntryFixture(t *testing.T, s store.Store, repo string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/entry-manifests")); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	var stream bytes.Buffer
	opt := index.Options{Repository: repo, Parser: parse.Options{Workers: 1, CacheDir: parsetest.CacheDir(t)}}
	summary, err := index.Emit(ctx, root, s, &stream, opt)
	if err != nil {
		t.Fatal(err)
	}
	out, err := entrytest.WithTieredFixtureRecords(&stream, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := ingest.Stream(ctx, out, store.WithRunOptions(s, store.RunOptions{Settings: summary.Settings.Record()})); err != nil {
		t.Fatal(err)
	}
	return root
}

// indexInferredOnlyEntryFixture is indexEntryFixture with only the
// inferred records of entrytest.TieredFixtureRecords: every command and
// tool holds only under assumptions (architecture rows CK10, CK11).
func indexInferredOnlyEntryFixture(t *testing.T, s store.Store, repo string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/entry-manifests")); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	var stream bytes.Buffer
	opt := index.Options{Repository: repo, Parser: parse.Options{Workers: 1, CacheDir: parsetest.CacheDir(t)}}
	summary, err := index.Emit(ctx, root, s, &stream, opt)
	if err != nil {
		t.Fatal(err)
	}
	out, err := entrytest.WithInferredOnlyRecords(&stream)
	if err != nil {
		t.Fatal(err)
	}
	if err := ingest.Stream(ctx, out, store.WithRunOptions(s, store.RunOptions{Settings: summary.Settings.Record()})); err != nil {
		t.Fatal(err)
	}
	return root
}

// checkEntryImpactStep is row MC-39: a change-impact step that rests on
// an inferred CLI command or MCP tool keeps its inferred provenance and
// carries its assumption ids and texts, which join the envelope's
// assumptions. (The change-impact traversal that marks such steps is
// tested in internal/changes, TestEntryTierImpact.)
func checkEntryImpactStep(t *testing.T) {
	t.Helper()
	e := newEnvelope("change_impact")
	text := "The committed program starts: its own startup code and the library's checks at startup run without error."
	step := impactStep(e, map[string]any{
		"kind": "exposes_cli_command", "relation": "I17", "provenance": "inferred", "confidence": 0.8,
		"entry_assumptions": []any{map[string]any{"id": "EA-3", "text": text}},
	})
	if step["provenance"] != "inferred" || !slices.Equal(step["assumes"].([]any), []any{"EA-3"}) || !slices.Equal(step["assumption_texts"].([]any), []any{text}) {
		t.Errorf("MC-39 step %v", step)
	}
	if len(e.Assumptions) != 1 || e.Assumptions[0].ID != "EA-3" || e.Assumptions[0].Text != text || e.Assumptions[0].Row != "MC-39" {
		t.Errorf("MC-39 envelope assumptions %+v", e.Assumptions)
	}
}
