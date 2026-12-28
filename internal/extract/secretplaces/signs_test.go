package secretplaces

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
)

// TestServicesInFindsEverySign: going through a text once finds the same
// signs as a search for each of them.
func TestServicesInFindsEverySign(t *testing.T) {
	if len(services) > 64 {
		t.Fatalf("%d services, and servicesIn has 64 bits", len(services))
	}
	var pieces []string
	for _, s := range services {
		for _, sign := range s.signs {
			pieces = append(pieces, sign, sign[1:], sign[:len(sign)-1])
		}
	}
	pieces = append(pieces, "", " ", "\n", "é", "\x00")
	r := rand.New(rand.NewSource(1))
	for range 50000 {
		var b strings.Builder
		for range r.Intn(5) {
			b.WriteString(pieces[r.Intn(len(pieces))])
		}
		text, held := b.String(), servicesIn(b.String())
		for i, s := range services {
			want := slices.ContainsFunc(s.signs, func(sign string) bool { return strings.Contains(text, sign) })
			if got := held&(1<<i) != 0; got != want {
				t.Fatalf("%q: sign of %s %t, want %t", text, s.label, got, want)
			}
		}
	}
}

// TestSecondInSign: every sign of more than one character is looked for.
func TestSecondInSign(t *testing.T) {
	for _, s := range longSigns {
		if !strings.Contains(secondInSign, s[1:2]) {
			t.Errorf("%q is never found", s)
		}
	}
	for _, s := range longSigns {
		if got := tokenize("a "+s+" b", language{}, nil); len(got) != 3 || got[1].text != s {
			t.Errorf("%q is read as %v", s, got)
		}
	}
}
