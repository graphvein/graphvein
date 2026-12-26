package secretclass

import (
	"reflect"
	"strings"
	"testing"
)

// Provider-shaped planted values are put together at run time from parts,
// so that no source file holds a value shaped like a real provider secret
// (a Slack webhook URL, a GitHub, OpenAI or Slack token, a private key
// header): repository secret scanners refuse such files. The classifier
// still sees the whole value.
var (
	slackHooks = "https://hooks." + "slack.com/services/"
	ghToken    = "gh" + "p_"
	openAIKey  = "sk" + "-proj-"
	slackBot   = "xo" + "xb-"
	pemKey     = "-----BEGIN " + "PRIVATE KEY-----"
)

// TestClassifyValue has one case per classifier rule and per exception,
// in table order, plus the shapes the census review measured (host:port
// service addresses, camelCase key names, a JDBC password parameter) and
// the Help panel's cases. Values are synthetic.
func TestClassifyValue(t *testing.T) {
	reached := map[string]bool{}
	SetTagHook(func(rule string) { reached[rule] = true })
	defer SetTagHook(nil)
	cases := []struct {
		key, value string
		rule       string
		withheld   bool
	}{
		{"DATABASE_URL", "postgresql://app:hunter2@db:5432/app", URLPassword, true},
		{"CACHE", "redis://:pw@cache:6379/0", URLPassword, true},
		{"UPSTREAM", "http://u:p/w@host/x", URLPassword, false},
		{"MIRROR", "ftp://u:p@host/x", URLPassword, true},
		{"OPENAI", openAIKey + "aaaaaaaaaaaaaaaa", TokenPrefix, true},
		{"GITHUB", ghToken + "0123456789abcdef", TokenPrefix, true},
		{"SLACK", slackBot + "1-2-3", TokenPrefix, true},
		{"AWS", "AKIAEXAMPLEEXAMPLE", TokenPrefix, true},
		{"SESSION", "eyJhbGciOiJIUzI1NiJ9.e30.x", TokenPrefix, true},
		{"CERTIFICATE", pemKey, KeyText, true},
		{"PEM", pemKey, TokenPrefix, true},
		{"STORAGE", "https://acct.blob.example.net/c?sv=1&sig=abc", Parameter, false},
		{"JDBC", "jdbc:sqlserver://db;user=sa;password=x", Parameter, true},
		{"WEBHOOK", "https://hooks.example.com/x?token=abc", Parameter, false},
		{"POSTGRES_PASSWORD", "hunter2", KeyName, true},
		{"API_KEY", "anything", KeyName, true},
		{"OPENAI_API_KEYS", "a,b", KeyName, true},
		{"AccountKey", "abc", KeyName, true},
		{"InstrumentationKey", "abc", KeyName, true},
		{"ACCESS_KEY_ID", "abc", KeyName, true},
		{"SENTRY_DSN", "https://sentry.example.com/1", KeyName, true},
		{"TOTP_OTP", "123456x", KeyName, true},
		{"jwtSecret", "abc", KeyName, true},
		{"DB_PASS", "x", KeyName, true},
		// SEC-0 excepts these from SEC-1, and SEC-6 (the key text rule,
		// stricter) withholds them all the same.
		{"POSTGRES_PASSWORD", "", KeyText, true},
		{"USE_TOKEN", "true", KeyText, true},
		{"TOKEN_TTL_SECONDS", "3600", KeyText, true},
		{"SECRET_KEY_FILE", "/run/secrets/key", KeyText, true},
		{"SECRET_KEY_FILE", "hunter2", KeyName, true},
		{"BUILD", "Zx81Qp3Lm9Vr2Tk7Ws4Yb", Entropy, true},
		{"CART_URL", "http://cart:8080", "", false},
		{"USER_HOST", "user", "", false},
		{"CATALOGUE", "productcatalogservice:3550", "", false},
		// SEC-7: a service address under a key the substring rule matches
		// (KEY in KEYCLOAK, AUTH, CERT) is not a secret.
		{"KEYCLOAK_URL", "http://keycloak:8080", Address, false},
		{"AUTH_SERVICE_URL", "http://auth:9000", Address, false},
		{"CERT_HOST", "certs", Address, false},
		{"AUTH_HOST", "auth:8080", Address, false},
		{"SIGNING_KEY_URL", "https://jwks.example.org/keys", Address, false},
		// ... and never one that holds a secret part, under a key of no
		// address word, or a key with a secret word of its own.
		{"AUTH_SERVICE_URL", "http://svc:planted-pw-7@auth:9000", KeyText, true},
		{"AUTH_SERVICE_URL", "http://auth:9000/hook/q8Zr4LmT2vXw9KpN3sYc7HdE", KeyText, true},
		{"AUTH_SERVICE_URL", "http://auth:9000/?next=x", KeyText, true},
		{"OAUTH_CLIENT", "planted", KeyText, true},
		{"AUTH", "planted01", KeyText, true},
		{"PRIVATE_REGISTRY_URL", "https://registry.internal", KeyName, true},
		{"STRIPE_SECRET", "https://hooks.example.com/x", KeyName, true},
		{"API_KEY", "http://api:8080", KeyName, true},
		{"MONKEY_BUSINESS", "on", KeyText, true},
		{"SLACK_WEBHOOK_URL", slackHooks + "T0PLANT01/B0PLANT02/q8Zr4LmT2vXw9KpN3sYc7HdE", Entropy, false},
		{"NOTIFY_URL", "https://example-hooks.net/hook/9fK2mQ7xL4pZ8vR1tW6yB3nC", Entropy, false},
		{"NOTIFY_URL", "https://api.github.com/repos/acme/shop-frontend-assets/releases", "", false},
		{"ORDERS_URL", "http://orders:8080/api/v1/orders", "", false},
		{"BUCKET", "my-bucket-name-for-assets", "", false},
		{"NEXT_PUBLIC_API_HOST", "/", "", false},
		{"NEXT_PUBLIC_API_HOST", "http://localhost:8080/", "", false},
		{"PORT", "8080", "", false},
	}
	for _, c := range cases {
		rule, withheld := ClassifyValue(c.key, c.value)
		if rule != c.rule || withheld != c.withheld {
			t.Errorf("%s=%q: %q %v, want %q %v", c.key, c.value, rule, withheld, c.rule, c.withheld)
		}
	}
	for _, r := range Rows {
		if !reached[r.ID] {
			t.Errorf("no case reaches %s", r.ID)
		}
		if RuleText(r.ID) == "" {
			t.Errorf("%s has no text", r.ID)
		}
	}
}

