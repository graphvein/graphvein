package secretplaces_test

import (
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/secretplaces"
	"github.com/graphvein/graphvein/internal/testscope"
)

type formCase struct{ file, source, want string }

func checkForms(t *testing.T, cases []formCase) {
	t.Helper()
	for _, c := range cases {
		if got := strings.Join(one(t, c.file, c.source), ", "); got != c.want {
			t.Errorf("%s, %.70q: places %q, want %q", c.file, c.source, got, c.want)
		}
	}
}

// TestLastWord checks that the last word of a name says what its value is.
func TestLastWord(t *testing.T) {
	checkForms(t, []formCase{
		// A prefix or an earlier word says private, token or password.
		{".env", "NEXT_PRIVATE_OIDC_PROMPT=\"login\"\n", ""},
		{".env", "NEXT_PRIVATE_UPLOAD_REGION=\"unknown\"\n", ""},
		{".env", "TOKEN_THROTTLE_RATE=5/min\n", ""},
		{".env", "CREDENTIAL_ALLOWED_HOSTS=a.corp.io\n", ""},
		{"a.yml", "rest:\n  reset_password_per_user: \"${RESET_PASSWORD_PER_USER_RATE_LIMIT_CONFIGURATION:10:60}\"\n", ""},
		{"Cargo.toml", "[lints]\nneedless_pass_by_ref_mut = \"warn\"\n", ""},
		{"a.go", "const tableAccessTokenSession = \"oauth2_access_session_01\"", ""},
		{"a.ts", "const user = { last_password_change: '2024-01-01T10:00:00' }", ""},
		// Words that say which one of several it is may follow.
		{".env", "SECRET_KEY_BASE=hunter22\n", "SO-6 SECRET_KEY_BASE"},
		{".env", "API_TOKEN_2=hunter22\nTOKEN2=hunter23\n", "SO-6 API_TOKEN_2, SO-6 TOKEN2"},
		{".env", "DB_PASSWORD_DEV=hunter22\nJWT_SECRET_OLD=hunter23\n", "SO-6 DB_PASSWORD_DEV, SO-6 JWT_SECRET_OLD"},
		{"a.ts", "x = { password_confirmation: 'hunter22', 'password-confirm': 'hunter22' }", "SO-4 password_confirmation, SO-4"},
		{".env", "OSS_ACCESSKEY=hunter22\nPGPASSWORD=hunter23\nDBPASS=hunter24\n", "SO-6 OSS_ACCESSKEY, SO-6 PGPASSWORD"},
		{".env", "NEXT_PRIVATE_SMTP_PASSWORD=hunter22\nVAPID_PRIVATE=hunter23\n", "SO-6 NEXT_PRIVATE_SMTP_PASSWORD, SO-6 VAPID_PRIVATE"},
		{"compose.yml", "services:\n  a:\n    environment:\n      A_URL: ${DB_ROOT_PASSWORD:-hunter22}\n", "SO-7 A_URL DB_ROOT_PASSWORD"},
	})
}

// TestNotASecret checks values no secret has, whatever the name says.
func TestNotASecret(t *testing.T) {
	checkForms(t, []formCase{
		{"a.yml", "limits:\n  token: ${TOKEN_LIMITS:10:60}\n  secret: \"100:1,2000:60\"\n", ""},
		{".env", "API_TOKEN=10/minute\nAPP_SECRET=100/h\n", ""},
		{".env", "STORAGE_KEY=eu-central-1\nAPI_TOKEN=us-gov-west-1\n", ""},
		{"dump.toml", "[users.columns]\ntoken = \"private\"\napi_token = \"public\"\n", ""},
		{"a.toml", "password = \"private\"\n", "SO-6 password"},
		// An ordinary word sent under a name that is no password's.
		{"a.js", "put({ url: '/hooks/1', secret: 'renewing' })", ""},
		{"a.test.js", "put({ secret: 'renewing' })", "SO-4 secret"},
		{"a.js", "put({ password: 'renewal' })", "SO-4 password"},
		{"a.js", "const secret = 'usethisapp'", "SO-4 secret"},
		{"a.js", "x = { jwtSecret: 'supersecret', APP_SECRET: 'usethisapp' }", "SO-4 jwtSecret, SO-4 APP_SECRET"},
		{"a.js", "x = { apiKey: process.env.SEARCH_API_KEY || 'temp' }", "SO-7 SEARCH_API_KEY SEARCH_API_KEY"},
		{".env", "STORE_SECRET_KEY=storeadmin\n", "SO-6 STORE_SECRET_KEY"},
	})
}

