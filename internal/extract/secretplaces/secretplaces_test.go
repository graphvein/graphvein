package secretplaces_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/secretplaces"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/store/sqlite"
	"github.com/graphvein/graphvein/internal/testscope"
)

const (
	fixture   = "../../../testdata/fixtures/security-overview"
	claimFile = "../../../docs/contract/claims/security-overview.md"
)

var inertNames = map[string]string{
	"_compose.yml": "compose.yml", "_compose.override.yml": "compose.override.yml", "tests/_compose.yml": "tests/compose.yml",
	"stack/_compose.yml": "stack/compose.yml", "stack/_compose.override.yml": "stack/compose.override.yml", "stack/_compose.bound.yml": "stack/compose.bound.yml",
	"_env": ".env", "_env.example": ".env.example", "judged/_env.docker": "judged/.env.docker", "_Dockerfile": "Dockerfile", "_github": ".github",
}

// signs is text no person wrote: letters and digits without words.
func signs(n int) string {
	const from = "Zq7Rk2Vx9Tb4Wm8Jc5Lp3Hd6"
	return strings.Repeat(from, n/len(from)+1)[:n]
}

// keyText is a private key of no use, built here so that no file holds one.
func keyText() string {
	return "-----BEGIN " + "PRIVATE KEY-----\n" + signs(64) + "\n" + signs(40) + "\n-----END " + "PRIVATE KEY-----\n"
}

func fixtureRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	for from, to := range inertNames {
		if err := os.Rename(filepath.Join(root, filepath.FromSlash(from)), filepath.Join(root, filepath.FromSlash(to))); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		"config/server.pem": keyText(),
		"src/image.ts":      "export const image = '" + strings.Repeat("planted", 1000) + "';\nexport const imageSecret = 'planted-code-3';\n",
		"src/tokens.ts":     "export const githubToken = '" + "gh" + "p_" + signs(36) + "';\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

type fixtureFacts struct {
	Files []heldFile
	Ports []servicePorts
}

type heldFile struct {
	File string
	Held any
}

type servicePorts struct {
	File, Service      string
	Ports, NetworkMode any
}

// TestFixture indexes the fixture, compares the stored places and ports with
// the golden, and looks for every value in all that the run writes.
func TestFixture(t *testing.T) {
	ctx := context.Background()
	root := fixtureRoot(t)
	path := filepath.Join(t.TempDir(), "index.db")
	s, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	defer func() {
		if !closed {
			s.Close()
		}
	}()
	var mu sync.Mutex
	reached := map[string]bool{}
	secretplaces.SetClaimTag(func(row string) { mu.Lock(); reached[row] = true; mu.Unlock() })
	defer secretplaces.SetClaimTag(nil)
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-11-18T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: filepath.Join(t.TempDir(), "cache")}}
	var first []byte
	for run := 0; run < 2; run++ {
		var stream bytes.Buffer
		summary, err := index.Emit(ctx, root, s, &stream, opt)
		if err != nil {
			t.Fatal(err)
		}
		if summary.Dropped != 0 {
			t.Errorf("run %d dropped %d files", run, summary.Dropped)
		}
		data := append([]byte(nil), stream.Bytes()...)
		if run == 1 && !bytes.Equal(first, data) {
			t.Error("a second run changes the stream")
		}
		first = data
		if _, err := ingest.StreamWithWrites(ctx, &stream, s); err != nil {
			t.Fatal(err)
		}
	}
	snapshot, err := s.Dump(ctx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	facts := fixtureFacts{}
	for _, n := range snapshot.Nodes {
		if text := fmt.Sprint(n); strings.Contains(text, signs(16)) {
			t.Errorf("%s: a key or a token is stored", n.Identity)
		}
		if held, ok := n.Attributes[secretplaces.Attribute]; ok && n.Kind == "file" {
			facts.Files = append(facts.Files, heldFile{n.File, held})
		}
		if n.Kind == "deploy_service" {
			facts.Ports = append(facts.Ports, servicePorts{n.File, n.Name, n.Attributes["ports"], n.Attributes["network_mode"]})
		}
	}
	golden.Check(t, fixture+".golden.json", facts)
	var rows []string
	for _, r := range secretplaces.Contract {
		rows = append(rows, r.ID)
		if !reached[r.ID] {
			t.Errorf("no file of the fixture reaches row %s", r.ID)
		}
	}
	if want := contractRows(t); !reflect.DeepEqual(rows, want) {
		t.Errorf("rows of the code %v, of the contract %v", rows, want)
	}
	// No value stands in a record of the stream or in the store, cached
	// facts included: the store's own files are searched as they are.
	closed = true
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	kept := map[string][]byte{"the stream": first}
	stored, err := filepath.Glob(path + "*")
	if err != nil || len(stored) == 0 {
		t.Fatalf("the store has no file: %v", err)
	}
	for _, f := range stored {
		if kept[filepath.Base(f)], err = os.ReadFile(f); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range kept {
		for _, value := range []string{"planted", signs(16)} {
			if k := bytes.Index(data, []byte(value)); k >= 0 {
				t.Errorf("%s holds a value: %q", name, data[max(0, k-80):min(len(data), k+40)])
			}
		}
	}
}

// contractRows are the rows of the first table of the claim file.
func contractRows(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(claimFile)
	if err != nil {
		t.Fatal(err)
	}
	_, text, _ := strings.Cut(string(data), "## Passwords, tokens and private keys")
	text, _, _ = strings.Cut(text, "\n## ")
	var rows []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "| SO-") {
			rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	return rows
}

// one reads one file and returns its places as "row name setting".
func one(t *testing.T, file, source string) []string {
	t.Helper()
	files, diagnostics := secretplaces.Link(map[string][]byte{file: []byte(source)}, testscope.Rules{}, testscope.Rules{})
	if len(diagnostics) > 0 {
		t.Fatalf("%s: %v", file, diagnostics)
	}
	var out []string
	for _, p := range files[file].Places {
		out = append(out, strings.TrimSpace(p.Row+" "+p.Name+" "+p.Setting))
	}
	return out
}

// TestForms checks single forms, both those that give a place and those that
// must not.
func TestForms(t *testing.T) {
	token := "gh" + "o_" + signs(36)
	jwt := "ey" + "J" + signs(20) + ".ey" + "J" + signs(30) + "." + signs(43)
	for _, c := range []struct{ file, source, want string }{
		{"a.ts", "const t = '" + token + "'", "SO-2 t"},
		{"a.md", "Use " + token + " here", "SO-2"},
		{"a.lock", token, ""},
		{"a.ts", "const jwt = '" + jwt + "'", "SO-2 jwt"},
		{"a.test.ts", "const jwt = '" + jwt + "'", ""},
		{"a.ts", "const t = '" + "gh" + "p_" + strings.Repeat("x", 36) + "'", ""},
		{"a.ts", "const id = '" + "AKIA" + "IOSFODNN7" + "EXAMPLE" + "'", ""},
		{"a.ts", "const pk = '" + "pk_live_" + signs(24) + "'", ""},
		{"a.pem", keyText(), "SO-1"},
		{"a.go", "const header = \"-----BEGIN " + "PRIVATE KEY-----\"", ""},
		{"a.md", "-----BEGIN " + "PRIVATE KEY-----\n...\n-----END " + "PRIVATE KEY-----", ""},
		{"a.ts", "const key = \"" + strings.ReplaceAll(keyText(), "\n", `\n`) + "\"", "SO-1 key"},
		{"a.ts", "x = { password: 'hunter22' }", "SO-4 password"},
		{"a.ts", "x = { password: 'pre' + rest }", ""},
		{"a.ts", "const password = `a1b2-${x}`", ""},
		{"a.ts", "ok ? token : 'abc12345'", ""},
		{"a.ts", "login.password !== 'hunter22'", ""},
		{"a.ts", "find('input[type=password]', { password: '#password' })", ""},
		{"a.ts", "const f = (token) => 'abcdef123456789012'", ""},
		{"a.ts", "enum K { Token = 'token', Secret = 'Secret', ApiKey = 'API key' }", ""},
		{"a.ts", "it's; const password = 'hunter22'", ""},
		{"a.ts", "const p = /['\"]/; const password = 'hunter22'", "SO-4 password"},
		{"a.vue", "<field :password=\"form.value1\" />", ""},
		{"a.java", "private String password = \"hunter22\";", "SO-4 password"},
		{"a.java", "@Value(\"${db.password}\") String password;", ""},
		{"a.rs", "const API_SECRET: &str = \"hunter22\";", "SO-4 API_SECRET"},
		{"a.rs", "let password = \"hunter22\".to_string();", "SO-4 password"},
		{"a.py", "password = \"hunter22\" if debug else None", "SO-5 password"},
		{"a.py", "password = get(\"hunter22\")", ""},
		{"a.php", "return ['password' => 'hunter22'];", "SO-4 password"},
		{"a.rb", "ENV.fetch('API_TOKEN', 'hunter22')", "SO-7 API_TOKEN API_TOKEN"},
		{"a.tf", "password = \"hunter22\"\n# password = \"hunter23\"", "SO-4 password"},
		{"a.tf", "password = var.password", ""},
		{"a.ts", "vi.stubEnv('API_SECRET', 'hunter22')", "SO-4 API_SECRET"},
		{"a.py", "url = 'https://user:pass@example.com/x'", ""},
		{"a.py", "url = 'redis://:hunter22@cache:6379'", "SO-3 url"},
		{"compose.yml", "services:\n  a:\n    environment:\n      A: ${A_SECRET-hunter22}\n", "SO-7 A A_SECRET"},
		{"compose.yml", "services:\n  a:\n    environment:\n      - A_SECRET\n      - B_SECRET=\n", ""},
		{"values.yaml", "auth:\n  existingSecret: my-secret\n  secretKey: password\n  password: \"\"\n", ""},
		{"values.yaml", "auth:\n  password: password\n", "SO-6 password"},
		{".github/workflows/a.yml", "jobs:\n  a:\n    uses: ./b.yml\n    secrets: inherit\n    with:\n      token: ${{ github.token }}\n", ""},
		{"values.yaml", "apiKey: not-a-key\npassword: not-set\nsecretKey: '---'\n", ""},
		{".env.example", "SECRET_KEY=---\nDB_PASSWORD=fixme-password\n", ""},
		{"a.vue", "<p>{{ $t('x', ['twilio://AccountSid:AuthToken@FromPhoneNo']) }}</p>", ""},
		{"a.js", "const mqttPassword = '!@#$Abcd'", "SO-4 mqttPassword"},
		{"a.go", "secret := \"usethisapp\"", "SO-4 secret"},
		{"a.ts", "kinds = { secret: 'plain', token: 'disable-auth' }", ""},
		{".github/workflows/ci.yml", "env:\n  ADMIN_PASSWORD: hunter22\n", "SO-6 ADMIN_PASSWORD"},
		{"config/de.yml", "password: Kennwort\n", ""},
		{"run.sh", "docker run -e APP_URL='postgres://app:hunter22@db:5432/app' x\n", "SO-3 APP_URL"},
		{"nsswitch.conf", "passwd:   compat\n", ""},
		{"pyproject.toml", "deps = [\n  \"pyjwt==2.15.0\",\n]\njwt = \"9.3\"\n", ""},
		{"a.php", "return ['password' => 'hashed', 'secret' => 'encrypted'];", ""},
		{"a.php", "match ($x) { self::ApiSecret => 'covered', };", ""},
		{"a.php", "const SESSION_KEY = 'locale';", ""},
		{"Makefile", "x:\n\tprintf \"API_SECRET=`pwgen -1s 32`\"\n", ""},
		{"app.toml", "secret = \"hunter22\" # text\nsecret_path = \"a\"\n", "SO-6 secret"},
		{"package-lock.json", "{\"password\": \"hunter22\"}", ""},
	} {
		if got := strings.Join(one(t, c.file, c.source), ", "); got != c.want {
			t.Errorf("%s, %.60q: places %q, want %q", c.file, c.source, got, c.want)
		}
	}
}

// TestGroups checks row SO-8.
func TestGroups(t *testing.T) {
	tests, err := testscope.Compile([]string{"lab/"}, []string{"e2e/"})
	if err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{
		"src/a.ts": "code", "src/a.test.ts": "test", "lab/a.ts": "test", "e2e/a.ts": "code", "cypress/a.ts": "test", "docker-compose.test.yml": "test",
		"compose.yml": "deployment", ".env": "deployment", "Dockerfile": "deployment", ".env.example": "example", "docker-compose.example.yml": "example", "examples/a.py": "example",
		"docs/a.ts": "documentation", "README.md": "documentation", ".github/workflows/a.yml": "ci", ".gitlab-ci.yml": "ci", "scripts/run.sh": "code", "scripts/run_test.sh": "test", "client/visual-tests/a.ts": "test", "src/tokenFixtures.ts": "test", "resources/docs/a.php": "documentation", "core/src/main/java/com/shop/docs/A.java": "code", "internal/testutil/a.go": "test", "latest/compose.yml": "deployment",
	} {
		if got := secretplaces.Group(file, tests, testscope.Rules{}); got != want {
			t.Errorf("%s: group %s, want %s", file, got, want)
		}
	}
}

// TestStoredForm checks that the stored form of a place holds no value.
func TestStoredForm(t *testing.T) {
	files, _ := secretplaces.Link(map[string][]byte{"a.ts": []byte("const password = 'hunter22'")}, testscope.Rules{}, testscope.Rules{})
	n := contract.Node{Attributes: map[string]any{secretplaces.Attribute: secretplaces.Value(files["a.ts"])}}
	if text := fmt.Sprint(n); strings.Contains(text, "hunter") {
		t.Error("the value is stored")
	}
}
