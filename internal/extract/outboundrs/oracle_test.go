package outboundrs

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The Rust URL oracle (testdata/rust-url-oracle.jsonl, recorded in the
// T119 task record (internal)): the URL the url crate 2.5.9, reqwest
// 0.13.5, ureq 3.5.2 and hyper 1.13.0 produce for 69 forms, measured
// outside this repository with the real crates. These
// tests check the pass against every case it can express: a URL the pass
// claims must be the URL the library holds (its origin and path; the
// query and fragment are not part of a path template), and every case the
// library refuses must be refused. A case the pass refuses although the
// library accepts it is counted, never a claim.

type oracleCase struct {
	Case        string  `json:"case"`
	Input       string  `json:"input"`
	ObservedURL *string `json:"observed_url"`
	Error       *string `json:"error"`
}

func oracleCases(t *testing.T) map[string]oracleCase {
	t.Helper()
	f, err := os.Open("testdata/rust-url-oracle.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]oracleCase{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var c oracleCase
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		out[c.Case] = c
	}
	if len(out) != 69 {
		t.Fatalf("%d oracle cases, want 69", len(out))
	}
	return out
}

// wantURL is the observed URL without query and fragment ("" for a
// library error or a URL that is no http(s) URL).
func wantURL(c oracleCase) string {
	if c.Error != nil || c.ObservedURL == nil {
		return ""
	}
	u := *c.ObservedURL
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return ""
	}
	return cutQuery(u)
}

var joinInput = regexp.MustCompile(`^base=(\S+) join\("(.*)"\)$`)
var parseInput = regexp.MustCompile(`^Url::parse\("(.*)"\)$`)

// TestURLCrateOracle checks Url::parse and Url::join (cases RP-*, RJ-*)
// against the url crate.
func TestURLCrateOracle(t *testing.T) {
	agree, refused := 0, 0
	for _, c := range oracleCases(t) {
		var got string
		var ok bool
		switch {
		case strings.HasPrefix(c.Case, "RP-"):
			m := parseInput.FindStringSubmatch(c.Input)
			if m == nil {
				t.Fatalf("%s: input %q", c.Case, c.Input)
			}
			origin, path, okp := splitBase(m[1])
			got, ok = origin+path, okp && readablePath(m[1])
		case strings.HasPrefix(c.Case, "RJ-"):
			m := joinInput.FindStringSubmatch(c.Input)
			if m == nil {
				t.Fatalf("%s: input %q", c.Case, c.Input)
			}
			got, ok = JoinURL(m[1], m[2])
		default:
			continue
		}
		want := wantURL(c)
		switch {
		case !ok:
			refused++
			t.Logf("%s refused by the pass; the url crate gives %q", c.Case, want)
		case got != want:
			t.Errorf("%s %s: pass %q, url crate %q", c.Case, c.Input, got, want)
		default:
			agree++
		}
	}
	t.Logf("url crate: %d agree, %d refused by the pass", agree, refused)
	if agree < 20 {
		t.Errorf("only %d cases agree", agree)
	}
}

// readablePath reports whether a literal URL has no character the url
// crate would percent-encode (the pass refuses those).
func readablePath(u string) bool {
	return !encodedLiteral([]segment{{Kind: SegLiteral, Text: u}})
}