// TestReferencesAndHints checks references written with two dollar signs, and
// addresses whose user and password are words in capitals.
func TestReferencesAndHints(t *testing.T) {
	checkForms(t, []formCase{
		{"Makefile", "x:\n\tpg_password=$$(openssl rand -hex 16); \\\n\tAPP_DSN=\"pgsql:host=db;dbname=a;password=$$pg_password\" run\n", ""},
		{"Makefile", "x:\n\tAPP_PASSWORD=\"$$pg_password\" run\n\tAPP_URL=\"postgres://app:$$pg_password@db/a\" run\n\tB_PASSWORD=$${X} run\n", ""},
		{"Makefile", "x:\n\tAPP_PASSWORD=\"hunter22\" run\n", "SO-6 APP_PASSWORD"},
		{"run.sh", "psql \"host=db password=$pg_password\"\nDB_DSN=\"host=db password=$pg_password\" run\n", ""},
		{"a.cjs", "x = ['MONGO_URL', 'text', 'mongodb://USER:PASSWORD@localhost:27017/a']", ""},
		{"a.py", "x = 'postgres://DB_USER:DB_PASS@localhost/a'", ""},
		{"a.py", "url = 'redis://:PASSWORD@localhost:6379'", "SO-3 url"},
		{"a.py", "url = 'postgres://app:PASSWORD@db/a'", "SO-3 url"},
		{"a.py", "url = 'postgres://user:password@localhost/a'", "SO-3 url"},
	})
}

// TestTypedAndPaired checks rows SO-24 and SO-25: a text typed into a password
// field, and a user and a password in one argument.
func TestTypedAndPaired(t *testing.T) {
	hex := strings.Repeat("ab12cd9e", 8)
	checkForms(t, []formCase{
		{"tests/a.e2e.js", "await page.locator('#at-field-password').fill('hunter-two-two')", "SO-24"},
		{"tests/a.e2e.js", "await page.locator('#at-field-username').fill('hunter-two-two')", ""},
		{"tests/a.e2e.js", "await page.locator('#at-field-password').fill(user.password)", ""},
		{"tests/a.e2e.js", "await page.locator('#at-field-password').fill('')", ""},
		{"tests/a.spec.ts", "await page.getByLabel('Password', { exact: true }).fill('hunter22')", "SO-24"},
		{"tests/a.spec.ts", "await page.getByLabel('Password').first().fill('hunter22')", "SO-24"},
		{"tests/a.spec.ts", "await page.fill('input[name=\"password\"]', 'hunter22')", "SO-24"},
		{"tests/a.spec.ts", "await page.fill('#email', 'hunter22')", ""},
		{"tests/a.spec.ts", "await user.type(screen.getByLabelText(/x/), 'hunter22')", ""},
		{"tests/a.spec.ts", "await user.type(screen.getByLabelText('New password'), 'hunter22')", "SO-24"},
		{"cypress/a.cy.js", "cy.get('#password').type('hunter22{enter}')", "SO-24"},
		{"cypress/a.cy.js", "cy.get('#password').type('{enter}')", ""},
		{"tests/test_a.py", "driver.find_element(By.ID, 'password').send_keys('hunter22')", "SO-24"},
		{"spec/a_spec.rb", "fill_in 'Password', with: 'hunter22'\nfill_in('user_password', with: 'hunter23')\nfill_in 'Email', with: 'hunter24'\n", "SO-24, SO-24"},
		{"a.ts", "log.fill('password', 'hunter22')", ""},
		{"a.ts", "draw.fill('hunter22')", ""},
		{".github/workflows/a.yml", "jobs:\n  a:\n    steps:\n      - run: |\n          x=$(printf '%s' 'ci-user:hunter-two' | base64)\n          y=$(echo -n \"$U:$P\" | base64)\n          z=$(echo -n '{\"a\":\"b\"}' | base64)\n", "SO-25"},
		{"run.sh", "curl -fsS -u admin:hunter22 https://a.corp.io/x\ncurl --user \"admin:hunter23\" https://a.corp.io\n", "SO-25, SO-25"},
		{"run.sh", "curl -u \"admin:$PW\" https://a.corp.io/x\ncurl -u \"$U:$P\" x\ndocker run -u 1000:1000 x\nchown -u a:b x\ncurl -u admin: x\n", ""},
		{"spec/a_spec.rb", "let(:fixed_token) { '" + hex + "' }\nlet!(:api_key) { '" + hex + "' }\nlet(:account) { '" + hex + "' }\nlet(:token) { create(:token) }\n", "SO-4 fixed_token, SO-4 api_key"},
		{"spec/a_spec.rb", "let(:password) { 'hunter22' }", "SO-4 password"},
		{"spec/a_spec.rb", "x.update!(access_token: '" + hex + "')", "SO-4 access_token"},
	})
}

