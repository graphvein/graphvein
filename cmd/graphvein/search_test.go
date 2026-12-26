package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestSearchCommand runs graphvein search over the text-search fixture.
func TestSearchCommand(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/text-search")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GRAPHVEIN_SQLITE_PATH", filepath.Join(root, ".graphvein", "index.db"))
	t.Setenv("GRAPHVEIN_POSTGRES_URL", "")
	call := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}
	if code, _, stderr := call("index", root, "--repository", "fixture"); code != 0 {
		t.Fatal(code, stderr)
	}
	for _, c := range []struct {
		args []string
		code int
		out  string
	}{
		{[]string{"orders.created", "--in", "services/orders", "--limit", "1", "--context", "1"}, 0, `file:services/orders/src/app.ts#services%2Forders%2Fsrc%2Fapp.ts
  services/orders/src/app.ts-6- // Topics are configured with ORDERS_TOPIC.
  services/orders/src/app.ts:7: const TOPIC = process.env.ORDERS_TOPIC ?? 'orders.created';
  services/orders/src/app.ts-8- 
2 matching lines in 1 file (scope production); 5 indexed files searched
1 more not shown; raise --limit
2 more lines in 1 test file; use --scope test
1 more line in 1 generated file; use --scope generated
`},
		{[]string{"--regexp", `INSERT .* \(id\)`, "--case-sensitive"}, 0, `function:services/orders/src/store.ts#save
  services/orders/src/store.ts:2: return query('INSERT INTO orders (id) VALUES ($1)', order.id);
1 matching line in 1 file (scope production); 10 indexed files searched
`},
		{[]string{"nowhere-in-here"}, 0, "0 matching lines in 0 files (scope production); 10 indexed files searched\n"},
		{[]string{"(", "--regexp"}, 2, ""},
		{[]string{"a", "--scope", "tests"}, 2, ""},
	} {
		args := append([]string{"search"}, c.args...)
		code, stdout, stderr := call(append(args, "--repository", "fixture", "--", root)...)
		if code != c.code || stdout != c.out || (code != 0) != (stderr != "") {
			t.Errorf("%v: %d %s\n%s\nwant\n%s", c.args, code, stderr, stdout, c.out)
		}
	}
	code, stdout, stderr := call("search", "settle(", root, "--repository", "fixture", "--json")
	var doc searchOutput
	if err := json.Unmarshal([]byte(stdout), &doc); code != 0 || err != nil {
		t.Fatal(code, err, stderr)
	}
	if doc.MatchingLines != 1 || len(doc.Results) != 1 || doc.Results[0].Node == nil || *doc.Results[0].Node != "function:services/orders/src/store.ts#settle" || doc.Results[0].Matches[0].Line != 5 {
		t.Errorf("json %s", stdout)
	}
}
