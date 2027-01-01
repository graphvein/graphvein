package contract

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"
)

// ValidPath rejects checkout-specific and ambiguous paths before they reach storage.
func ValidPath(p string, root bool) bool {
	if root && p == "." {
		return true
	}
	if p == "" || !utf8.ValidString(p) || strings.ContainsAny(p, "\\\x00\r\n") || strings.HasPrefix(p, "/") || strings.Contains(p, ":") || path.Clean(p) != p {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// plainByte reports a byte an identity holds as it is.
func plainByte(c byte, slash bool) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~' || slash && c == '/'
}

func escape(s string, slash bool) string {
	plain := 0
	for plain < len(s) && plainByte(s[plain], slash) {
		plain++
	}
	if plain == len(s) {
		return s
	}
	const hex = "0123456789ABCDEF"
	b := make([]byte, plain, len(s)+16)
	copy(b, s)
	for i := plain; i < len(s); i++ {
		if c := s[i]; plainByte(c, slash) {
			b = append(b, c)
		} else {
			b = append(b, '%', hex[c>>4], hex[c&15])
		}
	}
	return string(b)
}

// Identity builds the canonical stable key without body hashes or commit metadata.
func Identity(kind, file, qualified string) (string, error) {
	if !wireKind(kind) || !ValidPath(file, true) || qualified == "" || !utf8.ValidString(qualified) || strings.ContainsRune(qualified, 0) {
		return "", fmt.Errorf("invalid identity components")
	}
	return kind + ":" + escape(file, true) + "#" + escape(qualified, false), nil
}

// ParseIdentity requires canonical spelling to avoid duplicate identities.
func ParseIdentity(id string) (kind, file, qualified string, err error) {
	kind, rest, ok := strings.Cut(id, ":")
	if !ok {
		return "", "", "", fmt.Errorf("invalid identity %q", id)
	}
	p, q, ok := strings.Cut(rest, "#")
	if !ok {
		return "", "", "", fmt.Errorf("invalid identity %q", id)
	}
	file, e1 := url.PathUnescape(p)
	qualified, e2 := url.PathUnescape(q)
	canonical, e3 := Identity(kind, file, qualified)
	if e1 != nil || e2 != nil || e3 != nil || canonical != id {
		return "", "", "", fmt.Errorf("invalid identity %q", id)
	}
	return kind, file, qualified, nil
}

// ContentHash preserves potentially meaningful bytes while removing checkout line endings.
func ContentHash(source []byte) string {
	normalized := strings.ReplaceAll(strings.ReplaceAll(string(source), "\r\n", "\n"), "\r", "\n")
	return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(normalized)))
}
