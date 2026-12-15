package outbound

import (
	"net/netip"
	"strings"

	"github.com/graphvein/graphvein/internal/secretclass"
)

// The secret classifier itself is package secretclass, the one shared
// implementation (section "Secret classifier" of the claim document):
// the names below keep the outbound passes' vocabulary and delegate to it.

// SecretRow is one row of the secret classifier table (section
// "Environment files" of the claim document): a withheld value is never
// stored, logged, shown or used to resolve a service or host.
type SecretRow struct {
	ID string
	// Withholds is false only for the exceptions SEC-0 and SEC-7.
	Withholds bool
}

// Secret classifier rule IDs.
const (
	SecretURLPassword = secretclass.URLPassword
	SecretTokenPrefix = secretclass.TokenPrefix
	SecretParameter   = secretclass.Parameter
	SecretKeyName     = secretclass.KeyName
	SecretKeyNameSafe = secretclass.KeyNameSafe
	SecretEntropy     = secretclass.Entropy
	SecretKeyText     = secretclass.KeyText
	SecretAddress     = secretclass.Address
)

// SecretRows is the classifier table (secretclass.Rows) in the claim
// document's order.
var SecretRows = func() []SecretRow {
	out := make([]SecretRow, 0, len(secretclass.Rows))
	for _, r := range secretclass.Rows {
		out = append(out, SecretRow{ID: r.ID, Withholds: r.Withholds})
	}
	return out
}()

// Redacted is the text that replaces a secret part of a URL value
// (secretclass.Redacted).
const Redacted = secretclass.Redacted

// Redact is the shared classifier (secretclass.Redact): the value as it
// may be stored and shown, the rule that decided, and whether the whole
// value is withheld.
func Redact(key, value string) (shown, rule string, withheld bool) {
	return secretclass.Redact(key, value)
}

// ClassifyValue is Redact without the shown value (secretclass.ClassifyValue).
func ClassifyValue(key, value string) (rule string, withheld bool) {
	return secretclass.ClassifyValue(key, value)
}

// MaskURLText masks the secret parts of URL text written in code
// (secretclass.MaskURLText).
func MaskURLText(text string) string { return secretclass.MaskURLText(text) }

// HasRedacted reports a masked piece in a path or text.
func HasRedacted(s string) bool { return secretclass.HasRedacted(s) }

// KeyWords splits an environment key into upper-case words
// (secretclass.KeyWords).
func KeyWords(key string) []string { return secretclass.KeyWords(key) }

// SecretLookingKey is SEC-1's key test (secretclass.SecretLookingKey).
func SecretLookingKey(key string) bool { return secretclass.SecretLookingKey(key) }

// KeyWithheld reports whether the key rules withhold the whole value
// (secretclass.KeyWithheld).
func KeyWithheld(key, value string) bool { return secretclass.KeyWithheld(key, value) }

// Value shapes of a kept value (secretclass.Shape).
const (
	ShapeURL      = secretclass.ShapeURL
	ShapeHost     = secretclass.ShapeHost
	ShapeHostPort = secretclass.ShapeHostPort
	ShapeEmpty    = secretclass.ShapeEmpty
	ShapeOther    = secretclass.ShapeOther
)

// Shape is a kept value read as a host, host:port or URL.
type Shape = secretclass.Shape

// ValidHost reports a DNS name, an IPv4 address or a bracketed IPv6
// address (secretclass.ValidHost).
func ValidHost(s string) bool { return secretclass.ValidHost(s) }

// ValueShape reads a kept value (secretclass.ValueShape).
func ValueShape(v string) Shape { return secretclass.ValueShape(v) }

// nonPublicSuffixes are the last labels that never make a public host:
// the claim document's private labels and the special-use names of
// RFC 2606 and RFC 6761 (test, example, invalid, localhost; local is
// RFC 6762's), which name no host on the internet.
var nonPublicSuffixes = map[string]bool{"local": true, "localhost": true, "internal": true, "lan": true, "home": true, "svc": true,
	"test": true, "example": true, "invalid": true}

