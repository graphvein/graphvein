package secretmask

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// token is a random-looking text made here, so no committed file holds one.
const token = "q8Zr4LmT2v" + "Xw9KpN3sYc7HdE"

func TestFactsRestore(t *testing.T) {
	source := `const BASE = 'https://svc:plantedone@h.example/a?token=plantedtwo&page=1'
const API_KEY = "planted <three> & é"
const plain = '` + token + `'
const same = 'Name'
const token = '令牌更新成功'
get('--token <token>', 'the token',
  'plantedfour')
const escaped = "secret\u0041plantedfive"



const n = 'ordinary text'
`
	value := map[string]any{
		"Name": "BASE", "Text": "https://svc:plantedone@h.example/a?token=plantedtwo&page=1", "Key": "planted <three> & é", "Plain": []string{token, "/x/" + token + "/y"},
		"Args": "'--token <token>','the token','plantedfour'", "Escaped": "secretAplantedfive", "Ordinary": "ordinary text", "Cut": "https://svc:plantedo", "CutToken": "/x/" + token[:12], "Same": "Name", "Runes": "编辑令牌的 令牌更断", "Line": "a\nName",
	}
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	masked := Facts(data, []byte(source))
	for _, s := range []string{"plantedo", "plantedtwo", token[:8], "planted ", "three", "plantedfour", "plantedfive", token} {
		if bytes.Contains(masked, []byte(s)) {
			t.Errorf("the cached payload holds %q: %s", s, masked)
		}
	}
	if !bytes.Contains(masked, []byte("ordinary text")) {
		t.Errorf("ordinary text was replaced: %s", masked)
	}
	back, err := Restore(masked, []byte(source))
	if err != nil || !bytes.Equal(back, data) {
		t.Fatalf("restored %s (%v), want %s", back, err, data)
	}
	if _, err := Restore(masked, []byte("short")); !errors.Is(err, ErrRestore) {
		t.Fatalf("restoring with another source gave %v", err)
	}
	if got := Facts(data, []byte("nothing here")); !bytes.Equal(got, data) {
		t.Fatalf("a source without a suspect literal changed the payload: %s", got)
	}
}

// TestFactsOfALongLine: a bundled file is one long line; only the literals
// near a secret word are replaced, and the work grows with the file, not
// with its square.
func TestFactsOfALongLine(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&b, "var a%d='literal %d';", i, i)
		if i == 250 {
			b.WriteString("x='far from it';")
		}
		if i%500 == 0 {
			fmt.Fprintf(&b, "const PASSWORD='plantedvalue%d';", i)
		}
	}
	data, err := json.Marshal(map[string]string{"Text": b.String()})
	if err != nil {
		t.Fatal(err)
	}
	masked := Facts(data, []byte(b.String()))
	if bytes.Contains(masked, []byte("plantedvalue")) || !bytes.Contains(masked, []byte("far from it")) {
		t.Error("the literals near the word are not the ones replaced")
	}
	if back, err := Restore(masked, []byte(b.String())); err != nil || !bytes.Equal(back, data) {
		t.Errorf("not restored: %v", err)
	}
}

func call(t *testing.T, line int, name string) contract.Node {
	t.Helper()
	id, err := contract.Identity("client_call", "web/a.ts", "f."+name)
	if err != nil {
		t.Fatal(err)
	}
	return contract.Node{Type: "node", Kind: "client_call", Level: 4, Identity: id, Name: name, QualifiedName: "f." + name, File: "web/a.ts", Span: &contract.Span{StartLine: line, EndLine: line, EndColumn: 1},
		Attributes: map[string]any{"url_expression": strings.TrimPrefix(name, "GET ")}}
}

