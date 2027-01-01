package secretplaces_test

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/secretplaces"
	"github.com/graphvein/graphvein/internal/testscope"
)

// webToken is a signed token of no use with the given claims.
func webToken(claims string) string {
	part := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	return part(`{"alg":"HS256","typ":"JWT"}`) + "." + part(claims) + "." + signs(43)
}

// TestNames checks which names are shown: a key of a map can be the token
// itself, and a text before a colon can be a password.
func TestNames(t *testing.T) {
	token := "gh" + "p_" + signs(36)
	for _, c := range []struct{ file, source, want string }{
		{"a.py", `USERS = {"my-secret-token": "alice12345"}`, "SO-4"},
		{"a.py", `USERS = {"mysecrettoken": "alice12345"}`, "SO-4"},
		{"a.py", `USERS = {"db-password-1": "redis://:hunter22@cache:6379"}`, "SO-3"},
		{"a.js", "const tokens = { mySecretToken: 'alice12345' }", "SO-4"},
		{"a.js", "const tokens = { 'a': 1, 'mySecretToken': 'alice12345' }", "SO-4"},
		{"a.js", "const x = { 'my-secret-token': 'alice12345' }", "SO-4"},
		{"a.js", "const tokens = { DB_PASSWORD: 'alice12345' }", "SO-4 DB_PASSWORD"},
		{"a.js", "const db = { 'password': 'alice12345' }", "SO-4 password"},
		{"a.json", `{"db-password": "alice12345"}`, "SO-4 db-password"},
		{"a.json", `{"tokens": {"my-secret-token": "alice12345"}}`, "SO-4"},
		{"a.yml", "tokens:\n  my-secret-token: alice12345\n", "SO-6"},
		{"a.yml", "users:\n  - my-secret-token: alice12345\n", "SO-6"},
		{"a.yml", "database:\n  db-password: alice12345\n", "SO-6 db-password"},
		{"a.py", `x = {"` + signs(30) + `": "` + token + `"}`, "SO-2"},
		{"a.py", `x = {"my-secret-1": "` + token + `"}`, "SO-2"},
		{"a.sh", "curl -u hunter22:" + token + " x", "SO-2"},
		{"a.yml", "users:\n  - name: alice\n    password: hunter22\n", "SO-6 password"},
		{"a.toml", "[tokens]\nmy-secret-token = \"alice12345\"\n", "SO-6"},
		{"a.go", "tokens := map[string]string{\n\t\"mySecretToken\": \"alice12345\",\n}", "SO-4"},
		{"a.py", `tokens["mySecretToken"] = "alice12345"`, "SO-4"},
		{"a.py", `token = "` + token + `"`, "SO-2 token"},
		{"a.txt", signs(30) + ": " + keyText(), "SO-1"},
	} {
		if got := strings.Join(one(t, c.file, c.source), ", "); got != c.want {
			t.Errorf("%s, %.60q: places %q, want %q", c.file, c.source, got, c.want)
		}
	}
}

