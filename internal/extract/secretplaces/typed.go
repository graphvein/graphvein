package secretplaces

import (
	"regexp"
	"strings"
)

// This file reads passwords no name is given to: a text typed into a password
// field (SO-24), and a user with a password in one argument (SO-25).

var (
	// typing are the methods of browser tests that type a text.
	typing = map[string]bool{"fill": true, "type": true, "pressSequentially": true, "setValue": true, "addValue": true, "sendKeys": true, "send_keys": true, "typeText": true, "enterText": true}
	// pages are the receivers that take a field and a text.
	pages = map[string]bool{"page": true, "frame": true, "browser": true, "I": true}
	// passwordField is a selector or a label of a password field, and
	// otherField one of a field beside it.
	passwordField = regexp.MustCompile(`(?i)(?:^|[^a-z])[a-z]*(?:password|passwd|pwd|passphrase)(?:[-_ ]?(?:confirm(?:ation)?|repeat|input|field|again|new|old))?(?:$|[^a-z])`)
	otherField    = regexp.MustCompile(`(?i)(?:password|passwd|pwd)[-_ ]?(?:reset[-_ ]?)?(?:e-?mail|user|login|hint|code|title|policy|length|name|expir|search)`)
	selectorSign  = regexp.MustCompile(`[#.\[=]`)
	// pressedKey is a key a text of Cypress names: {enter}.
	pressedKey = regexp.MustCompile(`\{[A-Za-z+]+\}`)
)

// namesField reports a literal that names a password field.
func (c *codeReader) namesField(i int) bool {
	t := c.at(i)
	return t.kind == literal && passwordField.MatchString(t.text) && !otherField.MatchString(t.text)
}

// opening is the bracket the one at i closes, -1 when it is far away.
func (c *codeReader) opening(i int) int {
	depth := 0
	for k := i; k >= 0 && k > i-60; k-- {
		switch {
		case c.is(k, ")", "]", "}"):
			depth++
		case c.is(k, "(", "[", "{"):
			if depth--; depth == 0 {
				return k
			}
		}
	}
	return -1
}

// typed is SO-24: page.locator("#password").fill("text"),
// page.fill("#password", "text"), user.type(field("Password"), "text") and
// Capybara's fill_in "Password", with: "text".
func (c *codeReader) typed(i int) {
	t := c.at(i)
	if t.kind != word {
		return
	}
	if t.text == "fill_in" {
		k := i + 1
		if c.is(k, "(") {
			k++
		}
		if c.namesField(k) && c.is(k+1, ",") && c.is(k+2, "with") && c.is(k+3, ":") {
			c.typedText(k + 4)
		}
		return
	}
	if !typing[t.text] || !c.is(i-1, ".", "?.") || !c.is(i+1, "(") {
		return
	}
	first := i + 2
	if c.at(first).kind == literal {
		if c.is(first+1, ",") && c.at(first+2).kind == literal {
			if c.namesField(first) && (selectorSign.MatchString(c.at(first).text) || pages[c.at(i-2).text]) {
				c.typedText(first + 2)
			}
			return
		}
		// The field is an argument of a call before the method.
		for k := i - 2; c.is(k, ")"); {
			open := c.opening(k)
			if open < 0 {
				return
			}
			for n := open; n < k; n++ {
				if c.namesField(n) {
					c.typedText(first)
					return
				}
			}
			if k = open - 1; c.at(k).kind != word || !c.is(k-1, ".", "?.") {
				return
			}
			k -= 2
		}
		return
	}
	// The field is the first argument, and a call finds it.
	depth, named := 0, false
	for k := first; k < first+40 && k < len(c.ts); k++ {
		switch {
		case c.is(k, "(", "[", "{"):
			depth++
		case c.is(k, ")", "]", "}"):
			if depth--; depth < 0 {
				return
			}
		case depth > 0 && c.namesField(k):
			named = true
		case depth == 0 && c.is(k, ","):
			if named {
				c.typedText(k + 1)
			}
			return
		}
	}
}

// typedText adds the literal at i.
func (c *codeReader) typedText(i int) {
	v := c.at(i)
	if v.kind != literal || v.hole || c.used[i] {
		return
	}
	c.used[i] = true
	if text := pressedKey.ReplaceAllString(v.text, ""); c.value("password", text, true) {
		c.hides.literal(c, i, "")
		c.add(Place{Row: "SO-24", Form: FixedValue, Line: v.line, ToReplace: toBeReplaced.MatchString(text)}, noMember)
	}
}

// rubyLet is SO-4 for RSpec's let(:name) { "text" }.
func (c *codeReader) rubyLet(i int) {
	if !c.is(i, "let") {
		return
	}
	k := i + 1
	if c.is(k, "!") {
		k++
	}
	if name := c.at(k + 2); c.is(k, "(") && c.is(k+1, ":") && name.kind == word && c.is(k+3, ")") && c.is(k+4, "{") && c.at(k+5).kind == literal && c.is(k+6, "}") && c.secretName(name.text) {
		c.from = noMember
		c.fixed(k+5, name.text, false)
	}
}

var (
	// curlUser is the user curl sends: -u user:password.
	curlUser = regexp.MustCompile(`\bcurl\b[^|;]*?\s(?:-[A-Za-z]*u|--user|--proxy-user)(?:\s+|=)("[^"]*"|'[^']*'|[^\s"'|;&)]+)`)
	// encoded is a text a command turns into an Authorization header's.
	encoded  = regexp.MustCompile(`\b(?:printf|echo)\b[^|;]*?\s("[^"]*"|'[^']*'|[^\s"'|;&)]+)\s*\|\s*(?:base64|openssl\s+(?:enc\s+-)?base64)\b`)
	userPair = regexp.MustCompile(`^([^\s:/$%{}"']+):([^\s$%{}"'/][^\s$%{}"']*)$`)
)

// paired is SO-25: a user and a fixed password in one argument.
func (r *reader) paired(text string, line int) {
	if !strings.Contains(text, "curl") && !strings.Contains(text, "base64") {
		return
	}
	for _, form := range []*regexp.Regexp{curlUser, encoded} {
		for _, m := range form.FindAllStringSubmatch(text, -1) {
			p := userPair.FindStringSubmatch(strings.Trim(m[1], `"'`))
			if p == nil || isMarker(p[2]) || r.toFillIn(p[2]) || standIn(p[1], p[2]) {
				continue
			}
			r.hides.text(r, line, "", p[2])
			r.add(Place{Row: "SO-25", Form: FixedValue, Line: line, ToReplace: toBeReplaced.MatchString(p[2])}, noMember)
		}
	}
}