// clientCases are the request forms of the R, U and H cases written as
// Rust: B1 and B2 are the brief's bases.
var clientCases = map[string]string{
	"RR-01": `c.get("http://svc-a:8081/api/x?y=1").send()`,
	"RR-02": `c.get(format!("{}/users", "http://svc-a:8081/")).send()`,
	"RR-03": `c.get(format!("{}/users", "http://svc-a:8081")).send()`,
	"RR-04": `c.get(format!("{}{}", B1, "users")).send()`,
	"RR-05": `c.get("/users").send()`,
	"RR-06": `c.get("svc-a:8081/users").send()`,
	"RR-07": `c.get(reqwest::Url::parse(B1).unwrap().join("users").unwrap()).send()`,
	"RR-08": `c.get(reqwest::Url::parse(B2).unwrap().join("users").unwrap()).send()`,
	"RR-09": `c.post("http://svc-a:8081/api/x").body("{}").send()`,
	"RR-10": `c.request(reqwest::Method::PUT, "http://svc-b:8082/v1/items/7").send()`,
	"RR-11": `c.get("http://svc-a:8081/a b").send()`,
	"RR-12": `c.get("http://svc-a:8081/api/../x").send()`,
	"RR-15": `reqwest::get("http://svc-a:8081/top")`,
	"RR-16": `c.get("http://svc-a:8081/x#frag").send()`,
	"RU-01": `ureq::get("http://svc-a:8081/api/x").call()`,
	"RU-02": `ureq::get("http://svc-a:8081/api/../x").call()`,
	"RU-03": `ureq::get("/x").call()`,
	"RU-04": `ureq::get("http://svc-a:8081/a b").call()`,
	"RU-05": `ureq::post(format!("{}/users", "http://svc-a:8081/")).send("")`,
	"RU-06": `ureq::get(url::Url::parse(B2).unwrap().join("users").unwrap().as_str()).call()`,
	"RU-07": `ureq::get("svc-a:8081/x").call()`,
	"RU-08": `ureq::get("http://svc-a:8081/x").query("q", "1 2").call()`,
	"RH-01": `h.request(Request::builder().uri("http://svc-a:8081/api/x").body(Empty::new()).unwrap())`,
	"RH-02": `h.request(Request::builder().uri("/api/x").body(Empty::new()).unwrap())`,
	"RH-03": `h.request(Request::builder().uri("http://svc-a:8081/api/../x").body(Empty::new()).unwrap())`,
	"RH-04": `h.request(Request::builder().uri("http://svc-a:8081/a b").body(Empty::new()).unwrap())`,
	"RH-05": `h.request(Request::builder().uri(format!("{}/users", "http://svc-a:8081/")).body(Empty::new()).unwrap())`,
	"RH-06": `h.request(Request::builder().uri("http://svc-a:8081").body(Empty::new()).unwrap())`,
}

// notExpressed are the cases no source form of the pass writes: RR-13
// (not compiled with default features off), RR-14 (a base whose value is
// the run's environment), RH-07 and RH-08 (http::Uri parses, no request).
var notExpressed = []string{"RR-13", "RR-14", "RH-07", "RH-08"}

// TestClientOracle runs the pass on each R, U and H case written as Rust
// and compares the URL it claims (origin and path template) with the URL
// the library holds; a library error must give no URL.
func TestClientOracle(t *testing.T) {
	cases := oracleCases(t)
	var names []string
	for name := range clientCases {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("use hyper::Request;\nuse http_body_util::Empty;\nconst B1: &str = \"http://svc-a:8081/api\";\nconst B2: &str = \"http://svc-a:8081/api/\";\n")
	for _, name := range names {
		fmt.Fprintf(&b, "async fn case_%s(c: &reqwest::Client, h: &Hyper) { let _ = %s; }\n", strings.ReplaceAll(name, "-", "_"), clientCases[name])
	}
	b.WriteString("fn main() {}\n")
	files, modules := load(t, map[string]string{
		"Cargo.toml":  "[package]\nname = \"oracle\"\nedition = \"2021\"\n[dependencies]\nreqwest = \"0.13\"\nureq = \"3\"\nhyper = \"1\"\nhttp-body-util = \"0.1\"\nurl = \"2\"\n",
		"src/main.rs": b.String(),
	})
	nodes, _, _ := Link(Input{Files: files, Modules: modules})
	claimed := map[string]string{}
	for _, n := range nodes {
		if n.Kind != "client_call" {
			continue
		}
		name := strings.ReplaceAll(strings.TrimPrefix(strings.SplitN(n.QualifiedName, ".", 2)[0], "case_"), "_", "-")
		paths, _ := n.Attributes["paths"].([]map[string]any)
		if len(paths) != 1 {
			t.Fatalf("%s: %d paths", name, len(paths))
		}
		origin, _ := paths[0]["origin"].(string)
		template, _ := paths[0]["template"].(string)
		if origin != "" && template != "" {
			if trailing, _ := paths[0]["trailing_slash"].(bool); trailing {
				template += "/"
			}
			claimed[name] = origin + template
		}
	}
	agree, refused := 0, 0
	for _, name := range names {
		want := wantURL(cases[name])
		got, ok := claimed[name]
		switch {
		case !ok:
			refused++
			if want == "" {
				agree++
			} else {
				t.Logf("%s refused by the pass; the library holds %q", name, want)
			}
		case got != want:
			t.Errorf("%s %s: pass %q, library %q", name, clientCases[name], got, want)
		default:
			agree++
		}
	}
	for _, name := range notExpressed {
		if _, ok := cases[name]; !ok {
			t.Errorf("%s is no oracle case", name)
		}
	}
	t.Logf("clients: %d cases, %d agree (refusals of library errors included), %d refused by the pass", len(names), agree, refused)
}