// TestNoPassword checks texts that look like a password and are none.
func TestNoPassword(t *testing.T) {
	for _, c := range []struct{ file, source, want string }{
		{"a.ts", "const u = 'http://localhost:5173/@vite/client'", ""},
		{"a.ts", "const u = 'http://registry.corp.io:4873/@scope/pkg'", ""},
		{"a.ts", "const u = 'https://mail.corp.io:443/?mail=a@example.com'", ""},
		{"a.ts", "const u = 'https://app:hunter22@mail.corp.io:443/?mail=a@example.com'", "SO-3 u"},
		{"application.yml", "client-secret: ${my-app.client-secret}\n", ""},
		{"application.yml", "password: ${db-password}\n", ""},
		{"application.yml", "password: ${db-password:hunter22}\n", "SO-7 password db-password"},
		{"application.properties", "password=${my.db-password:hunter22}\n", "SO-7 password my.db-password"},
		{"application.properties", "password=${db-password}\n", ""},
		{".env", "PASSWORD=${DB_PASSWORD-hunter22}\n", "SO-7 PASSWORD DB_PASSWORD"},
		{"Dockerfile", "ENV PASSWORD=${DB_PASSWORD-hunter22}\n", "SO-7 PASSWORD DB_PASSWORD"},
		{"a.yml", "kind: SealedSecret\nspec:\n  encryptedData:\n    password: AgB" + signs(40) + "\n", ""},
		{".env", "JWT_EXP=15m\nJWT_MAX_AGE=30d\nLLM_MAX_TOKENS=1000000\nJWT_AUD=my-app\nJWT_ISS=my-app\nJWT_LEEWAY=1234567\nTOKEN_LIFE=1234567s\nPASSWORD_HASHER=argon\n", ""},
		{"a.ts", "const jwtSecret = '1500ms'", ""},
		{".env", "ADMIN_PASSWORD=12345678\n", "SO-6 ADMIN_PASSWORD"},
		{"a.ts", "const ACCESS_TOKEN_KEY = 'myapp_access_token_v2'", ""},
		{"a.ts", "const ACCESS_TOKEN_KEY = 'myapp:access-token:v2'", ""},
		{"a.ts", "const ACCESS_TOKEN_KEY = 'myapp_access_token_12'", ""},
		{"a.ts", "const password = 'mysecret_12'", "SO-4 password"},
		{"a.ts", "const clientSecret = 'client-secret-2'", "SO-4 clientSecret"},
		{".woodpecker.yml", "steps:\n  - image: x\n    environment:\n      TOKEN:\n        from_secret: docker_token\n", ""},
		{"a.yaml", "env:\n  - name: A\n    secretRef: db-password\n", ""},
		{".env", "ROOT_PASSWORD_SHA2=" + strings.Repeat("ab12", 16) + "\nPASSWORD_SCHEME=SHA512-CRYPT\n", ""},
		{"a.php", "return ['createToken' => 'AdminTokenResponse'];", ""},
		{"a.swift", `let url = "postgres://app:\(name)@db/app"`, ""},
	} {
		if got := strings.Join(one(t, c.file, c.source), ", "); got != c.want {
			t.Errorf("%s, %.60q: places %q, want %q", c.file, c.source, got, c.want)
		}
	}
}

// TestMoreForms checks common forms of single languages.
func TestMoreForms(t *testing.T) {
	long := strings.Repeat("a", 6000)
	for _, c := range []struct{ file, source, want string }{
		{"a.php", "<?php\n$password = 'hunter22';\n", "SO-4 password"},
		{"a.php", "class A { private $password = 'hunter22'; }", "SO-4 password"},
		{"a.php", "class A { private string $password = 'hunter22'; }", "SO-4 password"},
		{"a.php", "$this->password = 'hunter22';", "SO-4 password"},
		{"a.php", "$url = 'redis://:hunter22@cache:6379';", "SO-3 url"},
		{"a.php", "define('DB_PASSWORD', 'hunter22');", "SO-4 DB_PASSWORD"},
		{"a.php", "define( 'AUTH_KEY', 'put your unique phrase here' );", ""},
		{"a.tf", "variable \"db_password\" {\n  type    = string\n  default = \"hunter22\"\n}\n", "SO-4 db_password"},
		{"a.tf", "variable \"db_password\" {\n  validation { condition = true }\n  default = \"hunter22\"\n}\n", "SO-4 db_password"},
		{"a.tf", "variable \"db_password\" {}\nvariable \"name\" {\n  default = \"hunter22\"\n}\n", ""},
		{"a.rs", `let s = env::var("API_SECRET").unwrap_or("hunter22".to_string());`, "SO-7 API_SECRET API_SECRET"},
		{"a.rs", `let s = std::env::var("API_SECRET").unwrap_or_else(|_| "hunter22".into());`, "SO-7 API_SECRET API_SECRET"},
		{"a.java", `String s = System.getenv().getOrDefault("API_SECRET", "hunter22");`, "SO-7 API_SECRET API_SECRET"},
		{"a.py", `os.environ.setdefault("API_SECRET", "hunter22")`, "SO-7 API_SECRET API_SECRET"},
		{"a.yaml", "{{- if .Values.on }}\nenv:\n  - POSTGRES_PASSWORD=hunter22\n{{- end }}\n", "SO-6 POSTGRES_PASSWORD"},
		{"compose.yml", "services:\n  example:\n    environment:\n      DB_PASSWORD: hunter22\n  permissions:\n    environment:\n      DB_PASSWORD: hunter23\n", "SO-6 DB_PASSWORD, SO-6 DB_PASSWORD"},
		{"compose.yml", "x-pw: &pw hunter22\nservices:\n  a:\n    environment:\n      DB_PASSWORD: *pw\n", "SO-6 DB_PASSWORD"},
		{"a.ts", "const img = '" + long + "'\nconst password = 'hunter22'\n", "SO-4 password"},
	} {
		if got := strings.Join(one(t, c.file, c.source), ", "); got != c.want {
			t.Errorf("%s, %.60q: places %q, want %q", c.file, c.source, got, c.want)
		}
	}
}

