package secretclass

import (
	"strings"
	"testing"
)

// The planted values are made here, so no committed file holds a text
// shaped like a real credential.
func TestMaskURLText(t *testing.T) {
	random := "q8Zr4LmT2v" + "Xw9KpN3sYc7HdE"
	for _, c := range []struct{ in, want string }{
		// User information.
		{`'https://svc:planted@h.example/x'`, `'https://h.example/x'`},
		{`"https://svc:pl/an?t#ed@h.example/x"`, `"https://h.example/x"`},
		{`"https://planted@h.example/x"`, `"https://h.example/x"`},
		{`'https://svc:'+'planted'+'@h.example/x'`, `'https://h.example/x'`},
		{`"https://svc:" + "planted" + "@h.example/x"`, `"https://h.example/x"`},
		{"`https://svc:planted@h.example${path}?token=${token}`", "`https://h.example${path}?token=${token}`"},
		{"`https://${user}:${password}@h.example/x`", "`https://${user}:${password}@h.example/x`"},
		{"`https://${user||'planted'}:x@h.example/x`", "`https://h.example/x`"},
		{`'https://svc:planted'+host`, `'https://svc:{redacted}'+host`},
		{`"https://svc:%s@h.example/x" % "planted"`, `"https://svc:%s@h.example/x" % "{redacted}"`},
		{`"https://svc:{}@h.example/x".format("planted")`, `"https://svc:{}@h.example/x".format("{redacted}")`},
		{`postgres://svc:planted@db:5432/app?sslmode=disable&password=planted`, `postgres://db:5432/app?sslmode=disable&password={redacted}`},
		{`jdbc:postgresql://svc:planted@db/app`, `jdbc:postgresql://db/app`},
		{`"//svc:planted@h.example/x"`, `"//h.example/x"`},
		{`svc:planted@tcp(db:3306)/app`, `tcp(db:3306)/app`},
		{`host=db user=svc password=planted dbname=app`, `host=db user=svc password={redacted} dbname=app`},
		{`CREATE ROLE bob PASSWORD 'planted'`, `CREATE ROLE bob PASSWORD '{redacted}'`},
		{`"https://{redacted}@h.example/x"`, `"https://h.example/x"`},
		{`"https://{redacted}@h.example/x" % "planted"`, `"https://h.example/x" % "{redacted}"`},
		{`env("U","https://{redacted}@h.example")+"/orders"`, `env("U","https://h.example")+"/orders"`},
		{`Server=db;User Id=svc;Password=planted;Database=app`, `Server=db;User Id=svc;Password={redacted};Database=app`},
		{`jdbc:sqlserver://db:1433;user=svc;password=planted`, `jdbc:sqlserver://db:1433;user=svc;password={redacted}`},
		// Parameters.
		{`'/api/items?page=1&lang=en&token=planted'`, `'/api/items?page=1&lang=en&token={redacted}'`},
		{`"/x?a=1\u0026api_key=planted"`, `"/x?a=1\u0026api_key={redacted}"`},
		{`'/x#access_token=planted&type=bearer'`, `'/x#access_token={redacted}&type=bearer'`},
		{`'/x?q=` + random + `'`, `'/x?q={redacted}'`},
		{`'/x?token='+'planted'+'&a=b'`, `'/x?token='+'{redacted}'+'&a=b'`},
		{"`/x?token=pre${id}post`", "`/x?token={redacted}${id}{redacted}`"},
		{`'/x#` + random + `'`, `'/x#{redacted}'`},
		{`format!("/x?token={}", "planted")`, `format!("/x?token={}", "{redacted}")`},
	} {
		got := MaskURLText(c.in)
		if got != c.want {
			t.Errorf("MaskURLText(%s)\n got %s\nwant %s", c.in, got, c.want)
		}
		if again := MaskURLText(got); again != got {
			t.Errorf("masked twice: %s became %s", got, again)
		}
	}
	for _, same := range []string{
		`'/api/items?page=1&lang=en&sort=name'`, `/users?max_tokens=4096&token=`, `'http://localhost:3000/@vite/client'`,
		`"http://host:PORT/x"`, "`http://localhost:${port}/x`", `'http://localhost:'+port`, `"https://medium.com/@someone/post"`,
		`ssh://git@github.com/a/b.git`, `// note: a@b`, `password=password`, `f(password=password, user=user)`, `/x?q=${token}`,
		`https://unpkg.com/react@18.2.0/umd/react.production.min.js`, `'/x#section-2-of-the-long-introduction'`, `http://[::1]:8080/x`,
		`"http://"+host+":8080/x"`, `/wp-login.php?action=lostpassword`, `x=1;constrollbackStoredTokens=async(storedTokens)=>{f()}`, `a&&token=b`,
	} {
		if got := MaskURLText(same); got != same {
			t.Errorf("MaskURLText changed ordinary text %s to %s", same, got)
		}
	}
}

