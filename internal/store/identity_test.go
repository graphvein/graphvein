package store_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
)

// identityPlanted are the outbound-identity fixture's planted values (its
// README): none may reach the index stream or the store.
var identityPlanted = []string{"planted-env-key-5521", "planted-payment-token-0000000000", "Planted-Pass-4417", "planted-template-secret-7781",
	"planted-local-key-9931", "planted-configmap-secret-3310", "planted-k8s-secret-6620", "fast lane", "GEO_MODE",
	"Lm9Vr2Tk7Ws4Yb8Zx81Qp3H", "planted-auth-host-4410"}

// TestIdentityRoundTrip indexes the restored outbound-identity fixture
// (with its local, ignored env file) into every backend, reads the
// identity nodes back from the store and checks that the resolver gives
// the golden's answers from them; that no planted value reaches the index
// stream or the store; and that a second run replays without writes.
// Postgres runs only in CI (or with GRAPHVEIN_TEST_POSTGRES_URL).
func TestIdentityRoundTrip(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/fixtures/outbound-identity.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Answers []struct {
			Case      string
			Query     identity.Query
			Placement json.RawMessage
		}
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	backends(t, func(t *testing.T, s store.Store, _ *sql.DB) {
		ctx := context.Background()
		root := restoreIdentityFixture(t)
		opt := index.Options{Repository: "identity", GeneratedAt: "2026-12-13T00:00:00Z", Parser: parse.Options{Workers: 1, CacheDir: parsetest.CacheDir(t)}}
		var first []byte
		for run := 0; run < 2; run++ {
			var stream bytes.Buffer
			summary, err := index.Emit(ctx, root, s, &stream, opt)
			if err != nil {
				t.Fatal(err)
			}
			data := append([]byte(nil), stream.Bytes()...)
			for _, p := range identityPlanted {
				if bytes.Contains(data, []byte(p)) {
					t.Errorf("the index stream holds the planted value %q", p)
				}
			}
			writes, err := ingest.StreamWithWrites(ctx, &stream, s)
			if err != nil {
				t.Fatal(err)
			}
			if run == 1 && (!bytes.Equal(first, data) || summary.Parsed != 0 || writes.Files+writes.Nodes+writes.Edges+writes.Deleted != 0) {
				t.Fatal("identity replay", summary, writes)
			}
			first = data
		}
		snapshot, err := s.Dump(ctx, "identity")
		if err != nil {
			t.Fatal(err)
		}
		dump, err := json.Marshal(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range identityPlanted {
			if bytes.Contains(dump, []byte(p)) {
				t.Errorf("the store holds the planted value %q", p)
			}
		}
		m := identity.NewModel(snapshot.Nodes)
		for _, a := range want.Answers {
			got, err := json.Marshal(m.Resolve(a.Query))
			if err != nil {
				t.Fatal(err)
			}
			var x, y any
			_ = json.Unmarshal(got, &x)
			_ = json.Unmarshal(a.Placement, &y)
			gx, _ := json.Marshal(x)
			gy, _ := json.Marshal(y)
			if !bytes.Equal(gx, gy) {
				t.Errorf("%s: from the store %s, golden %s", a.Case, gx, gy)
			}
		}
	})
}

// restoreIdentityFixture copies the fixture with its real names (a
// leading and a trailing `_` dropped, `_env*` and `_gitignore` as dot files) and creates
// the local env file its restored .gitignore ignores.
func restoreIdentityFixture(t *testing.T) string {
	t.Helper()
	const fixture = "../../testdata/fixtures/outbound-identity"
	root := t.TempDir()
	err := filepath.WalkDir(fixture, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(fixture, p)
		if rel == "README.md" {
			return nil
		}
		dir, base := filepath.Split(rel)
		if strings.HasPrefix(base, "_") {
			base = strings.TrimSuffix(base[1:], "_")
			if strings.HasPrefix(base, "env") || base == "gitignore" {
				base = "." + base
			}
		}
		target := filepath.Join(root, dir, base)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	local := "GEO_URL=http://geo:8080\nLOCAL_API_KEY=planted-local-key-9931\n"
	if err := os.WriteFile(filepath.Join(root, "payment", "payment.local.env"), []byte(local), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}