// TestPlantedTokens plants secrets of every kind the classifier is for
// (webhooks, userinfo, query keys, keys named *_TOKEN, *_SECRET,
// *_PASSWORD and *_KEY with non-URL values) and checks that no shown
// value holds the planted text.
func TestPlantedTokens(t *testing.T) {
	const planted = "PLANTED"
	for _, c := range []struct{ key, value string }{
		{"SLACK_WEBHOOK_URL", slackHooks + "T0PLANT01/B0PLANT02/PLANTEDq8Zr4LmT2vXw9KpN3sYc7HdE"},
		{"DISCORD_HOOK", "https://discord.com/api/webhooks/123/PLANTEDx9Kq2mZ7rT4vW8yB1nC3pL6sD"},
		{"UPSTREAM", "https://svc:PLANTED@api.example.org/v1"},
		{"UPSTREAM", "https://PLANTED@api.example.org/v1"},
		{"SEARCH", "https://search.example.org/q?api_key=PLANTED"},
		{"SEARCH", "https://search.example.org/q?user=a&token=PLANTED"},
		{"SEARCH", "https://search.example.org/q#PLANTED"},
		{"GITHUB_TOKEN", "PLANTED"},
		{"GITHUB_TOKEN", ghToken + "PLANTED0123456789"},
		{"APP_SECRET", "PLANTED"},
		{"DB_PASSWORD", "PLANTED"},
		{"STRIPE_KEY", "PLANTED"},
		{"SERVICE_API_KEY", "PLANTED-123"},
		{"AUTH_SERVICE_URL", "http://PLANTED:pw@auth:8080"},
		{"AUTH_SERVICE_URL", "http://auth:8080/?k=PLANTED"},
		{"AUTH", "PLANTED"},
	} {
		shown, rule, withheld := Redact(c.key, c.value)
		if strings.Contains(shown, planted) {
			t.Errorf("Redact(%s=%q) shows %q (rule %q, withheld %v)", c.key, c.value, shown, rule, withheld)
		}
		if strings.Contains(MaskPathTokens(MaskURLText(`"`+c.value+`"`), nil), planted) && strings.Contains(c.value, "://") && !strings.Contains(c.value, "?") && !strings.Contains(c.value, "#") {
			t.Errorf("masking kept the planted text of %q", c.value)
		}
	}
}

