package secretclass

import (
	"math/rand"
	"strings"
	"testing"
)

// TestRandomTokensAreFound measures the share of random tokens no rule
// finds, for the alphabets tokens are made of. The seed is fixed, so the
// numbers are the same on every run.
func TestRandomTokensAreFound(t *testing.T) {
	const lower, upper, digits = "abcdefghijklmnopqrstuvwxyz", "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "0123456789"
	r := rand.New(rand.NewSource(1))
	for _, c := range []struct {
		name, alphabet string
		length         int
		most           float64
	}{
		{"base62", lower + upper + digits, 20, 0.06}, {"base62", lower + upper + digits, 24, 0.03}, {"base62", lower + upper + digits, 32, 0.02}, {"base62", lower + upper + digits, 43, 0.02}, {"base62", lower + upper + digits, 64, 0.02},
		{"base64url", lower + upper + digits + "-_", 20, 0.12}, {"base64url", lower + upper + digits + "-_", 24, 0.08}, {"base64url", lower + upper + digits + "-_", 32, 0.04}, {"base64url", lower + upper + digits + "-_", 43, 0.03},
		{"lower case and digits", lower + digits, 20, 0.06}, {"lower case and digits", lower + digits, 32, 0.02}, {"upper case and digits", upper + digits, 20, 0.06}, {"upper case and digits", upper + digits, 32, 0.02},
		{"hex", digits + "abcdef", 32, 0.02}, {"hex", digits + "abcdef", 64, 0.02},
	} {
		const n = 20000
		missed := 0
		for i := 0; i < n; i++ {
			b := make([]byte, c.length)
			for j := range b {
				b[j] = c.alphabet[r.Intn(len(c.alphabet))]
			}
			if text := "/hook/" + string(b) + "/run"; MaskPathTokens(text, nil) == text {
				missed++
			}
		}
		share := float64(missed) / n
		t.Logf("%s, %d characters: %.1f %% missed", c.name, c.length, 100*share)
		if share > c.most {
			t.Errorf("%s, %d characters: %.1f %% missed, at most %.0f %%", c.name, c.length, 100*share, 100*c.most)
		}
	}
	if len(strings.Fields(commonPairs)) != 200 {
		t.Errorf("%d pairs", len(strings.Fields(commonPairs)))
	}
}
