// Package secretclass is the one secret classifier of environment values
// and URL text (docs/contract/claims/outbound-http.md, section "Secret
// classifier"; docs/contract/claims/help-read-more.md row HR-8). Every
// reader asks it before a value is stored, shown, suggested, written or
// used to resolve anything: the identity pass, the Go and Python outbound
// passes (through package outbound), the deploy facts, and the Help
// panel's environments section with its presets, the API, MCP and "Copy
// as text". A withheld value is replaced by "hidden: <rule>" with its file
// and line and is never stored, logged, sent or used to resolve anything;
// a kept URL value may be masked ({redacted} parts), and only the masked
// value is stored and shown.
//
// It is a leaf package (standard library only) so that every reader can
// import it.
package secretclass

import (
	"math"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Rule ids.
const (
	// URLPassword (SEC-2): a URL with user information holding a password.
	URLPassword = "SEC-2"
	// TokenPrefix (SEC-3): a known token prefix (sk-, ghp_, AKIA, eyJ, ...).
	TokenPrefix = "SEC-3"
	// Parameter (SEC-5): a secret query or connection-string parameter.
	Parameter = "SEC-5"
	// KeyName (SEC-1): a secret word in the key.
	KeyName = "SEC-1"
	// KeyNameSafe (SEC-0): SEC-1's exception (an empty, boolean, short
	// integer or file path value holds no secret material).
	KeyNameSafe = "SEC-0"
	// Entropy (SEC-4): a long high-entropy token.
	Entropy = "SEC-4"
	// KeyText (SEC-6): the earlier key-name rule (substrings and words),
	// kept beside the table; the stricter rule wins.
	KeyText = "SEC-6"
	// Address (SEC-7): the exception to the key rules for a service
	// address: a key with no secret word of its own whose value is an
	// http(s) URL with nothing to mask, or a host or host:port under an
	// address key (AUTH_SERVICE_URL=http://auth:8080).
	Address = "SEC-7"
)

// Row is one rule of the classifier table.
type Row struct {
	ID string
	// Withholds is false only for the exceptions SEC-0 and SEC-7.
	Withholds bool
	// Text is the rule in plain words, shown as the reason of a hidden
	// value.
	Text string
}

// Rows is the classifier table in the order of the claim document.
var Rows = []Row{
	{URLPassword, true, "a URL with a password"},
	{TokenPrefix, true, "a known secret token prefix"},
	{Parameter, true, "a secret query or connection-string parameter"},
	{KeyName, true, "the variable's name looks secret"},
	{KeyNameSafe, false, "the name looks secret but the value holds no secret material"},
	{Entropy, true, "a long random-looking token"},
	{KeyText, true, "the variable's name holds a secret-looking word"},
	{Address, false, "the name looks secret but the value is a service address with nothing secret in it"},
}

// RuleText is the plain words of a rule id; "" for an unknown id.
func RuleText(id string) string {
	for _, r := range Rows {
		if r.ID == id {
			return r.Text
		}
	}
	return ""
}

// tagHook is a test-only hook: every classifier branch reports its rule.
var tagHook func(rule string)

// SetTagHook installs (nil removes) the hook every branch reports to.
// Tests only.
func SetTagHook(hook func(rule string)) { tagHook = hook }

func hit(rule string) string {
	if tagHook != nil {
		tagHook(rule)
	}
	return rule
}

// Redacted is the text that replaces a secret part of a URL value: a
// userinfo, a query, a fragment, or a path segment SEC-3 or SEC-4 holds
// (developer decision 2026-12-14).
const Redacted = "{redacted}"

// Redact applies the classifier to one entry: it returns the value as it
// may be stored and shown, the rule that decided, and whether the whole
// value is withheld.
//
// The key rules come first (developer decision 2026-12-14; the stricter
// rule wins): SEC-1 (with its exception SEC-0) and SEC-6 withhold the
// whole value, except SEC-7: a key holding no secret word of its own
// (SEC-1's words, or KEY/KEYS as its last word) whose value is an http(s)
// URL with no part to mask, or a host or host:port under a key whose last
// word names an address, is a service address and is kept. An http or
// https URL value is otherwise kept masked: its scheme, host, port and
// path shape stay, and a userinfo (SEC-2), a query (SEC-5 and any other),
// a fragment and every path segment that is a token (SEC-3) or
// high-entropy (SEC-4) become {redacted}. Any other value is classified by
// SEC-2, SEC-3, SEC-5 and SEC-4 in that order and withheld whole when a
// rule applies.
func Redact(key, value string) (shown, rule string, withheld bool) {
	if r, ok := keyRule(key, value); ok {
		if addressException(key, value) {
			return value, hit(Address), false
		}
		return "", hit(r), true
	}
	if masked, r, ok := maskURL(value); ok {
		if r != "" {
			hit(r)
		}
		return masked, r, false
	}
	switch {
	case urlWithPassword(value):
		return "", hit(URLPassword), true
	case tokenPrefix(value):
		return "", hit(TokenPrefix), true
	case secretParameter(value):
		return "", hit(Parameter), true
	case highEntropy(value):
		return "", hit(Entropy), true
	}
	return value, "", false
}

// ClassifyValue is Redact without the shown value: the rule that decided
// and whether the whole value is withheld. A kept URL value may be
// masked: store and show only Redact's value.
func ClassifyValue(key, value string) (rule string, withheld bool) {
	_, rule, withheld = Redact(key, value)
	return rule, withheld
}

// keyRule is the key rules' verdict: the rule that withholds the value
// (SEC-1, or SEC-6 after SEC-0 excepted it from SEC-1), ok false when
// neither applies.
func keyRule(key, value string) (string, bool) {
	if SecretLookingKey(key) {
		if !NoMaterial(key, value) {
			return KeyName, true
		}
		hit(KeyNameSafe)
	}
	if KeyTextSecret(key) {
		return KeyText, true
	}
	return "", false
}

// KeyWithheld reports whether the key rules withhold the whole value
// (SEC-1 with SEC-0, then SEC-6, less the SEC-7 exception): a reader
// that keeps only a URL's scheme and host (the deploy facts) still drops
// it.
func KeyWithheld(key, value string) bool {
	_, ok := keyRule(key, value)
	return ok && !addressException(key, value)
}

// ownSecretWords are the words that make a key secret by themselves:
// SEC-1's secret words. A key holding one, or KEY/KEYS as its last word,
// never takes the SEC-7 exception.
var ownSecretWords = secretWords

// addressWords are the last words of a key that names an address, for a
// bare host or host:port value under SEC-7.
var addressWords = map[string]bool{"URL": true, "URI": true, "HOST": true, "HOSTNAME": true, "ADDR": true, "ADDRESS": true, "ENDPOINT": true,
	"SERVER": true, "SERVICE": true, "DOMAIN": true, "ORIGIN": true, "BASE": true}

// addressException is SEC-7 (the developer's key rule of 2026-12-14,
// refined the same day: a service address is not a secret).
func addressException(key, value string) bool {
	words := KeyWords(key)
	if len(words) == 0 {
		return false
	}
	last := words[len(words)-1]
	if last == "KEY" || last == "KEYS" {
		return false
	}
	for _, w := range words {
		if ownSecretWords[w] {
			return false
		}
	}
	shape := ValueShape(value)
	switch shape.Kind {
	case ShapeURL:
		masked, _, ok := maskURL(value)
		return ok && masked == value
	case ShapeHost, ShapeHostPort:
		return addressWords[last]
	}
	return false
}

// tokenPrefixes are SEC-3's known secret token prefixes (case-sensitive).
var tokenPrefixes = []string{"sk-", "sk_live_", "sk_test_", "pk_live_", "rk_live_", "whsec_", "ghp_", "gho_", "ghs_", "github_pat_", "glpat-", "AKIA", "ASIA", "AIza", "ya29.", "eyJ", "-----BEGIN"}

var slackToken = regexp.MustCompile(`^xox[abpr]-`)

// secretParameters are SEC-5's query or connection-string parameter names.
var secretParameters = map[string]bool{"password": true, "passwd": true, "pwd": true, "key": true, "token": true, "sig": true, "signature": true,
	"secret": true, "apikey": true, "api_key": true, "access_token": true}

var parameterName = regexp.MustCompile(`[?&;]\s*([A-Za-z_][A-Za-z0-9_.-]*)\s*=`)

// secretWords are SEC-1's key words (upper case).
var secretWords = map[string]bool{"PASSWORD": true, "PASSWD": true, "PASS": true, "PWD": true, "SECRET": true, "SECRETS": true, "TOKEN": true, "TOKENS": true,
	"CREDENTIAL": true, "CREDENTIALS": true, "PRIVATE": true, "DSN": true, "SALT": true, "APIKEY": true, "PASSPHRASE": true, "OTP": true}

// keyQualifiers make "<word> KEY" secret-looking anywhere in a key (SEC-1).
var keyQualifiers = map[string]bool{"ACCESS": true, "SIGNING": true, "ENCRYPTION": true, "SESSION": true, "API": true, "PRIVATE": true, "MASTER": true}

// secretSegment reports a path segment (percent-decoded) that is a token
// (SEC-3) or a high-entropy string (SEC-4), with the rule.
func secretSegment(seg string) (string, bool) {
	if decoded, err := url.PathUnescape(seg); err == nil {
		seg = decoded
	}
	switch {
	case tokenPrefix(seg):
		return TokenPrefix, true
	case highEntropy(seg):
		return Entropy, true
	}
	return "", false
}

// maskURL masks an http or https URL value (Redact); ok is false for any
// other value. rule is the first rule that masked a part ("" when
// nothing was masked).
func maskURL(v string) (masked, rule string, ok bool) {
	lower := strings.ToLower(v)
	var scheme string
	switch {
	case strings.HasPrefix(lower, "http://"):
		scheme = v[:len("http://")]
	case strings.HasPrefix(lower, "https://"):
		scheme = v[:len("https://")]
	default:
		return "", "", false
	}
	if strings.ContainsAny(v, " \t\n\"'`<>\\") {
		return "", "", false
	}
	note := func(r string) {
		if rule == "" {
			rule = r
		}
	}
	rest := v[len(scheme):]
	frag := false
	if i := strings.Index(rest, "#"); i >= 0 {
		rest, frag = rest[:i], true
		note(Parameter)
	}
	query := false
	if i := strings.Index(rest, "?"); i >= 0 {
		rest, query = rest[:i], true
		note(Parameter)
	}
	authority, path := rest, ""
	if i := strings.Index(rest, "/"); i >= 0 {
		authority, path = rest[:i], rest[i:]
	}
	// A raw "/" in a password ends the authority early; the "@" after it
	// still marks user information.
	if at := strings.LastIndex(rest, "@"); at >= 0 && (strings.Contains(authority, "@") || strings.Contains(rest[:at], ":")) {
		note(URLPassword)
		after := rest[at+1:]
		authority, path = Redacted+"@"+after, ""
		if i := strings.Index(after, "/"); i >= 0 {
			authority, path = Redacted+"@"+after[:i], after[i:]
		}
	}
	segs := strings.Split(path, "/")
	for k, seg := range segs {
		if r, secret := secretSegment(seg); secret {
			note(r)
			segs[k] = Redacted
		}
	}
	out := scheme + authority + strings.Join(segs, "/")
	if query {
		out += "?" + Redacted
	}
	if frag {
		out += "#" + Redacted
	}
	return out, rule, true
}

// HasRedacted reports a masked piece in a path or text.
func HasRedacted(s string) bool { return strings.Contains(s, Redacted) }

// urlWithPassword is SEC-2: a `scheme://user:pass@` anywhere in the value.
func urlWithPassword(v string) bool {
	for rest := v; ; {
		i := strings.Index(rest, "://")
		if i < 0 {
			return false
		}
		rest = rest[i+3:]
		end := strings.IndexAny(rest, "/?# \t\n")
		auth := rest
		if end >= 0 {
			auth = rest[:end]
		}
		if at := strings.LastIndex(auth, "@"); at >= 0 && strings.Contains(auth[:at], ":") {
			return true
		}
		// A password holding a raw "/" ends the authority early; the "@"
		// after it still marks user information.
		if at := strings.Index(rest, "@"); at >= 0 && strings.Contains(rest[:at], ":") && !strings.ContainsAny(rest[:at], " \t\n") {
			return true
		}
	}
}

func tokenPrefix(v string) bool {
	for _, p := range tokenPrefixes {
		if strings.HasPrefix(v, p) {
			return true
		}
	}
	return slackToken.MatchString(v)
}

func secretParameter(v string) bool {
	for _, m := range parameterName.FindAllStringSubmatch(v, -1) {
		if secretParameters[strings.ToLower(m[1])] {
			return true
		}
	}
	return false
}

// KeyWords splits an environment key into upper-case words on `_`, `.`,
// `-` and camelCase boundaries (`AccountKey` is ACCOUNT, KEY).
func KeyWords(key string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToUpper(string(cur)))
			cur = cur[:0]
		}
	}
	runes := []rune(key)
	for i, r := range runes {
		if r == '_' || r == '.' || r == '-' {
			flush()
			continue
		}
		if unicode.IsUpper(r) && len(cur) > 0 {
			prev := runes[i-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	return words
}

// SecretLookingKey is SEC-1's key test: a secret word anywhere in the
// key, KEY or KEYS as its last word, or a qualifier word followed by KEY.
func SecretLookingKey(key string) bool {
	words := KeyWords(key)
	for i, w := range words {
		if secretWords[w] {
			return true
		}
		if (w == "KEY" || w == "KEYS") && (i == len(words)-1 || (i > 0 && keyQualifiers[words[i-1]])) {
			return true
		}
	}
	return false
}

// keyTextSubstrings and keyTextWords are SEC-6's lists.
var keyTextSubstrings = []string{"KEY", "SECRET", "TOKEN", "PASSWORD", "PASSWD", "PWD", "CREDENTIAL", "AUTH", "PRIVATE", "CERT"}
var keyTextWords = []string{"PASS", "DSN", "SALT", "PASSPHRASE", "OTP"}

// KeyTextSecret is SEC-6's key test: the key contains one of the
// substrings in any case, or has one of the words (also with a final S).
func KeyTextSecret(key string) bool {
	upper := strings.ToUpper(key)
	for _, w := range keyTextSubstrings {
		if strings.Contains(upper, w) {
			return true
		}
	}
	for _, w := range KeyWords(key) {
		for _, s := range keyTextWords {
			if w == s || w == s+"S" {
				return true
			}
		}
	}
	return false
}

var integerValue = regexp.MustCompile(`^[0-9]{1,6}$`)

// NoMaterial is SEC-0, the exception to SEC-1: an empty value, a boolean
// word, an integer of at most six digits, or (for a key whose last word is
// FILE) a file path.
func NoMaterial(key, v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "true", "false", "yes", "no", "on", "off":
		return true
	}
	if integerValue.MatchString(v) {
		return true
	}
	words := KeyWords(key)
	if len(words) > 0 && words[len(words)-1] == "FILE" && filePath(v) {
		return true
	}
	return false
}

var filePathShape = regexp.MustCompile(`^(\.{0,2}/|~/)?[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*/?$`)

func filePath(v string) bool {
	return strings.Contains(v, "/") && filePathShape.MatchString(v)
}

var entropyAlphabet = regexp.MustCompile(`^[A-Za-z0-9+/=_-]{20,}$`)

// highEntropy is SEC-4: 20 or more characters of `[A-Za-z0-9+/=_-]`, not
// starting with `-`, with a letter and a digit, and a Shannon entropy of
// at least 3.5 bits per character.
func highEntropy(v string) bool {
	if !entropyAlphabet.MatchString(v) || strings.HasPrefix(v, "-") {
		return false
	}
	if !strings.ContainsAny(v, "0123456789") || strings.IndexFunc(v, unicode.IsLetter) < 0 {
		return false
	}
	counts := map[rune]int{}
	for _, r := range v {
		counts[r]++
	}
	n := float64(len(v))
	var h float64
	for _, c := range counts {
		p := float64(c) / n
		h -= p * math.Log2(p)
	}
	return h >= 3.5
}

// Value shapes of a kept value: the only values a reader keeps are a
// host, a host:port, or an http/https URL without user information,
// query or fragment (a masked one keeps {redacted} path segments).
const (
	ShapeURL      = "url"
	ShapeHost     = "host"
	ShapeHostPort = "host_port"
	ShapeEmpty    = "empty"
	ShapeOther    = "other"
)

// Shape is a kept value read as a host, host:port or URL.
type Shape struct {
	Kind   string
	Scheme string
	Host   string
	Port   string
	Path   string
}

var hostLabel = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9_-]*[A-Za-z0-9])?$`)

// ValidHost reports whether s is a DNS name of letters, digits, `-` and
// `_` labels (not all digits), an IPv4 address or a bracketed IPv6
// address.
func ValidHost(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		ip, err := netip.ParseAddr(s[1 : len(s)-1])
		return err == nil && ip.Is6() && !ip.Is4In6() && ip.Zone() == ""
	}
	if ip, err := netip.ParseAddr(s); err == nil {
		return ip.Is4()
	}
	labels := strings.Split(s, ".")
	for _, l := range labels {
		if !hostLabel.MatchString(l) {
			return false
		}
	}
	return strings.Trim(labels[len(labels)-1], "0123456789") != ""
}

func validPortNumber(p string) bool {
	n, err := strconv.Atoi(p)
	return err == nil && n > 0 && n <= 65535 && strconv.Itoa(n) == p
}

// ValueShape reads a kept value. Kind is ShapeOther for anything that is
// not a host, a host:port or a plain http/https URL (a URL with user
// information, a query or a fragment is other); only the parts of the
// returned Shape may be stored.
func ValueShape(v string) Shape {
	if v == "" {
		return Shape{Kind: ShapeEmpty}
	}
	if HasRedacted(v) {
		return maskedShape(v)
	}
	if strings.ContainsAny(v, " \t\n\"'`$<>{}\\") {
		return Shape{Kind: ShapeOther}
	}
	lower := strings.ToLower(v)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		u, err := url.Parse(v)
		if err != nil || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(v, "#") || u.Opaque != "" {
			return Shape{Kind: ShapeOther}
		}
		host, port := u.Hostname(), u.Port()
		if strings.Contains(u.Host, "[") {
			host = "[" + host + "]"
		}
		if !ValidHost(host) || (port != "" && !validPortNumber(port)) || (strings.HasSuffix(u.Host, ":") && port == "") {
			return Shape{Kind: ShapeOther}
		}
		return Shape{Kind: ShapeURL, Scheme: strings.ToLower(u.Scheme), Host: host, Port: port, Path: u.EscapedPath()}
	}
	switch strings.ToLower(v) {
	case "true", "false", "yes", "no", "on", "off", "null", "none":
		return Shape{Kind: ShapeOther}
	}
	if h, p, ok := strings.Cut(v, ":"); ok {
		if !strings.Contains(p, ":") && ValidHost(h) && validPortNumber(p) {
			return Shape{Kind: ShapeHostPort, Host: h, Port: p}
		}
		return Shape{Kind: ShapeOther}
	}
	if ValidHost(v) {
		return Shape{Kind: ShapeHost, Host: v}
	}
	return Shape{Kind: ShapeOther}
}

