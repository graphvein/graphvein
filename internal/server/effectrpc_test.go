package server

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/store"
)

// TestEffectProcedureGoldens (ADR 0137) checks what the API says about the
// procedures of the Effect RPC fixture: the endpoint list, a handler written
// in place in another file than the procedure and joined to it under an
// assumption, and the chain through a handler that is a constant.
func TestEffectProcedureGoldens(t *testing.T) {
	const (
		jobs = "rpc_procedure:src/open.ts#PROCEDURE%20jobs.run"
		list = "rpc_procedure:src/rpcs.ts#Users.PROCEDURE%20ListUsers"
	)
	backends(t, func(t *testing.T, w, s store.Store) {
		ctx := context.Background()
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/effect-rpc/v4")); err != nil {
			t.Fatal(err)
		}
		var stream bytes.Buffer
		if _, err := index.Emit(ctx, root, w, &stream, index.Options{Repository: rpcRepo, Parser: parse.Options{Workers: 1, CacheDir: filepath.Join(t.TempDir(), "cache")}}); err != nil {
			t.Fatal(err)
		}
		if err := ingest.Stream(ctx, &stream, w); err != nil {
			t.Fatal(err)
		}
		opt := testOptions(root, s)
		opt.Repository = rpcRepo
		for _, tc := range []struct{ name, path string }{
			{"effect-endpoints", "/api/v0/api/endpoints?transport=rpc"},
			{"effect-endpoint-inline", "/api/v0/api/endpoint?id=" + url.QueryEscape(jobs)},
			{"effect-chain", chainPath(list)},
		} {
			rec := get(t, opt, http.MethodGet, tc.path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", tc.path, rec.Code, rec.Body.String())
			}
			golden.CheckRoot(t, filepath.Join("testdata", tc.name+".golden.json"), normalizeAPI(t, rec.Body.Bytes()), root)
		}
	})
}
