package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/store"
)

const (
	rpcRepo  = "rpc"
	rpcCount = "rpc_procedure:src/server/routers/post.ts#postRouter.PROCEDURE%20count"
	rpcAll   = "rpc_procedure:src/server/routers/post.ts#postRouter.PROCEDURE%20all"
)

// TestRemoteProcedureGoldens (ADR 0104) checks what the API says about the
// procedures of the tRPC fixture: the endpoint list, a procedure with a
// handler function and one written in place, its calls and their reasons,
// its flow, and its chain in both directions.
func TestRemoteProcedureGoldens(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		ctx := context.Background()
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/trpc/app")); err != nil {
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
			{"rpc-endpoints", "/api/v0/api/endpoints?transport=rpc"},
			{"rpc-endpoint-handler", "/api/v0/api/endpoint?id=" + url.QueryEscape(rpcCount)},
			{"rpc-endpoint-inline", "/api/v0/api/endpoint?scope=all&id=" + url.QueryEscape(rpcAll)},
			{"rpc-calls", "/api/v0/api/calls?transport=rpc&status=type_mismatch,unmatched,dynamic,client_unproven"},
			{"rpc-flow", "/api/v0/api/flow?id=" + url.QueryEscape(rpcCount)},
			{"rpc-chain", chainPath(rpcCount)},
			{"rpc-chain-inline", chainPath(rpcAll)},
			{"rpc-search", "/api/v0/search?kinds=symbol&q=post.co"},
		} {
			rec := get(t, opt, http.MethodGet, tc.path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", tc.path, rec.Code, rec.Body.String())
			}
			golden.CheckRoot(t, filepath.Join("testdata", tc.name+".golden.json"), normalizeAPI(t, rec.Body.Bytes()), root)
		}
		// The list and the procedure's page count the same callers.
		var list struct {
			Transports []struct {
				Transport string `json:"transport"`
				Endpoints []struct {
					ID          string `json:"id"`
					CallerCount int    `json:"caller_count"`
				} `json:"endpoints"`
			} `json:"transports"`
		}
		if err := json.Unmarshal(get(t, opt, http.MethodGet, "/api/v0/api/endpoints?transport=rpc", nil).Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		if len(list.Transports) != 1 || list.Transports[0].Transport != rpc.Transport || len(list.Transports[0].Endpoints) == 0 {
			t.Fatalf("transports = %+v", list.Transports)
		}
		for _, e := range list.Transports[0].Endpoints {
			var detail struct {
				Callers []struct {
					Edges []struct {
						Kind string `json:"kind"`
					} `json:"edges"`
				} `json:"callers"`
			}
			if err := json.Unmarshal(get(t, opt, http.MethodGet, "/api/v0/api/endpoint?id="+url.QueryEscape(e.ID), nil).Body.Bytes(), &detail); err != nil {
				t.Fatal(err)
			}
			if len(detail.Callers) != e.CallerCount {
				t.Errorf("%s: %d callers, the list says %d", e.ID, len(detail.Callers), e.CallerCount)
			}
		}
	})
}
