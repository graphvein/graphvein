package typescript

import "testing"

// TestUnicodeEscapeRange checks the \u escapes of the entry capture's
// lexing: four hex digits and braced code points up to U+10FFFF decode,
// anything past the last code point (or past 32 bits) is no escape and
// stays as written.
func TestUnicodeEscapeRange(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`a`, "a"},
		{`￿`, "￿"},
		{`\u{61}`, "a"},
		{`\u{10FFFF}`, "\U0010FFFF"},
		{`\u{110000}`, `\u{110000}`},
		{`\u{FFFFFFFF}`, `\u{FFFFFFFF}`},
		{`\u{100000000}`, `\u{100000000}`},
		{`\u{FFFFFFFFFFFFFFFFFFFF}`, `\u{FFFFFFFFFFFFFFFFFFFF}`},
		{`\u00G1`, `\u00G1`},
		{`\u+061`, `\u+061`},
		{`\u006`, `\u006`},
	}
	for _, c := range cases {
		if got := decodeIdentifier(c.in); got != c.want {
			t.Errorf("decodeIdentifier(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, in := range []string{`\u{110000}`, `\u{FFFFFFFF}`, `\u{100000000}`} {
		if got := decodeEscape(in); got != in[1:] {
			t.Errorf("decodeEscape(%q) = %q, want the escape as written without its backslash", in, got)
		}
	}
	if got := decodeEscape(`￿`); got != "￿" {
		t.Errorf("decodeEscape(`\\uFFFF`) = %q", got)
	}
}
