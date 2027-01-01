package effectrpc

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
)

const httpFixtures = "../../../testdata/fixtures/effect-http"

func httpFixture(t *testing.T, project string) Input { return fixtureAt(t, httpFixtures, project) }

// fixtureAt reads one project below a folder of fixtures.
func fixtureAt(t *testing.T, folder, project string) Input {
	t.Helper()
	root := filepath.Join(folder, project)
	files := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		rel, _ := filepath.Rel(root, p)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return input(t, files)
}

type httpOracle struct {
	Sends map[string]struct {
		Sent    []string
		Failure string
	}
}

func readHTTPOracle(t *testing.T, project string) httpOracle {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(httpFixtures, "oracle", project+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var o httpOracle
	if err := json.Unmarshal(data, &o); err != nil {
		t.Fatal(err)
	}
	return o
}

func httpRequests(t *testing.T, in Input) []contract.Node {
	t.Helper()
	nodes, _, _ := clients.LinkWithRoot(in.TypeScript, in.Modules, nil, nil, clients.Options{Effect: Requests(in)}, in.Sources, "", in.Tests)
	return nodes
}

// unreadRequests are the requests of the fixtures whose address the rows
// refuse, or know only in part, with what the record says instead.
var unreadRequests = map[string]string{
	"v4 GET https://new.example/a":                "address not read",
	"v4 GET https://proxy.example/in":             "address not read",
	"v4 GET https://one.example/same":             "address not read",
	"v4 GET https://two.example/same":             "address not read",
	"v4 GET https://usage.example/usage":          "HttpClient /usage",
	"v4 GET https://api.stripe.com/invoices":      `process.env.BILLING_URL??"https://api.stripe.com" /invoices`,
	"v4 POST https://api.example/orders":          " https://api.example/orders",
	"v4 DELETE https://api.example/order":         "address not read",
	"v4 GET https://chosen.example/x":             "address not read",
	"v4 GET https://let.example/x":                "address not read",
	"v3 GET https://glued.exampleitems":           "address not read",
	"v4 DELETE https://files.example/files/7":     "DELETE https://files.example/files/{id}",
	"v4 GET https://status.example/health?deep=1": "GET https://status.example/health",
}

// TestHTTPRequests compares the requests of the fixtures with what the real
// library sends for them (rows EH-Q1 to EH-Q8 and EH-U).
func TestHTTPRequests(t *testing.T) {
	parameter := regexp.MustCompile(`\{[^}]*\}`)
	for _, project := range []string{"v4", "v3", "beta"} {
		want := map[string]bool{}
		for id, s := range readHTTPOracle(t, project).Sends {
			if s.Failure != "" {
				t.Errorf("%s: the oracle failed: %s", id, s.Failure)
			}
			for _, r := range s.Sent {
				want[r] = false
			}
		}
		var said []string
		for _, n := range httpRequests(t, httpFixture(t, project)) {
			if n.Attributes["library"] != clients.LibraryEffect {
				t.Errorf("%s: %s is read as %v", project, n.Identity, n.Attributes["library"])
			}
			for _, p := range n.Attributes["paths"].([]map[string]any) {
				origin, _ := p["origin"].(string)
				template, _ := p["template"].(string)
				method, _ := n.Attributes["method"].(string)
				switch {
				case template == "":
					said = append(said, "address not read")
				case origin == "":
					base, _ := n.Attributes["base_expression"].(string)
					said = append(said, base+" "+template)
				default:
					text := method + " " + origin + template
					said = append(said, text)
					re := regexp.MustCompile("^" + parameter.ReplaceAllString(regexp.QuoteMeta(strings.NewReplacer("{", "\x01", "}", "\x02").Replace(text)), "") + `(\?.*)?$`)
					pattern := strings.NewReplacer("\x01", "{", "\x02", "}").Replace(re.String())
					pattern = parameter.ReplaceAllString(pattern, "[^/]+")
					found := false
					for r := range want {
						if ok, _ := regexp.MatchString(pattern, r); ok {
							want[r], found = true, true
						}
					}
					if !found && method != "" {
						t.Errorf("%s: %s is claimed at %s:%d; the library sends no such request", project, text, n.File, n.Span.StartLine)
					}
				}
			}
		}
		sort.Strings(said)
		all := "\n" + strings.Join(said, "\n") + "\n"
		for r, found := range want {
			if instead, listed := unreadRequests[project+" "+r]; listed {
				if !strings.Contains(all, "\n"+instead+"\n") {
					t.Errorf("%s: %s should be recorded as %q", project, r, instead)
				}
			} else if !found {
				t.Errorf("%s: %s is not read", project, r)
			}
		}
		if t.Failed() {
			t.Logf("%s says:%s", project, all)
		}
	}
}

// TestEffectHTTPContract keeps the rows of the code, the claim table and the
// public table the same, and checks that a fixture reaches each of them.
func TestEffectHTTPContract(t *testing.T) {
	link := regexp.MustCompile(`\]\([^)]*/`)
	rows := func(path string) (ids, lines []string) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
			if strings.HasPrefix(line, "| EH-") {
				ids, lines = append(ids, strings.TrimSpace(strings.Split(line, "|")[1])), append(lines, link.ReplaceAllString(line, "]("))
			}
		}
		return ids, lines
	}
	var code []string
	for _, r := range HTTPContract {
		code = append(code, r.ID)
	}
	ids, claims := rows("../../../docs/contract/claims/effect-http.md")
	_, public := rows("../../../docs/extract/effect-http.md")
	if !reflect.DeepEqual(ids, code) {
		t.Errorf("claim table rows %v, code %v", ids, code)
	}
	if !reflect.DeepEqual(claims, public) {
		t.Error("the claim table and docs/extract/effect-http.md differ")
	}
	reached := map[string]bool{}
	SetTagHook(func(row string) {
		if strings.HasPrefix(row, "EH-") && !slices.Contains(code, row) {
			t.Errorf("row %s is not in the contract", row)
		}
		reached[row] = true
	})
	defer SetTagHook(nil)
	for _, project := range []string{"v4", "v3", "beta"} {
		Requests(httpFixture(t, project))
	}
	for _, project := range []string{"v4", "v3", "adverse", "layered"} {
		Routes(fixtureAt(t, serverFixtures, project))
	}
	next := fixtureAt(t, serverFixtures, "next")
	next.Routes = []contract.Node{{File: "app/api/ping/route.ts", Attributes: map[string]any{"method": "GET", "paths": []map[string]any{{"template": "/api/ping"}}}}}
	Routes(next)
	for _, id := range code {
		if !reached[id] {
			t.Errorf("no fixture reaches row %s", id)
		}
	}
}