func TestRecords(t *testing.T) {
	kept := "k" + token
	routeID, err := contract.Identity("route", "api/r.ts", "GET /hooks/"+kept)
	if err != nil {
		t.Fatal(err)
	}
	nodes := []contract.Node{
		{Kind: "route", Identity: routeID, Name: "GET /hooks/" + kept},
		// Listed out of source order: the later line takes the ordinal.
		call(t, 9, "GET '/x/"+token+"a'"), call(t, 2, "GET '/x/"+token+"b'"), call(t, 5, "GET '/x?page=1'"), call(t, 6, "GET '/hooks/"+kept+"'"),
		call(t, 7, "GET 'https://u:planted@h.example/y'"),
	}
	// A folder with a random name, as Next.js writes them.
	folder := "static/" + "Z" + token + "/m.js"
	folderID, err := contract.Identity("file", folder, folder)
	if err != nil {
		t.Fatal(err)
	}
	nodes = append(nodes, contract.Node{Kind: "file", Identity: folderID, Name: "m.js", QualifiedName: folder, File: folder})
	r := NewRecords(nodes)
	var names []string
	for _, n := range nodes {
		n = r.Node(n)
		_, _, qualified, err := contract.ParseIdentity(n.Identity)
		if err != nil || qualified != n.QualifiedName && n.Kind != "route" {
			t.Errorf("identity %s does not hold %s (%v)", n.Identity, n.QualifiedName, err)
		}
		names = append(names, n.Identity)
	}
	id := func(name string) string { s, _ := contract.Identity("client_call", "web/a.ts", "f."+name); return s }
	want := []string{routeID, id("GET '/x/{redacted}'@2"), id("GET '/x/{redacted}'"), nodes[3].Identity, nodes[4].Identity, id("GET 'https://h.example/y'"), folderID}
	if strings.Join(names, "\n") != strings.Join(want, "\n") {
		t.Errorf("identities\n%s\nwant\n%s", strings.Join(names, "\n"), strings.Join(want, "\n"))
	}
	e := r.Edge(contract.Edge{Kind: "calls_route", Source: nodes[1].Identity, Target: routeID})
	if e.Source != want[1] || e.Target != routeID {
		t.Errorf("edge %+v", e)
	}
	for in, want := range map[string]string{
		`{"type":"node","kind":"column","name":"users.password","attributes":{"default":"'planted'","n":1.50}}`:                     `{"type":"node","kind":"column","name":"users.password","attributes":{"default":"'{redacted}'","n":1.50}}`,
		`{"kind":"column","name":"users.password","attributes":{"default":"scalar","default_value":"planted"}}`:                     `{"kind":"column","name":"users.password","attributes":{"default":"scalar","default_value":"{redacted}"}}`,
		`{"name":"DB_PASSWORD","example":["deploy/.env.example"],"default_commands":["push"]}`:                                      `{"name":"DB_PASSWORD","example":["deploy/.env.example"],"default_commands":["push"]}`,
		`{"kind":"column","name":"users.title","attributes":{"default":"'planted'"}}`:                                               `{"kind":"column","name":"users.title","attributes":{"default":"'planted'"}}`,
		`{"type":"diagnostic","message":"cannot read https://u:planted@h.example/x \"now\"","list":[true,null,{}],"file":"a/b.ts"}`: `{"type":"diagnostic","message":"cannot read https://h.example/x \"now\"","list":[true,null,{}],"file":"a/b.ts"}`,
		`{"calls":["` + nodes[1].Identity + `"]}`:                                                                                   `{"calls":["` + want[1] + `"]}`,
		`{"message":"no node ` + nodes[5].Identity + ` here"}`:                                                                      `{"message":"no node ` + want[5] + ` here"}`,
		`{"id":"function:src/a.ts#urlBase64ToUint8Array0a1B2c3D4e5F","file2":"static/` + token + `/x.js"}`:                          `{"id":"function:src/a.ts#urlBase64ToUint8Array0a1B2c3D4e5F","file2":"static/` + token + `/x.js"}`,
		`{"content_hash":"sha256:9f86d081884c7d659a2feaa0c55ad0159f86d081884c7d659a2feaa0c55ad015"}`:                                `{"content_hash":"sha256:9f86d081884c7d659a2feaa0c55ad0159f86d081884c7d659a2feaa0c55ad015"}`,
	} {
		got := string(r.Line([]byte(in)))
		if got != want {
			t.Errorf("Line\n got %s\nwant %s", got, want)
		}
		if again := string(r.Line([]byte(got))); again != got {
			t.Errorf("masked twice: %s became %s", got, again)
		}
	}
}

