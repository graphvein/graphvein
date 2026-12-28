package index_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/clients"
)

// declaredProject has functions whose request the source does not show (get,
// Lnk) and two it does (proven, maybe), with calls inside and outside of
// functions.
var declaredProject = map[string]string{
	"package.json": `{"dependencies":{"express":"4.21.0"}}`,
	"server.js": `const express = require('express');
const app = express();
const handle = (req, res) => res.json({});
app.get('/api/items', handle);
app.get('/items', handle);
app.get('/other', handle);
app.listen(3000);
`,
	"web/api.tsx": `import { client } from 'some-client';
export function get(path: string) { return client.ask(path); }
export const proven = (path: string) => fetch(path);
export const maybe = (path: string) => fetch(path.startsWith('/api') ? path : '/api' + path);
export function Lnk({ to }: { to: string }) { return <button onClick={() => client.ask(to)}>go</button>; }
`,
	"web/barrel.ts": "export { get } from './api';\nexport { get as fetchIt } from './api';\n",
	"web/calls.tsx": `import { get, proven, maybe, Lnk } from './api';
const API = 'api';
export const inside = () => get('/items');
export const table = { a: () => get('/other'), b: () => proven('/other') };
export const parts = () => get(` + "`/${API}/items`" + `);
export const added = () => get('/' + 'api/items');
export const known = () => maybe('/api/items');
export const short = () => maybe('/items');
export const Page = () => <Lnk to="/it&#101;ms?a=1&amp;b=2" />;
`,
}

// TestDeclaredCalls checks what an entry of clients.wrappers changes, and what
// it leaves alone (rows UD-C3, UD-R3, UD-I1, UD-P2 and UD-E1).
func TestDeclaredCalls(t *testing.T) {
	run := func(t *testing.T, entries ...string) (map[int]string, []string) {
		t.Helper()
		root := t.TempDir()
		files := map[string]string{}
		for name, text := range declaredProject {
			files[name] = text
		}
		if len(entries) > 0 {
			files["graphvein.yaml"] = "version: 1\nclients:\n  wrappers:\n    - " + strings.Join(entries, "\n    - ") + "\n"
		}
		for name, text := range files {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		snapshot, _ := pageIndexedAt(t, root)
		calls := map[int]string{}
		nodes, edges := pageCalls(snapshot)
		for key, n := range nodes {
			if n.File != "web/calls.tsx" {
				continue
			}
			text := fmt.Sprint(n.Attributes["status"])
			for _, e := range edges[key] {
				text += " " + routeOf(e.Target)
			}
			if n.Attributes["declared_wrapper"] != nil {
				text += " declared"
			}
			calls[n.Span.StartLine] = text
		}
		var problems []string
		for _, d := range snapshot.Diagnostics {
			if strings.HasPrefix(d.Code, "client_wrapper_") {
				problems = append(problems, d.Code+": "+d.Message)
			}
		}
		return calls, problems
	}
	const old = "{module: web/api.tsx, function: get, url: 0, method: GET}"
	const prefixed = "{module: web/api.tsx, function: get, url: 0, method: GET, prefix: /api}"
	plain := map[int]string{7: "linked GET /api/items", 8: "linked GET /api/items"}
	with := func(more map[int]string) map[int]string {
		out := map[int]string{}
		for _, m := range []map[int]string{plain, more} {
			for line, text := range m {
				out[line] = text
			}
		}
		return out
	}
	for _, tc := range []struct {
		name    string
		entries []string
		want    map[int]string
		problem string
	}{
		{"no entry", nil, plain, ""},
		// The call outside functions (line 4) stays as it was read before.
		{"an entry of the older form", []string{old}, with(map[int]string{3: "linked GET /items declared", 5: "linked GET /api/items declared", 6: "linked GET /api/items declared"}), ""},
		// Lines 5 and 6 hold the text already, written in parts; line 4 has
		// the declared call alone, not the one of the function beside it.
		{"a text in front of the path", []string{prefixed}, with(map[int]string{3: "linked GET /api/items declared", 4: "unmatched declared", 5: "dynamic declared", 6: "dynamic declared"}), ""},
		{"a call the source reads keeps its reading", []string{"{module: web/api.tsx, function: maybe, url: 0, method: GET, prefix: /api}"}, plain, ""},
		{"an attribute with character references", []string{"{module: web/api.tsx, function: Lnk, url: {attribute: to}, method: GET}"}, with(map[int]string{9: "linked GET /items declared"}), ""},
		{"two entries through a re-export", []string{prefixed, "{module: web/barrel.ts, function: fetchIt, url: 0, method: POST}"}, plain,
			clients.WrapperInvalidDiagnostic + ": clients.wrappers entries at line 4 (get in web/api.tsx) and line 5 (fetchIt in web/barrel.ts) name the same function; none of them is used. Keep one."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, problems := run(t, tc.entries...)
			for line := 1; line < 12; line++ {
				if got[line] != tc.want[line] {
					t.Errorf("calls.tsx:%d is %q, want %q", line, got[line], tc.want[line])
				}
			}
			if want := slices.DeleteFunc([]string{tc.problem}, func(p string) bool { return p == "" }); !slices.Equal(problems, want) {
				t.Errorf("diagnostics %q, want %q", problems, want)
			}
		})
	}
}
