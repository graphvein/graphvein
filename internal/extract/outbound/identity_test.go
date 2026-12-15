package outbound

import "testing"

// TestPublicHost checks the claim document's definition of a public host.
func TestPublicHost(t *testing.T) {
	for host, want := range map[string]bool{
		"api.github.com": true, "hooks.slack.com.": true, "8.8.8.8": true, "[2001:4860:4860::8888]": true,
		// Placeholder and reserved names (RFC 2606, RFC 6761, RFC 8375) and
		// documentation addresses (RFC 5737, RFC 3849) are never public.
		"example.org": false, "hooks.example.com.": false, "api.example.net": false, "orders.test": false, "x.example": false,
		"a.invalid": false, "router.home.arpa": false, "192.0.2.10": false, "198.51.100.1": false, "203.0.113.9": false,
		"[2001:db8::1]": false, "100.64.0.1": false, "example.community": true,
		"localhost": false, "orders": false, "db.local": false, "svc.cluster.local": false, "api.internal": false, "router.lan": false,
		"nas.home": false, "web.default.svc": false, "127.0.0.1": false, "10.0.0.5": false, "192.168.1.1": false, "169.254.169.254": false,
		"[::1]": false, "0.0.0.0": false, "1.2.3": false, "under_score.com": false, "": false,
	} {
		if got := PublicHost(host); got != want {
			t.Errorf("PublicHost(%q) = %v, want %v", host, got, want)
		}
	}
}

// TestShown checks the shared value classifier (ClassifyValue then
// ValueShape): one case per rule of the claim document's storage rule and
// of SEC-1 to SEC-5, and the kept shapes. Provider-shaped token values
// are joined from parts at run time so that no source file holds a value
// shaped like a real provider secret (secret scanners refuse such files).
func TestShown(t *testing.T) {
	for _, c := range []struct {
		key, value string
		want       bool
	}{
		{"ORDERS_URL", "http://orders:8080", true},
		{"ORDERS_URL", "https://orders.example.com/api", true},
		{"ORDERS_HOST", "orders", true},
		{"ORDERS_ADDR", "orders:8080", true},
		{"ORDERS_ADDR", "10.0.0.5:8080", true},
		{"ORDERS_URL", "http://user:pw@orders:8080", true},    // user information masked (SEC-2)
		{"ORDERS_URL", "http://orders:8080/?token=abc", true}, // query masked (SEC-5)
		{"ORDERS_URL", "http://orders:8080/#x", true},         // fragment masked
		{"SERVICE_API_KEY", "http://orders:8080", false},      // secret-looking key (SEC-1)
		{"GITHUB_TOKEN", "gh" + "p_abc", false},               // secret-looking key
		{"CLIENT_SECRET", "orders", false},                    // secret-looking key
		{"DB_PASS", "orders", false},                          // SEC-1 word PASS
		{"DSN", "orders", false},                              // SEC-1 word DSN
		{"UPSTREAM", "sk_" + "live_51Habc", false},            // token prefix (SEC-3)
		{"UPSTREAM", "AK" + "IAIOSFODNN7EXAMPLE", false},      // token prefix (SEC-3)
		{"UPSTREAM", "Zm9vYmFyYmF6cXV4MTIzNDU2Nzg5MA", false}, // high entropy (SEC-4)
		{"UPSTREAM", "postgres://orders:5432/db", false},      // not an http URL
		{"UPSTREAM", "free form text", false},                 // not a host
		{"UPSTREAM", "orders:http", false},                    // port not digits
		{"UPSTREAM", "", false},                               // empty
	} {
		if got := Shown(c.key, c.value); got != c.want {
			t.Errorf("Shown(%q, %q) = %v, want %v", c.key, c.value, got, c.want)
		}
	}
}