func TestMaskPathTokens(t *testing.T) {
	random := "q8Zr4LmT2v" + "Xw9KpN3sYc7HdE"
	hex := "9f86d08188" + "4c7d659a2feaa0c55ad015"
	for in, want := range map[string]string{
		"/hooks/" + random + "/run":               "/hooks/{redacted}/run",
		"/hooks/" + hex:                           "/hooks/{redacted}",
		"/bot1234567:" + random + "/sendMessage":  "/bot1234567:{redacted}/sendMessage",
		"/x/" + "ghp" + "_0123456789abcdef0123/y": "/x/{redacted}/y",
		"https://h.example/a/" + random:           "https://h.example/a/{redacted}",
		"`/hooks/" + random + "/${id}`":           "`/hooks/{redacted}/${id}`",
	} {
		got := MaskPathTokens(in, nil)
		if got != want {
			t.Errorf("MaskPathTokens(%s) = %s, want %s", in, got, want)
		}
		if again := MaskPathTokens(got, nil); again != got {
			t.Errorf("masked twice: %s became %s", got, again)
		}
		if kept := MaskPathTokens(in, map[string]bool{random: true, hex: true, "bot1234567:" + random: true, "ghp" + "_0123456789abcdef0123": true}); kept != in {
			t.Errorf("a segment of a route was masked: %s", kept)
		}
	}
	for _, same := range []string{
		"/docs/introduction-to-graph-rag-part2-2024", "/v1/getUserById2FromDatabase", "/v1/urlBase64ToUint8Array", "/assets/main.3f9a8b7c6d5e4f3a2b1c.js",
		"/flows/3fa85f64-5717-4562-b3fc-2c963f66afa6", "/models/claude-3-5-sonnet-20241022", "/dynamic-credentials/oauth2-credential/callback",
		"/raw/0a1b2c3d4e5f60718293a4b5c6d7e8f901234567/x", "/css/sk-fading-circle12.css", "/api/OAuth2PasswordRequestForm", "/{workspace_id_or_slug_2}/x",
	} {
		if got := MaskPathTokens(same, nil); got != same {
			t.Errorf("MaskPathTokens changed ordinary path %s to %s", same, got)
		}
	}
}

func TestMaskDefault(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"password", "'planted'", "'{redacted}'"}, {"password", "'planted'::text", "'{redacted}'::text"}, {"api_key", "planted", Redacted},
		{"token", "gen_random_uuid()", "gen_random_uuid()"}, {"token", "''", "''"}, {"password", "null", "null"}, {"name", "'planted'", "'planted'"},
		{"max_tokens", "4096", "4096"}, {"sort_key", "'name'", "'name'"},
	} {
		if got := MaskDefault(c.name, c.in); got != c.want {
			t.Errorf("MaskDefault(%s, %s) = %s, want %s", c.name, c.in, got, c.want)
		}
	}
	for in, want := range map[string]string{"token=planted": "token={redacted}", "X-Api-Key!=planted": "X-Api-Key!={redacted}", "mode=full": "mode=full", "token={redacted}": "token={redacted}", "token": "token", "password=f(x)": "password=f(x)"} {
		if got := MaskPair(in); got != want {
			t.Errorf("MaskPair(%s) = %s, want %s", in, got, want)
		}
	}
	if got := MaskTokens("uses " + "sk" + "-planted0a1b2c3d4e5f6g7h"); strings.Contains(got, "planted") {
		t.Errorf("MaskTokens kept %s", got)
	}
}

