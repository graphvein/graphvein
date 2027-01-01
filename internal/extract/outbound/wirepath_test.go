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

// TestServerSlashOracle checks KeepsLeadingSlashes against what the real
// servers answered (testdata/server-slashes.jsonl: requests sent over a raw
// socket to synthetic servers, ADR 0123): a listed framework answers 404 to
// every path that starts with `//`, for GET and POST, in every audited
// version and router setup, except a route whose first segment is no
// literal and a middleware that rewrites the URL.
func TestServerSlashOracle(t *testing.T) {
	f, err := os.Open("testdata/server-slashes.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	// The setups row CR-45 refuses (a wildcard or path parameter first) or
	// names in its text (a middleware that removes the slash).
	excepted := map[string]bool{"star": true, "path": true, "mw": true}
	checked := map[string]int{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		var c struct {
			Servers                []string
			Setup, Path, Get, Post string
		}
		if err := json.Unmarshal(s.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(c.Path, "//") || excepted[c.Setup] {
			continue
		}
		for _, server := range c.Servers {
			framework, _, _ := strings.Cut(server, " ")
			if KeepsLeadingSlashes[framework] == "" {
				continue
			}
			checked[framework]++
			if c.Post != "404" || c.Setup == "" && c.Get != "404" {
				t.Errorf("%s %s %s: GET %s, POST %s", server, c.Setup, c.Path, c.Get, c.Post)
			}
		}
	}
	for framework := range KeepsLeadingSlashes {
		if checked[framework] < 10 {
			t.Errorf("%s: %d cases", framework, checked[framework])
		}
	}
	for in, want := range map[string]string{"//a": "/a", "/a///b//": "/a/b/", "/a/b": "/a/b"} {
		if got := SingleSlashes(in); got != want {
			t.Errorf("SingleSlashes(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestBaseJoinOracle checks row OB-A11 against the paths the real clients
// sent for a base with and without a path and a final slash
// (testdata/base-joins.jsonl): requests 2.34.2, httpx 0.28.1, urllib,
// fetch of Node.js 24, axios 1.21.1, got 14.4.7, ky 2.0.0, request 2.88.2,
// undici 8.14.0, effect 4.2.1, Go net/http 1.27, reqwest 0.12.24. got takes its path
// without the leading slash, as it requires.
func TestBaseJoinOracle(t *testing.T) {
	f, err := os.Open("testdata/base-joins.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	seen := map[string]bool{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		var c struct{ Library, Join, Base, Path, Sent string }
		if err := json.Unmarshal(s.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		seen[c.Join] = true
		if got := JoinPath(c.Base, c.Path, c.Join); got != c.Sent {
			t.Errorf("%s %q: base %q and path %q give %s, the client sent %s", c.Library, c.Join, c.Base, c.Path, got, c.Sent)
		}
	}
	for _, join := range append([]string{JoinText}, BaseJoins...) {
		if !seen[join] {
			t.Errorf("no wire case for %q", join)
		}
	}
	if got := JoinPath("/api/", "", JoinText); got != "" {
		t.Errorf("a path that is not read gives %q", got)
	}
}
