package index_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/secretmask/planted"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// TestSecretsReplay: the masked fact cache gives back the exact facts, so a
// run that parses nothing writes the bytes of the run that parsed all
// (ADR 0122).
func TestSecretsReplay(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	values := planted.Write(t, "../../testdata/fixtures/secrets-in-code", root, true)
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-12-23T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
	run := func() (string, index.Summary) {
		var out bytes.Buffer
		summary, err := index.Emit(ctx, root, s, &out, opt)
		if err != nil {
			t.Fatal(err)
		}
		text := out.String()
		if err := ingest.Stream(ctx, &out, s); err != nil {
			t.Fatal(err)
		}
		return text, summary
	}
	first, parsed := run()
	second, replayed := run()
	if parsed.Parsed == 0 || parsed.Dropped != 0 || replayed.Parsed != 0 || replayed.Reused != parsed.Parsed {
		t.Errorf("parsed %d (dropped %d), then parsed %d and reused %d", parsed.Parsed, parsed.Dropped, replayed.Parsed, replayed.Reused)
	}
	if first != second {
		t.Error("the replayed run wrote another snapshot")
	}
	if found := values.Find([]byte(first)); len(found) > 0 {
		t.Errorf("the snapshot holds %v", found)
	}
	// The payload row of a Python file is masked as the file's row is.
	source, err := os.ReadFile(filepath.Join(root, "py", "app", "cli.py"))
	if err != nil {
		t.Fatal(err)
	}
	if len(values.Find(source)) == 0 {
		t.Fatal("cli.py holds no planted value")
	}
	scanned, err := scan.Walk(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range scanned.Files {
		if f.Record.Path != "py/app/cli.py" {
			continue
		}
		row, err := s.FactCache(ctx, "fixture", store.EntryCachePath(f.Record.Path), f.Record.ContentHash, fmt.Sprintf("%s/max=%d", index.Version, 2<<20))
		if err != nil || !bytes.Contains(row, []byte("<~")) {
			t.Errorf("the payload row of cli.py has no masked piece (%d bytes): %v", len(row), err)
		}
		if found := values.Find(row); len(found) > 0 {
			t.Errorf("the payload row of cli.py holds %v", found)
		}
	}
}

// TestFolderEnvironmentSecrets: what the folders set for their code is
// indexed, a file Git ignores too, and an address listed in graphvein.yaml
// links the calls whose text held a credential; no value is left in either.
func TestFolderEnvironmentSecrets(t *testing.T) {
	root := t.TempDir()
	values := planted.Write(t, "../../testdata/fixtures/secrets-in-code", root, true)
	s, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var out bytes.Buffer
	if _, err := index.Emit(context.Background(), root, s, &out, index.Options{Repository: "fixture", Parser: parse.Options{Workers: 1, CacheDir: parsetest.CacheDir(t)}}); err != nil {
		t.Fatal(err)
	}
	set, byAddress := map[string]bool{}, 0
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var n contract.Node
		if err := json.Unmarshal([]byte(line), &n); err != nil {
			t.Fatal(err)
		}
		if n.Kind == "folder_environment" {
			env, _ := n.Attributes["env"].([]any)
			for _, e := range env {
				e := e.(map[string]any)
				set[e["file"].(string)+" "+e["name"].(string)] = true
			}
		}
		if strings.Contains(line, `"row":"SI-D5"`) {
			byAddress++
		}
		if n.Kind == "folder_environment" || n.Kind == "service_listener" || n.Kind == "compose_identity" || n.Kind == "client_call" {
			if found := values.Find([]byte(line)); len(found) > 0 {
				t.Errorf("%s holds %v", n.Identity, found)
			}
		}
	}
	for _, want := range []string{"tools/Dockerfile SHOP_API", "tools/Dockerfile SHOP_PASSWORD", "tools/.env CATALOG_HOOK", "tools/.env DB_DSN", "tools/.env.local LOCAL_API", "tools/.env.local DB_PASSWORD", "web/.env VITE_API"} {
		if !set[want] {
			t.Errorf("%s is not indexed", want)
		}
	}
	if byAddress < 4 {
		t.Errorf("%d calls link by the listed address", byAddress)
	}
}

// TestSecretsOfAnotherRepositorysCache: a branch run reads the main
// repository's cached facts, whose masked pieces come back from the same
// source text.
func TestSecretsOfAnotherRepositorysCache(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	planted.Write(t, "../../testdata/fixtures/secrets-in-code", root, true)
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	run := func(repository, fallback string) (string, index.Summary) {
		var out bytes.Buffer
		summary, err := index.Emit(ctx, root, s, &out, index.Options{Repository: repository, CacheFallback: fallback, GeneratedAt: "2026-12-23T00:00:00Z", Parser: parse.Options{Workers: 1, CacheDir: parsetest.CacheDir(t)}})
		if err != nil {
			t.Fatal(err)
		}
		return strings.Replace(out.String(), `"repository":"`+repository+`"`, "", 1), summary
	}
	first, _ := run("main", "")
	second, summary := run("other", "main")
	if summary.Parsed != 0 || first != second {
		t.Errorf("parsed %d files; the same snapshot: %v", summary.Parsed, first == second)
	}
}