func TestHideLine(t *testing.T) {
	random := "q8Zr4LmT2v" + "Xw9KpN3sYc7HdE"
	for in, want := range map[string]string{
		`fetch('https://svc:planted@h.example/x?page=1&token=planted')`: `fetch('https://svc:*******@h.example/x?page=1&token=*******')`,
		`f('https://svc:' + 'planted' + '@h.example/x')`:                `f('https://svc:' + '*******' + '@h.example/x')`,
		`const ACCESS_TOKEN = 'planted'`:                                `const ACCESS_TOKEN = '*******'`,
		`const API_TOKEN: &str = "planted";`:                            `const API_TOKEN: &str = "*******";`,
		`  password: 'planted', user: 'svc'`:                            `  password: '*******', user: 'svc'`,
		`@click.option("--token", default="planted", help="the token")`: `@click.option("--token", default="*******", help="the token")`,
		`get("https://u:%s@h.example" % "planted")`:                     `get("https://u:%s@h.example" % "*******")`,
		`fetch('/hooks/` + random + `/run')`:                            `fetch('/hooks/` + strings.Repeat("*", len(random)) + `/run')`,
		`os.environ.get("ORDERS_TOKEN", "planted")`:                     `os.environ.get("ORDERS_TOKEN", "*******")`,
		`c.basic_auth("svc", Some("planted")).bearer_auth("planted")`:   `c.basic_auth("svc", Some("*******")).bearer_auth("*******")`,
		`get(u, auth=("svc", "planted"))`:                               `get(u, auth=("svc", "*******"))`,
		`gin.BasicAuth(gin.Accounts{"a": "planted", "b": "planted"})`:   `gin.BasicAuth(gin.Accounts{"a": "*******", "b": "*******"})`,
		`basicAuth({ users: { a: 'planted' }, realm: 'shop' })`:         `basicAuth({ users: { a: '*******' }, realm: 'shop' })`,
		`request({ auth: 'svc:planted' })`:                              `request({ auth: 'svc:*******' })`,
		`x = "https://svc:plänted@h.example"`:                           `x = "https://svc:*******@h.example"`,
	} {
		if got := HideLine(in); got != want {
			t.Errorf("HideLine(%s)\n got %s\nwant %s", in, got, want)
		}
	}
	for _, same := range []string{
		"const url = `https://${user}:${password}@h.example/x?token=${token}`", `const TOKEN_PATH = "/api/token"`, `import x from "github.com/a/b" // note: see a@b`,
		`password = os.environ["DB_PASSWORD"]`, `app.get('/api/items/:id', handler)`, `if token == "" { return errors.New("no token") }`, `max_tokens: 4096,`, `auth: 'required'`, `requireAuth("admin")`, `let token = $state<Token>('idToken');`, `let re_pwd = Regex::new(r"[?&]pwd=([a-z]{4})")?;`,
	} {
		if got := HideLine(same); got != same {
			t.Errorf("HideLine changed %s to %s", same, got)
		}
	}
}

// TestHideLines: a header alone starts no block, and a block ends where its
// text does; a checksum of a lock file is shown.
func TestHideLines(t *testing.T) {
	header, end := "-----BEGIN PRIVATE "+"KEY-----", "-----END PRIVATE "+"KEY-----"
	body := strings.Repeat("Ab+/", 16)
	hidden := strings.Repeat("*", len(body))
	sum := "q8Zr4LmT2vXw9KpN3sYc7HdE/q8Zr4LmT2vXw9KpN3sYc7HdE+q8Zr4LmT2v=="
	for _, c := range []struct{ name, file, in, want string }{
		{"a header in code", "a.go", "x := \"" + header + "\"\nif bad {\n\treturn 1\n}", "x := \"" + header + "\"\nif bad {\n\treturn 1\n}"},
		{"a header in code, an end far below", "a.go", "x := \"" + header + "\"\nif bad {\n\treturn 1\n}\ny := \"" + end + "\"", "x := \"" + header + "\"\nif bad {\n\treturn 1\n}\ny := \"" + end + "\""},
		{"a key", "a.pem", header + "\n" + body + "\n" + body + "\n" + end + "\nnext", header + "\n" + hidden + "\n" + hidden + "\n" + end + "\nnext"},
		{"a lock file", "a.json", "\"integrity\": \"sha512-" + sum + "\"\ngithub.com/a/b v1.0.0 h1:" + sum, "\"integrity\": \"sha512-" + sum + "\"\ngithub.com/a/b v1.0.0 h1:" + sum},
		{"a wheel", "uv.lock", "url = \"https://files.pythonhosted.org/packages/ab/cd/" + strings.Repeat("0a1b2c", 10) + "/x.whl\"", "url = \"https://files.pythonhosted.org/packages/ab/cd/" + strings.Repeat("0a1b2c", 10) + "/x.whl\""},
		{"db.ts is no translation", "src/db.ts", "password: 'planted'", "password: '*******'"},
		{"a translation", "src/i18n/en.ts", "password: 'planted'", "password: 'planted'"},
		{"a workflow named like a language", ".github/workflows/ci.yml", "DB_PASSWORD: planted-value", "DB_PASSWORD: *************"},
		{"a deployment file of two letters", "deploy/db.yml", "password: planted-value", "password: *************"},
		{"a deployment file named like a language", "deploy/id.yml", "DB_PASSWORD: planted-value", "DB_PASSWORD: *************"},
		{"a language in a folder with a dot", ".config/de.yml", "password: planted-value", "password: *************"},
		{"a module named messages", "src/messages/service.ts", "password: 'planted-value'", "password: '*************'"},
		{"a package named lang", "internal/lang/client.ts", "password: 'planted-value'", "password: '*************'"},
		{"a translation in a folder messages", "src/messages/de.ts", "password: 'planted-value'", "password: 'planted-value'"},
		{"a translation with a region", "app/pt-BR.yml", "password: Palavra-passe", "password: Palavra-passe"},
		{"a translation by its name", "src/de.json", "\"password\": \"planted\"", "\"password\": \"planted\""},
	} {
		lines := strings.Split(c.in, "\n")
		if got := strings.Join(HideLines(c.file, lines, 1, len(lines)), "\n"); got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", c.name, got, c.want)
		}
	}
	// The window ends inside the key: the end below it is seen.
	if got := HideLines("a.pem", []string{header, body, body, end}, 1, 2); len(got) != 2 || got[1] != hidden {
		t.Errorf("the window shows %q", got)
	}
}