// redactedSentinel stands in for {redacted} while a masked URL is parsed.
const redactedSentinel = "x-graphvein-redacted-x"

// maskedShape reads a URL Redact masked: the masked userinfo, query and
// fragment are not part of the shape, and a masked path segment stays
// {redacted} in the path.
func maskedShape(v string) Shape {
	lower := strings.ToLower(v)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return Shape{Kind: ShapeOther}
	}
	i := strings.Index(v, "://") + 3
	rest := strings.TrimPrefix(v[i:], Redacted+"@")
	if j := strings.IndexAny(rest, "?#"); j >= 0 {
		if tail := rest[j+1:]; tail != Redacted && tail != Redacted+"#"+Redacted {
			return Shape{Kind: ShapeOther}
		}
		rest = rest[:j]
	}
	plain := v[:i] + strings.ReplaceAll(rest, Redacted, redactedSentinel)
	if strings.ContainsAny(plain, "{}") {
		return Shape{Kind: ShapeOther}
	}
	s := ValueShape(plain)
	if s.Kind != ShapeURL || strings.Contains(s.Host, redactedSentinel) {
		return Shape{Kind: ShapeOther}
	}
	s.Path = strings.ReplaceAll(s.Path, redactedSentinel, Redacted)
	return s
}

// AddressKey reports a key whose last word names an address (SEC-7's words)
// and that holds no word of a secret.
func AddressKey(key string) bool {
	words := KeyWords(key)
	return len(words) > 0 && addressWords[words[len(words)-1]] && !SecretLookingKey(key)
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

// machineHosts are the names a container engine gives the machine it runs
// on: Docker Desktop's and Podman's.
var machineHosts = map[string]bool{"host.docker.internal": true, "gateway.docker.internal": true, "kubernetes.docker.internal": true, "host.containers.internal": true}

// MachineHost reports a name for the machine a container runs on. Unlike a
// loopback host, it reaches that machine from inside a container too.
func MachineHost(host string) bool {
	return machineHosts[strings.ToLower(strings.TrimSuffix(host, "."))]
}
