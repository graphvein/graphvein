package secretclass

import (
	"math/rand"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The expressions parameterValues and userPasswords are written out from.
var (
	parameterExpression = regexp.MustCompile("(?:[?&;#]|\\\\u0026|&amp;)[A-Za-z_][A-Za-z0-9_.\\-\\[\\]]*=([^\\s\"'`&;#<>\\\\]+)")
	userExpression      = regexp.MustCompile("[^\\s\"'`@/:]+:([^\\s\"'`@/]+)@")
)

// TestScansFindWhatTheExpressionsFind compares the two scans with their
// expressions on random texts made of the pieces that matter to them.
func TestScansFindWhatTheExpressionsFind(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	pieces := []string{"?", "&", ";", "#", "&amp;", "\\u0026", "\\", "=", "=", "a", "Zz", "_", "9", ".", "-", "[", "]", " ", "\n", "\v", "\"", "'", "`", "<", ">", "@", "@", ":", ":", "/", "é", "\xff", "\u2028", "amp;", "u0026", "?a=b", "u:p@"}
	found := 0
	for range 200000 {
		var b strings.Builder
		for range 1 + r.Intn(14) {
			b.WriteString(pieces[r.Intn(len(pieces))])
		}
		text := b.String()
		for _, c := range []struct {
			name       string
			expression *regexp.Regexp
			scan       func(string) []span
		}{{"parameterValues", parameterExpression, parameterValues}, {"userPasswords", userExpression, userPasswords}} {
			var want []span
			for _, m := range c.expression.FindAllStringSubmatchIndex(text, -1) {
				want = append(want, span{m[2], m[3]})
			}
			if got := c.scan(text); !slices.Equal(got, want) {
				t.Fatalf("%s(%q) = %v, want %v", c.name, text, got, want)
			}
			found += len(want)
		}
	}
	if found < 10000 {
		t.Errorf("only %d matches", found)
	}
}

// TestWebhookSigns: every address webhook finds holds one of the texts that
// decide whether it is looked for.
func TestWebhookSigns(t *testing.T) {
	secret := strings.Repeat("aB3", 5)
	for _, address := range []string{"hooks.slack.com/services/T0/B0/", "hooks.slack.com/workflows/", "hooks.slack.com/triggers/", "discord.com/api/webhooks/1/", "discordapp.com/api/v10/webhooks/1/",
		"api.telegram.org/bot", "api.telegram.org/file/bot", "x/services/TABCDEF/BABCDEF/", "x/services/T01/B01/", "x/services/T012/${bot}/", "x/services/{team}/B012/", "hooks.slack.com/services/${team}/${bot}/", "x/webhooks/123456/", "x/bot123456:"} {
		text := address + secret
		if webhook.FindString(text) == "" || !holdsOne(text, webhookSigns) {
			t.Errorf("%s: found %q, sign %v", address, webhook.FindString(text), holdsOne(text, webhookSigns))
		}
		// A short last part is one too.
		if got := MaskPathTokens(address+"q7w8e9r0t1y2", nil); strings.Contains(got, "q7w8") {
			t.Errorf("%s: %q", address, got)
		}
	}
}