// TestGroupsByUse checks that the folder and the use of a file say its group,
// not its ending.
func TestGroupsByUse(t *testing.T) {
	password := "password: hunter22\n"
	sources := map[string]string{
		"internal/configuration/test_resources/config.yml": password,
		"internal/configuration/test_resources/ca.pem":     keyText(),
		"internal/suites/MariaDB/configuration.yml":        password,
		"apps/web/__test__/setup.yml":                      password,
		"docker/testing/compose.yml":                       "services:\n  a:\n    environment:\n      DB_PASSWORD: hunter22\n",
		"shop-e2e/values.yml":                              password,
		"spec/factories/hooks.rb":                          "x = { password: 'hunter22' }",
		"www/specs/store/code_samples/JavaScript/post.js":  "x = { password: 'hunter22' }",
		"dev/api/requests/users-update.json":               `{"password": "hunter22"}`,
		"swagger/application.json":                         "{\n  \"openapi\": \"3.0.4\",\n  \"x\": {\"value\": {\"password\": \"hunter22\"}}\n}",
		"api/description.yml":                              "openapi: 3.1.0\nx:\n  password: hunter22\n",
		"api/settings.yml":                                 "swagger: true\npassword: hunter22\n",
		"deploy/kubernetes/ci/custom.yaml":                 password,
		"src/ci/runner.ts":                                 "const password = 'hunter22'",
		"deploy/lint.yaml":                                 password,
		"deploy/shared.yaml":                               password,
		"deploy/compose.yml":                               "services:\n  a:\n    environment:\n      DB_PASSWORD: hunter22\n",
		"docs.go":                                          "// deploy/shared.yaml is read at the start",
		".github/workflows/a.yml":                          "jobs:\n  a:\n    steps:\n      - run: helm lint . -f deploy/lint.yaml -f ./deploy/shared.yaml && docker compose -f deploy/compose.yml up\n",
		"config/app.yml":                                   password,
		"deploy/smoke.yaml":                                password,
		"docker/compat-smoke.sh":                           "DB_PASSWORD=\"hunter22\"\n",
		"config/.env.e2e_test":                             "DB_PASSWORD=hunter22\n",
		".env.docker":                                      "DB_PASSWORD=hunter22\n",
		".env.worker":                                      "DB_PASSWORD=hunter22\n",
		".env.mail":                                        "DB_PASSWORD=hunter22\n",
		".env.run":                                         "DB_PASSWORD=hunter22\n",
		".env.production":                                  "DB_PASSWORD=hunter22\n",
		"api/.env.dev":                                     "DB_PASSWORD=hunter22\n",
		"web/.env.dev":                                     "DB_PASSWORD=hunter22\n",
		"README.md":                                        "cp .env.docker .env\ncp -n ./.env.worker .env\ncp .env.run .env\ncp .env.production .env\ncp api/.env.dev api/.env\n",
		"start.sh":                                         "cp .env.mail .env\ndocker run --env-file .env.run x\n",
		"docker-compose.yml":                               "services:\n  a:\n    env_file: [.env.worker]\n",
		"pkg/docs.go":                                      "// Package pkg Code generated by a tool. DO NOT EDIT\nconst x = `{\n  \"swagger\": \"2.0\"}`\nconst password = \"hunter22\"\n",
		"pkg/client.go":                                    "// Code generated by a tool. DO NOT EDIT\nconst password = \"hunter22\"\n",
		"pkg/spec.go":                                      "const x = `{\n  \"swagger\": \"2.0\"}`\nconst password = \"hunter22\"\n",
		"src/a.ts":                                         "const password = 'hunter22'",
	}
	want := map[string]string{
		"internal/configuration/test_resources/config.yml": "test", "internal/configuration/test_resources/ca.pem": "test", "internal/suites/MariaDB/configuration.yml": "test",
		"apps/web/__test__/setup.yml": "test", "docker/testing/compose.yml": "test", "shop-e2e/values.yml": "test", "spec/factories/hooks.rb": "test",
		"www/specs/store/code_samples/JavaScript/post.js": "documentation", "dev/api/requests/users-update.json": "documentation", "swagger/application.json": "documentation", "api/description.yml": "documentation",
		"api/settings.yml": "deployment", "deploy/kubernetes/ci/custom.yaml": "ci", "src/ci/runner.ts": "code", "deploy/lint.yaml": "ci", "deploy/shared.yaml": "deployment", "deploy/compose.yml": "deployment",
		"config/app.yml": "deployment", "src/a.ts": "code",
		"deploy/smoke.yaml": "test", "docker/compat-smoke.sh": "test", "config/.env.e2e_test": "test",
		".env.docker": "example", "api/.env.dev": "example", ".env.worker": "deployment", ".env.mail": "deployment", ".env.run": "deployment", ".env.production": "deployment", "web/.env.dev": "deployment",
		"pkg/docs.go": "documentation", "pkg/client.go": "code", "pkg/spec.go": "code",
	}
	in := map[string][]byte{}
	for f, s := range sources {
		in[f] = []byte(s)
	}
	files, _ := secretplaces.Link(in, testscope.Rules{}, testscope.Rules{})
	for f, g := range want {
		if len(files[f].Places) == 0 || files[f].Group != g {
			t.Errorf("%s: group %q with %d places, want %s", f, files[f].Group, len(files[f].Places), g)
		}
	}
}

