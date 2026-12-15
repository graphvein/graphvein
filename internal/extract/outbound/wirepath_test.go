package outbound

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestWirePathOracle checks row OB-A10 against the request lines the
// clients sent (testdata/wire-paths.jsonl: the Go net/http and Python
// requests, httpx, aiohttp and urllib wire checks of T119, and the TS-O
// and RS-O cases whose raw request line holds a dot segment or `//`).
// A library ResolvesDots lists must send RemoveDots of the path when the
// rule reads it; any other library sends the path as written; every path
// still holding `//` or a dot segment after the rule has a reason, so the
// linker never matches it.
func TestWirePathOracle(t *testing.T) {
	f, err := os.Open("testdata/wire-paths.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	families := map[string]bool{}
	s := bufio.NewScanner(f)
	n := 0
	for s.Scan() {
		var c struct {
			Case, Library, Path, Sent string
		}
		if err := json.Unmarshal(s.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		n++
		families[c.Library] = true
		claimed := c.Path
		if ResolvesDots[c.Library] {
			if p, ok := RemoveDots(c.Path); ok {
				claimed = p
			}
		}
		if claimed != c.Sent && PathReason(claimed) == "" {
			t.Errorf("%s %s: the rule claims %s, the client sent %s", c.Case, c.Library, claimed, c.Sent)
		}
		if claimed == c.Sent && (strings.Contains(c.Sent, "//") || strings.Contains(c.Sent, "/../") || strings.Contains(c.Sent, "/./")) && PathReason(claimed) == "" {
			t.Errorf("%s %s: %s holds // or a dot segment and has no reason", c.Case, c.Library, claimed)
		}
		if !ResolvesDots[c.Library] && c.Sent != c.Path {
			t.Errorf("%s %s: sends %s for %s, but the library is not listed as resolving dots", c.Case, c.Library, c.Sent, c.Path)
		}
	}
	for _, lib := range []string{"net/http", LibraryRequests, LibraryHTTPX, LibraryAiohttp, LibraryUrllib, "native", "axios", LibraryGot, LibraryUndici, LibraryNodeFetch, LibraryReqwest, LibraryUreq, LibraryHyper} {
		if !families[lib] {
			t.Errorf("no wire case for %s", lib)
		}
	}
	t.Logf("%d wire cases", n)
}

func TestRemoveDots(t *testing.T) {
	for in, want := range map[string]string{
		"/api/../x":   "/x",
		"/a/./b":      "/a/b",
		"/a/b/..":     "/a/",
		"/a//../b":    "/a/b",
		"/{id}/../x":  "/{id}/../x",
		"/../x":       "/../x",
		"/a/%2e%2e/x": "/a/%2e%2e/x",
		"/plain/{id}": "/plain/{id}",
	} {
		if got, _ := RemoveDots(in); got != want {
			t.Errorf("RemoveDots(%s) = %s, want %s", in, got, want)
		}
	}
}