// TestPlanted puts a made-up value at every place a form has, as a value and
// as a name, and looks for it in all that leaves the package.
func TestPlanted(t *testing.T) {
	gh := "gh" + "p_" + signs(36)
	for _, planted := range []string{"planted-token-77", "plantedsecret", "planted_password_x9", signs(34), gh} {
		for file, forms := range map[string][]string{
			"a.py": {`USERS = {"%s": "alice12345"}`, `TOKENS = {"%s": "alice12345"}`, `x = {"%s": "` + gh + `"}`, `password = "%s"`, `os.getenv("A_SECRET", "%s")`, `os.environ.setdefault("A_SECRET", "%s")`,
				`url = "postgres://app:%s@db:5432/app"`, `connect("host=db password=%s")`, `TOKENS = {"%s": "redis://:hunter22@cache:6379"}`},
			"a.ts":   {`const tokens = { '%s': 'alice12345' }`, `const x = { password: on ? '%s' : '' }`, `z.object({ A_SECRET: z.string().default('%s') })`, `process.env.A_SECRET || '%s'`, `const users = new Map([['%s', 'alice12345']])`},
			"a.php":  {`$password = '%s';`, `define('A_SECRET', '%s');`, `$tokens = ['%s' => 'alice12345'];`},
			"a.tf":   {"variable \"a_secret\" {\n  default = \"%s\"\n}"},
			"a.json": {`{"password": "%s"}`, `{"tokens": {"%s": "alice12345"}}`, `{"users": {"%s": "` + gh + `"}}`},
			"compose.yml": {"services:\n  a:\n    environment:\n      DB_PASSWORD: %s\n", "services:\n  a:\n    environment:\n      - DB_PASSWORD=%s\n", "services:\n  a:\n    environment:\n      DB_PASSWORD: ${X:-%s}\n",
				"services:\n  a:\n    environment:\n      DB_PASSWORD: *%s\n", "services:\n  a:\n    command: x --password=%s\n", "services:\n  a:\n    command: [x, --password, %s]\n", "tokens:\n  %s: alice12345\n", "tokens:\n  - %s: " + gh + "\n"},
			".env":   {"DB_PASSWORD=%s\n", "A_URL=postgres://app:%s@db:5432/app\n"},
			"run.sh": {"DB_PASSWORD='%s'\n", "curl -u %s:" + gh + " x\n", "curl -u alice:%s https://x.io\n", "mysql --password=%s --host=db\n"},
			"a.md":   {"Use %s: " + gh + "\n", "password=%s token=" + gh + "\n"},
		} {
			for _, form := range forms {
				source := strings.ReplaceAll(form, "%s", planted)
				files, diagnostics := secretplaces.Link(map[string][]byte{file: []byte(source)}, testscope.Rules{}, testscope.Rules{})
				if text := fmt.Sprint(secretplaces.Value(files[file]), diagnostics); strings.Contains(text, planted) {
					t.Errorf("%s, %q: the value %q leaves the reader: %s", file, form, planted, text)
				}
			}
		}
	}
}

