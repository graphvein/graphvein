package pycalls

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// joinCase is one URL join the reader models (rows OB-PY4 and OB-A8):
// a literal base and a request path or reference, with the URL (or, for
// httpx, the path) the reader gives. ok false: the reader does not read
// the join.
type joinCase struct {
	Library string `json:"library"`
	Base    string `json:"base"`
	Path    string `json:"path"`
	want    string
	ok      bool
}

// joinCases are documented httpx and CPython behaviours plus edge shapes
// (trailing slashes, dot segments, absolute and network-path references).
var joinCases = []joinCase{
	{"httpx", "http://catalog:8000", "/items", "/items", true},
	{"httpx", "http://catalog:8000/", "items", "/items", true},
	{"httpx", "http://catalog:8000/api", "/stock", "/api/stock", true},
	{"httpx", "http://catalog:8000/api", "stock", "/api/stock", true},
	{"httpx", "http://catalog:8000/api/", "/stock", "/api/stock", true},
	{"httpx", "http://catalog:8000/api/", "stock", "/api/stock", true},
	// A network-path reference: httpx reads "stock" as a host; the reader
	// does not read it (OB-A2 refuses it).
	{"httpx", "http://catalog:8000/api/v1", "//stock", "", false},
	{"httpx", "http://catalog:8000/api", "", "/api/", true},
	{"httpx", "http://catalog:8000/api", "/a/b/", "/api/a/b/", true},
	{"urljoin", "http://catalog:8000/api/", "stock", "http://catalog:8000/api/stock", true},
	{"urljoin", "http://catalog:8000/api", "stock", "http://catalog:8000/stock", true},
	{"urljoin", "http://catalog:8000/api/v1", "/health", "http://catalog:8000/health", true},
	{"urljoin", "http://catalog:8000/api/v1/", "../v2/x", "http://catalog:8000/api/v2/x", true},
	{"urljoin", "http://catalog:8000/a/b/c", "./d", "http://catalog:8000/a/b/d", true},
	{"urljoin", "http://catalog:8000/a/b", "", "http://catalog:8000/a/b", true},
	{"urljoin", "http://catalog:8000/a", "http://billing:9000/x", "http://billing:9000/x", true},
	{"urljoin", "http://catalog:8000/a", "//billing:9000/x", "http://billing:9000/x", true},
	{"urljoin", "http://catalog:8000", "items", "http://catalog:8000/items", true},
	{"urljoin", "http://catalog:8000/a/b/", "../../../x", "http://catalog:8000/x", true},
	{"urljoin", "http://catalog:8000/a?q=1", "b", "", false},
}

// readJoin is what the reader gives for a case.
func readJoin(c joinCase) (string, bool) {
	if c.Library == "urljoin" {
		return joinURL(c.Base, c.Path)
	}
	u := classify([]seg{{lit: c.Base}}, false)
	r := classify([]seg{{lit: c.Path}}, false)
	if u.host == "" || !u.known || c.Path != "" && (r.form != "relative_on_base" || !r.known) {
		return "", false
	}
	return httpxMerge(u.path, c.Path), true
}

// TestURLJoinOracle checks the modelled joins: always against the
// documented values, and against the real httpx and CPython when the
// oracle's output is given (scripts/oracle/url_join.sh).
func TestURLJoinOracle(t *testing.T) {
	type entry struct {
		ID      string `json:"id"`
		Library string `json:"library"`
		Base    string `json:"base"`
		Path    string `json:"path"`
	}
	var list []entry
	for i, c := range joinCases {
		got, ok := readJoin(c)
		if ok != c.ok || ok && got != c.want {
			t.Errorf("%s(%q, %q): %q %v, want %q %v", c.Library, c.Base, c.Path, got, ok, c.want, c.ok)
		}
		list = append(list, entry{fmt.Sprint(i), c.Library, c.Base, c.Path})
	}
	if file := os.Getenv("GRAPHVEIN_URL_JOIN_WRITE"); file != "" {
		data, _ := json.Marshal(list)
		if err := os.WriteFile(file, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	file := os.Getenv("GRAPHVEIN_URL_JOIN_ORACLE")
	if file == "" {
		return
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var results []struct {
		ID, URL, Path, Error string
	}
	if err := json.Unmarshal(data, &results); err != nil {
		t.Fatal(err)
	}
	if len(results) != len(joinCases) {
		t.Fatalf("oracle gave %d results for %d cases", len(results), len(joinCases))
	}
	agree := 0
	for i, r := range results {
		c := joinCases[i]
		got, ok := readJoin(c)
		if !ok {
			// A join the reader does not read claims nothing.
			agree++
			continue
		}
		want := r.URL
		if c.Library == "httpx" {
			want = r.Path
		}
		if r.Error != "" || got != want {
			t.Errorf("%s(%q, %q): reader %q, library %q %s", c.Library, c.Base, c.Path, got, want, r.Error)
			continue
		}
		agree++
	}
	t.Logf("%d of %d joins agree with the libraries", agree, len(joinCases))
}
