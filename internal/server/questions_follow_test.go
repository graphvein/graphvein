package server

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/helpkind"
	"github.com/graphvein/graphvein/internal/store"
)

// helperProject serves an indexed project of the files.
func helperProject(t *testing.T, write, read store.Store, files map[string]string) *helpServer {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return newHelpServerAt(t, root, write, read)
}

const helperSource = `import axios from 'axios';
import { clean } from 'url-tools';
export function axiosPost(path: string, data: any) { return axios.post('/api' + clean(path), data); }
export const remove = (path: string) => axios.delete(` + "`/api/v1${clean(path)}`" + `);
async function request(path: string, init: any) { return fetch('/api' + clean(path), init); }
export function v1Post(path: string, body: any) { return request('/v1' + path, { method: 'POST', body }); }
export function team(path: string, id: string) { return fetch(` + "`/api/${id}/data${clean(path)}`" + `); }
export function versioned(path: string, version: string) { return fetch('/api/' + version + clean(path)); }
export function details(path: string) { return fetch(` + "`/api${clean(path)}/details`" + `); }
export function queried(path: string, query: string) { return fetch('/api' + clean(path) + query); }
export function many(path: string) {
  void fetch('/api/v5' + clean(path));
  return fetch('/api/v5' + clean(path) + '/test', { method: 'POST' });
}
export function joinedUp(path: string) { return fetch('/api' + clean('/v1', path)); }
export function call({ url, method = 'PUT' }: { url: string; method?: string }) { return fetch('/api' + clean(url), { method }); }
`

const helperCallers = `import { axiosPost, remove, v1Post, team, versioned, details, queried, many, joinedUp, call } from './http';
export function Page({ flag, rest }: { flag: boolean; rest: any }) {
  axiosPost('/items', {});
  remove('/items');
  v1Post('/items', {});
  team('/items', '7');
  versioned('/items', 'v2');
  details('/items');
  queried('/items', '?a=1');
  many('/items');
  joinedUp('/items');
  call({ url: '/items' });
  call({ url: '/items', method: 'POST' });
  call({ url: '/items', ...rest });
  call({ url: flag ? '/items' : '/zzz' });
  call({ ...rest, url: '/items' });
}
`

// TestHelperOffers: a question offers a method and a text in front of the path
// only when the code proves them whole (rows HR-24 and HR-25), and its preview
// shows what the next index run reads (row HR-26).
func TestHelperOffers(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		hs := helperProject(t, write, read, map[string]string{"package.json": `{"dependencies":{"axios":"1.7.9"}}`, "web/http.ts": helperSource, "web/pages.ts": helperCallers})
		asked := map[string]helpkind.Question{}
		for _, q := range hs.questions("?kind=client_wrapper").Questions.Items {
			asked[strings.TrimPrefix(q.Key, "function:web/http.ts#")] = q
		}
		for name, want := range map[string]struct{ first, prefix, note string }{
			"axiosPost": {"argument:0:POST", "/api", "The function writes `/api` in front of the path."},
			"remove":    {"argument:0:DELETE", "/api/v1", "The function writes `/api/v1` in front of the path."},
			"v1Post":    {"argument:0:POST", "/api/v1", "The function writes `/api/v1` in front of the path."},
			"team":      {"argument:0:GET", "", "Graphvein saw `/api/` and then a value it cannot read and then `/data` in front of the path."},
			"versioned": {"argument:0:GET", "", "Graphvein saw `/api/` and then a value it cannot read in front of the path."},
			"queried":   {"argument:0:GET", "", "Graphvein saw a value it cannot read behind the path."},
			"joinedUp":  {"argument:0:GET", "", "Graphvein saw `/api` and then a value it cannot read in front of the path."},
			"call":      {"argument:0.url:method0", "/api", "The function writes `/api` in front of the path."},
		} {
			q, ok := asked[name]
			if !ok {
				t.Errorf("%s is not asked about", name)
				continue
			}
			if q.Presets[0].ID != want.first || q.Answer.Prefix.Suggested != want.prefix || !slices.Contains(q.Notes, want.note) {
				t.Errorf("%s: first %q, text %q, notes %q; want %+v", name, q.Presets[0].ID, q.Answer.Prefix.Suggested, q.Notes, want)
			}
		}
		if label := asked["call"].Presets[0].Label; !strings.HasSuffix(label, "method: the method property of argument 1, PUT when absent") {
			t.Errorf("the default of call: %s", label)
		}
		// One answer does not describe these; "Add a helper" says why.
		for name, note := range map[string]string{
			"details": "The function writes `/details` behind the path. An answer cannot say that: the calls would be read without it.",
			"many":    "The function sends requests that differ in the method or in the text around the path. An answer describes one of them.",
		} {
			if _, ok := asked[name]; ok {
				t.Errorf("%s is asked about", name)
			}
			_, chosen, body := hs.helpers("?function=" + url.QueryEscape("function:web/http.ts#"+name))
			if chosen.Question == nil || !slices.Contains(chosen.Question.Notes, note) || chosen.Question.Answer.Prefix.Suggested != "" {
				t.Errorf("%s: %s", name, body)
			}
		}
		body, _ := json.Marshal(map[string]string{"kind": "client_wrapper", "key": asked["call"].Key, "preset": "argument:0.url:method0", "prefix": "/api"})
		_, p, text := hs.preview(string(body))
		var names []string
		for _, item := range p.Items.Items {
			names = append(names, item.Name)
		}
		if want := []string{"PUT /api/items", "POST /api/items", "a call of call", "a call of call", "/api/items"}; !slices.Equal(names, want) {
			t.Errorf("preview %q, want %q: %s", names, want, text)
		}
		hs.confirm(p)
		indexRoot(t, hs.root, hs.write)
		var indexed []string
		for _, c := range hs.clientCalls(read, "web/pages.ts", 12, 16) {
			name := "a call of call"
			if paths, _ := c.Attributes["paths"].([]any); len(paths) == 1 {
				if template, _ := paths[0].(map[string]any)["template"].(string); template != "" {
					name = template
					if m, _ := c.Attributes["method"].(string); m != "" {
						name = m + " " + template
					}
				}
			}
			indexed = append(indexed, name)
		}
		if !slices.Equal(indexed, names) {
			t.Errorf("the index run reads %q, the preview showed %q", indexed, names)
		}
	})
}

// clientCalls are the stored client calls of a file between two lines.
func (hs *helpServer) clientCalls(read store.Store, file string, from, to int) []contract.Node {
	hs.t.Helper()
	calls, err := read.Nodes(context.Background(), "fixture", store.Query{Kind: "client_call", File: file})
	if err != nil {
		hs.t.Fatal(err)
	}
	calls = slices.DeleteFunc(calls, func(c contract.Node) bool { return c.Span.StartLine < from || c.Span.StartLine > to })
	slices.SortFunc(calls, func(a, b contract.Node) int { return a.Span.StartLine - b.Span.StartLine })
	return calls
}
