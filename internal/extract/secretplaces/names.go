package secretplaces

import (
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/secretclass"
)

// This file decides which names of a place are shown (SO-20). A name can be
// the secret itself: the key of a map from tokens to users, or a password in
// front of a colon.

// given says how a text came to stand where a name is.
type given struct {
	// key is a key written as a literal, or a word of prose: any text can
	// stand there, not only a name a person chose.
	key bool
	// pos is the offset of the name when the brackets around it say what it
	// is a member of, -1 when within says it.
	pos int
	// within is the name of the map or section the name is a member of.
	within string
}

// noMember is a name that is no member of anything.
var noMember = given{pos: -1}

var (
	// listed are the last words of a map whose keys can be tokens or users.
	listed = map[string]bool{"TOKENS": true, "USERS": true, "KEYS": true, "APIKEYS": true, "ACCOUNTS": true, "SESSIONS": true, "PASSWORDS": true}
	// fieldNames are names no one takes for a secret, without separators.
	fieldNames = map[string]bool{"password": true, "passwd": true, "pass": true, "pwd": true, "passphrase": true, "secret": true, "token": true, "key": true, "apikey": true, "xapikey": true, "apitoken": true, "apisecret": true,
		"accesstoken": true, "refreshtoken": true, "authtoken": true, "bearertoken": true, "bottoken": true, "idtoken": true, "accesskey": true, "secretkey": true, "secretaccesskey": true, "clientsecret": true, "privatekey": true, "webhooksecret": true,
		"signingkey": true, "signingsecret": true, "encryptionkey": true, "jwtsecret": true, "authkey": true, "currentkey": true, "authorization": true, "hash": true, "user": true, "username": true, "value": true, "credential": true, "credentials": true,
		"privatetoken": true, "xauthtoken": true, "xaccesstoken": true,
		"url": true, "uri": true, "dsn": true, "host": true, "server": true, "database": true, "db": true, "redis": true, "postgres": true, "mysql": true, "mongo": true, "mongodb": true, "amqp": true, "rabbitmq": true, "broker": true,
		"default": true, "connection": true, "address": true, "endpoint": true, "cache": true, "queue": true, "backend": true, "proxy": true, "source": true, "target": true}
	settingShape = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+$`)
	// severalWords is a name of two words or more without a digit or dash.
	severalWords = regexp.MustCompile(`^[A-Za-z]+(?:[_.][A-Za-z]+)+$|^[A-Za-z]*[a-z][A-Z][A-Za-z]*$`)
)

func plainText(name string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "", ".", "").Replace(name))
}

// shown is the name a place is stored with, "" for a text that could be a
// secret. Every name of a place passes here.
func (r *reader) shown(name string, g given) string {
	tag("SO-20")
	if name == "" || len(name) > 80 || secretclass.RandomText(name) {
		return ""
	}
	last := name[strings.LastIndexByte(name, '.')+1:]
	if fieldNames[plainText(last)] && (last == name || !g.key) {
		return name
	}
	within := g.within
	if g.pos >= 0 {
		within = r.around(g.pos)
	}
	if words := secretclass.KeyWords(within); len(words) > 0 && listed[words[len(words)-1]] && !settingShape.MatchString(name) {
		return ""
	}
	if g.key && !severalWords.MatchString(name) && !settingShape.MatchString(name) {
		return ""
	}
	return name
}

// maxAround bounds the text searched for the bracket a name stands in.
const maxAround = 20000

var (
	// givenMap is what stands before the bracket of a map with a name.
	givenMap = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_-]*)["']?\]?\s*(?::[^=:{\n]{0,60})?(?::=|=>|=|:)\s*[A-Za-z0-9_.<>\[\], *&]{0,60}$`)
	// indexed is a name directly before a bracket: tokens["text"].
	indexed = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)\s*$`)
	// blockKey is the key of a YAML mapping.
	blockKey = regexp.MustCompile(`^\s*(?:- )*\s*["']?([A-Za-z_][A-Za-z0-9_.-]*)["']?\s*:`)
)

// around is the name of the map the text at pos is a member of, "" when none
// is seen: what stands before the bracket around it or, in YAML, the key the
// line is below.
func (r *reader) around(pos int) string {
	depth := 0
	for i := pos - 1; i >= 0 && i > pos-maxAround; i-- {
		switch r.source[i] {
		case '}', ']', ')':
			depth++
		case '{', '[', '(':
			if depth > 0 {
				depth--
				continue
			}
			before := r.source[max(0, i-200):i]
			m := givenMap.FindStringSubmatch(before)
			if m == nil {
				m = indexed.FindStringSubmatch(before)
			}
			if m != nil {
				return m[1]
			}
			if r.source[i] != '{' {
				depth = 0
				continue // a list or a group: look further out
			}
			return ""
		}
	}
	if r.kind == kindYAML {
		return r.above(pos)
	}
	return ""
}

// above is the key of the YAML mapping the line of pos stands in.
func (r *reader) above(pos int) string {
	start := strings.LastIndexByte(r.source[:pos], '\n') + 1
	indent := func(text string) int { return len(text) - len(strings.TrimLeft(text, " ")) }
	end := strings.IndexByte(r.source[start:], '\n')
	if end < 0 {
		end = len(r.source) - start
	}
	own := indent(r.source[start : start+end])
	for start > 0 && pos-start < maxAround {
		stop := start - 1
		start = strings.LastIndexByte(r.source[:stop], '\n') + 1
		text := r.source[start:stop]
		if trimmed := strings.TrimSpace(text); trimmed == "" || trimmed[0] == '#' || indent(text) > own {
			continue
		}
		if m := blockKey.FindStringSubmatch(text); m != nil && (indent(text) < own || strings.HasSuffix(strings.TrimSpace(text), ":")) {
			return m[1]
		}
		if indent(text) == 0 {
			return ""
		}
	}
	return ""
}

// nameBefore is the name a token or key at offset is given to on its line,
// as it is shown; "" when the line says none.
func (r *reader) nameBefore(offset int) (name, shown string) {
	start := strings.LastIndexByte(r.source[:offset], '\n') + 1
	m := givenBefore.FindStringSubmatchIndex(r.source[start:offset])
	if m == nil {
		return "", ""
	}
	name = r.source[start+m[2] : start+m[3]]
	if r.source[start+m[3]:offset] == ":" {
		return "", "" // user:token
	}
	g := given{pos: start + m[2]}
	quoted := m[2] > 0 && strings.IndexByte("\"'", r.source[start+m[2]-1]) >= 0
	g.key = r.kind == kindNone || quoted && r.kind == kindCode && !settingsMap.MatchString(r.file)
	return name, r.shown(name, g)
}

// settingsMap are the languages whose files are maps of settings: there a
// literal key is a name.
var settingsMap = regexp.MustCompile(`(?i)\.(?:json|jsonc|json5|php)$`)
