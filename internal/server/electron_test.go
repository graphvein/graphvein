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

// TestElectronGoldens (ADR 0155) checks what the API says about the messages
// of the Electron fixtures: the list of the channels, a handler with the
// callers in the preload script and in the page, one described by an object,
// the calls without a link and their reasons, the flow and the chain of a
// message, and the link between two components on the map.
func TestElectronGoldens(t *testing.T) {
	const (
		load = "ipc_command:src/main/index.ts#HANDLE%20notes%3Aload"
		pick = "ipc_command:src/methods.ts#pick.HANDLE%20files%3Apick"
	)
	backends(t, func(t *testing.T, w, s store.Store) {
		for project, cases := range map[string][]struct{ name, path string }{
			"app": {
				{"electron-endpoints", "/api/v0/api/endpoints?transport=tauri_ipc"},
				{"electron-endpoint", "/api/v0/api/endpoint?id=" + url.QueryEscape(load)},
				{"electron-calls", "/api/v0/api/calls?transport=tauri_ipc&status=unmatched,handler_unread,other_method,ambiguous,several_channels,bridge_unread,test_only"},
				{"electron-flow", "/api/v0/api/flow?id=" + url.QueryEscape(load)},
				{"electron-chain", chainPath(load)},
			},
			"unread": {
				{"electron-endpoint-described", "/api/v0/api/endpoint?id=" + url.QueryEscape(pick)},
				{"electron-calls-unread", "/api/v0/api/calls?transport=tauri_ipc&status=handler_unread,page_handler,dynamic"},
			},
			"workspace": {
				{"electron-architecture", "/api/v0/architecture"},
			},
		} {
			ctx := context.Background()
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/electron-ipc/"+project)); err != nil {
				t.Fatal(err)
			}
			var stream bytes.Buffer
			if _, err := index.Emit(ctx, root, w, &stream, index.Options{Repository: "electron-" + project, Parser: parse.Options{Workers: 1, CacheDir: filepath.Join(t.TempDir(), "cache")}}); err != nil {
				t.Fatal(err)
			}
			if err := ingest.Stream(ctx, &stream, w); err != nil {
				t.Fatal(err)
			}
			opt := testOptions(root, s)
			opt.Repository = "electron-" + project
			for _, tc := range cases {
				rec := get(t, opt, http.MethodGet, tc.path, nil)
				if rec.Code != http.StatusOK {
					t.Fatalf("%s: status %d %s", tc.path, rec.Code, rec.Body.String())
				}
				golden.CheckRoot(t, filepath.Join("testdata", tc.name+".golden.json"), normalizeAPI(t, rec.Body.Bytes()), root)
			}
		}
	})
}