// TestSecondSample checks the forms of the second judged sample that hold no
// password, and names that end with the product their secret is for.
func TestSecondSample(t *testing.T) {
	uuid := "8f14e45f-ceea-467f-a0e6-c51d0b8a1f3d"
	checkForms(t, []formCase{
		{"a.ts", "enum B { ApplePasswords = '" + uuid + "' }", ""},
		{"a.ts", "x = { password: '" + uuid + "', apiKey: '" + uuid + "' }", "SO-4 password, SO-4 apiKey"},
		{"a.mjs", "const k = requireEnv('MAP_API_KEY', 'MAP_ACCESS_KEY')", ""},
		{"a.mjs", "const k = requireEnv('MAP_API_KEY', 'hunter22')", "SO-7 MAP_API_KEY MAP_API_KEY"},
		{"a.py", "k = os.getenv('MAP_API_KEY', 'MAP_ACCESS_KEY')", "SO-7 MAP_API_KEY MAP_API_KEY"},
		{"a.js", "x = [{open:'{',close:'}',token:'delimiter.curly.v2'}, {token:'comment.keyword.$2'}]", ""},
		{"a.js", "x = { token: 'planted.curly.0123456789' }", "SO-4 token"},
		{".env", "API_KEY_ACME=hunter22\nSECRET_KEY_SHOP=hunter23\n", "SO-6 API_KEY_ACME, SO-6 SECRET_KEY_SHOP"},
		{".env", "API_KEY_ID=hunter22\nAPI_KEY_URL=hunter22\nACCESS_TOKEN_NAME=hunter22\nSECRET_KEY_LENGTH=hunter22\nTOKEN_ACME=hunter22\nACME_KEY_SHOP=hunter22\n", ""},
		{"a.ts", "x = { apiKeyAcme: 'hunter22' }", ""},
	})
}

