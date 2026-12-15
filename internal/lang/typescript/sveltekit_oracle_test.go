package typescript

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/parse"
)

// TestSvelteKitOracle compares the configuration Graphvein writes for a
// SvelteKit package (rows SK-1..SK-6) with the one `svelte-kit sync`
// writes, case by case: GRAPHVEIN_SVELTEKIT_ORACLE_DIR holds
// kit-<version>/cases/<case>/repo (the package as scanned) and
// generated.json (what the pinned release wrote; absent when the release
// rejected the configuration), as scripts/oracle/sveltekit_alias/oracle.sh
// prepares them. Opt-in: it needs Node and the installed releases.
func TestSvelteKitOracle(t *testing.T) {
	root := os.Getenv("GRAPHVEIN_SVELTEKIT_ORACLE_DIR")
	if root == "" {
		t.Skip("set GRAPHVEIN_SVELTEKIT_ORACLE_DIR (scripts/oracle/sveltekit_alias/oracle.sh)")
	}
	cases, err := filepath.Glob(filepath.Join(root, "*", "cases", "*"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(cases)
	compared, refusedBoth, disagreements := 0, 0, 0
	for _, dir := range cases {
		name := strings.TrimPrefix(dir, root+string(filepath.Separator))
		sources := map[string][]byte{}
		repo := filepath.Join(dir, "repo")
		err := filepath.WalkDir(repo, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git" || strings.HasPrefix(d.Name(), ".svelte-kit")) {
				return filepath.SkipDir
			}
			if d.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(repo, p)
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			sources[filepath.ToSlash(rel)] = data
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		got, generatedFile := svelteKitGenerated(t, sources)
		want, err := os.ReadFile(filepath.Join(dir, "generated.json"))
		switch {
		case err != nil && got == nil:
			refusedBoth++
			continue
		case err != nil:
			disagreements++
			t.Errorf("%s: the release rejects the configuration, Graphvein writes %s", name, generatedFile)
			continue
		case got == nil:
			// A refusal claims nothing: never a disagreement, but listed.
			t.Logf("%s: Graphvein does not read the configuration the release writes", name)
			continue
		}
		var a, b any
		if err := json.Unmarshal(want, &a); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := json.Unmarshal(got, &b); err != nil {
			t.Fatalf("%s: Graphvein's configuration: %v", name, err)
		}
		compared++
		if !reflect.DeepEqual(a, b) {
			disagreements++
			t.Errorf("%s: Graphvein writes\n%s\nthe release writes\n%s", name, got, want)
		} else if !bytes.Equal(bytes.TrimSpace(want), bytes.TrimSpace(got)) {
			t.Logf("%s: same JSON, different text", name)
		}
	}
	t.Logf("SvelteKit oracle: %d configurations compared, %d rejected by both, %d disagreements", compared, refusedBoth, disagreements)
}

// svelteKitGenerated runs the SK rows over one package as the indexer
// does and returns the one generated configuration, or nil.
func svelteKitGenerated(t *testing.T, sources map[string][]byte) ([]byte, string) {
	t.Helper()
	targets := SvelteKitConfigFiles(sources)
	jobs := make([]parse.Job, len(targets))
	for i, f := range targets {
		jobs[i] = parse.Job{Language: SvelteKitLanguage(f), Source: sources[f]}
	}
	readings := map[string]SvelteKitFile{}
	if len(jobs) > 0 {
		results, err := parse.Batch(context.Background(), jobs, parse.Options{})
		if err != nil {
			t.Fatal(err)
		}
		for i, r := range results {
			readings[targets[i]] = ReadSvelteKitFile(targets[i], r.Root, r.SyntaxError, r.Err)
		}
	}
	files := map[string]Facts{}
	for p := range sources {
		files[p] = Facts{}
	}
	r := NewModuleResolver(files, sources, WithSvelteKit(readings, nil))
	for _, d := range r.Diagnostics() {
		if d.Code == "sveltekit_config_unread" {
			t.Logf("%s", d.Message)
		}
	}
	if len(r.generated) > 1 {
		t.Fatalf("%d generated configurations in one case", len(r.generated))
	}
	for p, source := range r.generated {
		return source, p
	}
	return nil, ""
}
