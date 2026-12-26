package outbound

import (
	"strings"
	"testing"
)

func TestValueShape(t *testing.T) {
	cases := []struct {
		value string
		want  Shape
	}{
		{"http://cart:8080", Shape{Kind: ShapeURL, Scheme: "http", Host: "cart", Port: "8080"}},
		{"https://api.example.com/v1/", Shape{Kind: ShapeURL, Scheme: "https", Host: "api.example.com", Path: "/v1/"}},
		{"HTTP://user", Shape{Kind: ShapeURL, Scheme: "http", Host: "user"}},
		{"http://[::1]:80", Shape{Kind: ShapeURL, Scheme: "http", Host: "[::1]", Port: "80"}},
		{"user", Shape{Kind: ShapeHost, Host: "user"}},
		{"10.0.0.1", Shape{Kind: ShapeHost, Host: "10.0.0.1"}},
		{"user:8080", Shape{Kind: ShapeHostPort, Host: "user", Port: "8080"}},
		{"", Shape{Kind: ShapeEmpty}},
		{"http://u@host", Shape{Kind: ShapeOther}},
		{"http://host/?q=1", Shape{Kind: ShapeOther}},
		{"http://host/#f", Shape{Kind: ShapeOther}},
		{"http://host:99999", Shape{Kind: ShapeOther}},
		{"http://${HOST}:80", Shape{Kind: ShapeOther}},
		{"redis://cache:6379", Shape{Kind: ShapeOther}},
		{"true", Shape{Kind: ShapeOther}},
		{"8080", Shape{Kind: ShapeOther}},
		{"a b", Shape{Kind: ShapeOther}},
		{"user:pass", Shape{Kind: ShapeOther}},
	}
	for _, c := range cases {
		if got := ValueShape(c.value); got != c.want {
			t.Errorf("%q: %+v, want %+v", c.value, got, c.want)
		}
	}
}

// TestPlaceholderHost checks the placeholder and reserved documentation
// names of RFC 2606, RFC 6761, RFC 5737 and RFC 3849.
func TestPlaceholderHost(t *testing.T) {
	for h, want := range map[string]bool{"example.com": true, "api.example.org": true, "hooks.example.net.": true, "orders.test": true, "x.example": true,
		"a.invalid": true, "192.0.2.4": true, "[2001:db8::1]": true, "localhost": false, "orders": false, "api.github.com": false, "example.community": false,
		"10.0.0.1": false, "router.home.arpa": false} {
		if got := PlaceholderHost(h); got != want {
			t.Errorf("PlaceholderHost(%q) = %v, want %v", h, got, want)
		}
	}
}

func TestPublicAndLoopbackHosts(t *testing.T) {
	public := []string{"api.github.com", "openrouter.ai", "8.8.8.8", "example.co", "myexample.com", "test.io", "api.paypal.com"}
	// RFC 2606 and RFC 6761 names are placeholders, never public.
	placeholders := []string{"example.com", "api.example.com", "Example.NET.", "www.example.org", "shop.example", "app.test", "x.invalid", "api.localhost"}
	for _, h := range placeholders {
		if PublicHost(h) || !PlaceholderHost(h) {
			t.Errorf("%s is a placeholder: public %v, placeholder %v", h, PublicHost(h), PlaceholderHost(h))
		}
	}
	for _, h := range public {
		if PlaceholderHost(h) {
			t.Errorf("%s is no placeholder", h)
		}
	}
	notPublic := []string{"user", "localhost", "db.internal", "cart.svc", "cart.default.svc.cluster.local", "host.local", "10.1.2.3", "192.168.0.1", "127.0.0.1", "169.254.169.254", "[::1]", "printer.lan", "nas.home", "api.example.com", "under_score.org"}
	for _, h := range public {
		if !PublicHost(h) {
			t.Errorf("%s should be public", h)
		}
	}
	for _, h := range notPublic {
		if PublicHost(h) {
			t.Errorf("%s should not be public", h)
		}
	}
	for _, h := range []string{"localhost", "api.localhost", "127.0.0.1", "127.1.2.3", "0.0.0.0", "[::1]", "::"} {
		if !LoopbackHost(h) {
			t.Errorf("%s should be loopback", h)
		}
	}
	for _, h := range []string{"user", "10.0.0.1", "example.com"} {
		if LoopbackHost(h) {
			t.Errorf("%s should not be loopback", h)
		}
	}
}

// TestSecretRows keeps the classifier table of the claim document and
// SecretRows (secretclass.Rows, whose tests have one case per rule and
// exception, planted tokens included) 1:1: ids, order and outcomes.
func TestSecretRows(t *testing.T) {
	docs := tableRows(section(t, section(t, docText(t), "## Environment files"), "### Secret classifier"))
	if len(docs) != len(SecretRows) {
		t.Fatalf("document has %d rules, code %d", len(docs), len(SecretRows))
	}
	for i, r := range SecretRows {
		withholds := strings.HasPrefix(docs[i][2], "withheld")
		if docs[i][0] != r.ID || withholds != r.Withholds {
			t.Errorf("rule %d: document %s %q, code %+v", i, docs[i][0], docs[i][2], r)
		}
	}
}

// TestDeclarationsNameStoredTexts: the declarations are keyed by the stored
// text of a base expression, and the passes ask with the code's own.
func TestDeclarationsNameStoredTexts(t *testing.T) {
	const plain, code = "process.env.URL||'https://h.example'", "process.env.URL||'https://svc:planted@h.example'"
	d := NewDeclarations([]string{plain}, nil, nil).WithValues([]DeclaredValue{{Expression: plain, Environment: "production", Value: "http://orders:8000"}})
	if _, ok := d.Value(code); !ok || d.Declared(code) != IdentityDeclaredExternal {
		t.Errorf("the declaration does not reach the expression it names: %v, %q", ok, d.Declared(code))
	}
}
