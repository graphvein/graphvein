package contract

import (
	"net/url"
	"strings"
	"testing"
)

// TestEscapeEveryByte: letters, digits and -._~ stay, every other byte is
// written as %XX, the slash only when it is no part of a path.
func TestEscapeEveryByte(t *testing.T) {
	const plain = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
	for c := range 256 {
		s := "a" + string([]byte{byte(c)}) + "b"
		for _, slash := range []bool{false, true} {
			got := escape(s, slash)
			if stays := strings.IndexByte(plain, byte(c)) >= 0 || slash && c == '/'; stays != (got == s) {
				t.Errorf("%q, slash %t: %q", s, slash, got)
			}
			if back, err := url.PathUnescape(got); err != nil || back != s {
				t.Errorf("%q reads back as %q, %v", got, back, err)
			}
			if got != s && got != "a%"+strings.ToUpper(got[2:4])+"b" {
				t.Errorf("%q is not in capitals", got)
			}
		}
	}
}