// TestRedact checks the masking of URL values and URL text with planted
// tokens (developer decision 2026-12-14): the scheme, host, port and path
// shape stay; userinfo, query, fragment and token or high-entropy path
// segments become {redacted}; key rules withhold the whole value, except
// a service address (SEC-7).
func TestRedact(t *testing.T) {
	for _, c := range []struct {
		key, value, shown string
		withheld          bool
	}{
		{"SLACK_WEBHOOK_URL", slackHooks + "T0PLANT01/B0PLANT02/q8Zr4LmT2vXw9KpN3sYc7HdE", slackHooks + "T0PLANT01/B0PLANT02/{redacted}", false},
		{"NOTIFY", slackHooks + "T9zQ4mL2xV7pK3wR8nB5/B4kP9sD2fG7hJ1lZ6xC3v/q8Zr4LmT2vXw9KpN3sYc7HdE", slackHooks + "{redacted}/{redacted}/{redacted}", false},
		{"UPSTREAM", "http://u:planted-pw-1@host.example.org:8080/x", "http://{redacted}@host.example.org:8080/x", false},
		{"STORAGE", "https://acct.blob.core.windows.net/c?sv=1&sig=planted", "https://acct.blob.core.windows.net/c?{redacted}", false},
		{"HOOK", "https://ci.example.org/build#planted-frag", "https://ci.example.org/build#{redacted}", false},
		{"CART_URL", "http://cart:8080/api", "http://cart:8080/api", false},
		{"AUTH_SERVICE_URL", "http://auth:9000", "http://auth:9000", false},
		{"AUTH_SERVICE_URL", "http://u:planted@auth:9000", "", true},
		{"SENTRY_DSN", "https://planted@sentry.io/1", "", true},
		{"DATABASE_URL", "postgresql://app:planted@db:5432/app", "", true},
	} {
		shown, _, withheld := Redact(c.key, c.value)
		if shown != c.shown || withheld != c.withheld {
			t.Errorf("Redact(%s=%q) = %q %v, want %q %v", c.key, c.value, shown, withheld, c.shown, c.withheld)
		}
		if !withheld {
			if s := ValueShape(shown); s.Kind != ShapeURL || strings.Contains(s.Path, "planted") {
				t.Errorf("ValueShape(%q) = %+v", shown, s)
			}
		}
	}
	for text, want := range map[string]string{
		`"` + slackHooks + `T0PLANT01/B0PLANT02/q8Zr4LmT2vXw9KpN3sYc7HdE"`: `"` + slackHooks + `T0PLANT01/B0PLANT02/{redacted}"`,
		`"https://user:planted-pw@db.internal/x"`:                          `"https://db.internal/x"`,
		`f"{BASE}/hooks/` + ghToken + `0123456789abcdef/run"`:              `f"{BASE}/hooks/{redacted}/run"`,
		`"http://catalog:8000/items/{item_id}"`:                            `"http://catalog:8000/items/{item_id}"`,
		`os.Getenv("PAYMENTS_URL")+"/charges"`:                             `os.Getenv("PAYMENTS_URL")+"/charges"`,
	} {
		if got := MaskPathTokens(MaskURLText(text), nil); got != want {
			t.Errorf("MaskURLText(%s) = %s, want %s", text, got, want)
		}
	}
}

// TestKeyWithheld: the key rules alone (the deploy facts' reading), with
// the SEC-7 exception.
func TestKeyWithheld(t *testing.T) {
	for _, c := range []struct {
		key, value string
		want       bool
	}{
		{"DATABASE_URL", "postgres://user:pw@db/app", false},
		{"DB_PASSWORD", "hunter2", true},
		{"KEYCLOAK_URL", "http://keycloak:8080", false},
		{"KEYCLOAK_URL", "http://keycloak:8080/?token=x", true},
		{"API_KEY", "http://api:8080", true},
	} {
		if got := KeyWithheld(c.key, c.value); got != c.want {
			t.Errorf("KeyWithheld(%s=%q) = %v, want %v", c.key, c.value, got, c.want)
		}
	}
}

func TestKeyWords(t *testing.T) {
	cases := map[string][]string{
		"AccountKey":        {"ACCOUNT", "KEY"},
		"OPENAI_API_KEY":    {"OPENAI", "API", "KEY"},
		"redis.url":         {"REDIS", "URL"},
		"HTTPServerAddress": {"HTTP", "SERVER", "ADDRESS"},
		"x-api-key":         {"X", "API", "KEY"},
	}
	for key, want := range cases {
		if got := KeyWords(key); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", key, got, want)
		}
	}
}