// TestMarks checks the marks of a place: a text to be replaced, and a key its
// service gives to every client.
func TestMarks(t *testing.T) {
	google := "AI" + "za" + signs(35)
	for _, c := range []struct{ file, source, want string }{
		{"compose.yml", "services:\n  a:\n    environment:\n      DB_PASSWORD: replace-me\n", "SO-6 replace"},
		{"compose.yml", "services:\n  a:\n    environment:\n      DB_PASSWORD: changeme\n", "SO-6 replace"},
		{"compose.yml", "services:\n  a:\n    environment:\n      DB_PASSWORD: fixme-password\n", "SO-6 replace"},
		{"compose.yml", "services:\n  a:\n    environment:\n      DB_PASSWORD: ${X:-your_password}\n", "SO-7 replace"},
		{"compose.yml", "services:\n  a:\n    environment:\n      DB_URL: postgres://app:changeme@db/app\n", "SO-3 replace"},
		{"compose.yml", "services:\n  a:\n    environment:\n      DB_PASSWORD: hunter22\n", "SO-6"},
		{"compose.yml", "services:\n  a:\n    environment:\n      DB_PASSWORD: password\n", "SO-6"},
		{"compose.yml", "services:\n  a:\n    environment:\n      SMTP_PASS: SMTP_PASS_HERE\n", "SO-6 replace"},
		{".env.example", "DB_PASSWORD=changeme\n", ""},
		{"a.ts", "const jwtSecret = 'changethis'", "SO-4 replace"},
		{"a.ts", "const jwtSecret = 'your-secret-key'", ""},
		{"a.ts", "const key = '" + webToken(`{"iss":"supabase","role":"anon"}`) + "'", "SO-2 public Supabase anon key"},
		{"a.ts", "const key = '" + webToken(`{"iss":"supabase","role":"service_role"}`) + "'", "SO-2 signed token (JWT)"},
		{"a.ts", "const key = '" + webToken(`{"iss":"shop","role":"anon"}`) + "'", "SO-2 signed token (JWT)"},
		{"a.ts", "init({ apiKey: '" + google + "', authDomain: 'x.firebaseapp.com' })", "SO-2 public Firebase web key"},
		{"a.ts", "init({ apiKey: '" + google + "' })", "SO-2 Google API key"},
		{".env", "VITE_FIREBASE_API_KEY=" + google + "\n", "SO-2 public Firebase web key"},
		{".env", "FIREBASE_AUTH_DOMAIN=x\nGEMINI_API_KEY=" + google + "\n", "SO-2 Google API key"},
	} {
		files, _ := secretplaces.Link(map[string][]byte{c.file: []byte(c.source)}, testscope.Rules{}, testscope.Rules{})
		var got []string
		for _, p := range files[c.file].Places {
			text := p.Row
			if p.ToReplace {
				text += " replace"
			}
			if p.Public {
				text += " public"
			}
			got = append(got, strings.TrimSpace(text+" "+p.Service))
		}
		if text := strings.Join(got, ", "); text != c.want {
			t.Errorf("%s, %.60q: %q, want %q", c.file, c.source, text, c.want)
		}
	}
}

// TestReadInPart checks row SO-21: a file that is not read in full says so,
// also when it holds no place.
func TestReadInPart(t *testing.T) {
	long := "const image = '" + strings.Repeat("a", 6000) + "'\n"
	for _, c := range []struct{ file, source, want string }{
		{"a.ts", long, "long_lines"},
		{"a.ts", "const password = 'hunter22'\n", ""},
		{"a.json", strings.Repeat("{\"a\": 1}\n", 300000), "too_large"},
		{"a.yml", strings.Repeat("a: 1\n", 500000), "too_large"},
		{"a.md", long, ""},
	} {
		files, _ := secretplaces.Link(map[string][]byte{c.file: []byte(c.source)}, testscope.Rules{}, testscope.Rules{})
		if got := files[c.file].Part; got != c.want {
			t.Errorf("%s: read in part %q, want %q", c.file, got, c.want)
		}
	}
	for file, want := range map[string]secretplaces.Reading{"a.ts": secretplaces.ReadAll, ".env": secretplaces.ReadAll, "compose.yml": secretplaces.ReadAll, "README.md": secretplaces.ReadTokens,
		"locales/de.json": secretplaces.ReadTokens, "a.sql": secretplaces.ReadTokens, "yarn.lock": secretplaces.ReadKeys, "a.min.js": secretplaces.ReadKeys} {
		if got := secretplaces.ReadingOf(file); got != want {
			t.Errorf("%s: reading %d, want %d", file, got, want)
		}
	}
}
