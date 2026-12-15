package clients

import (
	"bufio"
	"net/url"
	"os"
	"strings"
	"testing"

	"encoding/json"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestNodeClientJoinOracle checks the URL each Node.js client form gives
// (rows OB-TS1 to OB-TS4, and the fetch and axios forms server-side code
// uses) against the TS-O truth tables measured with the real packages
// (axios 1.21.1, got 16.2.0, ky 2.2.0, undici 8.14.0, node-fetch 3.3.2 on
// Node.js 26.13.1; the observations are testdata/node-clients-truth.jsonl,
// one line per case of the T119 task record (internal)). Every case
// the client reader can express is read: a request the library sends
// must give the observed origin and path (query dropped, dot segments
// resolved); a request the library refuses must give no template, or a
// relative URL (which the server-side pass refuses,
// relative_url_without_base). The deviations the reader keeps on
// purpose are listed and checked as such.
func TestNodeClientJoinOracle(t *testing.T) {
	f, err := os.Open("testdata/node-clients-truth.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	observed := map[string]struct {
		URL   *string `json:"observed_url"`
		Error *string `json:"error"`
		Notes string  `json:"request_line"`
	}{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1<<20), 1<<20)
	for scanner.Scan() {
		var o struct {
			Case  string  `json:"case"`
			URL   *string `json:"observed_url"`
			Error *string `json:"error"`
			Notes string  `json:"request_line"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &o); err != nil {
			t.Fatal(err)
		}
		observed[o.Case] = struct {
			URL   *string `json:"observed_url"`
			Error *string `json:"error"`
			Notes string  `json:"request_line"`
		}{o.URL, o.Error, o.Notes}
	}
	if len(observed) != 67 {
		t.Fatalf("%d cases, want 67", len(observed))
	}
	const a, b1, b2, b3, bx = "http://svc-a:8081", "http://svc-a:8081/api", "http://svc-a:8081/api/", "http://svc-a:8081/api//", "http://svc-b:8082"
	lit := func(s string) expr { return expr{Kind: "literal", Name: s, Text: "'" + s + "'"} }
	obj := func(kv ...string) expr {
		props := map[string]facts.RouteExpr{}
		for i := 0; i+1 < len(kv); i += 2 {
			props[kv[i]] = lit(kv[i+1])
		}
		return expr{Kind: "object", Text: "{}"}.WithProperties(props)
	}
	axiosOn := func(base string) object { b := lit(base); return object{kind: "axios", key: "k", base: &b} }
	cases := map[string]request{
		"TF-01": {library: "fetch", url: lit(a + "/api/x?y=1")},
		"TF-02": {library: "fetch", url: lit("/x")},
		"TF-04": {library: "fetch", url: lit(a + "//users")},
		"TF-05": {library: "fetch", url: lit(a + "/api/../x")},
		"TF-06": {library: "fetch", url: lit(a + "/a b")},
		"TF-07": {library: "fetch", url: lit(a + "/api/x")},
		"TA-01": {library: "axios", object: axiosOn(b1), url: lit("users")},
		"TA-02": {library: "axios", object: axiosOn(b2), url: lit("users")},
		"TA-03": {library: "axios", object: axiosOn(b1), url: lit("/users")},
		"TA-04": {library: "axios", object: axiosOn(b2), url: lit("/users")},
		"TA-05": {library: "axios", object: axiosOn(b3), url: lit("/users")},
		"TA-06": {library: "axios", object: axiosOn(b2), url: lit("//users")},
		"TA-07": {library: "axios", object: axiosOn(b2), url: lit(bx + "/x")},
		"TA-08": {library: "axios", object: object{kind: "axios", key: "k", base: ptr(lit(b2)), absoluteAppended: true}, url: lit(bx + "/x")},
		"TA-09": {library: "axios", object: axiosOn(b2), url: lit("")},
		"TA-10": {library: "axios", object: axiosOn(b2), url: lit("../users")},
		"TA-11": {library: "axios", object: axiosOn(b2), url: lit("?q=1")},
		"TA-12": {library: "axios", object: axiosOn(b2), url: lit("users")},
		"TA-13": {library: "axios", object: object{kind: "external", file: "axios", name: "default"}, url: lit("/users")},
		"TA-14": {library: "axios", object: object{kind: "external", file: "axios", name: "default"}, url: lit("svc-a:8081/x")},
		"TA-15": {library: "axios", object: object{kind: "external", file: "axios", name: "default"}, url: lit("http:svc-a:8081/x")},
		"TA-16": {library: "axios", object: axiosOn(b2), url: lit("users")},
		"TA-17": {library: "axios", object: object{kind: "external", file: "axios", name: "default"}, url: lit("v1/items/7"), config: obj("baseURL", a)},
		"TG-S1": {library: libraryGot, url: lit("unicorn"), config: obj("prefixUrl", a)},
		"TG-01": {library: libraryGot, url: lit("users"), config: obj("prefixUrl", b1)},
		"TG-02": {library: libraryGot, url: lit("users"), config: obj("prefixUrl", b2)},
		"TG-03": {library: libraryGot, url: lit("/users"), config: obj("prefixUrl", b1)},
		"TG-04": {library: libraryGot, url: lit(bx + "/x"), config: obj("prefixUrl", b1)},
		"TG-05": {library: libraryGot, url: lit(bx + "/x"), config: obj("prefixUrl", b1, "allowAbsoluteUrls", "false")},
		"TG-06": {library: libraryGot, url: lit(""), config: obj("prefixUrl", b2)},
		"TG-07": {library: libraryGot, url: lit("../users"), config: obj("prefixUrl", b2)},
		"TG-08": {library: libraryGot, url: lit("users"), config: obj("prefixUrl", b2)},
		"TG-09": {library: libraryGot, url: lit("/users")},
		"TG-10": {library: libraryGot, object: object{kind: libraryGot, options: []nodeOptions{{file: "a.ts", value: obj("prefixUrl", b1)}}}, url: lit("v2/x")},
		"TG-11": {library: libraryGot, url: lit("users"), config: obj("prefixUrl", a+"/api?x=1")},
		"TK-01": {library: libraryKy, url: lit("users"), config: obj("baseUrl", b2)},
		"TK-02": {library: libraryKy, url: lit("/users"), config: obj("baseUrl", b2)},
		"TK-03": {library: libraryKy, url: lit("users"), config: obj("baseUrl", b1)},
		"TK-04": {library: libraryKy, url: lit("users"), config: obj("prefix", b1)},
		"TK-05": {library: libraryKy, url: lit("/users"), config: obj("prefix", b1)},
		"TK-06": {library: libraryKy, url: lit("/users"), config: obj("prefix", b3)},
		"TK-07": {library: libraryKy, url: lit(bx + "/x"), config: obj("baseUrl", b2)},
		"TK-08": {library: libraryKy, url: lit("users"), config: obj("prefix", "/api", "baseUrl", a)},
		"TK-09": {library: libraryKy, url: lit("users"), config: obj("prefixUrl", b2)},
		"TK-10": {library: libraryKy, url: lit("/x")},
		"TU-01": {library: libraryUndici, url: lit(a + "/api/x?y=1")},
		"TU-02": {library: libraryUndici, url: lit(a + "/api/../x")},
		"TU-03": {library: libraryUndici, url: expr{Kind: "dynamic", Text: "A"}},
		"TN-01": {library: "fetch", reported: libraryNodeFetch, url: lit(a + "/api/x")},
		"TN-02": {library: "fetch", reported: libraryNodeFetch, url: lit("/x")},
		"TN-03": {library: "fetch", reported: libraryNodeFetch, url: lit(a + "//users")},
		"TN-04": {library: "fetch", reported: libraryNodeFetch, url: lit(a + "/api/../x")},
	}
	// The ky join, the WHATWG resolution of a literal baseUrl, is also
	// checked on the plain URL cases.
	for id, c := range map[string][2]string{"TW-01": {"users", b1}, "TW-02": {"users", b2}, "TW-03": {"/users", b2}, "TW-07": {"", b2}, "TW-04": {"../users", b2}, "TW-05": {"//svc-b:8082/x", b2}} {
		cases[id] = request{library: libraryKy, url: lit(c[0]), config: obj("baseUrl", c[1])}
	}
	// The wire path (row OB-A10): every client removes dot segments before
	// it sends (the raw request line of TF-05, TA-10, TG-07, TU-02, TN-04
	// is GET /x or GET /users) and keeps `//` (TF-04, TN-03: GET //users).
	dots := map[string]bool{"TF-05": true, "TA-10": true, "TG-07": true, "TU-02": true, "TN-04": true}
	slashes := map[string]bool{"TF-04": true, "TN-03": true}
	r := resolver{files: map[string]facts.Facts{}, sources: map[string][]byte{"package.json": []byte(`{"dependencies":{"ky":"2.2.0"}}`)}}
	checked := 0
	for id, q := range cases {
		if q.method.Kind == "" {
			q.method = defaultMethod()
		}
		o, ok := observed[id]
		if !ok {
			t.Fatalf("%s: no observation", id)
		}
		attrs := r.attributes("a.ts", 0, q, "GET", true, nil)
		template, _ := attrs["path_template"].(string)
		origin, _ := attrs["origin"].(string)
		checked++
		if o.Error != nil || id == "TA-14" {
			// Refused by the library (TA-14: no http or https scheme):
			// no template, or a relative URL the server-side pass refuses.
			if template != "" && strings.HasPrefix(origin, "http") {
				t.Errorf("%s: the library refuses (%s); the reader gives %s%s", id, deref(o.Error), origin, template)
			}
			continue
		}
		if id == "TU-03" {
			if template != "" {
				t.Errorf("%s: a path option must leave the URL unread, got %s", id, template)
			}
			continue
		}
		if id == "TW-04" || id == "TW-05" || id == "TA-08" {
			// Not read: a dot segment on a ky baseUrl (no template), a
			// network-path input (an origin without a scheme, which the
			// server-side pass refuses), axios allowAbsoluteUrls (no
			// template).
			if template != "" && strings.HasPrefix(origin, "http") {
				t.Errorf("%s: want no template, got %s%s", id, origin, template)
			}
			continue
		}
		u, err := url.Parse(*o.URL)
		if err != nil {
			t.Fatal(err)
		}
		want := u.EscapedPath()
		if u.RawPath == "" {
			want = u.Path
		}
		want = strings.ReplaceAll(want, "%20", " ")
		wantOrigin := u.Scheme + "://" + u.Host
		switch {
		case dots[id]:
			wire := requestLine(o.Notes)
			if wire == "" {
				wire = resolveDots(want)
			}
			if strings.Contains(template, "..") || template != trimSlash(wire) {
				t.Errorf("%s: dot segments: got %s, sent %s", id, template, wire)
			}
		case slashes[id]:
			if template != want || !strings.Contains(want, "//") || requestLine(o.Notes) != want {
				t.Errorf("%s: slashes: got %s, observed %s (sent %s)", id, template, want, requestLine(o.Notes))
			}
		default:
			if origin != wantOrigin || template != trimSlash(want) {
				t.Errorf("%s: got %s%s, observed %s%s", id, origin, template, wantOrigin, want)
			}
		}
	}
	if checked < 55 {
		t.Errorf("%d cases checked", checked)
	}
	t.Logf("%d of 67 TS-O cases checked", checked)
}

func ptr(e expr) *expr { return &e }

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func trimSlash(p string) string {
	if len(p) > 1 {
		return strings.TrimSuffix(p, "/")
	}
	return p
}

// resolveDots removes dot segments as the URL standard does.
func resolveDots(p string) string {
	var out []string
	for _, s := range strings.Split(p, "/") {
		switch s {
		case ".":
		case "..":
			if len(out) > 1 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, s)
		}
	}
	return trimSlash(strings.Join(out, "/"))
}

// requestLine is the path of the raw request line the oracle captured
// ("GET /x", copied from the case's notes), "" when it has none.
func requestLine(line string) string {
	parts := strings.Fields(line)
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
}
