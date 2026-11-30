package rust

import "testing"

// TestReqMatches checks the version requirement reading against the
// examples of the Cargo reference ("Version requirement syntax").
func TestReqMatches(t *testing.T) {
	cases := []struct {
		req, version string
		match, ok    bool
	}{
		{"1.2.3", "1.2.3", true, true}, {"1.2.3", "1.9.0", true, true}, {"1.2.3", "2.0.0", false, true}, {"1.2.3", "1.2.2", false, true},
		{"1.2", "1.2.0", true, true}, {"1", "1.9.9", true, true}, {"0.2.3", "0.2.9", true, true}, {"0.2.3", "0.3.0", false, true},
		{"0.2", "0.2.0", true, true}, {"0.0.3", "0.0.3", true, true}, {"0.0.3", "0.0.4", false, true}, {"0.0", "0.0.9", true, true},
		{"0.0", "0.1.0", false, true}, {"0", "0.9.9", true, true}, {"0", "1.0.0", false, true}, {"^0.4", "0.4.35", true, true},
		{"~1.2.3", "1.2.9", true, true}, {"~1.2.3", "1.3.0", false, true}, {"~1.2", "1.2.0", true, true}, {"~1", "1.9.0", true, true},
		{"~1", "2.0.0", false, true}, {"*", "9.9.9", true, true}, {"1.*", "1.5.0", true, true}, {"1.*", "2.0.0", false, true},
		{"1.2.*", "1.2.7", true, true}, {"1.2.*", "1.3.0", false, true}, {">= 1.2.0", "1.2.0", true, true}, {"> 1", "1.9.9", false, true},
		{"> 1", "2.0.0", true, true}, {"< 2", "1.9.9", true, true}, {"< 2", "2.0.0", false, true}, {"= 1.2.3", "1.2.3", true, true},
		{"= 1.2.3", "1.2.4", false, true}, {">= 1.2, < 1.5", "1.4.9", true, true}, {">= 1.2, < 1.5", "1.5.0", false, true},
		{"<1.2, ^1.2.2", "1.2.2", false, true}, {"1.0.0-alpha", "1.0.0", false, false}, {"1.0", "1.0.0-beta", false, false},
		{"", "1.0.0", false, false},
	}
	for _, c := range cases {
		match, ok := reqMatches(c.req, c.version)
		if match != c.match || ok != c.ok {
			t.Errorf("reqMatches(%q, %q) = %v, %v; want %v, %v", c.req, c.version, match, ok, c.match, c.ok)
		}
	}
}