func TestShortToken(t *testing.T) {
	for _, s := range []string{"q8Zr4LmT2vXw9KpN", "q8Zr4LmT2vXw9KpN3s", "-q8Zr4LmT2vXw9KpN3"} {
		if !ShortToken(s) {
			t.Errorf("%s is no short token", s)
		}
	}
	for _, s := range []string{"q8Zr4LmT2v", "q8Zr4LmT2vXw9KpN3sYc", "0123456789abcdef", "0x0123456789abcdef", "zigbee2mqtt-config", "openai-compatible-1", "getting-started-2", "ordinarysegment"} {
		if ShortToken(s) {
			t.Errorf("%s is a short token", s)
		}
	}
	if !looksSecret("-q8Zr4LmT2vXw9KpN3sYc7HdE") {
		t.Error("a token that starts with - is not found")
	}
}

// TestNameSigns: every name that counts as secret holds a sign, else the
// source view and the text search would show its value.
func TestNameSigns(t *testing.T) {
	var names []string
	names = append(names, secretRoots...)
	for w := range secretWords {
		names = append(names, w)
	}
	for q := range keyQualifiers {
		names = append(names, q+"_KEY", strings.ToLower(q)+"Keys")
	}
	for _, name := range append(names, "authorization", "vault_secret_id", "to-ken") {
		if !SecretWord(name) {
			continue
		}
		if !lineSigns("x." + name + " = 1").secretName {
			t.Errorf("%s has no sign", name)
		}
	}
	for _, prefix := range []string{"sk-", "sk_live_", "sk_test_", "pk_live_", "rk_live_", "whsec_", "ghp_", "gho_", "ghs_", "github_pat_", "glpat-", "xoxa-", "xoxb-", "xoxp-", "xoxr-", "AKIA", "ASIA", "AIza", "ya29.", "eyJ"} {
		if !lineSigns("x = " + prefix + "0").token {
			t.Errorf("the token prefix %s has no sign", prefix)
		}
	}
}

func TestNamesSecret(t *testing.T) {
	for value, want := range map[string]bool{
		"password": true, "jwt-secret": true, "accessToken": true, "dbpassword": true, "userpasswords": true, "accesstoken": true, "DB_PASSWORD": true,
		"api_key": true, "encryption_key": true, "my-app-secret": true, "jwtsecret": true, "secretkey": true,
		"summertokenrain": false, "iloveapikeys": false, "gojwtcfjqfbvmo": false, "wdgetbbdmjwttd": false, "Gojwtcfjq": false, "xpwdq-rain": false,
		"dbuser": false, "shop": false, "": false,
	} {
		if got := NamesSecret(value); got != want {
			t.Errorf("%q: %v", value, got)
		}
	}
}
