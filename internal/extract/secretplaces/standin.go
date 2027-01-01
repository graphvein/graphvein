package secretplaces

import (
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/secretclass"
)

var (
	// pretends are words that say of any value that it only looks like one.
	pretends = map[string]bool{"mock": true, "mocked": true, "fake": true, "dummy": true, "stub": true}
	// tries are words that say it of a key or a token. A password may be
	// "test" where a program runs.
	tries = map[string]bool{"test": true, "testing": true, "tests": true, "example": true, "sample": true, "loadtest": true}
	// notSet is a text that ends by saying that nothing is set: NO-DEFINED, "API
	// key not configured".
	notSet = regexp.MustCompile(`(?i)^(?:[a-z']+[-_ ]+)*(?:no|not)[-_ ]+(?:set|defined|configured|provided)(?:[-_ ]+yet)?[.!]?$`)
	// supabaseConfig is the file in which env(NAME) stands for a variable.
	supabaseConfig = regexp.MustCompile(`(?:^|/)supabase/config\.toml$`)
	envCall        = regexp.MustCompile(`^env\(\s*[A-Za-z_][A-Za-z0-9_]*\s*\)$`)
	// settingName is the name of a setting of several words, and shownPrefix
	// what a bundler wants before the name of one that a page may read.
	settingName = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+$`)
	shownPrefix = regexp.MustCompile(`^(?:VITE|NEXT_PUBLIC|NUXT_PUBLIC|REACT_APP|EXPO_PUBLIC|GATSBY|PUBLIC|VUE_APP)_`)
	nameText    = regexp.MustCompile(`^[a-z]+(?:_[a-z]+)+$`)
)

// writtenWord reports a word people write, with a digit or two in it at most
// (`e2b`, `slant3d`): a part of a generated secret has more.
func writtenWord(w string) bool {
	digits := 0
	for i, c := range w {
		switch {
		case c >= 'a' && c <= 'z':
		case c >= '0' && c <= '9' && i > 0:
			digits++
		default:
			return false
		}
	}
	return len(w) <= 14 && digits <= 2
}

// pretendValue reports a value whose own words say that it stands for one
// (`mock-e2b-api-key`, `test-key`, `load-test`), and one that is a name built
// from a word of the name it is given to (`grant_expert_credential:
// "expert_admin"`). A view hides both all the same.
func (r *reader) pretendValue(name, value string) bool {
	if r.hides != nil {
		return false
	}
	words := strings.FieldsFunc(strings.ToLower(value), func(c rune) bool { return c == '-' || c == '_' || c == '.' || c == ' ' })
	password := passwordEnd.MatchString(name)
	if len(words) > 0 && !slices.ContainsFunc(words, func(w string) bool { return !writtenWord(w) }) {
		for _, w := range words {
			w = strings.TrimRight(w, "0123456789")
			if pretends[w] || tries[w] && !password && r.group != GroupDeployment {
				return true
			}
		}
	}
	if password || r.group == GroupDeployment || !nameText.MatchString(value) {
		return false
	}
	given := secretclass.KeyWords(name)
	return slices.ContainsFunc(given[:max(0, len(given)-1)], func(w string) bool { return len(w) > 2 && slices.Contains(words, strings.ToLower(w)) }) && !slices.ContainsFunc(words, func(w string) bool { return secretEnds.MatchString(strings.ToUpper(w)) })
}

// saysNone reports a fallback that says that nothing is set. A view hides it
// all the same.
func (r *reader) saysNone(value string) bool { return r.hides == nil && notSet.MatchString(value) }

// named reports a value that only names where the real one comes from: env(NAME)
// in Supabase's config.toml, and a text in capitals that is or ends with the
// name it is given to, which a container replaces when it starts
// (`VITE_SENTRY_DSN=SHOP_SENTRY_DSN`). A view hides both all the same.
func (r *reader) named(name, value string) bool {
	if r.hides != nil {
		return false
	}
	if supabaseConfig.MatchString(r.file) && envCall.MatchString(value) {
		return true
	}
	if !settingName.MatchString(name) || !settingName.MatchString(value) {
		return false
	}
	if value == name || strings.HasSuffix(value, "_"+name) {
		return true
	}
	own := shownPrefix.ReplaceAllString(name, "")
	return own != name && settingName.MatchString(own) && (value == own || strings.HasSuffix(value, "_"+own))
}
