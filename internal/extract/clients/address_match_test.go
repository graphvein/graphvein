package clients

import "testing"

// TestAddressTests checks which conditions hold for an address with unread
// parts: `*` stands for one, a leading one for a base address.
func TestAddressTests(t *testing.T) {
	address := func(text string) []piece {
		var out []piece
		start := 0
		for i := 0; i <= len(text); i++ {
			if i == len(text) || text[i] == '*' {
				if i > start {
					out = append(out, piece{literal: true, text: text[start:i]})
				}
				if i < len(text) {
					out = append(out, piece{expression: expr{Kind: "identifier", Name: "x"}})
				}
				start = i + 1
			}
		}
		return out
	}
	docker := `endpoints\/(?<id>\d+)\/docker\/`
	for _, c := range []struct {
		test    addressTest
		address string
		want    answer
	}{
		{addressTest{kind: "match", text: docker}, "/endpoints/*/docker/info", unknownAnswer},
		{addressTest{kind: "match", text: docker}, "/endpoints/7/docker/info", always},
		{addressTest{kind: "match", text: docker}, "/endpoints/*/kubernetes/*", never},
		{addressTest{kind: "match", text: docker}, "/endpoints/*/*/info", unknownAnswer},
		{addressTest{kind: "match", text: docker}, "/settings/*", never},
		{addressTest{kind: "match", text: docker}, "*/settings", unknownAnswer},
		{addressTest{kind: "match", text: docker, negated: true}, "/settings/*", always},
		{addressTest{kind: "match", text: "DOCKER", flags: "i"}, "/docker", always},
		{addressTest{kind: "match", text: `^\/v\d$`}, "/v*", unknownAnswer},
		{addressTest{kind: "match", text: `^\/v\d$`}, "/v*/x", never},
		{addressTest{kind: "match", text: `(?!x)a`}, "/b", unknownAnswer},
		{addressTest{kind: "match", text: "a", flags: "y"}, "/b", unknownAnswer},
		{addressTest{kind: "includes", text: "/auth/"}, "/users/*", never},
		{addressTest{kind: "includes", text: "auth"}, "/users/*", unknownAnswer},
		{addressTest{kind: "starts", text: "/api"}, "/api/*", always},
		{addressTest{kind: "starts", text: "/api"}, "/v2/*", never},
		{addressTest{kind: "starts", text: "http"}, "*/v2", unknownAnswer},
		{addressTest{kind: "ends", text: "/me"}, "/users/me", always},
		{addressTest{kind: "ends", text: "/me"}, "/users/*/posts", never},
		{addressTest{kind: "unknown"}, "/x", unknownAnswer},
	} {
		if got := c.test.holds(address(c.address), new(int)); got != c.want {
			t.Errorf("%+v on %s: %v, want %v", c.test, c.address, got, c.want)
		}
	}
}