// TestConfidence checks the numbers of inferred places against the counts they
// come from.
func TestConfidence(t *testing.T) {
	if secretplaces.ByName.Right != 46 || secretplaces.ByName.Judged != 60 {
		t.Errorf("by name: %d of %d, want 46 of 60", secretplaces.ByName.Right, secretplaces.ByName.Judged)
	}
	if want := contract.RoundConfidence(entry.WilsonLower(46, 60)); secretplaces.ByName.Confidence != want {
		t.Errorf("by name: %v, want %v", secretplaces.ByName.Confidence, want)
	}
	if want, ok := (entry.InferredFamily{Adjudicated: secretplaces.ByFormat.Judged}).Confidence(); !ok || secretplaces.ByFormat.Confidence != want || secretplaces.ByFormat.Judged != secretplaces.ByFormat.Right {
		t.Errorf("by format: %v, want %v", secretplaces.ByFormat.Confidence, want)
	}
}

// TestStandIns checks values whose own words say that they stand for one, and
// names given to a secret name. Passwords people really set stay.
func TestStandIns(t *testing.T) {
	checkForms(t, []formCase{
		{"a.py", "x = SecretStr(1)\napi_key = SecretStr('mock-e2b-api-key')\n", ""},
		{"a.py", "api_key = 'mock-slant3d-api-key'\ntoken = 'load-test'\nother_token = 'sk-or-test-key'\n", ""},
		{"compose.yml", "services:\n  a:\n    environment:\n      API_TOKEN: fake-mail-accepts-any-token\n", ""},
		{"a.py", "x = {'grant_expert_credential': 'expert_admin'}", ""},
		{"a.yml", "github-token: no-authentication\n", ""},
		// A password may be such a word where a program runs with it.
		{"compose.yml", "services:\n  a:\n    environment:\n      DB_PASSWORD: test\n      API_KEY: local-test-key\n", "SO-6 DB_PASSWORD, SO-6 API_KEY"},
		{"a.py", "password = 'test-1234'\n", "SO-4 password"},
		// A generated part.
		{"a.py", "api_key = 'sk-test-9f8a7b6c5d4e3f2a'\napi_token = 'mock-9f8a7b6c5d4e3f2a'\n", "SO-4 api_key, SO-4 api_token"},
	})
}

