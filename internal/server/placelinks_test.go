package server

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/changes"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/store"
)

// placeFiles is a server and a page whose axios object reaches code
// Graphvein does not follow (plugin.ts): the calls' links rest on it.
var placeFiles = map[string]string{
	"api/package.json": `{"name":"api","private":true,"dependencies":{"express":"4.21.2"}}`,
	"web/package.json": `{"name":"web","private":true,"dependencies":{"axios":"1.21.0"}}`,
	"api/server.js": `const express = require('express');
const app = express();
function list(req, res) { res.json({}); }
app.get('/api/files', list);
app.listen(3000);
`,
	"web/src/request.ts": "import axios from 'axios';\nexport const http = axios.create();\n",
	"web/src/plugin.ts":  "import { http } from './request';\nconst registry: unknown[] = [];\nregistry.push(http);\n",
	"web/src/files.ts":   "import { http } from './request';\nexport const getFiles = () => http.get('/api/files');\n",
}

func writePlaceFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestPlaceLinksOfAnswers checks that Flow, the architecture map, a chain
// and a change's impact carry the editor link of the place a link's
// assumption rests on, for the editor asked for, that an answer without
// such a place carries none, and that a place of the base index gets no
// link.
func TestPlaceLinksOfAnswers(t *testing.T) {
	root := t.TempDir()
	writePlaceFiles(t, root, placeFiles)
	runBackends(t, root, func(t *testing.T, rb runBackend) {
		defer writePlaceFiles(t, root, placeFiles)
		w, err := rb.open(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		writePlaceFiles(t, root, map[string]string{"api/server.js": strings.Replace(placeFiles["api/server.js"], "json({})", "json({ files: [] })", 1)})
		indexRoot(t, root, w)
		w.Close()
		opt := testOptions(root, rb.read)
		routes, err := rb.read.Nodes(context.Background(), "fixture", store.Query{Kind: "route"})
		if err != nil || len(routes) != 1 {
			t.Fatalf("routes %v, %v", routes, err)
		}
		route := url.QueryEscape(routes[0].Identity)
		const place = "web/src/plugin.ts:3"
		links := func(path string) map[string]any {
			t.Helper()
			rec := get(t, opt, "GET", path, nil)
			if rec.Code != 200 {
				t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
			}
			body := decodeMap(t, nil, rec.Body.Bytes())
			out, _ := body["place_links"].(map[string]any)
			if _, ide := body["ide"]; out != nil && !ide {
				t.Errorf("%s: place_links without ide", path)
			}
			return out
		}
		for _, path := range []string{
			"/api/v0/api/flow?id=" + route,
			"/api/v0/architecture?scope=production",
			"/api/v0/architecture/chain?id=" + route + "&direction=up",
			changesImpactPath + "?base=previous&id=" + url.QueryEscape("function:api/server.js#list"),
		} {
			for editor, scheme := range map[string]string{"": "vscode://", "zed": "zed://"} {
				q := path
				if editor != "" {
					q += "&editor=" + editor
				}
				got := links(q)
				link, _ := got[place].(map[string]any)
				if s, _ := link["link"].(string); len(got) != 1 || !strings.HasPrefix(s, scheme) || !strings.Contains(s, "web/src/plugin.ts:3") {
					t.Errorf("%s: place_links %v", q, got)
				}
			}
			if rec := get(t, opt, "GET", path+"&editor=no-such-editor", nil); rec.Code != 400 {
				t.Errorf("%s with an unknown editor: %d", path, rec.Code)
			}
		}
		if got := links("/api/v0/architecture/chain?id=" + route + "&direction=down"); got != nil {
			t.Errorf("a chain without such a link has place_links %v", got)
		}
		runs, err := rb.read.Runs(context.Background(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		step := func(fromHead bool) changes.Path {
			return changes.Path{Steps: []changes.Step{{FromHead: fromHead, LinkAssumptions: []clients.LinkAssumption{{ID: "AX-V1", Places: []string{place}}}}}}
		}
		api := newChangesAPI(opt)
		defer api.stopBackground()
		page := []changes.Path{step(true)}
		if got, err := api.stepPlaces(context.Background(), runs, nil, page, page); err != nil || got == nil || got.PlaceLinks[place] == nil {
			t.Errorf("a step of the head: %v, %v", got, err)
		}
		// A step read elsewhere, on any page, names lines of other files.
		if got, err := api.stepPlaces(context.Background(), runs, nil, page, append(page, step(false))); err != nil || got != nil {
			t.Errorf("a step of the base names the same place: %v, %v", got, err)
		}
	})
}