// reservedDomains are the second-level names RFC 2606 and RFC 6761
// reserve for documentation (and RFC 8375's home.arpa): placeholders,
// never a host a call reaches.
var reservedDomains = []string{"example.com", "example.net", "example.org", "home.arpa"}

// documentationPrefixes are the address blocks reserved for
// documentation (RFC 5737, RFC 3849) and the shared address space of
// RFC 6598: never a public host.
var documentationPrefixes = []netip.Prefix{
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("100.64.0.0/10"),
}

// placeholderSuffixes are the special-use top-level names of RFC 2606
// and RFC 6761 that stand in for a host (names under localhost are
// handled apart: localhost itself is loopback, not a placeholder).
var placeholderSuffixes = map[string]bool{"test": true, "example": true, "invalid": true}

// PlaceholderHost reports a placeholder or reserved documentation name:
// example.com, example.net, example.org and their subdomains, a name
// under .test, .example, .invalid or .localhost (RFC 2606, RFC 6761;
// localhost itself is not), or an address
// of the documentation blocks (RFC 5737, RFC 3849). Code that calls one
// names a stand-in, never a real host: such a call is unplaced with
// reason placeholder_host.
func PlaceholderHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		h = h[1 : len(h)-1]
	}
	if ip, err := netip.ParseAddr(h); err == nil {
		ip = ip.Unmap()
		for _, p := range documentationPrefixes[:4] {
			if p.Contains(ip) {
				return true
			}
		}
		return false
	}
	labels := strings.Split(h, ".")
	if placeholderSuffixes[labels[len(labels)-1]] {
		return true
	}
	if len(labels) > 1 && labels[len(labels)-1] == "localhost" {
		// A name under localhost (RFC 6761) stands in for the caller's
		// own machine; callers test LoopbackHost first.
		return true
	}
	for _, d := range reservedDomains[:3] {
		if h == d || strings.HasSuffix(h, "."+d) {
			return true
		}
	}
	return false
}

// PublicHost is the claim document's public host: a DNS name of at least
// two labels (letters, digits and inner hyphens only, at most 63
// characters each) whose last label is not local, localhost, internal,
// lan, home or svc and that does not end in cluster.local, or a global
// unicast IP address. Loopback, private, link-local and single-label
// hosts never are, nor are the placeholder and reserved names of RFC 2606
// and RFC 6761 (example.com, *.test, ...) and the documentation address
// blocks: a call to one of those reaches no real external system. It is
// the one definition every language pass and the identity pass share.
func PublicHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		h = h[1 : len(h)-1]
	}
	if ip, err := netip.ParseAddr(h); err == nil {
		ip = ip.Unmap()
		if ip.Zone() != "" {
			return false
		}
		for _, p := range documentationPrefixes {
			if p.Contains(ip) {
				return false
			}
		}
		return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast()
	}
	labels := strings.Split(h, ".")
	if len(labels) < 2 || nonPublicSuffixes[labels[len(labels)-1]] || strings.HasSuffix(h, ".cluster.local") || PlaceholderHost(h) {
		return false
	}
	for _, d := range reservedDomains {
		if h == d || strings.HasSuffix(h, "."+d) {
			return false
		}
	}
	for _, l := range labels {
		if !dnsLabel(l) {
			return false
		}
	}
	return ValidHost(h)
}

// dnsLabel is one label of a public DNS name: 1 to 63 letters, digits and
// hyphens, not starting or ending with a hyphen (an underscore never
// names a host on the internet).
func dnsLabel(l string) bool {
	if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
		return false
	}
	for _, r := range l {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// LoopbackHost reports a loopback or unspecified host (`localhost`,
// `*.localhost`, `127.0.0.0/8`, `0.0.0.0`, `::1`, `::`): the caller's own
// container, never another service.
func LoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		h = h[1 : len(h)-1]
	}
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if ip, err := netip.ParseAddr(h); err == nil {
		ip = ip.Unmap()
		return ip.IsLoopback() || ip.IsUnspecified()
	}
	return false
}