// TestNotAPassword checks the rules that followed from the places a judge
// called wrong, each with the form beside it that stays a place.
func TestNotAPassword(t *testing.T) {
	checkForms(t, []formCase{
		// A fallback that says that nothing is set.
		{"a.ts", "x = { key: process.env.API_KEY || 'NO-DEFINED' }", ""},
		{"a.ts", "x = process.env.API_TOKEN ?? 'token not configured yet'", ""},
		{"a.py", "k = os.getenv('DB_PASSWORD', 'not provided')\n", ""},
		{"a.ts", "x = process.env.API_KEY || 'not-set-in-stone-42'", "SO-7 API_KEY API_KEY"},
		{"a.ts", "x = process.env.DB_PASSWORD || 'undefined-behaviour'", "SO-7 DB_PASSWORD DB_PASSWORD"},
		// A text in capitals that names the variable which replaces it.
		{".env.production", "VITE_SENTRY_DSN=\"SHOP_SENTRY_DSN\"\nVITE_API_KEY=VITE_API_KEY\nAPI_TOKEN=SHOP_API_TOKEN\n", ""},
		{".env.production", "VITE_SENTRY_DSN=\"SHOP_SENTRY_DSN9\"\nDB_PASSWORD=HUNTER_TWO\nPASSWORD=MY_PASSWORD\n", "SO-6 VITE_SENTRY_DSN, SO-6 DB_PASSWORD, SO-6 PASSWORD"},
		// env(NAME) is a reference in Supabase's file alone.
		{"supabase/config.toml", "[auth.sms]\nauth_token = \"env(SMS_AUTH_TOKEN)\"\n", ""},
		{"supabase/config.toml", "[auth.sms]\nauth_token = \"env-hunter22\"\n", "SO-6 auth_token"},
		{"app/config.toml", "[sms]\nauth_token = \"env(SMS_AUTH_TOKEN)\"\n", "SO-6 auth_token"},
	})
}

// TestPrinted checks what a script prints in its help against what it writes,
// hands on or runs.
func TestPrinted(t *testing.T) {
	const help = "echo \"Example: export DB_PASSWORD=hunter22\""
	at := "SO-6 DB_PASSWORD"
	checkForms(t, []formCase{
		{"run.sh", help + "\n", ""},
		{"run.sh", "if [ -z \"$X\" ]; then\n  printf 'usage: DB_PASSWORD=hunter22 run\\n' >&2; exit 1\nfi\n", ""},
		{"run.sh", "usage() {\n  " + help + "\n}\n[ -n \"$1\" ] || usage\n", ""},
		{"run.sh", "for f in *; do\n  cat \"$f\"\ndone > all.txt\n" + help + "\n", ""},
		{"run.sh", help + " > .env\n", at},
		{"run.sh", help + " >> \"$GITHUB_ENV\"\n", at},
		{"run.sh", help + " | tee .env\n", at},
		{"run.sh", help + " |\n  tee .env\n", at},
		{"run.sh", "{\n  " + help + "\n} > .env\n", at},
		{"run.sh", "if true; then\n  " + help + "\nfi | tee .env\n", at},
		{"run.sh", "settings() {\n  " + help + "\n}\nsettings > .env\n", at},
		{"run.sh", "settings() {\n  " + help + "\n}\nX=$(settings)\n", at},
		{"run.sh", "exec > .env\n" + help + "\n", at},
		{"run.sh", "echo start && DB_PASSWORD=hunter22 ./run\n", at},
		{"run.sh", "X=$(" + help + ")\n", at},
		// A line of a settings file and nothing else may be taken from there.
		{"run.sh", "echo \"DB_PASSWORD=hunter22\"\n", at},
		{"run.sh", "DB_PASSWORD=hunter22 ./run\n", at},
	})
}

// TestHiddenAllTheSame checks that a view hides what is no place.
func TestHiddenAllTheSame(t *testing.T) {
	for _, c := range []formCase{
		{"a.ts", "x = { key: process.env.API_KEY || 'NO-DEFINED' }", "NO-DEFINED"},
		{".env.production", "VITE_SENTRY_DSN=\"SHOP_SENTRY_DSN\"\n", "SHOP_SENTRY_DSN"},
		{"supabase/config.toml", "[auth.sms]\nauth_token = \"env(SMS_AUTH_TOKEN)\"\n", "SMS_AUTH_TOKEN"},
		{"run.sh", "echo \"Example: export DB_PASSWORD=hunter22\"\n", "hunter22"},
	} {
		if got := strings.Join(secretplaces.HideLines(c.file, strings.Split(c.source, "\n"), 1, strings.Count(c.source, "\n")+1), "\n"); strings.Contains(got, c.want) {
			t.Errorf("%s shows %q: %q", c.file, c.want, got)
		}
	}
}