// TestShortTokensOfEnvironmentValues: a token of 16 to 19 characters in the
// address of an environment value is masked there and where a record repeats
// it, but not one a route of the repository holds, and not in other text.
func TestShortTokensOfEnvironmentValues(t *testing.T) {
	short, kept, other := token[:18], "k"+token[:16], "x"+token[:16]
	line := func(path string) string {
		return `{"kind":"folder_environment","attributes":{"env":[{"name":"A","value":{"host":"h.example","kind":"url","path":"` + path + `","scheme":"http"}}]}}`
	}
	node := contract.Node{Kind: "folder_environment", Attributes: map[string]any{"env": []any{
		map[string]any{"name": "A", "value": map[string]any{"host": "h.example", "kind": "url", "path": "/in/" + short, "scheme": "http"}},
		map[string]any{"name": "B", "value": map[string]any{"host": "h.example", "kind": "url", "path": "/in/" + kept, "scheme": "http"}}}}}
	r := NewRecords([]contract.Node{node, {Kind: "route", Name: "GET /hooks/" + kept}})
	for in, want := range map[string]string{
		line("/in/" + short + "/x"):               line("/in/{redacted}/x"),
		line("/in/" + kept):                       line("/in/" + kept),
		line("/in/" + other):                      line("/in/{redacted}"),
		`{"template":"/in/` + short + `/orders"}`: `{"template":"/in/{redacted}/orders"}`,
		`{"template":"/in/` + other + `/orders"}`: `{"template":"/in/` + other + `/orders"}`,
		`{"value":{"path":"/in/` + other + `"}}`:  `{"value":{"path":"/in/` + other + `"}}`,
	} {
		got := string(r.Line([]byte(in)))
		if got != want {
			t.Errorf("Line\n got %s\nwant %s", got, want)
		}
		if again := string(r.Line([]byte(got))); again != got {
			t.Errorf("masked twice: %s became %s", got, again)
		}
	}
}

// TestCallsOfARoute: every member of a route that repeats the text of its
// middleware is masked like the middleware itself.
func TestCallsOfARoute(t *testing.T) {
	r := NewRecords(nil)
	for _, member := range []string{"middleware", "function", "expression", "reason", "detail"} {
		in := `{"type":"node","kind":"route","attributes":{"` + member + `":"requireToken('planted')"}}`
		if got, want := string(r.Line([]byte(in))), strings.ReplaceAll(in, "planted", "{redacted}"); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

// TestNamesBesideAFile: only the node of a file keeps its names. A node of any
// other kind that names a file in its attributes has its own name masked.
func TestNamesBesideAFile(t *testing.T) {
	r := NewRecords(nil)
	for _, kind := range []string{"decision_record", "decision_left_out", "function", "client_call", "column", "route", "compose_identity", "external"} {
		in := `{"type":"node","identity":"` + kind + `:docs/a.md#a","kind":"` + kind + `","name":"Rotate ghp_` + token + token + `","qualified_name":"docs/a.md","attributes":{"mentions":[{"kind":"file","written":"a.go"},{"kind":"route","written":"GET /a"}],"title":{"text":"Rotate ghp_` + token + token + `"}}}`
		got := string(r.Line([]byte(in)))
		if strings.Contains(got, token) || !strings.Contains(got, `"qualified_name":"docs/a.md"`) || !strings.Contains(got, `{"kind":"file","written":"a.go"}`) {
			t.Errorf("%s: %s", kind, got)
		}
	}
	// The node of a file keeps its names, alone or in a list, and nothing else.
	name := "ghp_" + token + token + ".js"
	file := `{"type":"node","identity":"file:a/` + name + `#a%2F` + name + `","kind":"file","name":"` + name + `","qualified_name":"a/` + name + `","attributes":{}}`
	for _, in := range []string{file, `{"nodes":[` + file + `]}`} {
		if got := string(r.Line([]byte(in))); got != in {
			t.Errorf("a file's name changed: %s", got)
		}
	}
	in := strings.Replace(file, `"attributes":{}`, `"attributes":{"calls":[{"name":"`+name+`"}]}`, 1)
	if got := string(r.Line([]byte(in))); got == in {
		t.Errorf("a name inside a file's node is not masked: %s", got)
	}
}

// TestCutLiterals: the beginning of a literal the extractor shortened is
// replaced wherever it stands in the payload, by the longest text the two
// share.
func TestCutLiterals(t *testing.T) {
	var source, cut strings.Builder
	var names []string
	for i := range 300 {
		name := fmt.Sprintf("%c%c%03dplanted", 'a'+i%26, 'A'+i%25, i)
		names = append(names, name)
		fmt.Fprintf(&source, "const secret%d = '%s-the-rest'\n", i, name)
		fmt.Fprintf(&cut, "%s%s", strings.Repeat(".", i%7), name)
	}
	data, err := json.Marshal(cut.String())
	if err != nil {
		t.Fatal(err)
	}
	masked := Facts(data, []byte(source.String()))
	for _, name := range names {
		if bytes.Contains(masked, []byte(name[:6])) {
			t.Fatalf("the payload holds the beginning of %s", name)
		}
	}
	if back, err := Restore(masked, []byte(source.String())); err != nil || !bytes.Equal(back, data) {
		t.Fatalf("not restored: %v", err)
	}
}
